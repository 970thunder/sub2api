package repository

import (
	"context"
	"database/sql"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/lib/pq"
	"time"
)

// The active window adds one append per settled batch, never a dashboard scan.
// Keep a small clock-skew margin. PostgreSQL decides the accounting day.
func recordNewYearCharges(ctx context.Context, tx *sql.Tx, cmds []*service.UsageBillingCommand, indexes []int) error {
	now := time.Now().UTC()
	if now.Before(service.NewYearOpening().Add(-time.Minute)) || now.After(time.Date(2027, 1, 16, 0, 1, 0, 0, time.UTC)) {
		return nil
	}
	var ids, keys []int64
	var requests, amounts []string
	for _, i := range indexes {
		c := cmds[i]
		if !c.CampaignText || c.SubscriptionID != nil || c.BillingType != 0 || c.BalanceCost <= 0 {
			continue
		}
		ids = append(ids, c.UserID)
		keys = append(keys, c.APIKeyID)
		requests = append(requests, c.RequestID)
		amounts = append(amounts, usageBillingAmount(c.BalanceCost).StringFixed(8))
	}
	if len(ids) == 0 {
		return nil
	}
	return insertNewYearCharges(ctx, tx, ids, keys, requests, amounts)
}
func insertNewYearCharges(ctx context.Context, tx *sql.Tx, ids, keys []int64, requests, amounts []string) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO hy_campaign_charges(user_id,api_key_id,request_id,amount,day)
 SELECT uid,k,r,a,(now() AT TIME ZONE 'UTC')::date FROM unnest($1::bigint[],$2::bigint[],$3::text[],$4::numeric[]) u(uid,k,r,a)
 WHERE a>0 AND EXISTS (SELECT 1 FROM hy_campaigns WHERE id=2027 AND now()>=opens AND now()<spend_end) ON CONFLICT DO NOTHING`, pq.Array(ids), pq.Array(keys), pq.Array(requests), pq.Array(amounts))
	return err
}
