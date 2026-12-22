-- Only financial events. No trigger on per-request wallet deductions.
CREATE TABLE hy_finance_settings (
 id int PRIMARY KEY CHECK(id=1), enabled boolean NOT NULL DEFAULT false,
 app_id text NOT NULL DEFAULT '', secret_enc text NOT NULL DEFAULT '', recipient text NOT NULL DEFAULT '',
 daily boolean NOT NULL DEFAULT true, threshold numeric(20,8) NOT NULL DEFAULT 100,
 credit_cny numeric(20,8), cost_cny numeric(20,8), generation bigint NOT NULL DEFAULT 0
);
INSERT INTO hy_finance_settings(id) VALUES(1);
CREATE TABLE hy_finance_events (
 id bigserial PRIMARY KEY, source text NOT NULL UNIQUE, kind text NOT NULL, user_id bigint, actor bigint,
 occurred timestamptz NOT NULL DEFAULT now(), credits numeric(24,10) NOT NULL DEFAULT 0,
 before_balance numeric(24,10), after_balance numeric(24,10), bonus numeric(24,10) NOT NULL DEFAULT 0,
 cash numeric(24,8), currency text NOT NULL DEFAULT 'CNY', channel text NOT NULL DEFAULT '',
 paid_at timestamptz, ref bigint, note varchar(300) NOT NULL DEFAULT '', historic boolean NOT NULL DEFAULT false,
 CHECK(cash IS NULL OR paid_at IS NOT NULL)
);
CREATE INDEX hy_finance_when ON hy_finance_events(occurred DESC,id DESC);
CREATE INDEX hy_finance_paid ON hy_finance_events(paid_at) WHERE paid_at IS NOT NULL;
CREATE INDEX hy_finance_user ON hy_finance_events(user_id,occurred DESC);
CREATE TABLE hy_finance_confirmations (
 id bigserial PRIMARY KEY, event_id bigint NOT NULL REFERENCES hy_finance_events(id), actor bigint NOT NULL,
 amount numeric(20,2) NOT NULL CHECK(amount>=0), paid_at timestamptz NOT NULL,
 reason varchar(160) NOT NULL, created_at timestamptz NOT NULL DEFAULT now(), previous bigint NOT NULL,
 UNIQUE(event_id,previous)
);
CREATE INDEX hy_finance_last ON hy_finance_confirmations(event_id,id DESC);
CREATE TABLE hy_finance_audit (
 id bigserial PRIMARY KEY, actor bigint NOT NULL, action text NOT NULL, detail text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX hy_finance_cost_day ON hy_finance_audit(detail) WHERE action='cost_check';
CREATE TABLE hy_finance_devices (
 id bigserial PRIMARY KEY, actor bigint NOT NULL, label varchar(50) NOT NULL, token_digest text NOT NULL UNIQUE,
 created_at timestamptz NOT NULL DEFAULT now(), expires_at timestamptz NOT NULL, revoked_at timestamptz
);
CREATE TABLE hy_finance_outbox (
 id bigserial PRIMARY KEY, event_id bigint UNIQUE NOT NULL REFERENCES hy_finance_events(id),
 generation bigint NOT NULL, state text NOT NULL DEFAULT 'queued', attempts int NOT NULL DEFAULT 0,
 due timestamptz NOT NULL DEFAULT now(), result text NOT NULL DEFAULT '', sent_at timestamptz
);
CREATE INDEX hy_finance_due ON hy_finance_outbox(due,id) WHERE state='queued';
CREATE INDEX IF NOT EXISTS hy_finance_order_code ON payment_orders(recharge_code,user_id) WHERE order_type='balance';
CREATE VIEW hy_finance_book AS
 SELECT e.id,e.kind,e.user_id,e.actor,e.occurred,e.credits,e.before_balance,e.after_balance,e.bonus,
 coalesce(c.amount,e.cash) cash,e.currency,e.channel,coalesce(c.paid_at,e.paid_at) paid_at,e.ref,e.note,e.historic,
 coalesce(c.id,0) revision,c.reason,c.actor confirmed_by,
 (e.kind IN ('admin','redeem') AND e.credits>0 AND c.id IS NULL AND e.cash IS NULL) pending
 FROM hy_finance_events e LEFT JOIN LATERAL
 (SELECT * FROM hy_finance_confirmations WHERE event_id=e.id ORDER BY id DESC LIMIT 1) c ON true;

-- One receipt per paid balance order, even after a later refund. Never import its internal code separately.
INSERT INTO hy_finance_events(source,kind,user_id,occurred,credits,bonus,cash,currency,channel,paid_at,ref,historic)
SELECT 'order:'||id,'online',user_id,completed_at,amount,bonus_amount,pay_amount,
 coalesce(nullif(provider_snapshot->>'currency',''),'CNY'),payment_type,coalesce(paid_at,completed_at),id,true
 FROM payment_orders WHERE order_type='balance' AND completed_at IS NOT NULL;
INSERT INTO hy_finance_events(source,kind,user_id,occurred,credits,ref,historic)
SELECT 'code:'||r.id,CASE WHEN r.type='balance' THEN 'redeem' ELSE 'admin' END,r.used_by,r.used_at,r.value,r.id,true
 FROM redeem_codes r WHERE r.status='used' AND r.used_at IS NOT NULL AND r.type IN ('balance','admin_balance')
 AND NOT EXISTS(SELECT 1 FROM payment_orders p WHERE p.order_type='balance' AND p.recharge_code=r.code AND p.user_id=r.used_by);
INSERT INTO hy_finance_events(source,kind,user_id,occurred,credits,after_balance,ref,historic)
 SELECT 'transfer:'||id,'transfer',user_id,created_at,amount,balance_after,id,true FROM user_affiliate_ledger WHERE action='transfer';
-- Old refund amounts are wallet denominations. Never silently treat them as CNY.
INSERT INTO hy_finance_events(source,kind,user_id,occurred,ref,historic,channel)
 SELECT 'refund:'||id,'refund',user_id,refund_at,id,true,payment_type FROM payment_orders
 WHERE order_type='balance' AND refund_at IS NOT NULL AND status IN ('REFUNDED','PARTIALLY_REFUNDED');

CREATE FUNCTION hy_finance_enqueue() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NOT NEW.historic AND NEW.kind IN ('admin','redeem','online','refund','failed','daily','alert','adjustment') THEN
  INSERT INTO hy_finance_outbox(event_id,generation)
  SELECT NEW.id,generation FROM hy_finance_settings WHERE enabled ON CONFLICT DO NOTHING;
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER hy_finance_notify AFTER INSERT ON hy_finance_events FOR EACH ROW EXECUTE FUNCTION hy_finance_enqueue();

-- Deferred until the wallet mutation is committed. A failed redemption rolls back the event too.
CREATE FUNCTION hy_finance_redeemed() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE b numeric;
BEGIN
 IF NEW.status='used' AND NEW.type='balance' AND NEW.used_by IS NOT NULL AND NEW.value<>0 THEN
  IF EXISTS(SELECT 1 FROM payment_orders WHERE order_type='balance' AND recharge_code=NEW.code AND user_id=NEW.used_by) THEN
   RETURN NEW;
  END IF;
  SELECT balance INTO b FROM users WHERE id=NEW.used_by;
  INSERT INTO hy_finance_events(source,kind,user_id,occurred,credits,ref,before_balance,after_balance)
   VALUES('code:'||NEW.id,'redeem',NEW.used_by,coalesce(NEW.used_at,now()),NEW.value,NEW.id,
     CASE WHEN NEW.value>0 THEN b-NEW.value END,b) ON CONFLICT(source) DO NOTHING;
 END IF;
 RETURN NEW;
END $$;
CREATE CONSTRAINT TRIGGER hy_finance_redeem AFTER INSERT OR UPDATE OF status ON redeem_codes
 DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION hy_finance_redeemed();

CREATE FUNCTION hy_finance_order() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NEW.order_type='balance' AND NEW.completed_at IS NOT NULL AND NEW.status='COMPLETED' THEN
  INSERT INTO hy_finance_events(source,kind,user_id,occurred,credits,bonus,cash,currency,channel,paid_at,ref)
   VALUES('order:'||NEW.id,'online',NEW.user_id,NEW.completed_at,NEW.amount,NEW.bonus_amount,NEW.pay_amount,
    coalesce(nullif(NEW.provider_snapshot->>'currency',''),'CNY'),NEW.payment_type,coalesce(NEW.paid_at,NEW.completed_at),NEW.id)
   ON CONFLICT(source) DO NOTHING;
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER hy_finance_completed AFTER INSERT OR UPDATE OF status ON payment_orders FOR EACH ROW EXECUTE FUNCTION hy_finance_order();

CREATE FUNCTION hy_finance_refunded() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE p payment_orders%ROWTYPE; meta jsonb;
BEGIN
 IF NEW.action NOT IN ('REFUND_SUCCESS','REFUND_FAILED','REFUND_ROLLBACK_FAILED','REFUND_GATEWAY_FAILED') OR NEW.order_id !~ '^[0-9]{1,18}$' THEN RETURN NEW; END IF;
 SELECT * INTO p FROM payment_orders WHERE id=NEW.order_id::bigint AND order_type='balance';
 IF NOT FOUND THEN RETURN NEW; END IF;
 IF NEW.action='REFUND_SUCCESS' THEN
  BEGIN meta:=NEW.detail::jsonb; EXCEPTION WHEN invalid_text_representation THEN meta:='{}'::jsonb; END;
  INSERT INTO hy_finance_events(source,kind,user_id,occurred,credits,cash,currency,channel,paid_at,ref)
  VALUES('refund:'||p.id,'refund',p.user_id,NEW.created_at,
   -coalesce((meta->>'balanceDeducted')::numeric,0),-(meta->>'gatewayAmount')::numeric,
   coalesce(nullif(p.provider_snapshot->>'currency',''),'CNY'),p.payment_type,coalesce(p.refund_at,NEW.created_at),p.id)
  ON CONFLICT(source) DO NOTHING;
 ELSE
  INSERT INTO hy_finance_events(source,kind,user_id,occurred,ref,channel)
   VALUES('failed:'||NEW.id,'failed',p.user_id,NEW.created_at,p.id,NEW.action) ON CONFLICT DO NOTHING;
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER hy_finance_refund AFTER INSERT ON payment_audit_logs FOR EACH ROW EXECUTE FUNCTION hy_finance_refunded();

CREATE FUNCTION hy_finance_signup() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NEW.balance>0 THEN
  INSERT INTO hy_finance_events(source,kind,user_id,credits,before_balance,after_balance)
   VALUES('signup:'||NEW.id,'signup',NEW.id,NEW.balance,0,NEW.balance) ON CONFLICT DO NOTHING;
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER hy_finance_new_user AFTER INSERT ON users FOR EACH ROW EXECUTE FUNCTION hy_finance_signup();
CREATE FUNCTION hy_finance_transfer() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NEW.action='transfer' THEN
  INSERT INTO hy_finance_events(source,kind,user_id,credits,before_balance,after_balance,ref)
   VALUES('transfer:'||NEW.id,'transfer',NEW.user_id,NEW.amount,NEW.balance_after-NEW.amount,NEW.balance_after,NEW.id)
   ON CONFLICT DO NOTHING;
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER hy_finance_affiliate AFTER INSERT ON user_affiliate_ledger FOR EACH ROW EXECUTE FUNCTION hy_finance_transfer();
