package repository

import (
	"database/sql"
	_ "github.com/lib/pq"
	"github.com/stretchr/testify/require"
	"os"
	"strings"
	"testing"
)

func TestFinanceAdminAtomic(t *testing.T) {
	dsn := os.Getenv("HY_FINANCE_TEST_DSN")
	if !strings.Contains(dsn, "@127.0.0.1:61721/postgres?") {
		t.Skip("requires disposable local database")
	}
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	defer db.Close()
	tx, err := db.Begin()
	require.NoError(t, err)
	defer tx.Rollback()
	_, err = tx.Exec(`create temp table users(id bigint,balance numeric(24,10),updated_at timestamptz,deleted_at timestamptz);
 create temp table hy_finance_events(source text,kind text,user_id bigint,actor bigint,credits numeric,before_balance numeric,after_balance numeric,channel text,cash numeric,paid_at timestamptz,note text);
 insert into users(id,balance)values(1,10)`)
	require.NoError(t, err)
	var pre, post float64
	run := func(n float64, set bool, cash string) error {
		return tx.QueryRow(adminFinanceSQL, n, 1, set, 11, "offline", cash, "fixture").Scan(&pre, &post)
	}
	require.NoError(t, run(5, false, "4.55"))
	require.Equal(t, 10., pre)
	require.Equal(t, 15., post)
	require.NoError(t, run(5, true, ""))
	require.Equal(t, 15., pre)
	require.Equal(t, 5., post)
	require.ErrorIs(t, run(-8, false, ""), sql.ErrNoRows)
	var ok bool
	require.NoError(t, tx.QueryRow("select count(*)=2 and sum(cash)=4.55 and sum(credits)=-5 and bool_and(actor=11) from hy_finance_events").Scan(&ok))
	require.True(t, ok)
	_, err = tx.Exec("savepoint before_failure")
	require.NoError(t, err)
	require.Error(t, run(100, false, "invalid"))
	_, err = tx.Exec("rollback to savepoint before_failure")
	require.NoError(t, err)
	require.NoError(t, tx.QueryRow("select balance=5 from users where id=1").Scan(&ok))
	require.True(t, ok)
}
