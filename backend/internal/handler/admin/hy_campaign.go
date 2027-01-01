package admin

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"math/big"
	"net/http"
	"net/mail"
	"strconv"
	"strings"
	"time"
)

const campaignStatus = `SELECT json_build_object('server',now(),'state',state,'opens',opens,'closes',closes,'recharge_end',recharge_end,'coupon_end',coupon_end,'spend_end',spend_end,'contact',contact,
'stock',(SELECT stock FROM hy_campaign_prizes WHERE amount=100),
'consent',coalesce((SELECT show_mask FROM hy_campaign_consent WHERE user_id=$1),false),
'ticket',(SELECT min(id) FROM hy_campaign_tickets WHERE user_id=$1 AND state='ready' AND now()<closes),
'count',(SELECT count(*) FROM hy_campaign_tickets WHERE user_id=$1 AND state='ready' AND now()<closes),
'online',(SELECT count(*) FROM hy_campaign_tickets WHERE user_id=$1 AND day=(now() AT TIME ZONE 'UTC')::date AND source='online'),
'spent',coalesce((SELECT amount FROM hy_campaign_usage_daily WHERE user_id=$1 AND day=(now() AT TIME ZONE 'UTC')::date),0))
FROM hy_campaigns`

// Only opted-in winners enter the feed. Never send raw addresses, including
// custom domains, to the browser. Filter before limiting the latest draws.
const campaignFeed = `SELECT coalesce(json_agg(r ORDER BY r.id DESC),'[]') FROM (
 SELECT d.id,d.amount,
   CASE WHEN length(split_part(u.email,'@',1))>=3 AND u.email ~ '^[a-zA-Z0-9]'
        THEN left(u.email,1) ELSE '' END || '***@' ||
   CASE WHEN lower(split_part(u.email,'@',2)) IN ('qq.com','gmail.com','163.com','outlook.com','126.com','hotmail.com')
        THEN lower(split_part(u.email,'@',2)) ELSE '***' END AS nickname
 FROM hy_campaign_draws d
 JOIN hy_campaign_consent s ON s.user_id=d.user_id AND s.show_mask
 JOIN users u ON u.id=d.user_id AND u.deleted_at IS NULL
 WHERE d.id>$1 AND d.recovered_at IS NULL
   AND u.email ~ '^[^@[:space:]]+@[^@[:space:]]+[.][^@[:space:]]+$'
   AND EXISTS(SELECT 1 FROM hy_campaigns WHERE state='published' AND now()>=opens AND now()<closes)
 ORDER BY d.id DESC LIMIT 30
) r`

const campaignAdmin = `SELECT json_build_object('state',state,'opens',opens,'recharge_end',recharge_end,'coupon_end',coupon_end,'spend_end',spend_end,'closes',closes,'contact',contact,'ranked',ranked_at,'server',now(),
'users',(SELECT count(DISTINCT user_id) FROM hy_campaign_tickets),
'winners',(SELECT count(DISTINCT user_id) FROM hy_campaign_draws),
'draws',(SELECT count(*) FROM hy_campaign_draws),
'issued',(SELECT coalesce(sum(amount),0) FROM hy_campaign_draws),
'gift',(SELECT count(*)*10 FROM hy_campaign_gifts WHERE place<=5 AND claimed_at IS NOT NULL),
'bonus',(SELECT coalesce(sum(bonus_amount),0) FROM payment_orders JOIN hy_recharge_coupons ON order_id=payment_orders.id WHERE hy_recharge_coupons.state='used'),
'recovered',(SELECT coalesce(sum(amount),0) FROM hy_campaign_draws WHERE recovered_at IS NOT NULL),
'spend',(SELECT coalesce(sum(amount),0) FROM hy_campaign_usage_daily),
'charged',(SELECT coalesce(sum(pay_amount),0) FROM payment_orders p JOIN hy_campaign_tickets t ON t.source='online' AND p.id=t.ref),
'prizes',(SELECT json_agg(p ORDER BY amount DESC) FROM hy_campaign_prizes p),
'gifts',(SELECT json_agg(r ORDER BY place) FROM (SELECT g.user_id,u.username,g.place,g.spend,g.issued_at,g.claimed_at,o.state mail,o.result,o.attempts FROM hy_campaign_gifts g JOIN users u ON u.id=g.user_id LEFT JOIN hy_campaign_outbox o ON o.dedup='mail:'||g.user_id)r))
FROM hy_campaigns`

var campaignViews = map[string]string{
	"tickets": `SELECT id,user_id,day,source,ref,CASE WHEN state='ready' AND now()>='2027-01-16 00:10Z' THEN 'expired' ELSE state END state FROM hy_campaign_tickets`,
	"draws":   `SELECT id,user_id,ticket,amount,created_at,recovered_at FROM hy_campaign_draws`,
	"coupons": `SELECT id,user_id,rate,order_id,CASE WHEN state='available' AND expires_at<=now() THEN 'expired' ELSE state END state,expires_at FROM hy_recharge_coupons`,
	"alerts":  `SELECT id,topic,user_id,detail,state,attempts,result,created_at FROM hy_campaign_outbox WHERE topic IN ('notify','risk') OR state='failed'`,
	"audit":   `SELECT id,actor,action,reason,created_at FROM hy_campaign_audit`,
}

