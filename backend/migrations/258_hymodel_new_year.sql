-- A single, immutable ruleset. Database time bounds are always UTC.
CREATE TABLE hy_campaigns (
 id int PRIMARY KEY CHECK(id=2027), version int NOT NULL DEFAULT 1 CHECK(version=1),
 state text NOT NULL DEFAULT 'draft' CHECK(state IN ('draft','published','paused')),
 contact varchar(160) NOT NULL DEFAULT '', ranked_at timestamptz,
 opens timestamptz NOT NULL DEFAULT '2027-01-01 00:00Z', recharge_end timestamptz NOT NULL DEFAULT '2027-01-04 00:00Z',
 coupon_end timestamptz NOT NULL DEFAULT '2027-01-13 00:00Z', spend_end timestamptz NOT NULL DEFAULT '2027-01-16 00:00Z',
 closes timestamptz NOT NULL DEFAULT '2027-01-16 00:10Z'
);
INSERT INTO hy_campaigns(id) VALUES(2027);
CREATE TABLE hy_campaign_prizes (
 amount int PRIMARY KEY, odds int NOT NULL, stock int CHECK(stock>=0), issued bigint NOT NULL DEFAULT 0
);
INSERT INTO hy_campaign_prizes(amount,odds,stock) VALUES (100,50,1),(20,300,NULL),(5,3000,NULL),(2,6650,NULL);
CREATE TABLE hy_campaign_tickets (
 id bigserial PRIMARY KEY,user_id bigint NOT NULL, day date NOT NULL, source text NOT NULL CHECK(source IN ('online','token')),
 ref bigint NOT NULL, state text NOT NULL DEFAULT 'ready' CHECK(state IN ('ready','used','frozen','revoked','review')),
 created_at timestamptz DEFAULT now(), UNIQUE(user_id,day,source,ref)
);
CREATE UNIQUE INDEX hy_one_order_ticket ON hy_campaign_tickets(ref) WHERE source='online';
CREATE INDEX hy_ready ON hy_campaign_tickets(user_id,state,id);
CREATE TABLE hy_campaign_draws (
 id bigserial PRIMARY KEY,user_id bigint NOT NULL, ticket bigint NOT NULL UNIQUE REFERENCES hy_campaign_tickets,
 request_key uuid NOT NULL, amount int NOT NULL REFERENCES hy_campaign_prizes, roll int NOT NULL CHECK(roll BETWEEN 0 AND 9999),
 created_at timestamptz DEFAULT now(), recovered_at timestamptz, UNIQUE(user_id,request_key)
);
CREATE UNIQUE INDEX hy_single_grand ON hy_campaign_draws(amount) WHERE amount=100;
CREATE TABLE hy_campaign_consent(user_id bigint PRIMARY KEY, show_mask boolean NOT NULL, updated_at timestamptz DEFAULT now());
CREATE TABLE hy_campaign_charges (
 id bigserial PRIMARY KEY, user_id bigint NOT NULL, api_key_id bigint NOT NULL, request_id text NOT NULL,
 day date NOT NULL, amount numeric(28,8) NOT NULL CHECK(amount>0), processed boolean NOT NULL DEFAULT false,
 UNIQUE(api_key_id,request_id)
);
CREATE INDEX hy_charge_day ON hy_campaign_charges(day,user_id);
CREATE INDEX hy_charge_pending ON hy_campaign_charges(id) WHERE NOT processed;
CREATE TABLE hy_campaign_usage_daily (
 user_id bigint NOT NULL, day date NOT NULL, amount numeric(30,8) NOT NULL,
 granted bigint NOT NULL DEFAULT 0, PRIMARY KEY(user_id,day)
);
CREATE TABLE hy_campaign_gifts (
 user_id bigint PRIMARY KEY, place int UNIQUE NOT NULL CHECK(place BETWEEN 1 AND 10), spend numeric(30,10) NOT NULL,
 digest bytea UNIQUE, ciphertext text, recipient_hash bytea, approved_by bigint, issued_at timestamptz, claimed_at timestamptz
);
CREATE TABLE hy_recharge_coupons (
 id bigserial PRIMARY KEY,user_id bigint NOT NULL REFERENCES hy_campaign_gifts, slot int NOT NULL,
 rate int NOT NULL CHECK(rate IN (5,10)), state text NOT NULL DEFAULT 'available' CHECK(state IN ('available','locked','used')),
 order_id bigint UNIQUE, expires_at timestamptz NOT NULL DEFAULT '2027-01-13 00:00Z', UNIQUE(user_id,slot)
);
CREATE TABLE hy_campaign_outbox (
 id bigserial PRIMARY KEY, topic text NOT NULL, dedup text UNIQUE NOT NULL, user_id bigint, detail text NOT NULL DEFAULT '',
 state text NOT NULL DEFAULT 'queued', due timestamptz DEFAULT now(), attempts int DEFAULT 0, result text DEFAULT '',created_at timestamptz DEFAULT now()
);
CREATE INDEX hy_campaign_due ON hy_campaign_outbox(due) WHERE state IN ('queued','sending');
CREATE TABLE hy_campaign_audit (
 id bigserial PRIMARY KEY, actor bigint NOT NULL, action text NOT NULL, reason varchar(240) NOT NULL, created_at timestamptz DEFAULT now()
);

