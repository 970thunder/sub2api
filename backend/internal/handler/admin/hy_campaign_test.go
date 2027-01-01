package admin

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/Wei-Shaw/sub2api/internal/repository"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	_ "github.com/lib/pq"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestNewYearMail(t *testing.T) {
	for p := 1; p <= 10; p++ {
		subject, body, markup := giftContent(p, "A<script>", "NY27-MOCK")
		if !strings.Contains(subject, "2027") || strings.Contains(markup, "<script>") {
			t.Fatalf("invalid subject or unescaped name for place %d", p)
		}
		for _, phrase := range []string{"年度消费", "前五名", "第六至十名", "排名"} {
			if strings.Contains(subject+body+markup, phrase) {
				t.Fatalf("mail for place %d mentions %q", p, phrase)
			}
		}
		for _, content := range []string{body, markup} {
			for _, want := range []string{"新年伊始，我们为你准备了一份专属礼物", "NY27-MOCK", "/redeem", "2027 年 1 月 13 日 08:00"} {
				if !strings.Contains(content, want) {
					t.Fatalf("mail for place %d missing %q", p, want)
				}
			}
			if strings.Contains(content, "10 额度新年余额") != (p <= 5) ||
				strings.Contains(content, "3 张充值满 50 元赠 10%") != (p <= 5) ||
				strings.Contains(content, "1 张充值满 50 元赠 5%") != (p > 5) ||
				strings.Contains(content, "不含余额") != (p > 5) {
				t.Fatalf("wrong gift for place %d", p)
			}
		}
	}
}

const feedFixture = `WITH
 hy_campaigns(state,opens,closes) AS (VALUES ('published',now()-interval '1 day',now()+interval '1 day')),
 users(id,email,deleted_at) AS (VALUES
  (1,'alpha@QQ.COM',null::timestamp),(2,'xy@gmail.com',null),(3,'bravo@private.example',null),
  (4,'missing@163.com',null),(5,'revoked@163.com',null),(6,'deleted@163.com',now()),
  (7,'invalid@@qq.com',null),(8,'recovered@163.com',null)),
 hy_campaign_consent(user_id,show_mask) AS (VALUES (1,true),(2,true),(3,true),(5,false),(6,true),(7,true),(8,true)),
 hy_campaign_draws(id,user_id,amount,recovered_at) AS (
  SELECT i,least(i,8),5,CASE WHEN i=8 THEN now() END FROM generate_series(1,8) i
  UNION ALL SELECT i,4,2,null FROM generate_series(9,45) i
 ) `

func TestNewYearMaskedFeed(t *testing.T) {
	if os.Getenv("NY27_TEST_DB") != "ephemeral" {
		t.Skip("requires disposable database")
	}
	db, err := sql.Open("postgres", "postgres://postgres@testdb:5432/ny27_test?sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for after, want := range map[int]string{
		0: `[{"id":3,"amount":5,"nickname":"b***@***"},{"id":2,"amount":5,"nickname":"***@gmail.com"},{"id":1,"amount":5,"nickname":"a***@qq.com"}]`,
		2: `[{"id":3,"amount":5,"nickname":"b***@***"}]`,
		3: `[]`,
	} {
		var ok bool
		if err := db.QueryRow("SELECT ("+feedFixture+campaignFeed+")::jsonb=$2::jsonb", after, want).Scan(&ok); err != nil || !ok {
			t.Fatalf("masked feed after %d: match=%v err=%v", after, ok, err)
		}
	}
}

