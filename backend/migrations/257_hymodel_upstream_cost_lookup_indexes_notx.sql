-- Speed up the two bounded lookups used by the upstream-cost report.
-- The report only bridges token rows whose declared rate is zero.  Keeping
-- these predicates in partial indexes avoids changing billing semantics while
-- preventing one account-only bitmap scan per missing-rate row.
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_usage_logs_hy_cost_neighbor_lookup
    ON usage_logs (account_id, model, hy_upstream_host, upstream_endpoint, upstream_model, created_at)
    INCLUDE (hy_declared_rate)
    WHERE billing_mode = 'token';

CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_usage_logs_hy_cost_gap_created
    ON usage_logs (created_at)
    INCLUDE (id, account_id, hy_upstream_host, upstream_endpoint, model, upstream_model)
    WHERE billing_mode = 'token'
      AND hy_declared_rate = 0
      AND hy_upstream_host <> '';