-- Ledger entries do not trigger the payment, redeem or affiliate workflows.
CREATE FUNCTION hy_reward(uid bigint,delta int,kind_name text,ref_id bigint) RETURNS boolean LANGUAGE plpgsql AS $$
DECLARE b numeric;
BEGIN
 UPDATE users SET balance=balance+delta,updated_at=now()
 WHERE id=uid AND deleted_at IS NULL AND (delta>0 OR balance>=-delta) RETURNING balance INTO b;
 IF NOT FOUND THEN RETURN false; END IF;
 INSERT INTO hy_finance_events(source,kind,user_id,credits,before_balance,after_balance,ref,channel)
 VALUES(kind_name||':'||ref_id,kind_name,uid,delta,b-delta,b,ref_id,'new_year_2027');
 INSERT INTO hy_campaign_outbox(topic,dedup,user_id) VALUES('cache','cache:'||kind_name||':'||ref_id,uid);
 RETURN true;
END $$;

CREATE FUNCTION hy_prize_for(bucket int, available boolean) RETURNS int LANGUAGE sql IMMUTABLE STRICT AS $$
 SELECT CASE WHEN bucket<50 THEN CASE WHEN available THEN 100 ELSE 2 END
             WHEN bucket<350 THEN 20 WHEN bucket<3350 THEN 5 ELSE 2 END;
$$;

-- Lock the entitlement before checking replay. A client retry always returns its original result.
CREATE FUNCTION hy_open_envelope(uid bigint,tid bigint,k uuid,bucket int) RETURNS int LANGUAGE plpgsql AS $$
DECLARE prize int; did bigint; t hy_campaign_tickets%ROWTYPE; c hy_campaigns%ROWTYPE;
BEGIN
 SELECT * INTO c FROM hy_campaigns FOR SHARE;
 SELECT * INTO t FROM hy_campaign_tickets WHERE id=tid AND user_id=uid FOR UPDATE;
 IF NOT FOUND THEN RETURN 0; END IF;
 SELECT amount INTO prize FROM hy_campaign_draws WHERE user_id=uid AND request_key=k AND ticket=tid;
 IF FOUND THEN RETURN prize; END IF;
 IF t.state<>'ready' OR c.state<>'published' OR clock_timestamp()<c.opens OR clock_timestamp()>=c.closes
 OR NOT EXISTS(SELECT 1 FROM users WHERE id=uid AND deleted_at IS NULL AND status='active' AND role='user')
 THEN RETURN 0; END IF;
 prize:=hy_prize_for(bucket,true);
 UPDATE hy_campaign_prizes SET stock=stock-1,issued=issued+1 WHERE amount=prize AND (stock IS NULL OR stock>0);
 IF NOT FOUND THEN
  prize:=hy_prize_for(bucket,false);
  UPDATE hy_campaign_prizes SET issued=issued+1 WHERE amount=2;
 END IF;
 UPDATE hy_campaign_tickets SET state='used' WHERE id=tid;
 INSERT INTO hy_campaign_draws(user_id,ticket,request_key,amount,roll) VALUES(uid,tid,k,prize,bucket) RETURNING id INTO did;
 IF NOT hy_reward(uid,prize,'ny_draw',did) THEN RAISE EXCEPTION 'wallet unavailable'; END IF;
 IF prize>=20 THEN
  INSERT INTO hy_campaign_outbox(topic,dedup,user_id,detail) VALUES('notify','draw:'||did,uid,'新岁启程 · 已发放 '||prize||' 额度红包，流水 '||did);
 END IF;
 RETURN prize;
