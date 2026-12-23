package admin

import (
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	_ "github.com/lib/pq"
	"github.com/stretchr/testify/require"
)

func TestFinanceRouteRegistrationAndSession(t *testing.T) {
	router := gin.New()
	h := &DashboardHandler{finance: &financeConsole{}}
	h.RegisterFinance(router.Group("/api/v1/admin"))

	for _, op := range []string{"device", "revoke"} {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/finance/"+op, strings.NewReader("{}"))
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		require.Equal(t, http.StatusNotFound, w.Code, op)
	}
	for _, endpoint := range []string{"book", "settings"} {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/finance/"+endpoint, nil)
		req.Header.Set("Authorization", "Bearer "+strings.Repeat("a", 43))
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		require.Equal(t, http.StatusForbidden, w.Code, endpoint)
		require.Equal(t, "private, no-store", w.Header().Get("Cache-Control"))
	}
}

type fakeCostRepo struct{ service.UsageLogRepository }

func (fakeCostRepo) UpstreamCosts(context.Context, string, string) (json.RawMessage, error) {
	return json.RawMessage(`{"overflow":false,"rows":[{"host":"example.test","model":"check","scope":"wallet","source":"snapshot","kind":"token","matched":"3.5","cost":"4","requests":1,"unchecked":0}]}`), nil
}

type finCipher struct{}

func (finCipher) Encrypt(s string) (string, error) { return "wrap-" + s, nil }
func (finCipher) Decrypt(s string) (string, error) { return strings.TrimPrefix(s, "wrap-"), nil }

type finTransport func(*http.Request) (*http.Response, error)

