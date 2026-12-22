package admin

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"
)

const feishuRoot = "https://open.feishu.cn/open-apis"

type delivery struct {
	ID, Event, Generation     int64
	Attempt                   int
	App, Enc, Recipient, Text string
}

func (f *financeConsole) post(ctx context.Context, path, token string, body any, resp any) string {
	data, err := json.Marshal(body)
	if err != nil {
		return "encode"
	}
	req, err := http.NewRequestWithContext(ctx, "POST", feishuRoot+path, bytes.NewReader(data))
	if err != nil {
		return "request"
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := f.http.Do(req)
	if err != nil {
		return "network"
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return fmt.Sprintf("http-%d", res.StatusCode)
	}
	if json.NewDecoder(io.LimitReader(res.Body, 65536)).Decode(resp) != nil {
		return "response"
	}
	return ""
}
func (f *financeConsole) send(ctx context.Context, d delivery) string {
	if !financeRecipient.MatchString(d.Recipient) || !financeApp.MatchString(d.App) {
		return "configuration"
	}
	secret, e := f.secrets.Decrypt(d.Enc)
	if e != nil || secret == "" {
		return "secret"
	}
	var a struct {
		Code  *int
		Token string `json:"tenant_access_token"`
	}
	if s := f.post(ctx, "/auth/v3/tenant_access_token/internal", "", map[string]string{"app_id": d.App, "app_secret": secret}, &a); s != "" {
		return "auth-" + s
	}
	if a.Code == nil {
		return "auth-response"
	}
	if *a.Code != 0 || a.Token == "" {
		return fmt.Sprintf("auth-%d", *a.Code)
	}
	typ := "chat_id"
	if strings.HasPrefix(d.Recipient, "ou_") {
		typ = "open_id"
	}
	content, _ := json.Marshal(map[string]string{"text": d.Text})
	payload := map[string]string{"receive_id": d.Recipient, "msg_type": "text", "content": string(content), "uuid": fmt.Sprintf("hy-fin-%d-%d", d.Generation, d.Event)}
	var result struct {
		Code *int
		Data struct {
			ID string `json:"message_id"`
		}
	}
	if s := f.post(ctx, "/im/v1/messages?receive_id_type="+typ, a.Token, payload, &result); s != "" {
		return s
	}
	if result.Code == nil {
		return "response"
	}
	if *result.Code != 0 {
		return fmt.Sprintf("feishu-%d", *result.Code)
	}
	if result.Data.ID == "" {
		return "no-message-id"
	}
	return "ok"
}

const financeClaim = `
WITH claim AS (
 SELECT o.id FROM hy_finance_outbox o,hy_finance_settings s WHERE s.enabled AND s.generation=o.generation
 AND o.state='queued' AND o.due<=now() ORDER BY o.due,o.id LIMIT 1 FOR UPDATE OF o SKIP LOCKED
), changed AS (
 UPDATE hy_finance_outbox o SET due=now()+interval '60 seconds',attempts=o.attempts+1 FROM claim WHERE claim.id=o.id RETURNING o.*
)
SELECT o.id,o.event_id,o.generation,o.attempts,s.app_id,s.secret_enc,s.recipient,
 'HyModel · '|| CASE e.kind WHEN 'online' THEN '在线充值成功' WHEN 'redeem' THEN '兑换码入账'
 WHEN 'admin' THEN '管理员调整' WHEN 'refund' THEN '退款成功' WHEN 'failed' THEN '退款异常'
 WHEN 'daily' THEN '经营日报' WHEN 'alert' THEN '核对提醒' ELSE '资金变动' END
 ||CASE WHEN abs(e.credits)>=s.threshold THEN ' · 大额' ELSE '' END
 ||chr(10)||'流水 #'||e.id||coalesce(' · 用户 #'||e.user_id,'')||coalesce(' · 操作人 #'||e.actor,'')
 ||CASE WHEN e.kind IN ('daily','alert') THEN chr(10)||e.note WHEN e.kind='failed' THEN chr(10)||'请检查原订单' ELSE
 chr(10)||'额度变动 '||trim_scale(e.credits)||coalesce(' · 余额 '||trim_scale(e.before_balance)||' → '||trim_scale(e.after_balance),'')
 ||CASE WHEN e.cash IS NOT NULL THEN chr(10)||'付款变动 '||e.currency||' '||trim_scale(e.cash)
 WHEN e.pending AND e.kind='redeem' THEN chr(10)||'待核 · 面额参考 ¥'||trim_scale(e.credits) WHEN e.pending THEN chr(10)||'管理员操作 · 实收未登记' ELSE '' END END
 ||CASE WHEN e.kind='online' THEN chr(10)||'渠道 '||e.channel||' · 含赠送 '||trim_scale(e.bonus) ELSE '' END
 ||coalesce(chr(10)||'关联编号 #'||e.ref,'')||chr(10)||to_char(e.occurred AT TIME ZONE 'Asia/Shanghai','YYYY-MM-DD HH24:MI:SS')
 FROM changed o JOIN hy_finance_book e ON e.id=o.event_id JOIN hy_finance_settings s ON s.id=1`

func (f *financeConsole) deliver(ctx context.Context) error {
	var d delivery
	err := f.db.QueryRowContext(ctx, financeClaim).Scan(&d.ID, &d.Event, &d.Generation, &d.Attempt, &d.App, &d.Enc, &d.Recipient, &d.Text)
	if err != nil {
		return err
	}
	state := "queued"
	result := f.send(ctx, d)
	if result == "ok" {
		state = "sent"
	} else if d.Attempt >= 6 {
		state = "failed"
	}
	_, err = f.db.ExecContext(ctx, `UPDATE hy_finance_outbox SET state=$2,result=$3,sent_at=CASE WHEN $2='sent' THEN now() END,due=now()+(least(3600,power(3,attempts)*5)*interval '1 second') WHERE id=$1 AND attempts=$4 AND state='queued'`, d.ID, state, result, d.Attempt)
	return err
}

const financeChecks = `
WITH alerts AS (
 SELECT 'stuck:'||id source,id ref,'已付款超过 10 分钟，尚未完成入账' note FROM payment_orders
 WHERE order_type='balance' AND paid_at>now()-interval '2 days' AND paid_at<now()-interval '10 minutes' AND completed_at IS NULL
 AND status IN ('PAID','RECHARGING','FAILED')
 UNION ALL
 SELECT 'mismatch:'||p.id,p.id,'订单与内部兑换记录金额或归属不一致' FROM payment_orders p
 WHERE p.order_type='balance' AND p.completed_at>now()-interval '2 days' AND NOT EXISTS
 (SELECT 1 FROM redeem_codes r WHERE r.code=p.recharge_code AND r.used_by=p.user_id AND r.value=p.amount AND r.status='used' AND r.type='balance')
 UNION ALL
 SELECT 'missing-refund:'||p.id,p.id,'退款已完成，缺少成功审计，请核对退款金额' FROM payment_orders p
 WHERE p.order_type='balance' AND p.refund_at BETWEEN now()-interval '2 days' AND now()-interval '2 minutes'
 AND NOT EXISTS(SELECT 1 FROM hy_finance_events e WHERE e.source='refund:'||p.id)
)
INSERT INTO hy_finance_events(source,kind,ref,note) SELECT source,'alert',ref,note FROM alerts ON CONFLICT DO NOTHING`
const financeDaily = `
WITH target AS (SELECT (now() AT TIME ZONE 'Asia/Shanghai')::date-1 AS day FROM hy_finance_settings
 WHERE daily AND (now() AT TIME ZONE 'Asia/Shanghai')::time>=time '08:00'),
bounds AS (SELECT day,day::timestamp AT TIME ZONE 'Asia/Shanghai' lo,(day+1)::timestamp AT TIME ZONE 'Asia/Shanghai' hi FROM target)
INSERT INTO hy_finance_events(source,kind,note)
 SELECT 'daily:'||day,'daily',day||' · 人民币净流入 ¥'||coalesce((SELECT trim_scale(sum(cash)) FROM hy_finance_book WHERE paid_at>=lo AND paid_at<hi AND currency='CNY'),0)
 ||' · 发放额度 '||coalesce((SELECT trim_scale(sum(credits)) FROM hy_finance_book WHERE occurred>=lo AND occurred<hi AND credits>0),0)
 ||' · 待核 '||(SELECT count(*) FROM hy_finance_book WHERE occurred>=lo AND occurred<hi AND pending)||' 笔'
 FROM bounds ON CONFLICT DO NOTHING`

func (f *financeConsole) run() {
	tick := time.NewTicker(4 * time.Second)
	defer tick.Stop()
	var next, nextCost time.Time
	for now := range tick.C {
		ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		if !now.Before(next) {
			next = now.Add(5 * time.Minute)
			for _, q := range []string{financeChecks, financeDaily} {
				if _, err := f.db.ExecContext(ctx, q); err != nil {
					slog.Warn("finance reconciliation unavailable")
				}
			}
		}
		local := now.In(userAnalyticsZone)
		if local.Hour() >= 8 && !now.Before(nextCost) {
			nextCost = now.Add(time.Hour)
			if err := f.checkCost(ctx, local.AddDate(0, 0, -1).Format(time.DateOnly)); err != nil {
				slog.Warn("finance daily cost check unavailable")
			}
		}
		err := f.deliver(ctx)
		cancel()
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			if strings.Contains(err.Error(), "database is closed") {
				return
			}
			slog.Warn("finance notification queue unavailable")
		}
	}
}

