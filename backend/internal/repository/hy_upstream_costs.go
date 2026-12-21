package repository

import (
	"context"
	"encoding/json"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

// Resolve only the inputs needed for pre-upgrade rows. Never read an API key
// or put raw URLs, probe payloads or credentials in the dashboard response.
type legacyCostAccount struct {
	ID int64 `json:"id"`
	service.CostDeclaration
	Hosts   map[string]string `json:"hosts"`
	Covered map[string]bool   `json:"covered"`
}

func (r *usageLogRepository) legacyCostAccounts(ctx context.Context) (string, error) {
	rows, err := r.sql.QueryContext(ctx, `
 SELECT id,platform,type,jsonb_build_object('base_url',credentials->'base_url',
 'api_protocol',credentials->'api_protocol','api_base_urls',credentials->'api_base_urls'),
 extra->'upstream_billing_probe',now() FROM accounts`)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	accounts := make([]legacyCostAccount, 0)
	for rows.Next() {
		var a service.Account
		var creds, probe []byte
		var now time.Time
		if err := rows.Scan(&a.ID, &a.Platform, &a.Type, &creds, &probe, &now); err != nil {
			return "", err
		}
		if json.Unmarshal(creds, &a.Credentials) != nil {
			continue
		}
		var snapshot map[string]any
		if len(probe) > 0 && json.Unmarshal(probe, &snapshot) == nil {
			a.Extra = map[string]any{service.UpstreamBillingProbeExtraKey: snapshot}
		}
		c := legacyCostAccount{ID: a.ID, CostDeclaration: a.CostDeclarationAt(now), Hosts: map[string]string{}, Covered: map[string]bool{}}
		for _, p := range []string{"", service.APIProtocolChatCompletions, service.APIProtocolResponses, service.APIProtocolAnthropic} {
			c.Hosts[p], c.Covered[p] = a.CostRoute(p)
		}
		accounts = append(accounts, c)
	}
	if err := rows.Err(); err != nil {
		return "", err
	}
	b, err := json.Marshal(accounts)
	return string(b), err
}

// New requests never inherit a later declaration, even when the stored rate
// is zero. For legacy data apply today's schedule at each request's local time.
const upstreamCostsSQL = `
WITH config AS MATERIALIZED (
 SELECT c.*,CASE WHEN c.zone<>'' AND c.zone IN (SELECT name FROM pg_timezone_names) THEN c.zone END AS valid_zone
 FROM jsonb_to_recordset($3::jsonb) AS c(id bigint,hosts jsonb,covered jsonb,
   base_rate numeric,peak_rate numeric,zone text,start_min int,end_min int)

), usage AS (
 SELECT l.*,u.role,
   CASE WHEN l.upstream_endpoint IN ('/v1/messages','/messages') THEN 'anthropic'
        WHEN l.upstream_endpoint IN ('/v1/responses','/responses','/v1/responses/compact','/responses/compact') THEN 'responses'
        WHEN l.upstream_endpoint IN ('/v1/chat/completions','/chat/completions') THEN 'chat_completions'
        ELSE '' END AS protocol
 FROM usage_logs l LEFT JOIN users u ON u.id=l.user_id
 WHERE l.created_at >= ($1::date::timestamp AT TIME ZONE 'Asia/Shanghai')
   AND l.created_at < (($2::date+1)::timestamp AT TIME ZONE 'Asia/Shanghai')
   AND l.created_at <= now()
), attributed AS (
 SELECT l.*,
   nullif(CASE WHEN l.hy_declared_rate IS NOT NULL THEN l.hy_upstream_host
               ELSE c.hosts->>l.protocol END,'') AS host,
   CASE WHEN l.billing_mode='token' THEN
     CASE WHEN l.hy_declared_rate IS NOT NULL THEN l.hy_declared_rate
          WHEN c.covered->>l.protocol='true' THEN
            CASE WHEN c.zone='' THEN c.base_rate
                 WHEN c.valid_zone IS NOT NULL THEN
                   CASE WHEN (l.created_at AT TIME ZONE c.valid_zone)::time >= c.start_min * interval '1 minute'
                         AND (l.created_at AT TIME ZONE c.valid_zone)::time < c.end_min * interval '1 minute'
                        THEN c.peak_rate ELSE c.base_rate END END
     END END AS applied,
   coalesce(l.account_stats_cost,l.total_cost,0) AS price
 FROM usage l LEFT JOIN config c ON l.hy_declared_rate IS NULL AND c.id=l.account_id
), buckets AS MATERIALIZED (
 SELECT (created_at AT TIME ZONE 'Asia/Shanghai')::date AS day,
        account_id,group_id,host,
        coalesce(nullif(requested_model,''),model) AS requested,
        coalesce(nullif(upstream_model,''),model) AS model,
        coalesce(account_rate_multiplier,1) AS rate,rate_multiplier AS user_rate,
        CASE WHEN role='admin' THEN 'admin'
             WHEN role='user' AND billing_type=0 THEN 'wallet'
             WHEN role='user' AND billing_type=1 THEN 'subscription'
             ELSE 'other' END AS scope,
        CASE WHEN host IS NOT NULL AND applied>0 AND applied<=100 THEN applied END AS declared_rate,
        hy_declared_rate IS NULL AS legacy,
        count(*) AS requests,
        sum(input_tokens::bigint+output_tokens+cache_creation_tokens+cache_read_tokens) AS tokens,
        sum(actual_cost) AS charged,sum(price) AS base,
        count(*) FILTER(WHERE account_stats_cost IS NULL) AS fallback,
        count(*) FILTER(WHERE price<=0) AS unpriced,
        sum(actual_cost) FILTER(WHERE price>0) AS comparable,
        sum(price) FILTER(WHERE price>0) AS priced
 FROM attributed
 GROUP BY 1,2,3,4,5,6,7,8,9,10,11,(account_stats_cost IS NULL)
 LIMIT 10001
), factors AS (
 SELECT *, CASE WHEN host IN ('hubway.cc','z.hubway.cc') THEN 0.1 ELSE 1 END AS conversion
 FROM buckets
), report AS (
 SELECT b.day,b.host,b.account_id,a.name AS account_name,b.group_id,g.name AS group_name,b.requested,b.model,b.scope,
        b.rate,b.user_rate,b.declared_rate,b.conversion,b.declared_rate*b.conversion AS factor,
        CASE WHEN declared_rate IS NULL THEN 'unavailable' WHEN legacy THEN 'history' ELSE 'snapshot' END AS source,
        requests,tokens,fallback,charged::text,base::text,(base*rate)::text AS original,
        CASE WHEN declared_rate IS NULL THEN requests ELSE unpriced END AS unchecked,
        coalesce(priced*declared_rate*conversion,0)::text AS cost,
        CASE WHEN declared_rate IS NOT NULL THEN coalesce(comparable,0) ELSE 0 END::text AS matched
 FROM factors b LEFT JOIN accounts a ON a.id=b.account_id LEFT JOIN groups g ON g.id=b.group_id
)
SELECT json_build_object(
 'as_of',now(),'since',(SELECT (min(created_at) AT TIME ZONE 'Asia/Shanghai')::date FROM usage_logs),
 'overflow',(SELECT count(*)>10000 FROM buckets),
 'rows',CASE WHEN (SELECT count(*)<=10000 FROM buckets) THEN
     coalesce((SELECT json_agg(report) FROM report),'[]') ELSE '[]'::json END
)`

func (r *usageLogRepository) UpstreamCosts(ctx context.Context, start, end string) (json.RawMessage, error) {
	config, err := r.legacyCostAccounts(ctx)
	if err != nil {
		return nil, err
	}
	var data []byte
	err = scanSingleRow(ctx, r.sql, upstreamCostsSQL, []any{start, end, config}, &data)
	return json.RawMessage(data), err
}
