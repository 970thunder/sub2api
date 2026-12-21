-- NULL rate identifies pre-upgrade rows. New writers explicitly store zero
-- when the request lacks a trustworthy declaration. No historical rewrite.
ALTER TABLE usage_logs
    ADD COLUMN IF NOT EXISTS hy_upstream_host text,
    ADD COLUMN IF NOT EXISTS hy_declared_rate numeric(12,9);
