-- HyModel user analytics. Only closed Shanghai days are published.
-- The separate calendar distinguishes a completed zero-use day from a gap.
CREATE TABLE IF NOT EXISTS hy_user_days (
    day date PRIMARY KEY,
    built_at timestamptz,
    archived boolean NOT NULL DEFAULT false
);

CREATE TABLE IF NOT EXISTS hy_user_daily (
    day date NOT NULL REFERENCES hy_user_days(day) ON DELETE CASCADE,
    user_id bigint NOT NULL,
    billing_type smallint NOT NULL,
    amount numeric(30,10) NOT NULL,
    inputs bigint NOT NULL,
    outputs bigint NOT NULL,
    writes bigint NOT NULL,
    reads bigint NOT NULL,
    requests bigint NOT NULL,
    last_used timestamptz NOT NULL,
    PRIMARY KEY (day,user_id,billing_type)
);
CREATE INDEX IF NOT EXISTS hy_user_daily_detail ON hy_user_daily(user_id,day);

-- Do no heavy work in the migration or in the gateway write path.
-- Readers see either the previous committed day or its complete replacement.
CREATE OR REPLACE FUNCTION hy_build_user_day(d date, seal boolean DEFAULT false)
RETURNS void LANGUAGE plpgsql AS $body$
DECLARE
    sealed boolean;
BEGIN
    IF d >= (now() AT TIME ZONE 'Asia/Shanghai')::date THEN
        RAISE EXCEPTION 'user analytics day is not closed';
    END IF;
    INSERT INTO hy_user_days(day) VALUES(d) ON CONFLICT DO NOTHING;
    SELECT archived INTO sealed FROM hy_user_days WHERE day=d FOR UPDATE;
    IF sealed THEN RETURN; END IF;
    DELETE FROM hy_user_daily WHERE day=d;
    INSERT INTO hy_user_daily(day,user_id,billing_type,amount,inputs,outputs,writes,reads,requests,last_used)
    SELECT d,user_id,billing_type,COALESCE(sum(actual_cost),0),
           COALESCE(sum(input_tokens),0),COALESCE(sum(output_tokens),0),
           COALESCE(sum(cache_creation_tokens),0),COALESCE(sum(cache_read_tokens),0),
           count(*),max(created_at)
    FROM usage_logs
    WHERE created_at >= (d::timestamp AT TIME ZONE 'Asia/Shanghai')
      AND created_at < ((d+1)::timestamp AT TIME ZONE 'Asia/Shanghai')
    GROUP BY user_id,billing_type;
    UPDATE hy_user_days SET built_at=clock_timestamp(),archived=seal WHERE day=d;
END;
$body$;

-- Accelerator over complete months only. Recomputed from daily facts,
-- never a second source of truth.
CREATE TABLE IF NOT EXISTS hy_user_monthly (LIKE hy_user_daily INCLUDING DEFAULTS INCLUDING CONSTRAINTS);
CREATE UNIQUE INDEX IF NOT EXISTS hy_user_month_key ON hy_user_monthly(day,user_id,billing_type);
CREATE TABLE IF NOT EXISTS hy_user_months (day date PRIMARY KEY,built_at timestamptz NOT NULL);
CREATE OR REPLACE FUNCTION hy_refresh_user_month() RETURNS boolean LANGUAGE plpgsql AS $body$
DECLARE
    m date;
BEGIN
    DELETE FROM hy_user_monthly WHERE day < (now() AT TIME ZONE 'Asia/Shanghai')::date-729;
    DELETE FROM hy_user_months WHERE day < (now() AT TIME ZONE 'Asia/Shanghai')::date-729;
    SELECT b INTO m FROM (
        SELECT date_trunc('month',day)::date b,max(built_at) last_change,count(built_at) days
        FROM hy_user_days GROUP BY 1
    ) d LEFT JOIN hy_user_months v ON v.day=d.b
    WHERE d.days=(b+interval '1 month')::date-b AND (v.day IS NULL OR d.last_change>v.built_at)
    ORDER BY b DESC LIMIT 1;
    IF m IS NULL THEN RETURN false; END IF;
    DELETE FROM hy_user_monthly WHERE day=m;
    INSERT INTO hy_user_monthly
    SELECT m,user_id,billing_type,sum(amount),sum(inputs),sum(outputs),sum(writes),sum(reads),sum(requests),max(last_used)
    FROM hy_user_daily WHERE day>=m AND day<m+interval '1 month' GROUP BY user_id,billing_type;
    INSERT INTO hy_user_months VALUES(m,statement_timestamp())
    ON CONFLICT(day) DO UPDATE SET built_at=excluded.built_at;
    RETURN true;
END;
$body$;

