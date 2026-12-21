package repository

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// Build in bounded transactions. The day marker survives restarts, even for
// empty days. Always publish the newest missing days first. Revisit recent
// days and rotate through older days to pick up delayed ingestion.
func (r *dashboardAggregationRepository) SyncUserDays(ctx context.Context) error {
	db, ok := r.sql.(*sql.DB)
	if !ok {
		return nil
	}
	for n := 0; n < 16; n++ {
		if n > 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(80 * time.Millisecond):
			}
		}
		done, err := buildUserDay(ctx, db, n == 0)
		if err != nil || done {
			return err
		}
	}
	return nil
}

func buildUserDay(ctx context.Context, db *sql.DB, prune bool) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	var locked bool
	if err = tx.QueryRowContext(ctx, "SELECT pg_try_advisory_xact_lock(hashtext('hy_user_days'))").Scan(&locked); err != nil || !locked {
		return true, err
	}
	if prune {
		if _, err = tx.ExecContext(ctx, `DELETE FROM hy_user_days WHERE day < (now() AT TIME ZONE 'Asia/Shanghai')::date-729`); err != nil {
			return false, err
		}
	}
	var date string
	err = tx.QueryRowContext(ctx, `
 WITH bounds AS (
  SELECT (now() AT TIME ZONE 'Asia/Shanghai')::date AS today,
         (min(created_at) AT TIME ZONE 'Asia/Shanghai')::date AS oldest FROM usage_logs
 ), days AS (
  SELECT today-i AS d,today FROM bounds CROSS JOIN generate_series(1,729) i
  WHERE today-i>=oldest OR EXISTS(SELECT 1 FROM hy_user_days z WHERE z.day=today-i AND z.built_at IS NULL)
     OR (today-i=(SELECT max(day)+1 FROM hy_user_days) AND (oldest IS NULL OR today-i<oldest))
 )
 SELECT d::text FROM days LEFT JOIN hy_user_days h ON h.day=d
 WHERE NOT COALESCE(h.archived,false) AND
  (h.built_at IS NULL OR h.built_at < now()-CASE WHEN d>=today-2 THEN interval '15 minutes' ELSE interval '24 hours' END)
 ORDER BY (h.day IS NOT NULL AND h.built_at IS NULL) DESC,h.built_at NULLS FIRST,d DESC LIMIT 1`).Scan(&date)
	if err == sql.ErrNoRows {
		var more bool
		if err = tx.QueryRowContext(ctx, "SELECT hy_refresh_user_month()").Scan(&more); err != nil {
			return false, err
		}
		return !more, tx.Commit()
	}
	if err != nil {
		return false, err
	}
	if _, err = tx.ExecContext(ctx, "SELECT hy_build_user_day($1::date)", date); err != nil {
		return false, err
	}
	return false, tx.Commit()
}

// Seal a day from the last full snapshot BEFORE either batch deletion or
// partition removal. A partial cleanup can safely retry without overwriting
// archived totals from an incomplete set of remaining logs.
func (r *dashboardAggregationRepository) ArchiveUserDays(ctx context.Context, cutoff time.Time) error {
	db, ok := r.sql.(*sql.DB)
	if !ok {
		return nil
	}
	rows, err := db.QueryContext(ctx, `
 WITH b AS (SELECT (now() AT TIME ZONE 'Asia/Shanghai')::date AS today,
  (min(created_at) AT TIME ZONE 'Asia/Shanghai')::date AS oldest FROM usage_logs)
 SELECT (today-i)::text FROM b CROSS JOIN generate_series(1,729) i
 LEFT JOIN hy_user_days h ON h.day=today-i
 WHERE (today-i>=oldest OR h.day IS NOT NULL) AND ((today-i)::timestamp AT TIME ZONE 'Asia/Shanghai')<$1
 AND NOT coalesce(archived,false) ORDER BY 1 LIMIT 17`, cutoff)
	if err != nil {
		return err
	}
	defer rows.Close()
	var dates []string
	for rows.Next() {
		var d string
		if err = rows.Scan(&d); err != nil {
			return err
		}
		dates = append(dates, d)
	}
	if err = rows.Err(); err != nil {
		return err
	}
	for i, d := range dates {
		if i == 16 {
			return fmt.Errorf("user history archive pending, retry next cycle")
		}
		step, cancel := context.WithTimeout(ctx, 12*time.Second)
		_, err = db.ExecContext(step, "SELECT hy_build_user_day($1::date,true)", d)
		cancel()
		if err != nil {
			return err
		}
	}
	return nil
}
