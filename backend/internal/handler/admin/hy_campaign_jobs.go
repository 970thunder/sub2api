package admin

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"html"
	"log/slog"
	"strings"
	"time"
)

func giftContent(place int, name, code string) (string, string, string) {
	if name == "" {
		name = "HyModel 用户"
	}
	tier, items := "前五名", "10 额度新年余额（长期有效）\n3 张充值满 50 元赠 10% 的专属优惠券"
	if place > 5 {
		tier, items = "第六至十名", "1 张充值满 50 元赠 5% 的专属优惠券，本礼包不含余额奖励"
	}
	subject := "🎁 HyModel 2027 新年礼遇｜感谢你陪我们走过这一年"
	message := fmt.Sprintf("亲爱的 %s：\n\n新年快乐！\n过去的一年里，你在 HyModel 发出的每一次请求，都可能是一段代码的诞生、一个灵感的实现，或是一个新项目的开始。\n很高兴，我们能够成为这些创造背后的一部分。\n\n感谢你一直以来的信任与支持。作为 HyModel 年度消费%s的用户，我们为你准备了一份专属的新年礼物。\n\n🎁 你的 2027 专属礼包\n%s", name, tier, items)
	footer := "请于北京时间 2027 年 1 月 13 日 08:00 前完成兑换及优惠券使用。兑换码仅限你的账号使用，请妥善保管。专属券与阶梯优惠不可叠加。\n\n愿新的一年，你的每一个想法都能顺利落地，每一次创造都能收获惊喜。\n新岁启程，继续一起创造。\nHyModel 团队 · 2027 年元旦"
	const link = "https://codex.hyper99.top/redeem"
	lines := func(s string) string { return strings.ReplaceAll(html.EscapeString(s), "\n", "<br>") }
	body := `<div style="max-width:580px;margin:auto;background:#fff6df;color:#552621;border-radius:22px;font:16px/1.9 sans-serif"><div style="background:linear-gradient(130deg,#600c25,#c53825);color:#ffdf9c;padding:30px;font-size:24px">✺　HyModel · 新岁启程　✺</div><div style="padding:28px">` + lines(message) + `<div style="padding:16px;background:#ffe5bb;word-break:break-all;margin:20px 0">专属兑换码<br><b>` + html.EscapeString(code) + `</b></div><a style="color:#a8271f" href="` + link + `">前往 HyModel 领取新年礼物 →</a><br><br>` + lines(footer) + `</div></div>`
	return subject, message + "\n\n专属兑换码\n" + code + "\n" + link + "\n\n" + footer, body
}

func (f *financeConsole) runCampaign() {
	timer := time.NewTicker(4 * time.Second)
	defer timer.Stop()
	var tick, check time.Time
	for now := range timer.C {
		if now.Before(time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)) {
			continue
		}
		if now.After(time.Date(2027, 1, 17, 0, 0, 0, 0, time.UTC)) && now.Before(tick) {
			continue
		}
		if now.After(time.Date(2027, 1, 17, 0, 0, 0, 0, time.UTC)) {
			tick = now.Add(5 * time.Minute)
		}
		if !now.Before(tick) && now.Before(time.Date(2027, 1, 17, 0, 0, 0, 0, time.UTC)) {
			final := now.After(time.Date(2027, 1, 15, 23, 55, 0, 0, time.UTC)) && now.Before(time.Date(2027, 1, 16, 0, 10, 0, 0, time.UTC))
			tick = now.Add(28 * time.Second)
			if final {
				tick = now.Add(4 * time.Second)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			if _, e := f.db.ExecContext(ctx, "SELECT hy_campaign_tick($1)", final || !now.Before(check)); e != nil {
				slog.Warn("元旦活动资格处理失败")
			} else if !now.Before(check) {
				check = now.Add(5 * time.Minute)
			}
			cancel()
		}
		for i := 0; i < 20; i++ {
			ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
			done := f.campaignJob(ctx)
			cancel()
			if !done {
				break
			}
		}
	}
}
func (f *financeConsole) campaignJob(ctx context.Context) bool {
	var id, uid int64
	var topic, detail string
	var attempts int
	err := f.db.QueryRowContext(ctx, `WITH q AS (SELECT o.id FROM hy_campaign_outbox o WHERE o.state IN ('queued','sending') AND due<=now() AND
 (topic<>'mail' OR EXISTS(SELECT 1 FROM hy_campaigns WHERE state='published' OR now()>=coupon_end)) ORDER BY id LIMIT 1 FOR UPDATE SKIP LOCKED)
 UPDATE hy_campaign_outbox o SET state='sending',due=now()+interval '5 minutes',attempts=attempts+1 FROM q WHERE o.id=q.id
 RETURNING o.id,topic,coalesce(user_id,0),detail,attempts`).Scan(&id, &topic, &uid, &detail, &attempts)
	if err != nil {
		return false
	}
	result := "unavailable"
	switch topic {
	case "cache":
		if f.invalidateAward(ctx, uid) == nil {
			result = "ok"
		}
	case "mail":
		var to, name, enc string
		var place int
		var hash, digest []byte
		err = f.db.QueryRowContext(ctx, `SELECT u.email,coalesce(u.username,''),g.place,g.ciphertext,g.recipient_hash,g.digest FROM hy_campaign_gifts g JOIN users u ON u.id=g.user_id,hy_campaigns c
 WHERE g.user_id=$1 AND g.claimed_at IS NULL AND u.deleted_at IS NULL AND u.status='active' AND u.role='user' AND c.state='published' AND now()>=opens AND now()<coupon_end`, uid).Scan(&to, &name, &place, &enc, &hash, &digest)
		recipient := sha256.Sum256([]byte(to))
		if err != nil || !bytes.Equal(recipient[:], hash) {
			result = "blocked"
			break
		}
		code, e := f.secrets.Decrypt(enc)
		actual := sha256.Sum256([]byte(code))
		if e != nil || !bytes.Equal(actual[:], digest) || len(code) != 45 || !strings.HasPrefix(code, "NY27-") {
			result = "secret"
			break
		}
		subject, plain, body := giftContent(place, name, code)
		if f.mail.SendGift(ctx, to, subject, plain, body) == nil {
			result = "ok"
		} else {
			result = "smtp"
		}
	case "risk", "notify":
		d := delivery{Event: -id, Text: detail}
		if f.db.QueryRowContext(ctx, "SELECT app_id,secret_enc,recipient,generation FROM hy_finance_settings WHERE enabled").Scan(&d.App, &d.Enc, &d.Recipient, &d.Generation) == nil {
			result = f.send(ctx, d)
		} else {
			result = "disabled"
		}
	}
	state := "queued"
	if result == "ok" {
		state = "sent"
	} else if attempts >= 5 || result == "blocked" || result == "disabled" {
		state = "failed"
	}
	_, err = f.db.ExecContext(ctx, `UPDATE hy_campaign_outbox SET result=$2,state=$3,due=now()+make_interval(mins=>$4) WHERE id=$1 AND state='sending' AND attempts=$5`, id, result, state, 1<<min(attempts, 8), attempts)
	if err != nil {
		slog.Warn("元旦通知回执保存失败", "id", id)
	}
	return true
}
