package admin

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

type financeConsole struct {
	mail interface {
		SendGift(context.Context, string, string, string, string) error
	}
	billing   *service.BillingCacheService
	keys      *service.APIKeyService
	db        *sql.DB
	secrets   service.SecretEncryptor
	http      *http.Client
	dashboard *service.DashboardService
}

func ProvideDashboardWithFinance(s *service.DashboardService, a *service.DashboardAggregationService, db *sql.DB, enc service.SecretEncryptor, mail *service.EmailService, billing *service.BillingCacheService, keys *service.APIKeyService) *DashboardHandler {
	h := NewDashboardHandler(s, a)
	h.finance = &financeConsole{mail: mail, billing: billing, keys: keys, db: db, secrets: enc, dashboard: s, http: &http.Client{Timeout: 9 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
	go h.finance.run()
	go h.finance.runCampaign()
	return h
}
func (h *DashboardHandler) RegisterFinance(admin *gin.RouterGroup) {
	g := admin.Group("/finance")
	g.Use(func(c *gin.Context) {
		c.Header("Cache-Control", "private, no-store")
		sub, ok := middleware.GetAuthSubjectFromContext(c)
		if !ok || sub.UserID <= 0 || c.GetString("auth_method") != "jwt" || h.finance == nil {
			c.AbortWithStatusJSON(403, gin.H{"code": 403, "message": "Administrator session required"})
			return
		}
		c.Set("finance_actor", sub.UserID)
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 32768)
	})
	g.GET("/book", func(c *gin.Context) { h.finance.book(c) })
	g.GET("/settings", func(c *gin.Context) { h.finance.settings(c) })
	for _, op := range []string{"confirm", "batch", "expense", "retry", "settings"} {
		g.POST("/"+op, func(c *gin.Context) { h.finance.write(c, op) })
	}
}

const financeQuery = `
WITH bounds AS (
 SELECT $1::date::timestamp AT TIME ZONE 'Asia/Shanghai' lo, ($2::date+1)::timestamp AT TIME ZONE 'Asia/Shanghai' hi
), period AS MATERIALIZED (
 SELECT b.*,
	  coalesce(u.role,'') AS user_role,
  (b.pending AND NOT b.historic AND coalesce(u.role,'')='user' AND
   (b.kind='redeem' OR (b.kind='admin' AND b.channel IN ('offline','alipay','wechat')))) AS cash_pending
 FROM hy_finance_book b LEFT JOIN users u ON u.id=b.user_id,bounds WHERE b.occurred>=lo AND b.occurred<hi
), cashflow AS MATERIALIZED (
	 SELECT b.*,''::text AS user_role,false AS cash_pending FROM hy_finance_book b,bounds WHERE paid_at>=lo AND paid_at<hi AND cash IS NOT NULL
), entries AS (
 SELECT b.*, occurred AS sort_time FROM period b WHERE NOT $6::boolean
 UNION ALL SELECT b.*, paid_at AS sort_time FROM cashflow b WHERE $6
), selected AS MATERIALIZED (
 SELECT * FROM entries WHERE ($3='' OR kind=$3 OR ($3='pending' AND cash_pending)) AND ($4::bigint=0 OR user_id=$4)
), page AS (
 SELECT id,kind,user_id,actor,occurred,credits,before_balance,after_balance,bonus,cash,currency,channel,paid_at,ref,
  historic,revision,pending,cash_pending,confirmed_by,note,reason,
  (SELECT state FROM hy_finance_outbox o WHERE o.event_id=selected.id) delivery
 FROM selected ORDER BY sort_time DESC,id DESC LIMIT 50 OFFSET $5
), daily AS (
	 SELECT (occurred AT TIME ZONE 'Asia/Shanghai')::date AS day,
	  sum(greatest(credits,0)) FILTER(WHERE user_role='user') issued,
  count(*) events FROM period GROUP BY 1
), receipts AS (
 SELECT (paid_at AT TIME ZONE 'Asia/Shanghai')::date AS day,sum(cash) amount,
  sum(cash) FILTER (WHERE cash>0) received, -sum(cash) FILTER (WHERE cash<0) outgoing,
  sum(cash) FILTER (WHERE kind='redeem') redeemed,
  sum(cash) FILTER (WHERE kind='online') online,
  count(*) payments FROM cashflow WHERE currency='CNY' GROUP BY 1
), calendar AS (
 SELECT d::date AS day,coalesce(issued,0) issued,coalesce(events,0) events,
  coalesce(amount,0) net,coalesce(received,0) received,coalesce(outgoing,0) outgoing,
  coalesce(redeemed,0) redeemed,coalesce(online,0) online,coalesce(payments,0) payments
 FROM generate_series($1::date::timestamp,$2::date::timestamp,interval '1 day') d
 LEFT JOIN daily ON daily.day=d::date LEFT JOIN receipts ON receipts.day=d::date
), monthly AS (
 SELECT to_char(day,'YYYY-MM') AS month,min(day) AS first_day,max(day) AS last_day,
  sum(received) received,sum(outgoing) outgoing,sum(net) net,sum(redeemed) redeemed,sum(online) online,
  sum(issued) issued,sum(events) events,sum(payments) payments FROM calendar GROUP BY 1
)
SELECT json_build_object(
 'as_of',now(),'from',$1::date,'to',$2::date,
 'total',(SELECT count(*) FROM selected),
 'rows',coalesce((SELECT json_agg(page) FROM page),'[]'),
	'issued',coalesce((SELECT sum(credits) FROM period WHERE credits>0 AND user_role='user'),0),
 'pending',coalesce((SELECT sum(credits) FROM period WHERE cash_pending),0),
 'estimated',coalesce((SELECT sum(credits) FROM period WHERE cash_pending AND kind='redeem'),0),
 'unconfirmed',(SELECT count(*) FROM period WHERE cash_pending),
	'legacy_unclassified',coalesce((SELECT sum(credits) FROM period WHERE historic AND pending),0),
	'legacy_unclassified_count',(SELECT count(*) FROM period WHERE historic AND pending),
 'refund_unknown',(SELECT count(*) FROM period WHERE kind='refund' AND cash IS NULL),
 'received',coalesce((SELECT sum(cash) FROM cashflow WHERE currency='CNY' AND cash>0),0),
 'refunds',coalesce((SELECT -sum(cash) FROM cashflow WHERE currency='CNY' AND kind='refund'),0),
 'expenses',coalesce((SELECT -sum(cash) FROM cashflow WHERE currency='CNY' AND kind='expense'),0),
 'net',coalesce((SELECT sum(cash) FROM cashflow WHERE currency='CNY'),0),
 'foreign',coalesce((SELECT json_agg(x) FROM (SELECT currency,sum(cash) amount FROM cashflow WHERE currency<>'CNY' GROUP BY 1)x),'[]'),
 'series',(SELECT json_agg(json_build_object('day',day,'issued',issued,'net',net) ORDER BY day) FROM calendar),
 'monthly',(SELECT json_agg(monthly ORDER BY month) FROM monthly),
 'first_event',(SELECT (min(occurred) AT TIME ZONE 'Asia/Shanghai')::date FROM hy_finance_events),
 'selected_totals',(SELECT json_build_object('credits',coalesce(sum(credits),0),
   'cash',coalesce(sum(cash) FILTER(WHERE currency='CNY'),0),'pending',count(*) FILTER(WHERE cash_pending)) FROM selected),
	'groups',coalesce((SELECT json_agg(x) FROM (SELECT kind,count(*) n,sum(credits) credits,sum(bonus) bonus FROM period
	 WHERE user_role='user' OR (user_role='' AND kind IN ('expense','refund','failed','alert','daily'))
	 GROUP BY kind ORDER BY n DESC)x),'[]'),
 'cashflow',coalesce((SELECT json_agg(x) FROM (SELECT kind,currency,count(*) n,sum(cash) cash FROM cashflow GROUP BY kind,currency)x),'[]'),
	'alerts',coalesce((SELECT json_agg(x) FROM (SELECT id,kind,occurred,credits,ref,user_id,channel,CASE WHEN kind IN ('daily','alert') THEN note END AS summary FROM period WHERE kind IN ('daily','alert','failed','refund') OR cash_pending OR (user_role='user' AND credits>=(SELECT threshold FROM hy_finance_settings)) ORDER BY occurred DESC LIMIT 80)x),'[]'),
 'audit',coalesce((SELECT json_agg(x) FROM (SELECT actor,action,detail,created_at FROM hy_finance_audit,bounds WHERE created_at>=lo AND created_at<hi ORDER BY id DESC LIMIT 100)x),'[]'),
 'rates',(SELECT json_build_object('credit',credit_cny,'cost',cost_cny) FROM hy_finance_settings)
)`

func (f *financeConsole) book(c *gin.Context) {
	start, end, ok := dashboardPeriod(c, time.Now(), 366)
	if !ok {
		response.BadRequest(c, "Invalid finance date range (maximum 366 days, through today in Asia/Shanghai)")
		return
	}
	basis := c.DefaultQuery("basis", "occurred")
	page, err := strconv.Atoi(c.DefaultQuery("page", "1"))
	uid, e := strconv.ParseInt(c.DefaultQuery("user", "0"), 10, 64)
	if (basis != "paid" && basis != "occurred") || err != nil || e != nil || uid < 0 || page < 1 || page > 100000 || len(c.Query("kind")) > 24 {
		response.BadRequest(c, "Invalid date or filter")
		return
	}
	timeout := 12 * time.Second
	if c.Query("view") == "cost" {
		timeout = 25 * time.Second
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), timeout)
	defer cancel()
	var raw json.RawMessage
	if c.Query("view") == "cost" {
		raw, err = f.costSummary(ctx, start, end)
	} else {
		err = f.db.QueryRowContext(ctx, financeQuery, start, end, c.Query("kind"), uid, 50*(page-1), basis == "paid").Scan(&raw)
	}
	if err != nil {
		response.Error(c, 503, "Finance report unavailable")
		return
	}
	response.Success(c, raw)
}

