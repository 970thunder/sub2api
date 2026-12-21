package repository

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

func (r *opsRepository) GetOpenAITokenStats(ctx context.Context, filter *service.OpsOpenAITokenStatsFilter) (*service.OpsOpenAITokenStatsResponse, error) {
	if r == nil || r.db == nil {
		return nil, fmt.Errorf("nil ops repository")
	}
	if filter == nil {
		return nil, fmt.Errorf("nil filter")
	}
	if filter.StartTime.IsZero() || filter.EndTime.IsZero() {
		return nil, fmt.Errorf("start_time/end_time required")
	}
	// 允许 start_time == end_time（结果为空），与 service 层校验口径保持一致。
	if filter.StartTime.After(filter.EndTime) {
		return nil, fmt.Errorf("start_time must be <= end_time")
	}

	dashboardFilter := &service.OpsDashboardFilter{
		StartTime: filter.StartTime.UTC(),
		EndTime:   filter.EndTime.UTC(),
		Platform:  strings.TrimSpace(strings.ToLower(filter.Platform)),
		GroupID:   filter.GroupID,
	}

	join, where, baseArgs, next := buildUsageWhere(dashboardFilter, dashboardFilter.StartTime, dashboardFilter.EndTime, 1)

	if filter.ByAccount {
		// On-demand only. One indexed time range scan, bounded wait and result.
		if filter.EndTime.Sub(filter.StartTime) > 24*time.Hour {
			return nil, fmt.Errorf("account breakdown exceeds one day")
		}
		queryCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
		defer cancel()
		// Resolve current display names only for the top routes. Keep historical
		// samples even if a group or account has since been deleted.
		q := `WITH routes AS (
  SELECT ul.group_id, ul.account_id, ul.model,
         COALESCE(ul.service_tier, '') AS tier, COALESCE(ul.reasoning_effort, '') AS effort,
         COUNT(*) AS samples, COUNT(*) FILTER (WHERE ul.first_token_ms >= 30000) AS slow,
         ROUND(percentile_cont(0.5) WITHIN GROUP (ORDER BY ul.first_token_ms))::bigint AS p50,
         ROUND(percentile_cont(0.95) WITHIN GROUP (ORDER BY ul.first_token_ms))::bigint AS p95,
         COUNT(*) OVER() AS total
  FROM usage_logs ul ` + join + " " + where + ` AND ul.first_token_ms IS NOT NULL
  GROUP BY 1,2,3,4,5
  ORDER BY slow DESC, p95 DESC, 1,2,3,4,5 LIMIT 50
)
SELECT r.*, COALESCE(g.name, ''), COALESCE(a.name, '')
FROM routes r
LEFT JOIN groups g ON g.id = r.group_id AND g.deleted_at IS NULL
LEFT JOIN accounts a ON a.id = r.account_id AND a.deleted_at IS NULL
ORDER BY r.slow DESC, r.p95 DESC, r.group_id, r.account_id, r.model, r.tier, r.effort`
		rows, err := r.db.QueryContext(queryCtx, q, baseArgs...)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		resp := &service.OpsOpenAITokenStatsResponse{TimeRange: filter.TimeRange, StartTime: dashboardFilter.StartTime, EndTime: dashboardFilter.EndTime, Platform: dashboardFilter.Platform, GroupID: filter.GroupID, Items: []*service.OpsOpenAITokenStatsItem{}}
		for rows.Next() {
			var x service.OpsTTFTRoute
			if err := rows.Scan(&x.GroupID, &x.AccountID, &x.Model, &x.Tier, &x.Effort, &x.Samples, &x.Slow, &x.P50, &x.P95, &resp.Total, &x.GroupName, &x.AccountName); err != nil {
				return nil, err
			}
			resp.Routes = append(resp.Routes, x)
		}
		return resp, rows.Err()
	}

	baseCTE := `
WITH stats AS (
  SELECT
    ul.model AS model,
    COUNT(*)::bigint AS request_count,
    ROUND(
      1000.0 * (SUM(ul.output_tokens) FILTER (WHERE ul.duration_ms > 0 AND ul.output_tokens > 0))
      / (SUM(ul.duration_ms) FILTER (WHERE ul.duration_ms > 0 AND ul.output_tokens > 0)),
      2
    )::float8 AS avg_tokens_per_sec,
    ROUND(AVG(ul.first_token_ms)::numeric, 2)::float8 AS avg_first_token_ms,
    COALESCE(SUM(ul.output_tokens), 0)::bigint AS total_output_tokens,
    COALESCE(ROUND(AVG(ul.duration_ms)::numeric, 0), 0)::bigint AS avg_duration_ms,
    COUNT(CASE WHEN ul.first_token_ms IS NOT NULL THEN 1 END)::bigint AS requests_with_first_token
  FROM usage_logs ul
  ` + join + `
  ` + where + `
  GROUP BY ul.model
)
`

	countSQL := baseCTE + `SELECT COUNT(*) FROM stats`
	var total int64
	if err := r.db.QueryRowContext(ctx, countSQL, baseArgs...).Scan(&total); err != nil {
		return nil, err
	}

	querySQL := baseCTE + `
SELECT
  model,
  request_count,
  avg_tokens_per_sec,
  avg_first_token_ms,
  total_output_tokens,
  avg_duration_ms,
  requests_with_first_token
FROM stats
ORDER BY request_count DESC, model ASC`

	args := make([]any, 0, len(baseArgs)+2)
	args = append(args, baseArgs...)

	if filter.IsTopNMode() {
		querySQL += fmt.Sprintf("\nLIMIT $%d", next)
		args = append(args, filter.TopN)
	} else {
		offset := (filter.Page - 1) * filter.PageSize
		querySQL += fmt.Sprintf("\nLIMIT $%d OFFSET $%d", next, next+1)
		args = append(args, filter.PageSize, offset)
	}

	rows, err := r.db.QueryContext(ctx, querySQL, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	items := make([]*service.OpsOpenAITokenStatsItem, 0, 32)
	for rows.Next() {
		item := &service.OpsOpenAITokenStatsItem{}
		var avgTPS sql.NullFloat64
		var avgFirstToken sql.NullFloat64
		if err := rows.Scan(
			&item.Model,
			&item.RequestCount,
			&avgTPS,
			&avgFirstToken,
			&item.TotalOutputTokens,
			&item.AvgDurationMs,
			&item.RequestsWithFirstToken,
		); err != nil {
			return nil, err
		}
		if avgTPS.Valid {
			v := avgTPS.Float64
			item.AvgTokensPerSec = &v
		}
		if avgFirstToken.Valid {
			v := avgFirstToken.Float64
			item.AvgFirstTokenMs = &v
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	resp := &service.OpsOpenAITokenStatsResponse{
		TimeRange: strings.TrimSpace(filter.TimeRange),
		StartTime: dashboardFilter.StartTime,
		EndTime:   dashboardFilter.EndTime,
		Platform:  dashboardFilter.Platform,
		GroupID:   dashboardFilter.GroupID,
		Items:     items,
		Total:     total,
	}
	if filter.IsTopNMode() {
		topN := filter.TopN
		resp.TopN = &topN
	} else {
		resp.Page = filter.Page
		resp.PageSize = filter.PageSize
	}
	return resp, nil
}
