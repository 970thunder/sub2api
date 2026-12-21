package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
	"os"
	"testing"
	"time"
)

func TestUserAnalyticsPostgres(t *testing.T) {
	dsn := os.Getenv("HY_ANALYTICS_TEST_DSN")
	if dsn == "" {
		t.Skip("set HY_ANALYTICS_TEST_DSN to an isolated PostgreSQL database")
	}
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	defer db.Close()
	ctx := context.Background()
	tx, err := db.BeginTx(ctx, nil)
	require.NoError(t, err)
	defer tx.Rollback()
	_, err = tx.Exec(`CREATE SCHEMA analytics_fixture;
 SET LOCAL search_path=analytics_fixture;
 CREATE TABLE users(id bigint,email text,username text,role text,status text,balance numeric,frozen_balance numeric,created_at timestamptz,deleted_at timestamptz);
 CREATE TABLE usage_logs(user_id bigint,created_at timestamptz,billing_type smallint,actual_cost numeric,input_tokens int,output_tokens int,cache_creation_tokens int,cache_read_tokens int);
 INSERT INTO users VALUES (1,'a@example.test','Same','user','active',5,1,now(),NULL),
 (2,'b@example.test','Same','user','disabled',-1,0,now(),NULL),
 (3,'c@example.test','','user','active',0,0,now(),NULL),
 (4,'d@example.test','','admin','active',999,0,now(),NULL),
 (5,'e@example.test','Gone','user','disabled',100,0,now(),now());
 INSERT INTO usage_logs VALUES (1,now(),0,1,1,1,1,1),(2,now(),0,1,10,1,1,1),
 (2,now(),1,80,100,0,0,0),(4,now(),0,999,1,1,1,1),(5,now(),0,200,10,0,0,0),
 (1,((now() AT TIME ZONE 'Asia/Shanghai')::date::timestamp AT TIME ZONE 'Asia/Shanghai')-interval '1 second',0,2,1,1,1,1);`)
	require.NoError(t, err)
	migration, err := os.ReadFile("../../migrations/254_hymodel_user_daily.sql")
	require.NoError(t, err)
	_, err = tx.Exec(string(migration))
	require.NoError(t, err)
	var today, yesterday string
	require.NoError(t, tx.QueryRow("SELECT (now() at time zone 'Asia/Shanghai')::date::text,((now() at time zone 'Asia/Shanghai')::date-1)::text").Scan(&today, &yesterday))
	repo := &usageLogRepository{sql: tx}
	q := service.UserAnalyticsQuery{Start: yesterday, End: today, Metric: "amount", Page: 1, Size: 10}
	read := func(view string) map[string]any {
		q.View = view
		data, err := repo.UserAnalytics(ctx, q)
		require.NoError(t, err, view)
		var v map[string]any
		require.NoError(t, json.Unmarshal(data, &v))
		return v
	}
	result := func(view string) map[string]any { return read(view)["result"].(map[string]any) }
	top := func() map[string]any { return result("ranking")["rows"].([]any)[0].(map[string]any) }
	require.Equal(t, true, read("ranking")["partial"])
	require.Equal(t, 1., top()["id"])
	build := func(seal bool) {
		_, e := tx.Exec("SELECT hy_build_user_day($1,$2)", yesterday, seal)
		require.NoError(t, e)
	}
	build(false)
	build(false)
	require.Equal(t, false, read("ranking")["partial"])
	require.Equal(t, 3., top()["amount"])
	require.Equal(t, 4., result("ranking")["amount"])
	q.Metric = "tokens"
	require.Equal(t, 2., top()["id"])
	require.Equal(t, 113., top()["tokens"])
	q.Metric = "requests"
	require.Equal(t, 1., top()["id"])
	q.Metric = "amount"
	q.Combined = true
	require.Equal(t, 81., top()["amount"])
	q.Combined = false
	q.IncludeAdmin = true
	require.Equal(t, 4., top()["id"])
	q.IncludeAdmin = false
	q.Metric = "balance"
	q.Size = 1
	q.Page = 2
	require.Equal(t, "c***@example.test", top()["name"])
	a := result("overview")["assets"].(map[string]any)
	require.Equal(t, 4., a["balance"])
	require.Equal(t, 1., a["frozen"])
	require.Equal(t, 0., a["median"])
	require.Equal(t, 999., a["admin_balance"])
	require.Equal(t, -1., result("insights")["debt"])
	require.Equal(t, "day", result("trends")["unit"])
	q.Start = today
	require.Equal(t, "hour", result("trends")["unit"])
	q.Start = yesterday
	q.UserID = 1
	require.Equal(t, 3., result("detail")["wallet"])
	q.UserID = 4
	require.Nil(t, read("detail")["result"])
	q.UserID = 0
	_, err = tx.Exec("UPDATE usage_logs SET actual_cost=7 WHERE created_at<now()")
	require.NoError(t, err)
	build(false)
	require.Equal(t, 9., result("ranking")["amount"])
	build(true)
	_, err = tx.Exec("DELETE FROM usage_logs WHERE created_at<now()")
	require.NoError(t, err)
	build(false)
	require.Equal(t, 9., result("ranking")["amount"])
}