func (h *DashboardHandler) RegisterCampaign(group *gin.RouterGroup, admin bool) {
	f := h.finance
	root := group.Group("", func(c *gin.Context) {
		c.Header("Cache-Control", "private, no-store")
		sub, ok := middleware.GetAuthSubjectFromContext(c)
		role, _ := middleware.GetUserRoleFromContext(c)
		if f == nil || !ok || sub.UserID < 1 || (admin && (c.GetString("auth_method") != "jwt" || role != "admin")) {
			c.AbortWithStatus(403)
			return
		}
		c.Set("ny_uid", sub.UserID)
		limit := int64(2048)
		if admin && strings.HasSuffix(c.FullPath(), "/campaigns/pages/:id") {
			limit = 24 << 10
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, limit)
	})
	f.registerCampaignPages(root, admin)
	g := root.Group("/campaigns/new-year-2027")
	if admin {
		g.GET("", func(c *gin.Context) {
			f.campaignJSON(c, campaignAdmin)
		})
		g.GET("/records", func(c *gin.Context) {
			view := c.Query("view")
			q, ok := campaignViews[view]
			if !ok {
				response.BadRequest(c, "无效分类")
				return
			}
			uid, _ := strconv.ParseInt(c.Query("user"), 10, 64)
			page, _ := strconv.Atoi(c.Query("page"))
			filter := ""
			args := []any{max(0, min(page, 100000)) * 50}
			if uid > 0 && view != "audit" {
				filter = " WHERE user_id=$2"
				args = append(args, uid)
			}
			f.campaignJSON(c, "SELECT coalesce(json_agg(r),'[]') FROM (SELECT * FROM ("+q+") data"+filter+" ORDER BY id DESC LIMIT 50 OFFSET $1) r", args...)
		})
		g.GET("/preview", func(c *gin.Context) {
			place, _ := strconv.Atoi(c.Query("place"))
			subject, body, _ := giftContent(place, "HyModel 用户", "【专属兑换码】")
			response.Success(c, gin.H{"subject": subject, "body": body})
		})
		g.POST("/manage", f.manageCampaign)
		return
	}
	g.GET("", func(c *gin.Context) { f.campaignJSON(c, campaignStatus, c.GetInt64("ny_uid")) })
	root.GET("/coupons", func(c *gin.Context) {
		f.campaignJSON(c, "SELECT coalesce(json_agg(r ORDER BY id),'[]') FROM ("+campaignViews["coupons"]+" WHERE user_id=$1) r", c.GetInt64("ny_uid"))
	})
	g.GET("/history", func(c *gin.Context) {
		page, _ := strconv.Atoi(c.Query("page"))
		f.campaignJSON(c, `SELECT coalesce(json_agg(r),'[]') FROM (SELECT id,ticket,amount,created_at,recovered_at FROM hy_campaign_draws WHERE user_id=$1 ORDER BY id DESC LIMIT 50 OFFSET $2) r`, c.GetInt64("ny_uid"), max(0, min(page, 100000))*50)
	})
	g.GET("/feed", func(c *gin.Context) {
		after, _ := strconv.ParseInt(c.Query("after"), 10, 64)
		f.campaignJSON(c, campaignFeed, after)
	})
	g.POST("/consent", func(c *gin.Context) {
		var in struct{ Show *bool }
		if c.ShouldBindJSON(&in) != nil || in.Show == nil {
			response.BadRequest(c, "请确认选择")
			return
		}
		f.campaignJSON(c, `INSERT INTO hy_campaign_consent(user_id,show_mask)VALUES($1,$2) ON CONFLICT(user_id) DO UPDATE SET show_mask=excluded.show_mask,updated_at=now() RETURNING to_json(show_mask)`, c.GetInt64("ny_uid"), *in.Show)
	})
	g.POST("/draw", f.draw)
}
func (f *financeConsole) campaignJSON(c *gin.Context, q string, args ...any) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 6*time.Second)
	defer cancel()
	var raw json.RawMessage
	if e := f.db.QueryRowContext(ctx, q, args...).Scan(&raw); e != nil {
		response.Error(c, 503, "活动数据暂不可用")
		return
	}
	response.Success(c, raw)
}
func (f *financeConsole) invalidateAward(ctx context.Context, uid int64) error {
	f.keys.InvalidateAuthCacheByUserID(ctx, uid)
	return f.billing.InvalidateUserBalance(ctx, uid)
}
func (f *financeConsole) draw(c *gin.Context) {
	var in struct {
		Ticket int64
		Key    string
	}
	if c.ShouldBindJSON(&in) != nil || in.Ticket < 1 || uuid.Validate(in.Key) != nil {
		response.BadRequest(c, "无效抽奖请求")
		return
	}
	n, e := rand.Int(rand.Reader, big.NewInt(10000))
	if e != nil {
		response.Error(c, 503, "请稍后重试")
		return
	}
	uid := c.GetInt64("ny_uid")
	var amount int
	ctx, cancel := context.WithTimeout(c.Request.Context(), 8*time.Second)
	defer cancel()
	if e = f.db.QueryRowContext(ctx, "SELECT hy_open_envelope($1,$2,$3,$4)", uid, in.Ticket, in.Key, n.Int64()).Scan(&amount); e != nil {
		response.Error(c, 503, "请重试同一红包，或查看中奖记录")
		return
	}
	if amount == 0 {
		response.Error(c, 409, "红包已拆、已冻结或活动未开放")
		return
	}
	_ = f.invalidateAward(ctx, uid)
	response.Success(c, gin.H{"amount": amount, "ticket": in.Ticket})
}
func (f *financeConsole) manageCampaign(c *gin.Context) {
	var in struct {
		Action, Reason, Contact string
		User                    int64
		Authorized              bool
	}
	if c.ShouldBindJSON(&in) != nil || strings.TrimSpace(in.Reason) == "" || len([]rune(in.Reason)) > 240 {
		response.BadRequest(c, "请提供操作原因")
		return
	}
	actor := c.GetInt64("ny_uid")
	ctx := c.Request.Context()
	tx, e := f.db.BeginTx(ctx, nil)
	if e != nil {
		response.Error(c, 503, "操作暂不可用")
		return
	}
	defer tx.Rollback()
	var state string
	var valid bool
	if tx.QueryRowContext(ctx, "SELECT state,now()>=opens AND now()<coupon_end FROM hy_campaigns WHERE now()<closes FOR UPDATE").Scan(&state, &valid) != nil {
		response.BadRequest(c, "活动已结束")
		return
	}
	switch {
	case in.Action == "publish" && state == "draft" && strings.TrimSpace(in.Contact) != "" && in.Authorized:
		_, e = tx.ExecContext(ctx, "UPDATE hy_campaigns SET state='published',contact=$1", in.Contact)
	case in.Action == "pause" && state == "published":
		_, e = tx.ExecContext(ctx, "UPDATE hy_campaigns SET state='paused'")
	case in.Action == "resume" && state == "paused":
		_, e = tx.ExecContext(ctx, "UPDATE hy_campaigns SET state='published'")
	case (in.Action == "issue" || in.Action == "resend") && valid && in.Authorized && state == "published":
		var email string
		var issued bool
		e = tx.QueryRowContext(ctx, `SELECT u.email,g.issued_at IS NOT NULL FROM hy_campaign_gifts g JOIN users u ON u.id=g.user_id
 WHERE u.id=$1 AND u.deleted_at IS NULL AND u.status='active' AND u.role='user' AND g.claimed_at IS NULL FOR UPDATE OF g`, in.User).Scan(&email, &issued)
		addr, err := mail.ParseAddress(email)
		if e != nil || err != nil || addr.Address != email || issued != (in.Action == "resend") {
			response.BadRequest(c, "无可发放的礼包或邮箱无效")
			return
		}
		recipient := sha256.Sum256([]byte(email))
		if !issued {
			var b [20]byte
			if _, e = rand.Read(b[:]); e != nil {
				response.Error(c, 503, "生成失败")
				return
			}
			code := "NY27-" + strings.ToUpper(hex.EncodeToString(b[:]))
			enc, err := f.secrets.Encrypt(code)
			if err != nil || enc == "" || enc == code {
				response.Error(c, 503, "无法加密")
				return
			}
			hash := sha256.Sum256([]byte(code))
			_, e = tx.ExecContext(ctx, "UPDATE hy_campaign_gifts SET digest=$2,ciphertext=$3,recipient_hash=$4,approved_by=$5,issued_at=now() WHERE user_id=$1", in.User, hash[:], enc, recipient[:], actor)
		}
		if e == nil {
			var res sql.Result
			res, e = tx.ExecContext(ctx, `INSERT INTO hy_campaign_outbox(topic,user_id,dedup) VALUES('mail',$1,'mail:'||$1::bigint)
 ON CONFLICT(dedup) DO UPDATE SET state='queued',attempts=0,result='',due=now() WHERE hy_campaign_outbox.state IN ('failed','sent')`, in.User)
			if e == nil {
				if count, _ := res.RowsAffected(); count != 1 {
					response.BadRequest(c, "发信处理中")
					return
				}
			}
		}
	default:
		response.BadRequest(c, "当前状态不允许该操作，请核对授权")
		return
	}
	if e == nil {
		_, e = tx.ExecContext(ctx, "INSERT INTO hy_campaign_audit(actor,action,reason) VALUES($1,$2,$3)", actor, fmt.Sprintf("%s/%d", in.Action, in.User), in.Reason)
	}
	if e != nil || tx.Commit() != nil {
		response.Error(c, 503, "操作未确认，请刷新核实")
		return
	}
	response.Success(c, true)
}
