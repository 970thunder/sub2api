package admin

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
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
	db        *sql.DB
	secrets   service.SecretEncryptor
	http      *http.Client
	dashboard *service.DashboardService
}

func ProvideDashboardWithFinance(s *service.DashboardService, a *service.DashboardAggregationService, db *sql.DB, enc service.SecretEncryptor) *DashboardHandler {
	h := NewDashboardHandler(s, a)
	h.finance = &financeConsole{db: db, secrets: enc, dashboard: s, http: &http.Client{Timeout: 9 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
	go h.finance.run()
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
	g.GET("/book", func(c *gin.Context) { h.finance.book(c, false) })
	g.GET("/settings", func(c *gin.Context) { h.finance.settings(c) })
	g.POST("/:op", func(c *gin.Context) { h.finance.write(c) })
}
func financeDigest(s string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(s))) }
func (h *DashboardHandler) MobileFinance(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	token, ok := strings.CutPrefix(c.GetHeader("Authorization"), "Bearer ")
	var yes bool
	if !ok || len(token) != 43 || h.finance == nil {
		response.Error(c, 401, "Device authorization required")
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 3*time.Second)
	defer cancel()
	if err := h.finance.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM hy_finance_devices d JOIN users u ON u.id=d.actor WHERE d.token_digest=$1 AND d.revoked_at IS NULL AND d.expires_at>now() AND u.role='admin' AND u.status='active' AND u.deleted_at IS NULL)`, financeDigest(token)).Scan(&yes); err != nil {
		response.Error(c, 503, "Device service unavailable")
		return
	}
	if !yes {
		response.Error(c, 401, "Device authorization required")
		return
	}
	h.finance.book(c, true)
}

const financeQuery = `
WITH bounds AS (
 SELECT $1::date::timestamp AT TIME ZONE 'Asia/Shanghai' lo, ($2::date+1)::timestamp AT TIME ZONE 'Asia/Shanghai' hi
), period AS MATERIALIZED (
 SELECT b.* FROM hy_finance_book b,bounds WHERE occurred>=lo AND occurred<hi
), cashflow AS MATERIALIZED (
 SELECT b.* FROM hy_finance_book b,bounds WHERE paid_at>=lo AND paid_at<hi AND cash IS NOT NULL
), selected AS (
 SELECT * FROM period WHERE ($3='' OR kind=$3 OR ($3='pending' AND pending)) AND ($4::bigint=0 OR user_id=$4)
), page AS (
 SELECT id,kind,user_id,actor,occurred,credits,before_balance,after_balance,bonus,cash,currency,channel,paid_at,ref,
  historic,revision,pending,confirmed_by,CASE WHEN NOT $6 THEN note END note,CASE WHEN NOT $6 THEN reason END reason,
  (SELECT state FROM hy_finance_outbox o WHERE o.event_id=selected.id) delivery
 FROM selected ORDER BY occurred DESC,id DESC LIMIT 50 OFFSET $5
), daily AS (
 SELECT (occurred AT TIME ZONE 'Asia/Shanghai')::date AS day, sum(greatest(credits,0)) issued,
  sum(credits) FILTER(WHERE pending AND kind='redeem') estimate FROM period GROUP BY 1
), receipts AS (
 SELECT (paid_at AT TIME ZONE 'Asia/Shanghai')::date AS day,sum(cash) amount FROM cashflow WHERE currency='CNY' GROUP BY 1
)
SELECT json_build_object(
 'as_of',now(),'from',$1::date,'to',$2::date,
 'cursor',(SELECT coalesce(max(id),0) FROM hy_finance_events WHERE NOT historic),
 'total',(SELECT count(*) FROM selected),
 'rows',coalesce((SELECT json_agg(page) FROM page),'[]'),
 'issued',coalesce((SELECT sum(credits) FROM period WHERE credits>0),0),
 'pending',coalesce((SELECT sum(credits) FROM period WHERE pending),0),
 'estimated',coalesce((SELECT sum(credits) FROM period WHERE pending AND kind='redeem'),0),
 'unconfirmed',(SELECT count(*) FROM period WHERE pending),
 'refund_unknown',(SELECT count(*) FROM period WHERE kind='refund' AND cash IS NULL),
 'received',coalesce((SELECT sum(cash) FROM cashflow WHERE currency='CNY' AND cash>0),0),
 'refunds',coalesce((SELECT -sum(cash) FROM cashflow WHERE currency='CNY' AND kind='refund'),0),
 'expenses',coalesce((SELECT -sum(cash) FROM cashflow WHERE currency='CNY' AND kind='expense'),0),
 'net',coalesce((SELECT sum(cash) FROM cashflow WHERE currency='CNY'),0),
 'foreign',coalesce((SELECT json_agg(x) FROM (SELECT currency,sum(cash) amount FROM cashflow WHERE currency<>'CNY' GROUP BY 1)x),'[]'),
 'series',(SELECT json_agg(json_build_object('day',d::date,'issued',coalesce(issued,0),'net',coalesce(amount,0)) ORDER BY d) FROM generate_series($1::date::timestamp,$2::date::timestamp,interval '1 day') d LEFT JOIN daily ON daily.day=d::date LEFT JOIN receipts ON receipts.day=d::date),
 'groups',coalesce((SELECT json_agg(x) FROM (SELECT kind,count(*) n,sum(credits) credits,sum(bonus) bonus FROM period GROUP BY kind ORDER BY n DESC)x),'[]'),
 'cashflow',coalesce((SELECT json_agg(x) FROM (SELECT kind,currency,count(*) n,sum(cash) cash FROM cashflow GROUP BY kind,currency)x),'[]'),
 'alerts',coalesce((SELECT json_agg(x) FROM (SELECT id,kind,occurred,credits,ref,user_id,channel,CASE WHEN kind IN ('daily','alert') THEN note END AS summary FROM period WHERE kind IN ('daily','alert','failed','refund') OR pending OR credits>=(SELECT threshold FROM hy_finance_settings) ORDER BY occurred DESC LIMIT 80)x),'[]'),
 'audit',coalesce((SELECT json_agg(x) FROM (SELECT actor,action,detail,created_at FROM hy_finance_audit,bounds WHERE created_at>=lo AND created_at<hi ORDER BY id DESC LIMIT 100)x),'[]'),
 'rates',(SELECT json_build_object('credit',credit_cny,'cost',cost_cny) FROM hy_finance_settings)
)`

func (f *financeConsole) book(c *gin.Context, mobile bool) {
	start, end, ok := upstreamPeriod(c, time.Now())
	page, err := strconv.Atoi(c.DefaultQuery("page", "1"))
	uid, e := strconv.ParseInt(c.DefaultQuery("user", "0"), 10, 64)
	if !ok || err != nil || e != nil || uid < 0 || page < 1 || page > 100000 || len(c.Query("kind")) > 24 {
		response.BadRequest(c, "Invalid date or filter")
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 12*time.Second)
	defer cancel()
	var raw json.RawMessage
	if mobile && c.Query("view") == "pulse" {
		err = f.db.QueryRowContext(ctx, `SELECT json_build_object('cursor',coalesce(max(id) FILTER(WHERE NOT historic),0),'pending',count(*) FILTER(WHERE pending)) FROM hy_finance_book`).Scan(&raw)
	} else if c.Query("view") == "cost" {
		raw, err = f.costSummary(ctx, start, end)
	} else {
		err = f.db.QueryRowContext(ctx, financeQuery, start, end, c.Query("kind"), uid, 50*(page-1), mobile).Scan(&raw)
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
		raw, e := f.dashboard.UpstreamCosts(ctx, start, end)
		if e != nil {
			return nil, e
		}
		var out json.RawMessage
		e = f.db.QueryRowContext(ctx, `
 WITH input AS (SELECT * FROM json_to_recordset($1::json->'rows') x(host text,scope text,model text,matched numeric,cost numeric,unchecked bigint,requests bigint,kind text)),
 totals AS (SELECT host,model,sum(matched) charged,sum(cost) cost,sum(requests) requests,sum(unchecked) unchecked,sum(requests) FILTER(WHERE kind<>'token') fixed FROM input WHERE scope='wallet' GROUP BY 1,2)
 SELECT json_build_object('overflow',$1::json->'overflow','since',$1::json->'since','charged',sum(charged),'cost',sum(cost),'unchecked',sum(unchecked),'fixed',sum(fixed),
 'rows',coalesce((SELECT json_agg(x) FROM (SELECT * FROM totals ORDER BY cost DESC LIMIT 200)x),'[]')) FROM totals`, string(raw)).Scan(&out)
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
 'devices',coalesce((SELECT json_agg(x) FROM (SELECT id,label,expires_at,actor FROM hy_finance_devices WHERE revoked_at IS NULL AND expires_at>now() ORDER BY id DESC)x),'[]'),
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
func (f *financeConsole) write(c *gin.Context) {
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
	op := c.Param("op")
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
   SELECT id,$2,CASE WHEN $7 THEN credits ELSE nullif($3,'')::numeric END,$4::date::timestamp AT TIME ZONE 'Asia/Shanghai',$5,$6
   FROM hy_finance_book WHERE id=$1 AND kind IN ('redeem','admin') AND credits>0 AND revision=$6
    AND (NOT $7 OR (pending AND kind='redeem' AND credits=round(credits,2))) ON CONFLICT DO NOTHING RETURNING id`, i.ID, actor, r.Amount, r.Day, r.Reason, i.Revision, op == "batch").Scan(&id)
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
	case "device":
		if len([]rune(r.Label)) > 50 || strings.TrimSpace(r.Label) == "" {
			response.BadRequest(c, "Device label required")
			return
		}
		buf := make([]byte, 32)
		if _, err = rand.Read(buf); err != nil {
			response.Error(c, 503, "Device unavailable")
			return
		}
		token := base64.RawURLEncoding.EncodeToString(buf)
		err = tx.QueryRowContext(ctx, `INSERT INTO hy_finance_devices(actor,label,token_digest,expires_at) VALUES($1,$2,$3,now()+interval '30 days') RETURNING id`, actor, r.Label, financeDigest(token)).Scan(&r.ID)
		result["token"] = token
		detail = fmt.Sprintf("#%d", r.ID)
	case "revoke":
		err = tx.QueryRowContext(ctx, `UPDATE hy_finance_devices SET revoked_at=now() WHERE id=$1 AND revoked_at IS NULL RETURNING id`, r.ID).Scan(&r.ID)
		detail = fmt.Sprintf("#%d", r.ID)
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