END $$;

-- Payment amount and coupon rate are calculated by the server and snapshotted at creation.
CREATE FUNCTION hy_order_campaign() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE cid bigint; principal bigint; d date; t hy_campaign_tickets%ROWTYPE; win hy_campaign_draws%ROWTYPE; paid timestamptz;
BEGIN
 IF NEW.order_type<>'balance' THEN RETURN NEW; END IF;
 cid:=(NEW.provider_snapshot->>'ny_coupon')::bigint;
 IF TG_OP='INSERT' THEN
  IF cid IS NOT NULL THEN
   UPDATE hy_recharge_coupons SET state='locked',order_id=NEW.id
    WHERE id=cid AND user_id=NEW.user_id AND state='available' AND expires_at>clock_timestamp()
    AND NEW.expires_at<=expires_at AND rate=(NEW.provider_snapshot->>'ny_rate')::int
    AND (NEW.provider_snapshot->>'ny_cents')::bigint>=5000 AND EXISTS(
     SELECT 1 FROM hy_campaigns WHERE state='published' AND clock_timestamp()>=opens AND clock_timestamp()<coupon_end FOR SHARE);
   IF NOT FOUND THEN RAISE EXCEPTION 'coupon unavailable'; END IF;
  END IF;
  RETURN NEW;
 END IF;
 IF NEW.status=OLD.status AND NEW.completed_at IS NOT DISTINCT FROM OLD.completed_at THEN RETURN NEW; END IF;
 IF cid IS NOT NULL THEN
  IF NEW.status='COMPLETED' THEN
   UPDATE hy_recharge_coupons SET state='used' WHERE id=cid AND order_id=NEW.id AND state='locked';
   IF FOUND THEN
    INSERT INTO hy_finance_events(source,kind,user_id,ref,channel,note)
    VALUES('ny_coupon:'||NEW.id,'ny_coupon',NEW.user_id,NEW.id,'new_year_2027','赠额 '||NEW.bonus_amount||' 已计入在线充值') ON CONFLICT DO NOTHING;
   ELSIF NOT EXISTS(SELECT 1 FROM hy_recharge_coupons WHERE id=cid AND order_id=NEW.id AND state='used') THEN
    INSERT INTO hy_campaign_outbox(topic,dedup,user_id,detail) VALUES('risk','coupon:'||NEW.id,NEW.user_id,'关单后到账，请核查订单 '||NEW.id) ON CONFLICT DO NOTHING;
   END IF;
  ELSIF NEW.status IN ('CANCELLED','EXPIRED','FAILED') AND NEW.paid_at IS NULL AND NEW.provider_snapshot->>'ny_closed'='true' THEN
   UPDATE hy_recharge_coupons SET state='available',order_id=NULL WHERE id=cid AND order_id=NEW.id AND state='locked';
  END IF;
 END IF;
 paid:=coalesce((NEW.provider_snapshot->>'ny_paid_at')::timestamptz,NEW.paid_at);
 IF paid IS NULL OR paid<'2027-01-01 00:00Z' OR paid>='2027-01-04 00:00Z' OR coalesce(NEW.provider_snapshot->>'currency','CNY')<>'CNY' THEN RETURN NEW; END IF;
 principal:=least(coalesce((NEW.provider_snapshot->>'ny_cents')::bigint,round(NEW.pay_amount*100/(1+NEW.fee_rate/100))::bigint),round(NEW.pay_amount*100)::bigint);
 IF principal<5000 THEN RETURN NEW; END IF;
 d:=(paid AT TIME ZONE 'UTC')::date;
 IF NEW.status='COMPLETED' AND NEW.completed_at IS NOT NULL AND OLD.completed_at IS NULL THEN
  PERFORM pg_advisory_xact_lock(hashtextextended('ny:'||NEW.user_id||':'||d,0));
  IF (SELECT count(*) FROM hy_campaign_tickets WHERE user_id=NEW.user_id AND day=d AND source='online')<2
  AND EXISTS(SELECT 1 FROM hy_campaigns WHERE state<>'draft' AND clock_timestamp()<closes) THEN
   INSERT INTO hy_campaign_tickets(user_id,day,source,ref) VALUES(NEW.user_id,d,'online',NEW.id) ON CONFLICT DO NOTHING;
  END IF;
  RETURN NEW;
 END IF;
 SELECT * INTO t FROM hy_campaign_tickets WHERE source='online' AND ref=NEW.id FOR UPDATE;
 IF NOT FOUND OR t.state IN ('review','revoked') THEN RETURN NEW; END IF;
 IF NEW.status IN ('REFUND_REQUESTED','REFUND_PENDING','REFUNDING') THEN
  UPDATE hy_campaign_tickets SET state='frozen' WHERE id=t.id;
  RETURN NEW;
 END IF;
 SELECT * INTO win FROM hy_campaign_draws WHERE ticket=t.id;
 IF NEW.status IN ('REFUNDED','PARTIALLY_REFUNDED') AND round(principal*(1-NEW.refund_amount/nullif(NEW.amount,0)))<5000 THEN
  UPDATE hy_campaign_tickets SET state='revoked' WHERE id=t.id;
  IF win.id IS NOT NULL THEN
   IF hy_reward(t.user_id,-win.amount,'ny_recovery',win.id) THEN
    UPDATE hy_campaign_draws SET recovered_at=now() WHERE id=win.id;
   ELSE
    UPDATE hy_campaign_tickets SET state='review' WHERE id=t.id;
    INSERT INTO hy_campaign_outbox(topic,dedup,user_id,detail) VALUES('risk','refund:'||NEW.id,t.user_id,'余额不足，需人工追回红包，订单 '||NEW.id) ON CONFLICT DO NOTHING;
   END IF;
  END IF;
 ELSIF NEW.status IN ('COMPLETED','REFUND_FAILED','PARTIALLY_REFUNDED') AND t.state='frozen' THEN
  UPDATE hy_campaign_tickets SET state=CASE WHEN win.id IS NULL THEN 'ready' ELSE 'used' END WHERE id=t.id;
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER hy_campaign_payment AFTER INSERT OR UPDATE OF status,completed_at ON payment_orders FOR EACH ROW EXECUTE FUNCTION hy_order_campaign();