var financeCostCache = newSnapshotCache(time.Minute)

func (f *financeConsole) costSummary(ctx context.Context, start, end string) (json.RawMessage, error) {
	financeCostCache.mu.Lock()
	if len(financeCostCache.items) > 16 {
		clear(financeCostCache.items)
	}
	financeCostCache.mu.Unlock()
	entry, _, err := financeCostCache.GetOrLoad(start+"/"+end, func() (any, error) {
		// Bound each cold scan, never sum truncated detail pages. Work backwards
		// so an annual request can skip dates before the first retained log.
		last, err := time.Parse(time.DateOnly, end)
		if err != nil {
			return nil, err
		}
		var chunks []json.RawMessage
		for last.Format(time.DateOnly) >= start {
			first := last.AddDate(0, 0, -13)
			raw, e := f.dashboard.UpstreamCosts(ctx, max(start, first.Format(time.DateOnly)), last.Format(time.DateOnly))
			if e != nil {
				return nil, e
			}
			var meta struct {
				Since    string
				Overflow bool
			}
			if e = json.Unmarshal(raw, &meta); e != nil {
				return nil, e
			}
			if meta.Overflow {
				return json.RawMessage(`{"overflow":true,"rows":[]}`), nil
			}
			var chunk json.RawMessage
			e = f.db.QueryRowContext(ctx, `
 WITH input AS (SELECT * FROM json_to_recordset($1::json->'rows') x(host text,scope text,model text,matched numeric,cost numeric,unchecked bigint,requests bigint,kind text)),
 totals AS (SELECT host,model,sum(matched) charged,sum(cost) cost,sum(unchecked) unchecked,sum(requests) FILTER(WHERE kind<>'token') fixed FROM input WHERE scope='wallet' GROUP BY 1,2)
 SELECT json_build_object('since',$1::json->'since','rows',coalesce(json_agg(totals),'[]')) FROM totals`, string(raw)).Scan(&chunk)
			if e != nil {
				return nil, e
			}
			chunks = append(chunks, chunk)
			if meta.Since == "" || meta.Since >= first.Format(time.DateOnly) {
				break
			}
			last = first.AddDate(0, 0, -1)
		}
		data, e := json.Marshal(chunks)
		if e != nil {
			return nil, e
		}
		var out json.RawMessage
		e = f.db.QueryRowContext(ctx, `
 WITH totals AS (
 SELECT host,model,sum(charged) charged,sum(cost) cost,sum(unchecked) unchecked,sum(fixed) fixed
 FROM json_array_elements($1::json) chunk CROSS JOIN LATERAL json_to_recordset(chunk->'rows')
 x(host text,model text,charged numeric,cost numeric,unchecked bigint,fixed bigint)
 GROUP BY 1,2)
 SELECT json_build_object('overflow',false,'since',$1::json->0->'since','charged',sum(charged),'cost',sum(cost),'unchecked',sum(unchecked),'fixed',sum(fixed),
 'rows',coalesce((SELECT json_agg(x) FROM (SELECT * FROM totals ORDER BY cost DESC,host,model LIMIT 200)x),'[]')) FROM totals`, string(data)).Scan(&out)
		return out, e
	})
	if err != nil {
		return nil, err
	}
	return entry.Payload.(json.RawMessage), nil
}
func (f *financeConsole) settings(c *gin.Context) {
	var raw json.RawMessage
	err := f.db.QueryRowContext(c.Request.Context(), `SELECT json_build_object('enabled',enabled,'app_id',app_id,'recipient',recipient,'configured',secret_enc<>'','daily',daily,'threshold',threshold,'credit',credit_cny,'cost',cost_cny,'generation',generation,
 'queue',coalesce((SELECT json_agg(x) FROM (SELECT id,event_id,state,attempts,result,due,sent_at FROM hy_finance_outbox ORDER BY (state='failed') DESC,id DESC LIMIT 50)x),'[]')) FROM hy_finance_settings`).Scan(&raw)
	if err != nil {
		response.Error(c, 503, "Settings unavailable")
		return
	}
	response.Success(c, raw)
}

