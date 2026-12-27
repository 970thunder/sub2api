package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"

	"github.com/stretchr/testify/require"
)

func TestUpstreamCostsPostgres(t *testing.T) {
	dsn := os.Getenv("HY_ANALYTICS_TEST_DSN")
	if dsn == "" {
		t.Skip("requires an isolated PostgreSQL database")
	}
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	defer db.Close()
	ctx := context.Background()
	tx, err := db.BeginTx(ctx, nil)
	require.NoError(t, err)
	defer tx.Rollback()
	_, err = tx.Exec(`
 SET LOCAL timezone='UTC';
 CREATE TEMP TABLE accounts(id int,name text,credentials jsonb,platform text default 'openai',type text default 'apikey',extra jsonb);
 CREATE TEMP TABLE groups(id int,name text,image_price_1k numeric,image_price_2k numeric,image_price_4k numeric,image_price_8k numeric,web_search_price_per_call numeric);
 CREATE TEMP TABLE users(id int,role text);
 CREATE TEMP TABLE usage_logs(created_at timestamptz,user_id int,account_id int,group_id int,upstream_endpoint text,requested_model text,model text,upstream_model text,account_rate_multiplier numeric,rate_multiplier numeric,billing_type int,actual_cost numeric,total_cost numeric,account_stats_cost numeric,input_tokens int default 2,output_tokens int default 3,cache_creation_tokens int default 4,cache_read_tokens int default 5,billing_mode text default 'token',image_size text,image_count int,id bigserial);
 INSERT INTO accounts VALUES
 (1,'A','{"base_url":"https://HUBWAY.cc:443/api?key=private","api_key":"private"}'),
 (2,'B','{"base_url":"https://fallback.test","api_protocol":"adaptive","api_base_urls":{"responses":"https://z.hubway.cc","anthropic":"https://hubway.cc.example/path"}}'),
 (3,'C','{"base_url":"https://hubway.cc@private.example"}'),
 (4,'D','{"base_url":"https://example.org/api"}');
 INSERT INTO groups VALUES(1,'group A');
 INSERT INTO users VALUES(1,'user'),(2,'admin');
 INSERT INTO usage_logs(created_at,user_id,account_id,group_id,upstream_endpoint,requested_model,model,upstream_model,account_rate_multiplier,rate_multiplier,billing_type,actual_cost,total_cost,account_stats_cost)
 SELECT '2024-12-31 16:00Z',1,1,1,'/v1/responses','alias','model','real',n,0.2,0,2,15,10 FROM unnest(ARRAY[0.1,1,10]) n;
 INSERT INTO usage_logs VALUES
 ('2024-12-31 15:59:59Z',1,1,1,'/v1/messages',NULL,'outside',NULL,1,1,0,100,100,NULL),
 ('2025-01-01 16:00Z',1,1,1,'/v1/messages',NULL,'outside',NULL,1,1,0,100,100,NULL),
 ('2025-01-01 00:00Z',1,2,1,'/v1/responses',NULL,'r',NULL,1,1,1,1,20,NULL),
 ('2025-01-01 00:00Z',2,2,1,'/v1/messages',NULL,'a',NULL,1.1,1,0,2,10,NULL),
 ('2025-01-01 00:00Z',1,2,1,'/v1/chat/completions',NULL,'c',NULL,NULL,1,0,2,9,0),
 ('2025-01-01 00:00Z',1,3,1,NULL,NULL,'url',NULL,1,1,0,1,2,NULL),
 ('2025-01-01 00:00Z',1,99,1,NULL,NULL,'gone',NULL,1,1,0,1,2,NULL),
 ('2025-01-01 00:00Z',1,4,1,NULL,NULL,'zero',NULL,1,1,0,0,0.0000000001,NULL);`)
	require.NoError(t, err)
	migration, err := os.ReadFile("../../migrations/255_hymodel_upstream_cost_snapshot.sql")
	require.NoError(t, err)
	for range 2 {
		_, err = tx.Exec(string(migration))
		require.NoError(t, err)
	}
	_, err = tx.Exec(`
 UPDATE accounts SET extra=jsonb_build_object('upstream_billing_probe',jsonb_build_object(
 'status','ok','received_at',now()-interval '1 minute','fresh_until',now()+interval '1 minute',
 'data',jsonb_build_object('billing_scope','token','resolved_rate_multiplier',case id when 1 then 0.9 when 4 then 0.035 else 1.2 end,'peak_rate_enabled',false)));
 UPDATE accounts SET platform='kimi' WHERE id=2;`)
	require.NoError(t, err)
	repo := &usageLogRepository{sql: tx}
	read := func(day string) []map[string]any {
		raw, e := repo.UpstreamCosts(ctx, day, day)
		require.NoError(t, e)
		require.NotContains(t, string(raw), "private")
		var data struct {
			Rows  []map[string]any
			Since string
		}
		require.NoError(t, json.Unmarshal(raw, &data))
		require.Equal(t, "2024-12-31", data.Since)
		return data.Rows
	}
	require.Empty(t, read("2024-12-30"))
	rows := read("2025-01-01")
	require.Len(t, rows, 9)
	for _, r := range rows {
		require.Equal(t, 14., r["tokens"])
		require.Equal(t, "group A", r["group_name"])
		switch r["model"] {
		case "real":
			require.Equal(t, "alias", r["requested"])
			require.Equal(t, "0.90", r["cost"])
			require.Equal(t, "history", r["source"])
			require.Equal(t, 0.9, r["declared_rate"])
			require.Equal(t, "2", r["matched"])
			require.Equal(t, map[float64]string{0.1: "1.0", 1: "10", 10: "100"}[r["rate"].(float64)], r["original"])
		case "r":
			require.Equal(t, "z.hubway.cc", r["host"])
			require.Equal(t, "subscription", r["scope"])
			require.Equal(t, 1., r["fallback"])
			require.Equal(t, "routeMismatch", r["source"])
			require.Equal(t, "0", r["cost"])
		case "a":
			require.Equal(t, "admin", r["scope"])
			require.Equal(t, "11.0", r["original"])
			require.Equal(t, "0", r["cost"])
		case "c":
			require.Equal(t, "fallback.test", r["host"])
			require.Equal(t, "0", r["matched"])
			require.Equal(t, 1., r["unchecked"])
		case "url", "gone":
			require.Nil(t, r["host"])
			require.Equal(t, 1., r["unchecked"])
			require.Equal(t, "0", r["matched"])
		case "zero":
			require.Equal(t, "0.0000000000035", r["cost"])
			require.Equal(t, "0", r["matched"])
		default:
			t.Fatalf("unexpected row %v", r)
		}
	}

	_, err = tx.Exec(`
 UPDATE accounts SET extra=jsonb_set(extra,'{upstream_billing_probe,data}',
 '{"billing_scope":"token","resolved_rate_multiplier":0.035,"peak_rate_enabled":true,"peak_start":"08:00","peak_end":"09:00","timezone":"Asia/Shanghai","peak_rate_multiplier":2}') WHERE id=4;
 INSERT INTO usage_logs(created_at,user_id,account_id,model,billing_mode,total_cost,actual_cost,hy_upstream_host,hy_declared_rate)
 VALUES ('2025-01-03 00:00Z',1,4,'flux','token',10,1,NULL,NULL),
 ('2025-01-03 01:00Z',1,4,'flux','token',10,1,NULL,NULL),
 ('2025-01-03 01:00Z',1,4,'fixed','token',10,1,'z.hubway.cc',1.2),
 ('2025-01-03 01:00Z',1,4,'missing','token',10,1,'example.org',0),
 ('2025-01-03 01:00Z',1,4,'video','video',10,1,NULL,NULL),
 ('2025-01-03 01:00Z',1,4,'tiny','token',0.0000000001,0,'hubway.cc',0.000000001);`)
	require.NoError(t, err)
	rows = read("2025-01-03")
	require.Len(t, rows, 6)
	var costs []string
	for _, row := range rows {
		switch row["model"] {
		case "flux":
			costs = append(costs, row["cost"].(string))
		case "fixed":
			require.Equal(t, "snapshot", row["source"])
			require.Equal(t, "z.hubway.cc", row["host"])
			require.Equal(t, "1.2000000000", row["cost"])
		case "tiny":
			require.Equal(t, "0.00000000000000000001", row["cost"])
		case "video":
			require.Equal(t, "unsupportedMode", row["source"])
			require.Equal(t, "0", row["matched"])
		default:
			require.Equal(t, "unavailable", row["source"])
			require.Equal(t, "0", row["matched"])
		}
	}
	require.ElementsMatch(t, []string{"0.70", "0.350"}, costs)

	// Fixed prices use the recorded pre-rate amount, including on hy.3 rows
	// with an explicit zero token rate. Neither user nor account rate is a cost multiplier.
	_, err = tx.Exec(`
 UPDATE groups SET image_price_1k=0.02,image_price_2k=0.04,image_price_4k=0.06,image_price_8k=0.10,web_search_price_per_call=0.08 WHERE id=1;
 INSERT INTO usage_logs(created_at,user_id,account_id,group_id,model,billing_mode,total_cost,actual_cost,hy_upstream_host,hy_declared_rate,image_size,image_count,account_rate_multiplier,rate_multiplier)
 SELECT '2025-01-04 01:00Z',1,4,1,'img','image',0.02,0.02,CASE WHEN n>44 THEN 'example.org' END,CASE WHEN n>44 THEN 0 END,'1K',1,1,1 FROM generate_series(1,53) n;
 INSERT INTO usage_logs(created_at,user_id,account_id,group_id,model,billing_mode,total_cost,actual_cost,hy_upstream_host,hy_declared_rate,image_size,image_count,account_rate_multiplier,rate_multiplier)
 VALUES ('2025-01-04 01:00Z',1,4,1,'multi','image',0.12,0.24,'example.org',0,'2K',3,4,2),
 ('2025-01-04 01:00Z',1,4,1,'prior','image',0.05,0.12,'example.org',0,'4K',1,1,1),
 ('2025-01-04 01:00Z',1,4,1,'large','image',0.1,0.1,'example.org',0,'8K',1,1,1),
 ('2025-01-04 01:00Z',1,4,1,'free','image',0,0,'example.org',0,'8K',1,1,1),
 ('2025-01-04 01:00Z',1,4,1,'unknown','image',0.1,0.1,'',0,'8K',1,1,1);
 INSERT INTO usage_logs(created_at,user_id,account_id,group_id,model,billing_mode,total_cost,account_stats_cost,actual_cost,upstream_endpoint,account_rate_multiplier,rate_multiplier)
 SELECT '2025-01-04 01:00Z',1,CASE WHEN n<=4 THEN 1 ELSE 4 END,1,'astra','per_request',0.08,0.08,0.0096,'/v1/alpha/search',CASE WHEN n<=4 THEN 0.1 ELSE 1 END,0.12 FROM generate_series(1,11) n;
 INSERT INTO usage_logs(created_at,user_id,account_id,group_id,model,billing_mode,total_cost,account_stats_cost,actual_cost,upstream_endpoint,account_rate_multiplier,rate_multiplier)
 VALUES ('2025-01-04 01:00Z',1,1,1,'fixed','per_request',2,1.5,0.5,'/v1/other',0.1,0.25);
 `)
	require.NoError(t, err)
	rows = read("2025-01-04")
	require.Len(t, rows, 9)
	for _, r := range rows {
		require.Nil(t, r["declared_rate"])
		switch r["model"] {
		case "img":
			require.Equal(t, 53., r["requests"])
			require.Equal(t, "1.06", r["cost"])
			require.Equal(t, "groupPrice", r["source"])
			require.Equal(t, 0., r["fallback"])
		case "multi":
			require.Equal(t, 3., r["quantity"])
			require.Equal(t, "0.0400000000", r["unit_price"])
			require.Equal(t, "0.12", r["cost"])
			require.Equal(t, "0.24", r["matched"])
		case "large":
			require.Equal(t, "groupPrice", r["source"])
		case "prior":
			require.Equal(t, "recordPrice", r["source"])
			require.Equal(t, "0.05", r["cost"])
			require.Equal(t, 1., r["fallback"])
		case "free":
			require.Equal(t, "missingPrice", r["source"])
			require.Equal(t, 1., r["unchecked"])
		case "unknown":
			require.Equal(t, "missingHost", r["source"])
			require.Equal(t, "0", r["matched"])
		case "astra":
			require.Equal(t, "search", r["kind"])
			require.Equal(t, "groupPrice", r["source"])
			if r["host"] == "hubway.cc" {
				require.Equal(t, "0.032", r["cost"])
				require.Equal(t, "0.0384", r["matched"])
			} else {
				require.Equal(t, "0.56", r["cost"])
			}
		case "fixed":
			require.Equal(t, "accountPrice", r["source"])
			require.Equal(t, "0.15", r["cost"])
		default:
			t.Fatalf("unexpected fixed row %v", r)
		}
	}
	_, err = tx.Exec(`
 INSERT INTO usage_logs(created_at,user_id,account_id,group_id,model,billing_mode,total_cost,actual_cost,upstream_endpoint,hy_upstream_host,hy_declared_rate)
 SELECT '2025-01-05 01:00Z'::timestamptz+n*interval '3 seconds',1,1,1,m,'token',1,1,'/v1/responses',
 CASE WHEN m='otherhost' AND n=1 THEN 'example.org' ELSE 'hubway.cc' END,
 CASE WHEN n=0 THEN 0 WHEN m='conflict' AND n=1 THEN 1.6 ELSE 1.2 END
 FROM unnest(ARRAY['bridge','conflict','otherhost','oneway']) m CROSS JOIN generate_series(-1,1) n WHERE m<>'oneway' OR n<>1;`)
	require.NoError(t, err)
	var inferred int
	for _, r := range read("2025-01-05") {
		if r["source"] == "neighbor" {
			inferred++
			require.Equal(t, "bridge", r["model"])
			require.Equal(t, "0.1200000000", r["cost"])
		}
		if r["source"] == "unavailable" {
			require.NotEqual(t, "bridge", r["model"])
			require.Equal(t, "0", r["matched"])
		}
	}
	require.Equal(t, 1, inferred)
	for status, reason := range map[string]string{"failed": "probeFailed", "unsupported": "probeUnsupported", "missing": "missingDeclaration"} {
		_, err = tx.Exec(`UPDATE accounts SET extra=jsonb_set(extra,'{upstream_billing_probe,status}',to_jsonb($1::text)) WHERE id=4`, status)
		require.NoError(t, err)
		for _, row := range read("2025-01-03") {
			if row["model"] == "flux" {
				require.Equal(t, reason, row["source"])
				require.Equal(t, "0", row["matched"])
			}
		}
	}
	_, err = tx.Exec(`UPDATE accounts SET extra=jsonb_set(extra,'{upstream_billing_probe,status}','"failed"'),credentials='{}'`)
	require.NoError(t, err)
	for _, row := range read("2025-01-03") {
		if row["model"] == "fixed" {
			require.Equal(t, "1.2000000000", row["cost"])
		} else if row["model"] != "tiny" {
			require.Equal(t, "0", row["matched"])
		}
	}

	// Each batch has the same token mix but a different local selling price.
	// The purchase price must not inherit the user's peak schedule or either local multiplier.
	t.Setenv("HY_FLUXAI_FLASH_ACCOUNT_ID", "4")
	_, err = tx.Exec(`
 INSERT INTO usage_logs(created_at,user_id,account_id,group_id,model,upstream_model,requested_model,upstream_endpoint,
   hy_upstream_host,hy_declared_rate,input_tokens,output_tokens,cache_read_tokens,cache_creation_tokens,
   account_stats_cost,total_cost,actual_cost,rate_multiplier,account_rate_multiplier,billing_type)
 SELECT '2026-12-26 16:00Z',1,4,1,'alias',m,'alias','/v1/chat/completions',
   'api.fluxapi.vip',0.06,1000000,100000,2000000,0,0.216,sale,sale*0.15,0.15,2,0
 FROM unnest(ARRAY['deepseek-v4.1-flash','deepseek-v4.1-flash-1214']) m CROSS JOIN unnest(ARRAY[1.44,2.88]) sale;
 INSERT INTO usage_logs(created_at,user_id,account_id,model,upstream_model,requested_model,upstream_endpoint,
   hy_upstream_host,hy_declared_rate,input_tokens,output_tokens,cache_read_tokens,cache_creation_tokens,
   account_stats_cost,total_cost,actual_cost,billing_mode)
 SELECT CASE WHEN tag='earlier' THEN '2026-12-26 15:59:59Z' ELSE '2026-12-26 16:00Z' END::timestamptz,
   1,CASE WHEN tag='account' THEN 3 ELSE 4 END,'deepseek-v4.1-flash',
   CASE WHEN tag='other' THEN 'deepseek-v4.1-flash-extra' END,tag,'/v1/chat/completions',
   CASE WHEN tag='host' THEN 'api.fluxapi.vip.example' ELSE 'api.fluxapi.vip' END,
   CASE WHEN tag='rate' THEN 0.07 WHEN tag='missing' THEN 0 ELSE 0.06 END,
   1,0,0,CASE WHEN tag='write' THEN 1 ELSE 0 END,
   CASE WHEN tag='changed' THEN 0.9 ELSE 0.00000015 END,1,1,CASE WHEN tag='fixed' THEN 'per_request' ELSE 'token' END
 FROM unnest(ARRAY['earlier','account','other','host','rate','missing','write','changed','fixed','tiny']) tag;`)
	require.NoError(t, err)
	require.Equal(t, "snapshot", read("2026-12-26")[0]["source"])
	rows = read("2026-12-27")
	require.Len(t, rows, 11)
	for _, r := range rows {
		switch r["requested"] {
		case "alias":
			require.Equal(t, "fluxFlash", r["source"])
			require.Equal(t, 2., r["requests"])
			require.Equal(t, "5.76000000", r["base"])
			require.Equal(t, "0.34560000000000000", r["cost"])
			require.Equal(t, "0.864", r["original"])
			require.Equal(t, "0.6480", r["charged"])
			require.Equal(t, r["charged"], r["matched"])
		case "tiny":
			require.Equal(t, "fluxFlash", r["source"])
			require.Equal(t, "0.00000012000000000", r["cost"])
		case "account", "other", "host":
			require.Equal(t, "snapshot", r["source"])
			require.Equal(t, "0.00000000900000000", r["cost"])
		case "fixed":
			require.Equal(t, "accountPrice", r["source"])
		case "write", "rate", "changed", "missing":
			require.Equal(t, "fluxUnverified", r["source"])
			require.Equal(t, 1., r["unchecked"])
			require.Equal(t, "0", r["matched"])
			require.Equal(t, "0", r["cost"])
		default:
			t.Fatalf("unexpected row %v", r)
		}
	}
	for _, id := range []string{"", "-4", "invalid"} {
		t.Setenv("HY_FLUXAI_FLASH_ACCOUNT_ID", id)
		for _, r := range read("2026-12-27") {
			require.NotContains(t, r["source"], "flux")
		}
	}
}

