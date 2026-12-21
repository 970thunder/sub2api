package repository

import (
	"context"
	"encoding/json"
)

// Aggregate before looking up configuration. Host attribution uses current
// routes, while both prices and rate multipliers are historical snapshots.
// Keep numeric amounts as decimal strings for exact regrouping in the UI.
const upstreamCostsSQL = `
WITH buckets AS MATERIALIZED (
 SELECT (l.created_at AT TIME ZONE 'Asia/Shanghai')::date AS day,
        l.account_id,l.group_id,l.upstream_endpoint,
        coalesce(nullif(l.requested_model,''),l.model) AS requested,
        coalesce(nullif(l.upstream_model,''),l.model) AS model,
        coalesce(l.account_rate_multiplier,1) AS rate,l.rate_multiplier AS user_rate,
        CASE WHEN u.role='admin' THEN 'admin'
             WHEN u.role='user' AND l.billing_type=0 THEN 'wallet'
             WHEN u.role='user' AND l.billing_type=1 THEN 'subscription'
             ELSE 'other' END AS scope,
        count(*) AS requests,
        sum(l.input_tokens::bigint+l.output_tokens+l.cache_creation_tokens+l.cache_read_tokens) AS tokens,
        sum(l.actual_cost) AS charged,
        sum(coalesce(l.account_stats_cost,l.total_cost)) AS base,
        count(*) FILTER(WHERE l.account_stats_cost IS NULL) AS fallback,
        count(*) FILTER(WHERE coalesce(l.account_stats_cost,l.total_cost,0)<=0) AS unpriced,
        sum(l.actual_cost) FILTER(WHERE coalesce(l.account_stats_cost,l.total_cost)>0) AS comparable,
        sum(coalesce(l.account_stats_cost,l.total_cost)) FILTER(WHERE coalesce(l.account_stats_cost,l.total_cost)>0) AS priced
 FROM usage_logs l LEFT JOIN users u ON u.id=l.user_id
 WHERE l.created_at >= ($1::date::timestamp AT TIME ZONE 'Asia/Shanghai')
   AND l.created_at < (($2::date+1)::timestamp AT TIME ZONE 'Asia/Shanghai')
   AND l.created_at <= now()
 -- Preserve fallback-only buckets for the optional pricing-source filter.
 GROUP BY 1,2,3,4,5,6,7,8,9,(l.account_stats_cost IS NULL)
 LIMIT 10001
), routes AS (
 SELECT b.*,a.name AS account_name,g.name AS group_name,
   CASE WHEN b.upstream_endpoint IN ('/v1/messages','/messages') THEN 'anthropic'
        WHEN b.upstream_endpoint IN ('/v1/responses','/responses','/v1/responses/compact','/responses/compact') THEN 'responses'
        WHEN b.upstream_endpoint IN ('/v1/chat/completions','/chat/completions') THEN 'chat_completions'
   END AS protocol,
   a.credentials->>'api_protocol'='adaptive' AS adaptive,
   a.credentials->'api_base_urls' AS urls,a.credentials->>'base_url' AS base_url
 FROM buckets b LEFT JOIN accounts a ON a.id=b.account_id LEFT JOIN groups g ON g.id=b.group_id
), hosts AS MATERIALIZED (
 -- Never select credentials, paths, userinfo or query parameters into the result.
 SELECT day,account_id,account_name,group_id,group_name,requested,model,rate,user_rate,scope,
        requests,tokens,charged,base,fallback,unpriced,comparable,priced,
        substring(lower(btrim(CASE WHEN adaptive THEN
           coalesce(nullif(btrim(urls->>protocol),''),CASE WHEN protocol='chat_completions' THEN base_url END)
           ELSE base_url END))
           FROM '^https?://([a-z0-9-]+(?:[.][a-z0-9-]+)*)[.]?(?::[0-9]+)?(?:[/?#]|$)') AS host
 FROM routes
), factors AS (
 SELECT *,CASE WHEN host IN ('hubway.cc','z.hubway.cc') THEN 0.1 ELSE rate END AS factor
 FROM hosts
), report AS (
 SELECT day,host,account_id,account_name,group_id,group_name,requested,model,scope,rate,user_rate,factor,
        requests,tokens,fallback,charged::text,base::text,(base*rate)::text AS original,
        CASE WHEN host IS NULL OR factor<=0 THEN requests ELSE unpriced END AS unchecked,
        CASE WHEN host IS NOT NULL AND factor>0 THEN coalesce(priced*factor,0) ELSE 0 END::text AS cost,
        CASE WHEN host IS NOT NULL AND factor>0 THEN coalesce(comparable,0) ELSE 0 END::text AS matched
 FROM factors
)
SELECT json_build_object(
 'as_of',now(),'since',(SELECT (min(created_at) AT TIME ZONE 'Asia/Shanghai')::date FROM usage_logs),
 'overflow',(SELECT count(*)>10000 FROM buckets),
 'rows',CASE WHEN (SELECT count(*)<=10000 FROM buckets) THEN
     coalesce((SELECT json_agg(report) FROM report),'[]') ELSE '[]'::json END
)`

func (r *usageLogRepository) UpstreamCosts(ctx context.Context, start, end string) (json.RawMessage, error) {
	var data []byte
	err := scanSingleRow(ctx, r.sql, upstreamCostsSQL, []any{start, end}, &data)
	return json.RawMessage(data), err
}