func (f finTransport) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestFinancePostgres(t *testing.T) {
	dsn := os.Getenv("HY_FINANCE_TEST_DSN")
	if !strings.Contains(dsn, "@127.0.0.1:61721/postgres?") {
		t.Skip("requires disposable database upgraded to hy.1")
	}
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	defer db.Close()
	db.SetMaxOpenConns(1)
	exec := func(s string) { t.Helper(); _, err := db.Exec(s); require.NoError(t, err) }
	val := func(s string) string { t.Helper(); var x string; require.NoError(t, db.QueryRow(s).Scan(&x)); return x }
	exec("CREATE SCHEMA hy_fin_fixture;SET search_path=hy_fin_fixture")
	defer db.Exec("DROP SCHEMA hy_fin_fixture CASCADE")
	for _, table := range []string{"users", "payment_orders", "payment_audit_logs", "user_affiliate_ledger", "redeem_codes"} {
		exec("CREATE TABLE " + table + " AS TABLE public." + table + " WITH NO DATA")
	}
	exec(`insert into users(id,role,status,balance) values(1,'admin','active',0),(2,'user','active',40);
 insert into payment_orders(id,user_id,amount,pay_amount,bonus_amount,recharge_code,payment_type,order_type,paid_at,completed_at,status) values (1,2,12,10,2,'inner','aipay','balance',now(),now(),'COMPLETED');
 insert into redeem_codes(id,used_by,code,type,status,value,used_at) values (11,2,'inner','balance','used',12,now()),(12,2,'gift','balance','used',20,now()),(13,2,'admin','admin_balance','used',8,now())`)
	migration, err := os.ReadFile("../../../migrations/256_hymodel_finance.sql")
	require.NoError(t, err)
	exec(string(migration))
	require.Equal(t, "3", val("select count(*) from hy_finance_events"))
	require.Equal(t, "0", val("select count(*) from hy_finance_outbox"))
	f := &financeConsole{db: db, secrets: finCipher{}}
	call := func(method, path, payload string, want int) map[string]any {
		t.Helper()
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(method, "/"+path, strings.NewReader(payload))
		c.Request.Header.Set("Content-Type", "application/json")
		c.Set("finance_actor", int64(1))
		if method == "POST" {
			f.write(c, path)
		} else if path == "settings" {
			f.settings(c)
		} else {
			f.book(c)
		}
		require.Equal(t, want, w.Code, w.Body.String())
		var b struct{ Data map[string]any }
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &b))
		require.NotContains(t, w.Body.String(), "fixture-secret")
		return b.Data
	}
	call("POST", "settings", `{"enabled":true,"threshold":"100","daily":true,"app_id":"cli_example0123","recipient":"oc_example12345","secret":"fixture-secret"}`, 200)
	settings := call("GET", "settings", "", 200)
	require.Equal(t, true, settings["configured"])
	_, hasDevices := settings["devices"]
	require.False(t, hasDevices)
	exec(`BEGIN;insert into redeem_codes(id,used_by,code,type,status,value,used_at) values(14,2,'rolled','balance','used',20,now());ROLLBACK;`)
	require.Equal(t, "0", val("select count(*) from hy_finance_outbox"))
	exec(`insert into payment_orders(id,user_id,amount,pay_amount,bonus_amount,recharge_code,payment_type,order_type,paid_at,status) values(2,2,21,20,1,'p2','aipay','balance',now(),'RECHARGING');
 insert into redeem_codes(id,used_by,code,type,status,value,used_at) values(15,2,'p2','balance','used',21,now()),(16,2,'external','balance','used',50,now());
 update payment_orders set status='COMPLETED',completed_at=now() where id=2;
 update payment_orders set status='COMPLETED' where id=2;
 update redeem_codes set status='used' where id=16;
 insert into payment_audit_logs(id,order_id,action,detail,created_at) values(3,'2','REFUND_SUCCESS','{"gatewayAmount":4,"balanceDeducted":5}',now())`)
	require.Equal(t, "3", val("select count(*) from hy_finance_outbox"))
	exec(financeChecks)
	f.dashboard = service.NewDashboardService(fakeCostRepo{}, nil, nil, nil)
	require.EqualValues(t, 4, call("GET", "book?view=cost", "", 200)["cost"])
	exec("UPDATE hy_finance_settings SET credit_cny=1,cost_cny=1")
	require.NoError(t, f.checkCost(context.Background(), "2026-01-02"))
	require.NoError(t, f.checkCost(context.Background(), "2026-01-02"))
	require.Equal(t, "1", val("select count(*) from hy_finance_events where kind='alert'"))
	exec(financeDaily)
	b := call("GET", "book", "", 200)
	require.EqualValues(t, 26, b["net"])
	require.EqualValues(t, 78, b["pending"])
	require.EqualValues(t, 70, b["estimated"])
	require.EqualValues(t, 111, b["issued"])
	date := time.Now().In(userAnalyticsZone).Format(time.DateOnly)
	item := val("select id from hy_finance_events where source='code:16'")
	single := "{\"id\":" + item + ",\"day\":\"" + date + "\",\"reason\":\"manual\",\"amount\":\"46.75\"}"
	call("POST", "confirm", single, 200)
	call("POST", "confirm", single, 409)
	batch := "{\"items\":[{\"id\":" + val("select id from hy_finance_events where source='code:12'") + "}],\"day\":\"" + date + "\",\"reason\":\"batch\"}"
	call("POST", "batch", batch, 200)
	call("POST", "batch", batch, 409)
	expense := `{"amount":"5.75","channel":"fee","label":"0123456789abcdef","reason":"fee","day":"` + date + `"}`
	call("POST", "expense", expense, 200)
	call("POST", "expense", expense, 409)
	require.EqualValues(t, 87, call("GET", "book", "", 200)["net"])
	attempts := 0
	f.http = &http.Client{Transport: finTransport(func(r *http.Request) (*http.Response, error) {
		require.Equal(t, "open.feishu.cn", r.URL.Host)
		res := `{"code":0,"tenant_access_token":"fixture"}`
		if strings.Contains(r.URL.Path, "messages") {
			attempts++
			require.Equal(t, "Bearer fixture", r.Header.Get("Authorization"))
			raw, _ := io.ReadAll(r.Body)
			require.NotContains(t, string(raw), "fixture-secret")
			require.NotContains(t, string(raw), "external")
			if attempts == 1 {
				res = `{"code":999}`
			} else {
				res = `{"code":0,"data":{"message_id":"example"}}`
			}
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(res))}, nil
	})}
	require.NoError(t, f.deliver(context.Background()))
	require.Equal(t, "1", val("select count(*) from hy_finance_outbox where result='feishu-999' and state='queued'"))
	exec("update hy_finance_outbox set due=now()-interval '1 minute' where result='feishu-999'")
	require.NoError(t, f.deliver(context.Background()))
	require.Equal(t, "1", val("select count(*) from hy_finance_outbox where state='sent' and attempts=2"))
}