// Scan a closed Shanghai day at most once per process per day. Negative estimates
// exclude fixed-price references and unknown rows. They never affect cash receipts.
func (f *financeConsole) checkCost(ctx context.Context, day string) error {
	var ready bool
	if err := f.db.QueryRowContext(ctx, `SELECT daily AND coalesce(credit_cny,0)>0 AND coalesce(cost_cny,0)>0 AND NOT EXISTS(SELECT 1 FROM hy_finance_audit WHERE action='cost_check' AND detail=$1) FROM hy_finance_settings`, day).Scan(&ready); err != nil || !ready {
		return err
	}
	raw, err := f.dashboard.UpstreamCosts(ctx, day, day)
	if err != nil {
		return err
	}
	_, err = f.db.ExecContext(ctx, `
 WITH x AS (
 SELECT host,model,sum(matched)*s.credit_cny-sum(cost)*s.cost_cny gap
 FROM json_to_recordset($1::json->'rows') r(host text,scope text,model text,kind text,unchecked bigint,matched numeric,cost numeric,source text)
 CROSS JOIN hy_finance_settings s WHERE scope='wallet' AND kind='token' AND unchecked=0 AND source<>'neighbor'
 GROUP BY host,model,s.credit_cny,s.cost_cny
 ), losses AS (SELECT * FROM x WHERE gap<0 ORDER BY gap LIMIT 5),
 a AS (INSERT INTO hy_finance_events(source,kind,note)
 SELECT 'negative:'||$2||':'||host||':'||model,'alert',left($2||' · '||host||' / '||model||' · 估算差额 ¥'||round(gap,4)||'，需核对上游账单',300)
 FROM losses ON CONFLICT DO NOTHING)
 INSERT INTO hy_finance_audit(actor,action,detail) SELECT 0,'cost_check',$2 WHERE ($1::json->>'overflow')::boolean=false ON CONFLICT DO NOTHING`, string(raw), day)
	return err
}