// Deliberately no configurable host. This fixture runs only on the disposable internal Docker network.
func TestNewYearIsolatedSchema(t *testing.T) {
	if os.Getenv("NY27_TEST_DB") != "ephemeral" {
		t.Skip("requires disposable database")
	}
	db, e := sql.Open("postgres", "postgres://postgres@testdb:5432/ny27_test?sslmode=disable")
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	if e = repository.ApplyMigrations(context.Background(), db); e != nil {
		t.Fatal(e)
	}
	if e = repository.ApplyMigrations(context.Background(), db); e != nil {
		t.Fatal(e)
	}
	var correct bool
	if err := db.QueryRow(`SELECT opens=$1 AND opens='2027-01-01 00:00:00+08'
 AND recharge_end='2027-01-04 08:00:00+08' AND coupon_end='2027-01-13 08:00:00+08'
 AND spend_end='2027-01-16 08:00:00+08' AND closes='2027-01-16 08:10:00+08'
 AND to_regclass('ops_alert_silences') IS NOT NULL FROM hy_campaigns WHERE id=2027`, service.NewYearOpening()).Scan(&correct); err != nil || !correct {
		t.Fatalf("unexpected NY27 schedule or missing alert migration: %v", err)
	}
	var raw json.RawMessage
	if e = db.QueryRow(campaignStatus, 1).Scan(&raw); e != nil {
		t.Fatal(e)
	}
	if !strings.Contains(string(raw), "draft") {
		t.Fatal("must default to draft")
	}
	if e = db.QueryRow(campaignAdmin).Scan(&raw); e != nil {
		t.Fatal(e)
	}

	for _, q := range campaignViews {
		if _, e = db.Exec(q + " LIMIT 0"); e != nil {
			t.Fatal(e)
		}
	}
	if _, e = db.Exec("SELECT hy_campaign_tick(true)"); e != nil {
		t.Fatal(e)
	}
	if _, e = db.Exec("SELECT rate FROM hy_recharge_coupons,hy_campaigns c WHERE hy_recharge_coupons.id=$1 AND user_id=$2 AND hy_recharge_coupons.state='available' AND expires_at>now() AND c.state='published' AND now()>=opens", 1, 1); e != nil {
		t.Fatal(e)
	}
}

type stubCampaignSecrets struct{}

func (stubCampaignSecrets) Encrypt(code string) (string, error) { return "wrapped-" + code, nil }
func (stubCampaignSecrets) Decrypt(code string) (string, error) {
	return strings.TrimPrefix(code, "wrapped-"), nil
}

type mockCampaignMail struct {
	calls int
	first string
}

