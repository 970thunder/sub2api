package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"testing"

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
 CREATE TEMP TABLE accounts(id int,name text,credentials jsonb);
 CREATE TEMP TABLE groups(id int,name text);
 CREATE TEMP TABLE users(id int,role text);
 CREATE TEMP TABLE usage_logs(created_at timestamptz,user_id int,account_id int,group_id int,upstream_endpoint text,requested_model text,model text,upstream_model text,account_rate_multiplier numeric,rate_multiplier numeric,billing_type int,actual_cost numeric,total_cost numeric,account_stats_cost numeric,input_tokens int default 2,output_tokens int default 3,cache_creation_tokens int default 4,cache_read_tokens int default 5);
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
			require.Equal(t, "1.0", r["cost"])
			require.Equal(t, "2", r["matched"])
			require.Equal(t, map[float64]string{0.1: "1.0", 1: "10", 10: "100"}[r["rate"].(float64)], r["original"])
		case "r":
			require.Equal(t, "z.hubway.cc", r["host"])
			require.Equal(t, "subscription", r["scope"])
			require.Equal(t, 1., r["fallback"])
			require.Equal(t, "2.0", r["cost"])
		case "a":
			require.Equal(t, "admin", r["scope"])
			require.Equal(t, "11.0", r["cost"])
		case "c":
			require.Equal(t, "fallback.test", r["host"])
			require.Equal(t, "0", r["matched"])
			require.Equal(t, 1., r["unchecked"])
		case "url", "gone":
			require.Nil(t, r["host"])
			require.Equal(t, 1., r["unchecked"])
			require.Equal(t, "0", r["matched"])
		case "zero":
			require.Equal(t, "0.0000000001", r["cost"])
			require.Equal(t, "0", r["matched"])
		default:
			t.Fatalf("unexpected row %v", r)
		}
	}
}