-- Only process committed, deduplicated wallet charges. Catch-up is bounded per call.
CREATE FUNCTION hy_campaign_tick(reconcile boolean) RETURNS void LANGUAGE plpgsql AS $$
DECLARE c hy_campaigns%ROWTYPE; d date; total numeric; r record;
BEGIN
 IF NOT pg_try_advisory_xact_lock(20270101,27) THEN RETURN; END IF;
 SELECT * INTO c FROM hy_campaigns;
 IF c.state='draft' OR now()<c.opens THEN RETURN; END IF;
 IF now()<c.closes THEN
  WITH batch AS (SELECT id FROM hy_campaign_charges WHERE NOT processed ORDER BY id LIMIT 10000 FOR UPDATE SKIP LOCKED),
  paid AS (UPDATE hy_campaign_charges SET processed=true FROM batch WHERE hy_campaign_charges.id=batch.id
    RETURNING user_id,day,amount)
  INSERT INTO hy_campaign_usage_daily(user_id,day,amount)
   SELECT user_id,day,sum(amount) FROM paid GROUP BY user_id,day
   ON CONFLICT(user_id,day) DO UPDATE SET amount=hy_campaign_usage_daily.amount+excluded.amount;
  FOR r IN SELECT * FROM hy_campaign_usage_daily WHERE granted<floor(amount/20) ORDER BY day,user_id LIMIT 1000 FOR UPDATE LOOP
   INSERT INTO hy_campaign_tickets(user_id,day,source,ref)
   SELECT r.user_id,r.day,'token',i FROM generate_series(r.granted+1,least(floor(r.amount/20)::bigint,r.granted+5000)) i
   ON CONFLICT DO NOTHING;
   UPDATE hy_campaign_usage_daily SET granted=least(floor(amount/20)::bigint,granted+5000) WHERE day=r.day AND user_id=r.user_id;
   IF r.amount>=200 THEN
    INSERT INTO hy_campaign_outbox(topic,dedup,user_id,detail) VALUES('risk','usage:'||r.user_id||':'||r.day,r.user_id,'单日文本消费达到 200 额度，请核查') ON CONFLICT DO NOTHING;
   END IF;
  END LOOP;
 END IF;
 IF c.ranked_at IS NULL AND now()>=c.opens+interval '5 minutes' AND now()<c.coupon_end THEN
  IF (SELECT count(*) FROM hy_user_days WHERE day BETWEEN '2026-09-22' AND '2026-12-31' AND built_at IS NOT NULL)=('2027-01-01'::date-'2026-09-22'::date) THEN
   WITH amounts AS (
    SELECT user_id,amount FROM hy_user_daily WHERE day BETWEEN '2026-09-22' AND '2026-12-31' AND billing_type=0
    UNION ALL SELECT user_id,actual_cost FROM usage_logs WHERE billing_type=0 AND created_at>='2026-12-31 16:00Z' AND created_at<c.opens
   ), ranked AS (
    SELECT u.id,sum(a.amount) spend,row_number() OVER(ORDER BY sum(a.amount) DESC,u.created_at,u.id) pos
    FROM amounts a JOIN users u ON u.id=a.user_id WHERE u.deleted_at IS NULL AND u.role='user' AND u.status='active'
    GROUP BY u.id,u.created_at HAVING sum(a.amount)>0
   )
   INSERT INTO hy_campaign_gifts(user_id,place,spend) SELECT id,pos,spend FROM ranked WHERE pos<=10;
   UPDATE hy_campaigns SET ranked_at=now();
  ELSE
   INSERT INTO hy_campaign_outbox(topic,dedup,detail) VALUES('risk','rank','日汇总缺失，年度礼包尚未锁榜') ON CONFLICT DO NOTHING;
  END IF;
 END IF;
 SELECT coalesce(sum(amount),0) INTO total FROM hy_campaign_draws;
 total:=total+10*(SELECT count(*) FROM hy_campaign_gifts WHERE place<=5 AND claimed_at IS NOT NULL)
  +coalesce((SELECT sum(p.bonus_amount) FROM hy_recharge_coupons a JOIN payment_orders p ON a.order_id=p.id WHERE a.state='used'),0);
 INSERT INTO hy_campaign_outbox(topic,dedup,detail)
 SELECT 'notify','budget:'||x,'元旦活动累计赠额已达到 '||x FROM (SELECT 300 x UNION ALL SELECT generate_series(500,floor(total)::int,500)) q WHERE x<=total ON CONFLICT DO NOTHING;
 IF NOT reconcile THEN RETURN; END IF;
 IF now()<c.closes THEN
  -- Backfill committed payments missed before publication, locking against refunds.
  FOR r IN
   SELECT p.id,p.user_id,(coalesce((p.provider_snapshot->>'ny_paid_at')::timestamptz,p.paid_at) AT TIME ZONE 'UTC')::date AS paid_day
   FROM payment_orders p WHERE p.paid_at>=c.opens AND p.order_type='balance' AND p.status='COMPLETED' AND p.completed_at IS NOT NULL
    AND coalesce(p.provider_snapshot->>'currency','CNY')='CNY' AND p.pay_amount>=50
    AND coalesce((p.provider_snapshot->>'ny_cents')::bigint,round(p.pay_amount*100/(1+p.fee_rate/100))::bigint)>=5000
    AND coalesce((p.provider_snapshot->>'ny_paid_at')::timestamptz,p.paid_at)>=c.opens
    AND coalesce((p.provider_snapshot->>'ny_paid_at')::timestamptz,p.paid_at)<c.recharge_end
    AND NOT EXISTS(SELECT 1 FROM hy_campaign_tickets t WHERE t.source='online' AND t.ref=p.id)
    ORDER BY p.paid_at,p.id LIMIT 2000 FOR UPDATE OF p SKIP LOCKED
  LOOP
   PERFORM pg_advisory_xact_lock(hashtextextended('ny:'||r.user_id||':'||r.paid_day,0));
   IF (SELECT count(*) FROM hy_campaign_tickets WHERE user_id=r.user_id AND day=r.paid_day AND source='online')<2 THEN
    INSERT INTO hy_campaign_tickets(user_id,day,source,ref) VALUES(r.user_id,r.paid_day,'online',r.id) ON CONFLICT DO NOTHING;
   END IF;
  END LOOP;
  INSERT INTO hy_campaign_outbox(topic,dedup,user_id,detail)
   SELECT 'risk','check:'||ch.user_id||':'||ch.day,ch.user_id,'消费档位对账异常，UTC '||ch.day
   FROM (SELECT user_id,day,sum(amount) amount FROM hy_campaign_charges WHERE processed
     AND day>=(now() AT TIME ZONE 'UTC')::date-1 GROUP BY user_id,day) ch
   LEFT JOIN hy_campaign_usage_daily u ON u.user_id=ch.user_id AND u.day=ch.day
   WHERE u.amount IS DISTINCT FROM ch.amount OR u.granted<>floor(ch.amount/20)
   ON CONFLICT DO NOTHING;
 END IF;
 FOR d IN SELECT generate_series('2027-01-01'::date,least((now() AT TIME ZONE 'UTC')::date-1,'2027-01-15'::date),interval '1 day')::date LOOP
  INSERT INTO hy_campaign_outbox(topic,dedup,detail)
   SELECT 'notify','daily:'||d,'元旦活动 UTC '||d||' · 拆红包 '||count(*)||' 次，赠送 '||coalesce(sum(amount),0)||'，累计活动赠送 '||total
   FROM hy_campaign_draws WHERE (created_at AT TIME ZONE 'UTC')::date=d ON CONFLICT DO NOTHING;
 END LOOP;
END $$;

CREATE FUNCTION hy_claim_gift(uid bigint,hash bytea) RETURNS int LANGUAGE plpgsql AS $$
DECLARE pos int;
BEGIN
 PERFORM 1 FROM hy_campaigns WHERE state='published' AND clock_timestamp()>=opens AND clock_timestamp()<coupon_end FOR SHARE;
 IF NOT FOUND THEN RETURN 0; END IF;
 UPDATE hy_campaign_gifts SET claimed_at=now(),ciphertext=NULL WHERE user_id=uid AND digest=hash AND claimed_at IS NULL
 AND EXISTS(SELECT 1 FROM users WHERE id=uid AND deleted_at IS NULL AND role='user' AND status='active') RETURNING place INTO pos;
 IF NOT FOUND THEN RETURN 0; END IF;
 IF pos<=5 AND NOT hy_reward(uid,10,'ny_gift',uid) THEN RAISE EXCEPTION 'wallet unavailable'; END IF;
 INSERT INTO hy_recharge_coupons(user_id,slot,rate)
 SELECT uid,i,CASE WHEN pos<=5 THEN 10 ELSE 5 END FROM generate_series(1,CASE WHEN pos<=5 THEN 3 ELSE 1 END)i;
 RETURN pos;
END $$;