func (m *mockCampaignMail) SendGift(ctx context.Context, to, title, body, html string) error {
	m.calls++
	if m.calls == 1 {
		m.first = body
		return errors.New("offline")
	}
	if body != m.first || !strings.Contains(body, "NY27-") || to != "ny27@example.invalid" {
		return errors.New("changed")
	}
	return nil
}
func TestNewYearGiftQueue(t *testing.T) {
	if os.Getenv("NY27_TEST_DB") != "ephemeral" {
		t.Skip("isolated database only")
	}
	db, e := sql.Open("postgres", "postgres://postgres@testdb:5432/ny27_test?sslmode=disable")
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	ctx := context.Background()
	if e = repository.ApplyMigrations(ctx, db); e != nil {
		t.Fatal(e)
	}
	exec := func(q string) {
		t.Helper()
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	defer func() {
		_, err := db.Exec(`DELETE FROM hy_campaign_outbox WHERE user_id=345; DELETE FROM hy_finance_events WHERE user_id=345;
 DELETE FROM hy_recharge_coupons WHERE user_id=345;DELETE FROM hy_campaign_gifts WHERE user_id=345;
 DELETE FROM payment_orders WHERE user_id=345;DELETE FROM users WHERE id=345;
 UPDATE hy_campaigns SET state='draft',opens=DEFAULT,coupon_end=DEFAULT,closes=DEFAULT`)
		if err != nil {
			t.Error(err)
		}
	}()
	exec(`UPDATE hy_campaigns SET state='published', opens=now()-interval '1 day',coupon_end=now()+interval '1 day',closes=now()+interval '2 days';
 INSERT INTO users(id,email,password_hash) VALUES(345,'ny27@example.invalid','test');
 INSERT INTO hy_campaign_gifts(user_id,place,spend) VALUES(345,1,30)`)
	mail := &mockCampaignMail{}
	f := financeConsole{db: db, mail: mail, secrets: stubCampaignSecrets{}}
	post := func(action string, expected int) {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Set("ny_uid", int64(2))
		c.Request = httptest.NewRequest("POST", "/", strings.NewReader(fmt.Sprintf(`{"user":345,"action":"%s","authorized":true,"reason":"test"}`, action)))
		f.manageCampaign(c)
		if w.Code != expected {
			t.Fatalf("action %s status %d", action, w.Code)
		}
	}
	post("issue", 200)
	post("issue", 400)
	if !f.campaignJob(ctx) {
		t.Fatal("no job")
	}
	exec("UPDATE hy_campaign_outbox SET due=now()")
	if !f.campaignJob(ctx) {
		t.Fatal("no retry")
	}
	post("resend", 200)
	if !f.campaignJob(ctx) || mail.calls != 3 {
		t.Fatal("resend failed")
	}
	var state string
	if err := db.QueryRow("SELECT state FROM hy_campaign_outbox WHERE topic='mail'").Scan(&state); err != nil || state != "sent" {
		t.Fatal(state, err)
	}
	// Even validly wrapped material must match the approved gift and recipient.
	post("resend", 200)
	exec("UPDATE hy_campaign_gifts SET ciphertext='wrapped-NY27-'||repeat('Z',40) WHERE user_id=345")
	if !f.campaignJob(ctx) || mail.calls != 3 {
		t.Fatal("mismatched gift must never be mailed")
	}
	exec("UPDATE hy_campaign_outbox SET due=now(); UPDATE users SET email='changed@example.invalid' WHERE id=345")
	if !f.campaignJob(ctx) || mail.calls != 3 {
		t.Fatal("changed recipient must not receive a gift")
	}
	if err := db.QueryRow("SELECT result FROM hy_campaign_outbox WHERE topic='mail'").Scan(&state); err != nil || state != "blocked" {
		t.Fatal(state, err)
	}
	exec(`SELECT hy_claim_gift(345,digest) FROM hy_campaign_gifts WHERE user_id=345;
 INSERT INTO payment_orders(user_id,amount,pay_amount,bonus_amount,expires_at,order_type,status,provider_snapshot)
 SELECT 345,55,50,5,'2027-01-01 00:05Z','balance','PENDING',jsonb_build_object('ny_coupon',id,'ny_rate',10,'ny_cents',5000) FROM hy_recharge_coupons WHERE user_id=345 AND slot=1;
 UPDATE payment_orders SET paid_at='2027-01-01 01:00Z',completed_at=now(),status='COMPLETED' WHERE user_id=345;`)
	if err := db.QueryRow("SELECT state FROM hy_recharge_coupons WHERE user_id=345 AND slot=1").Scan(&state); err != nil || state != "used" {
		t.Fatal(state, err)
	}
	var paid, bonus, credits float64
	if err := db.QueryRow("SELECT sum(cash),sum(bonus),sum(credits) FROM hy_finance_book WHERE user_id=345").Scan(&paid, &bonus, &credits); err != nil || paid != 50 || bonus != 5 || credits != 65 {
		t.Fatal(err, paid, bonus, credits)
	}
}

func TestCampaignGuard(t *testing.T) {
	for _, tc := range []struct {
		role, method string
		status       int
	}{{"", "", 403}, {"user", "jwt", 403}, {"admin", "admin_api_key", 403}, {"admin", "jwt", 200}} {
		r := gin.New()
		r.Use(func(c *gin.Context) {
			c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 2})
			c.Set(string(middleware.ContextKeyUserRole), tc.role)
			c.Set("auth_method", tc.method)
		})
		h := &DashboardHandler{finance: &financeConsole{}}
		h.RegisterCampaign(r.Group("/admin"), true)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("GET", "/admin/campaigns/new-year-2027/preview?place=1", nil))
		if w.Code != tc.status {
			t.Fatal(tc, w.Code)
		}
	}
}
