-- Midnight in Beijing is 16:00 UTC on the preceding day. Keep UTC quotas and all closing times.
-- Preserve publication state, contact details, prize inventory and existing records.
ALTER TABLE hy_campaigns ALTER COLUMN opens SET DEFAULT '2026-12-31 16:00:00+00';
UPDATE hy_campaigns SET opens=DEFAULT
 WHERE id=2027 AND opens='2027-01-01 00:00:00+00' AND ranked_at IS NULL;

CREATE OR REPLACE FUNCTION hy_order_campaign() RETURNS trigger LANGUAGE plpgsql AS $$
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
 IF paid IS NULL OR NOT EXISTS (
   SELECT 1 FROM hy_campaigns WHERE id=2027 AND paid>=opens AND paid<recharge_end
 ) OR coalesce(NEW.provider_snapshot->>'currency','CNY')<>'CNY' THEN RETURN NEW; END IF;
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

CREATE OR REPLACE FUNCTION hy_campaign_tick(reconcile boolean) RETURNS void LANGUAGE plpgsql AS $$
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
   -- The campaign now opens at a Shanghai day boundary. Include only completed 2026 days.
   WITH amounts AS (
    SELECT user_id,amount FROM hy_user_daily WHERE day BETWEEN '2026-09-22' AND '2026-12-31' AND billing_type=0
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
 FOR d IN SELECT generate_series((c.opens AT TIME ZONE 'UTC')::date,least((now() AT TIME ZONE 'UTC')::date-1,'2027-01-15'::date),interval '1 day')::date LOOP
  INSERT INTO hy_campaign_outbox(topic,dedup,detail)
   SELECT 'notify','daily:'||d,'元旦活动 UTC '||d||' · 拆红包 '||count(*)||' 次，赠送 '||coalesce(sum(amount),0)||'，累计活动赠送 '||total
   FROM hy_campaign_draws WHERE (created_at AT TIME ZONE 'UTC')::date=d ON CONFLICT DO NOTHING;
 END LOOP;
END $$;
