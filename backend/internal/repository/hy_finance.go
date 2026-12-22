package repository

import (
	"context"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/service"
)

// The admin mutation and its financial record must either both commit or both roll back.
// Other balance mutations retain their existing queries.
const adminFinanceSQL = `
WITH target AS (
 SELECT id,balance FROM users WHERE id=$2 AND deleted_at IS NULL FOR UPDATE
), change AS (
 UPDATE users u SET balance=CASE WHEN $3::boolean THEN $1::numeric ELSE t.balance+$1 END,updated_at=now()
 FROM target t WHERE u.id=t.id AND ($3 OR t.balance+$1>=0)
 RETURNING u.id,t.balance AS previous,u.balance
), recorded AS (
 INSERT INTO hy_finance_events(source,kind,user_id,actor,credits,before_balance,after_balance,channel,cash,paid_at,note)
 SELECT 'admin:'||gen_random_uuid(),'admin',id,nullif($4::bigint,0),balance-previous,previous,balance,
 $5,nullif($6,'')::numeric,CASE WHEN $6<>'' THEN now() END,left($7,300) FROM change WHERE balance<>previous
)
SELECT previous,balance FROM change`

func scanFinanceAdjustment(ctx context.Context, c *dbent.Client, original string, n float64, id int64, set bool) (service.BalanceChange, bool, error) {
	a, yes := service.FinanceAdjustmentFrom(ctx)
	if !yes {
		return scanBalanceChange(ctx, c, original, n, id)
	}
	return scanBalanceChange(ctx, c, adminFinanceSQL, n, id, set, a.Actor, a.Channel, a.Received, a.Note)
}