// Exercise the actual SQL writers against a temporary table. Matching the
// number of parameters alone cannot detect misplaced same-type values.
func TestUpstreamCostInsertPostgres(t *testing.T) {
	dsn := os.Getenv("HY_ANALYTICS_TEST_DSN")
	if dsn == "" {
		t.Skip("requires an isolated PostgreSQL database")
	}
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	defer db.Close()
	ctx := context.Background()
	tx, err := db.BeginTx(ctx, nil)
	require.NoError(t, err)
	defer tx.Rollback()
	prepare := func(id string, rate float64) usageLogInsertPrepared {
		return prepareUsageLogInsert(&service.UsageLog{UserID: 1, APIKeyID: 2, AccountID: 3, Model: "test", RequestID: id,
			ActualCost: 0.0123, HyDeclaredRate: rate, HyUpstreamHost: "example.org", UpstreamRequestID: &id, CreatedAt: time.Now()})
	}
	batch, args := buildUsageLogBatchInsertQuery([]string{"one"}, map[string]usageLogInsertPrepared{"one": prepare("one", 0.035)})
	_, columns, ok := strings.Cut(batch, "INSERT INTO usage_logs (")
	require.True(t, ok)
	cols := strings.Split(strings.SplitN(columns, ")", 2)[0], ",")
	require.Len(t, cols, len(usageLogInsertArgTypes))
	for i := range cols {
		cols[i] = strings.TrimSpace(cols[i]) + " " + usageLogInsertArgTypes[i]
	}
	_, err = tx.Exec("CREATE TEMP TABLE usage_logs(id bigserial," + strings.Join(cols, ",") + ",unique(request_id,api_key_id))")
	require.NoError(t, err)
	_, err = tx.Exec(batch, args...)
	require.NoError(t, err)
	best, args := buildUsageLogBestEffortInsertQuery([]usageLogInsertPrepared{prepare("two", 1.2), prepare("three", 0), prepare("one", 10)})
	_, err = tx.Exec(best, args...)
	require.NoError(t, err)
	require.NoError(t, execUsageLogInsertNoResult(ctx, tx, prepare("four", 0.7)))
	var n int
	require.NoError(t, tx.QueryRow(`SELECT count(*) FROM usage_logs WHERE hy_upstream_host='example.org' AND actual_cost=0.0123 AND upstream_request_id=request_id AND hy_declared_rate=CASE request_id WHEN 'one' THEN 0.035 WHEN 'two' THEN 1.2 WHEN 'three' THEN 0 WHEN 'four' THEN 0.7 END`).Scan(&n))
	require.Equal(t, 4, n)
}