func TestUserAnalyticsRetention(t *testing.T) {
	if os.Getenv("HY_VOLUME_TEST") != "1" {
		t.Skip("isolated fixture only")
	}
	db, err := sql.Open("postgres", os.Getenv("HY_ANALYTICS_TEST_DSN"))
	require.NoError(t, err)
	defer db.Close()
	db.SetMaxOpenConns(1)
	ctx := context.Background()
	run := func(q string) { _, e := db.Exec(q); require.NoError(t, e) }
	run("CREATE SCHEMA hy_retention_test")
	defer db.Exec("DROP SCHEMA hy_retention_test CASCADE")
	run("SET search_path=hy_retention_test")
	run(`CREATE TABLE usage_logs(id bigint,user_id bigint,created_at timestamptz,billing_type smallint,actual_cost numeric,input_tokens int,output_tokens int,cache_creation_tokens int,cache_read_tokens int);
 INSERT INTO usage_logs SELECT n,n,((now() AT TIME ZONE 'Asia/Shanghai')::date-n)::timestamp AT TIME ZONE 'Asia/Shanghai',0,2,1,1,1,1 FROM generate_series(1,20) n;`)
	migration, err := os.ReadFile("../../migrations/254_hymodel_user_daily.sql")
	require.NoError(t, err)
	run(string(migration))
	repo := &dashboardAggregationRepository{sql: db}
	check := func(query string, want int) {
		var got int
		require.NoError(t, db.QueryRow(query).Scan(&got))
		require.Equal(t, want, got)
	}
	require.NoError(t, repo.SyncUserDays(ctx))
	check("SELECT count(*) FROM hy_user_days", 16)
	repo = &dashboardAggregationRepository{sql: db}
	require.NoError(t, repo.SyncUserDays(ctx))
	check("SELECT sum(requests) FROM hy_user_daily", 20)
	now := time.Now().In(time.FixedZone("Asia/Shanghai", 28800))
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	cleanup := &usageCleanupRepository{sql: db}
	n, err := cleanup.DeleteUsageLogsBatch(ctx, service.UsageCleanupFilters{StartTime: today.AddDate(0, 0, -4), EndTime: today.AddDate(0, 0, -4).Add(time.Hour)}, 100)
	require.NoError(t, err)
	require.Equal(t, int64(1), n)
	check("SELECT count(*) FROM hy_user_days WHERE built_at IS NULL", 1)
	require.NoError(t, repo.SyncUserDays(ctx))
	check("SELECT sum(requests) FROM hy_user_daily", 19)
	cutoff := today.AddDate(0, 0, -10)
	require.NoError(t, repo.ArchiveUserDays(ctx, cutoff))
	check("SELECT count(*) FROM hy_user_days WHERE archived", 10)
	run("DELETE FROM usage_logs WHERE id>10")
	require.NoError(t, repo.ArchiveUserDays(ctx, cutoff))
	require.NoError(t, repo.SyncUserDays(ctx))
	check("SELECT sum(requests) FROM hy_user_daily", 19)
}

func TestUserAnalyticsVolume(t *testing.T) {
	if os.Getenv("HY_VOLUME_TEST") != "1" {
		t.Skip("isolated 10M fixture only")
	}
	db, e := sql.Open("postgres", os.Getenv("HY_ANALYTICS_TEST_DSN"))
	require.NoError(t, e)
	defer db.Close()
	ctx := context.Background()
	tx, e := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	require.NoError(t, e)
	defer tx.Rollback()
	var from, to string
	require.NoError(t, tx.QueryRow("SELECT ((now() at time zone 'Asia/Shanghai')::date-364)::text,(now() at time zone 'Asia/Shanghai')::date::text").Scan(&from, &to))
	repo := &usageLogRepository{sql: tx}
	q := service.UserAnalyticsQuery{Start: from, End: to, Metric: "amount", Page: 1, Size: 10}
	for _, view := range []string{"overview", "ranking", "insights", "trends", "detail"} {
		q.View = view
		if view == "detail" {
			q.UserID = 3
		}
		start := time.Now()
		data, err := repo.UserAnalytics(ctx, q)
		require.NoError(t, err)
		t.Logf("%s elapsed=%v", view, time.Since(start))
		require.True(t, json.Valid(data))
		if view == "ranking" {
			var ok bool
			require.NoError(t, tx.QueryRow(`WITH a AS (
    SELECT user_id, sum(actual_cost) FILTER(WHERE billing_type=0) amount,
    sum(input_tokens+output_tokens+cache_creation_tokens+cache_read_tokens) tokens,count(*) requests
    FROM usage_logs WHERE user_id<>1000 AND created_at>=($1::date::timestamp AT TIME ZONE 'Asia/Shanghai')
    GROUP BY user_id), b AS (SELECT * FROM a ORDER BY amount DESC,user_id LIMIT 10)
    SELECT (SELECT sum(amount) FROM a)=($2::json#>>'{result,amount}')::numeric AND
     (SELECT json_agg(b ORDER BY amount DESC,user_id)::jsonb FROM b)=
     (SELECT json_agg(json_build_object('user_id',j->'id','amount',j->'amount','tokens',j->'tokens','requests',j->'requests'))::jsonb FROM json_array_elements($2::json#>'{result,rows}') j)`, from, string(data)).Scan(&ok))
			require.True(t, ok)
		}
	}
}
