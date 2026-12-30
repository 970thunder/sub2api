"""Run with Python 3 and Docker. No external network, volumes, SMTP or real wallet."""
from pathlib import Path
import subprocess as sp
import uuid
import time

name='ny27-'+uuid.uuid4().hex[:10]
def docker(*args,stdin=None):
    return sp.run(['docker',*args],input=stdin,encoding='utf-8',capture_output=True,check=True).stdout.strip()
def sql(script):
    try:
        return docker('exec','-i',name,'psql','-v','ON_ERROR_STOP=1','-U','postgres','-Atq',stdin=script)
    except sp.CalledProcessError as exc:
        raise RuntimeError(exc.stderr) from exc
def bench(script):
    docker('exec','-i',name,'sh','-c','cat >/tmp/race',stdin=script)
    proc=sp.run(['docker','exec',name,'pgbench','-U','postgres','-n','-c','100','-j','8','-t','1','-f','/tmp/race','postgres'],capture_output=True,text=True)
    print(proc.stdout[-320:])
    assert proc.returncode==0,proc.stderr[:400]
def test():
    migration=Path(__file__).with_name('258_hymodel_new_year.sql').read_text('utf-8')
    fixtures="""
    CREATE TABLE users(id bigint primary key,role text default 'user',status text default 'active',deleted_at timestamptz,balance numeric default 0,created_at timestamptz default now(),updated_at timestamptz);
    CREATE TABLE payment_orders(id bigint primary key, user_id bigint, order_type text default 'balance', status text default 'PENDING',provider_snapshot jsonb default '{}',amount numeric default 50,pay_amount numeric default 50,fee_rate numeric default 0,bonus_amount numeric default 0,refund_amount numeric,paid_at timestamptz,completed_at timestamptz,expires_at timestamptz default '2027-01-03');
    CREATE TABLE hy_finance_events(source text unique,kind text,user_id bigint,credits numeric default 0,before_balance numeric,after_balance numeric,ref bigint,channel text,note text,cash numeric);
    CREATE TABLE hy_user_days(day date,built_at timestamptz);
    CREATE TABLE hy_user_daily(day date,user_id bigint,billing_type int,amount numeric);
    CREATE TABLE usage_logs(created_at timestamptz,user_id bigint,billing_type int,actual_cost numeric);
    INSERT INTO users(id) SELECT generate_series(1,110);
    CREATE TABLE fake_clock(t timestamptz);
    INSERT INTO fake_clock VALUES ('2027-01-02 00:00Z');
    CREATE FUNCTION nytime() RETURNS timestamptz LANGUAGE SQL AS 'SELECT t FROM fake_clock';
    """
    sql(fixtures+migration.replace('clock_timestamp()','nytime()').replace('now()','nytime()'))
    sql("""INSERT INTO hy_campaign_tickets(user_id,day,source,ref) SELECT id,'2027-01-01','token',1 FROM users;
    INSERT INTO hy_user_days SELECT d,now() FROM generate_series('2026-09-22'::date,'2026-12-31'::date,interval '1 day') d;
    INSERT INTO hy_user_daily SELECT '2026-12-31',id,0,100 FROM users;
    INSERT INTO usage_logs VALUES('2026-12-31 16:00Z',9,0,10),('2027-01-01 00:00Z',1,0,1000),('2026-12-31 18:00Z',2,1,2000);
    SELECT hy_campaign_tick(true);""")
    for available,expected in [('true',[5000,30000,300000,665000]),('false',[0,30000,300000,670000])]:
        counts=sql(f"""WITH sample AS MATERIALIZED (SELECT hy_prize_for(floor(random()*10000)::int,{available}) prize FROM generate_series(1,1000000))
        SELECT count(*) FILTER(WHERE prize=100),count(*) FILTER(WHERE prize=20),count(*) FILTER(WHERE prize=5),count(*) FILTER(WHERE prize=2) FROM sample""")
        print('available',available,counts)
        actual=list(map(int,counts.split('|')))
        assert sum(actual)==1000000 and all(abs(a-b)<=7*b**.5 for a,b in zip(actual,expected))
    assert sql("SELECT count(*) FROM hy_campaign_gifts")=='0'
    sql("UPDATE hy_campaigns SET state='published'; SELECT hy_campaign_tick(true)")
    assert sql("SELECT user_id FROM hy_campaign_gifts ORDER BY place LIMIT 1")=='9'
    assert sql("SELECT count(*) FROM hy_campaign_gifts")=='10'
    bench("SELECT hy_open_envelope(1,1,gen_random_uuid(),400);")
    assert sql("SELECT balance FROM users WHERE id=1")=='5'
    assert sql("SELECT hy_open_envelope(1,1,request_key,0) FROM hy_campaign_draws")=='5'
    bench("SELECT hy_open_envelope(:client_id+2,:client_id+2,gen_random_uuid(),0);")
    assert sql("SELECT count(*) FROM hy_campaign_draws WHERE amount=100")=='1'
    assert sql("SELECT sum(balance) FROM users")=='303'
    assert sql("SELECT count(*) FROM hy_finance_events WHERE cash IS NULL")=='101'
    sql("""INSERT INTO hy_campaign_charges(user_id,api_key_id,request_id,day,amount) VALUES
    (103,1,'a','2027-01-01',19.99999999),(103,2,'b','2027-01-02',20),(104,1,'c','2027-01-01',40),(105,1,'d','2027-01-01',60);
    SELECT hy_campaign_tick(true); SELECT hy_campaign_tick(true);""")
    assert sql('SELECT string_agg(granted::text,\',\' ORDER BY user_id,day) FROM hy_campaign_usage_daily')=='0,1,2,3'
    sql("""UPDATE hy_campaign_gifts SET digest='hello' WHERE user_id=9;""")
    assert sql("SELECT hy_claim_gift(1,'hello')")=='0'
    assert sql("SELECT hy_claim_gift(9,'hello')")=='1'
    assert sql("SELECT hy_claim_gift(9,'hello')")=='0'
    assert sql("SELECT count(*) FROM hy_recharge_coupons")=='3'
    sql("""CREATE FUNCTION reserve(oid int) RETURNS void LANGUAGE plpgsql AS $$
    BEGIN INSERT INTO payment_orders(id,user_id,provider_snapshot) VALUES(oid,9,'{"ny_coupon":1,"ny_cents":5000,"ny_rate":10}');
    EXCEPTION WHEN raise_exception THEN IF SQLERRM<>'coupon unavailable' THEN RAISE; END IF; END $$;""")
    bench("SELECT reserve(:client_id+1);")
    assert sql("SELECT count(*) FROM payment_orders")=='1'
    sql("""UPDATE payment_orders SET status='CANCELLED',provider_snapshot=provider_snapshot||'{"ny_closed":true}'::jsonb;
    SELECT reserve(200); UPDATE payment_orders SET paid_at='2027-01-01 23:00Z',completed_at=now(),status='COMPLETED' WHERE id=200;
    INSERT INTO payment_orders(id,user_id) VALUES (201,9),(202,9),(203,9);
    UPDATE payment_orders SET status='COMPLETED',paid_at='2027-01-01 23:00Z',completed_at=now() WHERE id>=200;""")
    assert sql("SELECT count(*) FROM hy_campaign_tickets WHERE source='online'")=='2'
    sql("UPDATE payment_orders SET status='REFUND_PENDING' WHERE id=200;")
    draw="SELECT hy_open_envelope(9,id,gen_random_uuid(),100) FROM hy_campaign_tickets WHERE ref=200"
    assert sql(draw)=='0'
    sql("UPDATE payment_orders SET status='REFUND_FAILED' WHERE id=200")
    assert sql(draw)=='20'
    sql("UPDATE payment_orders SET status='REFUNDED',refund_amount=50 WHERE id=200")
    assert sql("SELECT state FROM hy_recharge_coupons WHERE id=1")=='used'
    assert sql("SELECT credits FROM hy_finance_events WHERE kind='ny_recovery'")=='-20'
    sql("""INSERT INTO payment_orders(id,user_id,provider_snapshot,pay_amount,fee_rate) VALUES
    (300,108,'{"ny_cents":4999}',50.20,1),(301,108,'{"currency":"USD"}',50,0),
    (302,108,'{"ny_paid_at":"2027-01-03T23:59:59Z","ny_cents":5000}',50,0),(303,108,'{}',50,0);
    UPDATE payment_orders SET status='COMPLETED',paid_at='2027-01-04 00:00Z',completed_at=now() WHERE id>=300;
    UPDATE payment_orders SET status='COMPLETED',paid_at='2027-01-03 00:00Z' WHERE id IN(300,301);
    SELECT hy_campaign_tick(true);""")
    assert sql("SELECT string_agg(ref::text,',') FROM hy_campaign_tickets WHERE user_id=108 AND source='online'")=='302'
    assert sql("SELECT hy_open_envelope(108,id,gen_random_uuid(),345) FROM hy_campaign_tickets WHERE ref=302")=='20'
    sql("UPDATE users SET balance=0 WHERE id=108; UPDATE payment_orders SET status='PARTIALLY_REFUNDED',refund_amount=1 WHERE id=302")
    assert sql("SELECT state FROM hy_campaign_tickets WHERE ref=302")=='review'
    assert sql("SELECT balance FROM users WHERE id=108")=='0'
    for user in [8,10]:
        sql(f"UPDATE hy_campaign_gifts SET digest='code{user}' WHERE user_id={user}")
    assert int(sql("SELECT hy_claim_gift(8,'code8')"))>5
    assert sql("SELECT string_agg(rate::text,',') FROM hy_recharge_coupons WHERE user_id=8")=='5'
    # Exercise the service's actual pre-credit guard in the disposable database.
    source=(Path(__file__).parents[1]/'internal/service/payment_fulfillment.go').read_text('utf8')
    guard=source.split("const reservePaidCouponSQL = `")[1].split("`")[0]
    def reserve_paid(oid):
        return sql(f"PREPARE reserve_paid(bigint,bigint) AS {guard}; EXECUTE reserve_paid({oid},9)")
    sql("""INSERT INTO payment_orders(id,user_id,provider_snapshot) VALUES
       (401,9,'{"ny_coupon":2,"ny_cents":5000,"ny_rate":10}');
       UPDATE payment_orders SET status='CANCELLED',provider_snapshot=provider_snapshot||'{"ny_closed":true}'::jsonb WHERE id=401;
       INSERT INTO payment_orders(id,user_id,provider_snapshot) VALUES
       (402,9,'{"ny_coupon":2,"ny_cents":5000,"ny_rate":10}');
       UPDATE payment_orders SET status='RECHARGING',paid_at=now() WHERE id=401""")
    assert reserve_paid(401)==reserve_paid(401)=='f'
    assert sql("SELECT count(*) FROM hy_campaign_outbox WHERE dedup='coupon:401'")=='1'
    assert sql("SELECT order_id FROM hy_recharge_coupons WHERE id=2")=='402'
    sql("""UPDATE payment_orders SET status='CANCELLED',provider_snapshot=provider_snapshot||'{"ny_closed":true}'::jsonb WHERE id=402""")
    assert reserve_paid(401)==reserve_paid(401)=='t'
    assert sql("SELECT order_id FROM hy_recharge_coupons WHERE id=2")=='401'
    assert reserve_paid(402)=='f'
    sql("UPDATE fake_clock SET t='2027-01-13 00:00Z'")
    assert sql("SELECT hy_claim_gift(10,'code10')")=='0'
    sql("UPDATE hy_campaigns SET state='paused'")
    assert sql("SELECT hy_open_envelope(110,110,gen_random_uuid(),0)")=='0'
    sql("UPDATE hy_campaigns SET state='published'")
    sql("UPDATE fake_clock SET t='2027-01-16 00:10Z'")
    assert sql("SELECT hy_open_envelope(110,110,gen_random_uuid(),0)")=='0'
    # Compare transaction-local wallet mutation with the same mutation plus the event insert.
    for active in (False,True):
        append="""INSERT INTO hy_campaign_charges(user_id,api_key_id,request_id,day,amount)
        SELECT uid,k,r,'2027-01-02'::date,a FROM unnest(ARRAY[109],ARRAY[1],ARRAY[i::text],ARRAY[.0001]) u(uid,k,r,a)
        ON CONFLICT DO NOTHING;""" if active else ""
        elapsed=sql(f"""CREATE OR REPLACE FUNCTION bench_wallet() RETURNS numeric LANGUAGE plpgsql AS $$
        DECLARE start_at timestamptz:=clock_timestamp(); BEGIN FOR i IN 1..10000 LOOP
        UPDATE users SET balance=balance-.0001 WHERE id=109; {append}
        END LOOP; RETURN extract(epoch FROM clock_timestamp()-start_at)*100; END $$;
        SELECT bench_wallet();""")
        print("database-only us/op",active,elapsed)
    print("PASS ledger, stock, replay, refunds, coupon race, UTC, ranking, spend")
try:
    docker('run','--network','none','-d','--name',name,'-e','POSTGRES_HOST_AUTH_METHOD=trust','postgres:17-alpine','-c','max_connections=135')
    for attempt in range(60):
        try:
            if 'accepting' in docker('exec',name,'pg_isready','-h','127.0.0.1','-U','postgres'):break
        except sp.CalledProcessError:pass
        time.sleep(.5)
    test()
finally:
    docker('rm','-fv',name)