type financeRequest struct {
	ID, Revision, Generation                                                        int64
	Amount, Day, Reason, Channel, Label, Recipient, Secret, Credit, Cost, Threshold string
	Enabled, Daily                                                                  bool
	AppID                                                                           string `json:"app_id"`
	Items                                                                           []struct{ ID, Revision int64 }
}

var financeMoney = regexp.MustCompile(`^[0-9]{1,10}([.][0-9]{1,2})?$`)
var financeRate = regexp.MustCompile(`^[0-9]{1,8}([.][0-9]{1,8})?$`)
var financeRecipient = regexp.MustCompile(`^(oc|ou)_[A-Za-z0-9_-]{10,90}$`)
var financeApp = regexp.MustCompile(`^cli_[a-zA-Z0-9]{8,50}$`)

func positiveRate(v string) bool { return financeRate.MatchString(v) && strings.Trim(v, "0.") != "" }
func (f *financeConsole) write(c *gin.Context, op string) {
	var r financeRequest
	if c.ShouldBindJSON(&r) != nil {
		response.BadRequest(c, "Invalid request")
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 6*time.Second)
	defer cancel()
	actor := c.GetInt64("finance_actor")
	tx, err := f.db.BeginTx(ctx, nil)
	if err != nil {
		response.Error(c, 503, "Database unavailable")
		return
	}
	defer tx.Rollback()
	result := gin.H{"saved": true}
	detail := ""
	r.Reason = strings.TrimSpace(r.Reason)
	if len([]rune(r.Reason)) > 160 {
		response.BadRequest(c, "Reason too long")
		return
	}
	validDate := func() bool {
		d, e := time.ParseInLocation(time.DateOnly, r.Day, userAnalyticsZone)
		return e == nil && d.Year() >= 2000 && !d.After(time.Now())
	}
	switch op {
	case "confirm", "batch":
		if !validDate() || r.Reason == "" {
			response.BadRequest(c, "Date and reason required")
			return
		}
		if op == "confirm" {
			if !financeMoney.MatchString(r.Amount) || r.ID < 1 {
				response.BadRequest(c, "Invalid amount")
				return
			}
			r.Items = []struct{ ID, Revision int64 }{{r.ID, r.Revision}}
		} else if len(r.Items) < 1 || len(r.Items) > 50 {
			response.BadRequest(c, "Select 1–50 entries")
			return
		}
		for _, i := range r.Items {
			var id int64
			err = tx.QueryRowContext(ctx, `INSERT INTO hy_finance_confirmations(event_id,actor,amount,paid_at,reason,previous)
   SELECT b.id,$2,CASE WHEN $7 THEN b.credits ELSE nullif($3,'')::numeric END,$4::date::timestamp AT TIME ZONE 'Asia/Shanghai',$5,$6
   FROM hy_finance_book b JOIN users u ON u.id=b.user_id WHERE b.id=$1 AND b.kind IN ('redeem','admin') AND b.credits>0 AND b.revision=$6 AND u.role='user'
    AND (NOT $7 OR (b.pending AND NOT b.historic AND b.kind='redeem' AND b.credits=round(b.credits,2))) ON CONFLICT DO NOTHING RETURNING id`, i.ID, actor, r.Amount, r.Day, r.Reason, i.Revision, op == "batch").Scan(&id)
			if err != nil {
				response.Error(c, 409, "Entry changed or already settled. Refresh before retrying.")
				return
			}
			var receipt string
			err = tx.QueryRowContext(ctx, "SELECT amount::text FROM hy_finance_confirmations WHERE id=$1", id).Scan(&receipt)
			if err != nil {
				response.Error(c, 503, "Unable to verify receipt")
				return
			}
			detail += fmt.Sprintf("#%d/v%d ¥%s %s ", i.ID, id, receipt, r.Day)
		}
	case "expense":
		if !validDate() || !financeMoney.MatchString(r.Amount) || !positiveRate(r.Amount) || r.Reason == "" || !regexp.MustCompile(`^(server|fee|upstream|other)$`).MatchString(r.Channel) || !regexp.MustCompile(`^[a-zA-Z0-9-]{16,64}$`).MatchString(r.Label) {
			response.BadRequest(c, "Invalid expense")
			return
		}
		err = tx.QueryRowContext(ctx, `INSERT INTO hy_finance_events(source,kind,actor,occurred,cash,paid_at,channel,note) VALUES('expense:'||$1,'expense',$2,$3::date::timestamp AT TIME ZONE 'Asia/Shanghai',-$4::numeric,$3::date::timestamp AT TIME ZONE 'Asia/Shanghai',$5,$6) ON CONFLICT DO NOTHING RETURNING id`, r.Label, actor, r.Day, r.Amount, r.Channel, r.Reason).Scan(&r.ID)
		detail = fmt.Sprintf("#%d CNY %s", r.ID, r.Amount)
	case "retry":
		err = tx.QueryRowContext(ctx, `UPDATE hy_finance_outbox SET state='queued',due=now(),attempts=0 WHERE id=$1 AND state='failed' AND generation=(SELECT generation FROM hy_finance_settings WHERE enabled) RETURNING id`, r.ID).Scan(&r.ID)
		detail = fmt.Sprintf("#%d", r.ID)
	case "settings":
		if !positiveRate(r.Threshold) || (r.Credit != "" && !positiveRate(r.Credit)) || (r.Cost != "" && !positiveRate(r.Cost)) ||
			(r.Enabled && (!financeRecipient.MatchString(r.Recipient) || !financeApp.MatchString(r.AppID))) || len(r.AppID) > 56 || len(r.Recipient) > 96 || len(r.Secret) > 256 {
			response.BadRequest(c, "Invalid finance settings")
			return
		}
		var enc string
		if r.Secret != "" {
			enc, err = f.secrets.Encrypt(r.Secret)
			if err != nil {
				response.Error(c, 503, "Secret storage unavailable")
				return
			}
		}
		err = tx.QueryRowContext(ctx, `UPDATE hy_finance_settings SET enabled=$1,app_id=$2,recipient=$3,secret_enc=CASE WHEN $4<>'' THEN $4 WHEN app_id=$2 THEN secret_enc ELSE '' END,daily=$5,threshold=$6,credit_cny=nullif($7,'')::numeric,cost_cny=nullif($8,'')::numeric,
  generation=generation+CASE WHEN recipient<>$3 OR app_id<>$2 THEN 1 ELSE 0 END WHERE id=1 AND generation=$9 AND (NOT $1 OR $4<>'' OR (secret_enc<>'' AND app_id=$2)) RETURNING generation`, r.Enabled, r.AppID, r.Recipient, enc, r.Daily, r.Threshold, r.Credit, r.Cost, r.Generation).Scan(&r.Generation)
		detail = fmt.Sprintf("enabled=%t generation=%d", r.Enabled, r.Generation)
		if err == nil {
			_, err = tx.ExecContext(ctx, `UPDATE hy_finance_outbox SET state='cancelled' WHERE generation<>$1 AND state IN ('queued','failed')`, r.Generation)
		}
	default:
		response.BadRequest(c, "Unsupported operation")
		return
	}
	if err == nil {
		_, err = tx.ExecContext(ctx, `INSERT INTO hy_finance_audit(actor,action,detail) VALUES($1,$2,$3)`, actor, op, detail)
	}
	if err != nil || tx.Commit() != nil {
		response.Error(c, 409, "Finance update rejected. Refresh and verify inputs.")
		return
	}
	response.Success(c, result)
}
