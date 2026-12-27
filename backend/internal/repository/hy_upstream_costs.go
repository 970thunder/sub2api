package repository

import (
	"context"
	"encoding/json"
	"os"
	"strconv"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

// Resolve only the inputs needed for pre-upgrade rows. Never read an API key
// or put raw URLs, probe payloads or credentials in the dashboard response.
type legacyCostAccount struct {
	ID     int64  `json:"id"`
	Reason string `json:"reason"`
	service.CostDeclaration
	Hosts   map[string]string `json:"hosts"`
	Covered map[string]bool   `json:"covered"`
}

func (r *usageLogRepository) legacyCostAccounts(ctx context.Context) (string, error) {
	rows, err := r.sql.QueryContext(ctx, `
 SELECT id,platform,type,jsonb_build_object('base_url',credentials->'base_url',
 'api_protocol',credentials->'api_protocol','api_base_urls',credentials->'api_base_urls'),
 extra->'upstream_billing_probe',now() FROM accounts`)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	accounts := make([]legacyCostAccount, 0)
	for rows.Next() {
		var a service.Account
		var creds, probe []byte
		var now time.Time
		if err := rows.Scan(&a.ID, &a.Platform, &a.Type, &creds, &probe, &now); err != nil {
			return "", err
		}
		if json.Unmarshal(creds, &a.Credentials) != nil {
			continue
		}
		var snapshot map[string]any
		if len(probe) > 0 && json.Unmarshal(probe, &snapshot) == nil {
			a.Extra = map[string]any{service.UpstreamBillingProbeExtraKey: snapshot}
		}
		c := legacyCostAccount{ID: a.ID, CostDeclaration: a.CostDeclarationAt(now), Hosts: map[string]string{}, Covered: map[string]bool{}}
		if c.Base == 0 {
			switch snapshot["status"] {
			case service.UpstreamBillingProbeStatusUnsupported:
				c.Reason = "probeUnsupported"
			case service.UpstreamBillingProbeStatusFailed:
				c.Reason = "probeFailed"
			case service.UpstreamBillingProbeStatusOK:
				c.Reason = "invalidDeclaration"
			default:
				c.Reason = "missingDeclaration"
			}
		}
		for _, p := range []string{"", service.APIProtocolChatCompletions, service.APIProtocolResponses, service.APIProtocolAnthropic} {
			c.Hosts[p], c.Covered[p] = a.CostRoute(p)
		}
		accounts = append(accounts, c)
	}
	if err := rows.Err(); err != nil {
		return "", err
	}
	b, err := json.Marshal(accounts)
	return string(b), err
}

// New requests never inherit a later declaration, even when the stored rate
// is zero. For legacy data apply today's schedule at each request's local time.
const upstreamCostsSQL = `
WITH config AS MATERIALIZED (
 SELECT c.*,CASE WHEN c.zone<>'' AND c.zone IN (SELECT name FROM pg_timezone_names) THEN c.zone END AS valid_zone
 FROM jsonb_to_recordset($3::jsonb) AS c(id bigint,reason text,hosts jsonb,covered jsonb,
   base_rate numeric,peak_rate numeric,zone text,start_min int,end_min int)
), gaps AS MATERIALIZED (
 SELECT id,account_id,created_at,hy_upstream_host,upstream_endpoint,model,upstream_model
 FROM usage_logs
 WHERE created_at >= ($1::date::timestamp AT TIME ZONE 'Asia/Shanghai')
   AND created_at < (($2::date+1)::timestamp AT TIME ZONE 'Asia/Shanghai')
   AND created_at <= now() AND billing_mode='token' AND hy_declared_rate=0 AND hy_upstream_host<>''
), bridge AS MATERIALIZED (
 -- Only bridge an isolated gap bracketed by agreeing, recorded rates.
 -- Restrict the indexed lookups to missing snapshots, outside the main aggregation.
 SELECT l.id,
 (SELECT CASE WHEN min(n.created_at)<l.created_at AND max(n.created_at)>l.created_at
             AND min(n.hy_declared_rate)=max(n.hy_declared_rate)
             AND bool_and(coalesce(n.hy_declared_rate,0)>0)
             THEN min(n.hy_declared_rate) END
  FROM usage_logs n
  WHERE n.account_id=l.account_id AND n.hy_upstream_host=l.hy_upstream_host
    AND n.created_at BETWEEN l.created_at-interval '30 seconds' AND l.created_at+interval '30 seconds'
    AND n.created_at<>l.created_at AND n.created_at<=now() AND n.billing_mode='token'
    AND n.upstream_endpoint=l.upstream_endpoint AND n.model=l.model
    AND n.upstream_model IS NOT DISTINCT FROM l.upstream_model) AS inferred
 FROM gaps l
), usage AS (
 SELECT l.*,u.role,
   -- Invoice-derived estimate for one account and two exact routed SKUs.
   -- Do not extrapolate to cache writes, other rates or a changed pricing basis.
   CASE WHEN l.account_id=$4::bigint AND l.hy_upstream_host='api.fluxapi.vip'
         AND l.created_at >= TIMESTAMPTZ '2026-12-27 00:00:00+08'
         AND l.billing_mode='token'
         AND coalesce(nullif(l.upstream_model,''),l.model) IN ('deepseek-v4.1-flash','deepseek-v4.1-flash-1214')
     THEN CASE WHEN l.hy_declared_rate=0.06 AND l.upstream_endpoint='/v1/chat/completions'
                AND l.cache_creation_tokens=0 AND l.input_tokens>=0 AND l.output_tokens>=0 AND l.cache_read_tokens>=0
                AND l.account_stats_cost=(l.input_tokens*0.15+l.output_tokens*0.60+l.cache_read_tokens*0.003)*0.000001
               THEN 'fluxFlash' ELSE 'fluxUnverified' END
   END AS flash_tariff,
   CASE WHEN l.upstream_endpoint IN ('/v1/messages','/messages') THEN 'anthropic'
        WHEN l.upstream_endpoint IN ('/v1/responses','/responses','/v1/responses/compact','/responses/compact') THEN 'responses'
        WHEN l.upstream_endpoint IN ('/v1/chat/completions','/chat/completions') THEN 'chat_completions'
        ELSE '' END AS protocol,
   CASE WHEN l.billing_mode='image' THEN 'image'
        WHEN l.billing_mode='per_request' AND l.upstream_endpoint IN ('/v1/alpha/search','/alpha/search') THEN 'search'
        WHEN l.billing_mode='per_request' THEN 'request'
        WHEN l.billing_mode='token' THEN 'token' ELSE 'unsupported' END AS kind
 FROM usage_logs l LEFT JOIN users u ON u.id=l.user_id
 WHERE l.created_at >= ($1::date::timestamp AT TIME ZONE 'Asia/Shanghai')
   AND l.created_at < (($2::date+1)::timestamp AT TIME ZONE 'Asia/Shanghai')
   AND l.created_at <= now()
), attributed AS (
 SELECT l.*,
   nullif(CASE WHEN l.hy_declared_rate IS NOT NULL THEN l.hy_upstream_host
               ELSE c.hosts->>l.protocol END,'') AS host,
   CASE WHEN l.kind='token' THEN
     CASE WHEN l.hy_declared_rate>0 THEN l.hy_declared_rate
          WHEN l.hy_declared_rate=0 THEN bridge.inferred
          WHEN l.hy_declared_rate IS NULL AND c.covered->>l.protocol='true' THEN
            CASE WHEN c.zone='' THEN c.base_rate
                 WHEN c.valid_zone IS NOT NULL THEN
                   CASE WHEN (l.created_at AT TIME ZONE c.valid_zone)::time >= c.start_min * interval '1 minute'
                         AND (l.created_at AT TIME ZONE c.valid_zone)::time < c.end_min * interval '1 minute'
                        THEN c.peak_rate ELSE c.base_rate END END
     END END AS applied,
   CASE WHEN l.kind='token' AND l.hy_declared_rate IS NULL THEN
          CASE WHEN c.covered->>l.protocol='false' THEN 'routeMismatch' ELSE nullif(c.reason,'') END
   END AS reason,
   coalesce(l.account_stats_cost,l.total_cost,0) AS price
 FROM usage l LEFT JOIN config c ON l.hy_declared_rate IS NULL AND c.id=l.account_id
 LEFT JOIN bridge ON bridge.id=l.id
), buckets AS MATERIALIZED (
 SELECT (created_at AT TIME ZONE 'Asia/Shanghai')::date AS day,
        account_id,group_id,host,
        coalesce(nullif(requested_model,''),model) AS requested,
        coalesce(nullif(upstream_model,''),model) AS model,
        coalesce(account_rate_multiplier,1) AS rate,rate_multiplier AS user_rate,
        CASE WHEN role='admin' THEN 'admin'
             WHEN role='user' AND billing_type=0 THEN 'wallet'
             WHEN role='user' AND billing_type=1 THEN 'subscription'
             ELSE 'other' END AS scope,
        CASE WHEN host IS NOT NULL AND applied>0 AND applied<=100 THEN applied END AS declared_rate,
        CASE WHEN kind<>'token' THEN NULL WHEN hy_declared_rate IS NULL THEN 'history' WHEN hy_declared_rate=0 THEN 'neighbor' ELSE 'snapshot' END AS origin,
        kind, CASE WHEN kind='image' THEN upper(image_size) END AS tier,
        CASE WHEN kind='image' THEN image_count WHEN kind IN ('search','request') THEN 1 END AS units,
        CASE WHEN kind IN ('image','search','request') THEN price END AS line_price,
        account_stats_cost IS NULL AS missing_account_price,
        price>0 AS positive,reason,flash_tariff,
        count(*) AS requests,
        sum(input_tokens::bigint+output_tokens+cache_creation_tokens+cache_read_tokens) AS tokens,
        sum(actual_cost) AS charged,sum(price) AS local_base,
        coalesce(sum((input_tokens*2.0+output_tokens*8.0+cache_read_tokens*0.04)*0.000001)
                 FILTER (WHERE flash_tariff='fluxFlash'),sum(price)) AS base
 FROM attributed
 GROUP BY 1,2,3,4,5,6,7,8,9,10,11,12,13,14,15,16,17,18,19
 LIMIT 10001
), tariffs AS (
 SELECT b.*,a.name AS account_name,g.name AS group_name,
        CASE WHEN b.host IN ('hubway.cc','z.hubway.cc') THEN 0.1 ELSE 1 END AS conversion,
        CASE WHEN b.kind='search' THEN g.web_search_price_per_call
             WHEN b.kind='image' THEN CASE b.tier WHEN '1K' THEN g.image_price_1k
               WHEN '2K' THEN g.image_price_2k WHEN '4K' THEN g.image_price_4k
               WHEN '8K' THEN g.image_price_8k END END AS group_price
 FROM buckets b LEFT JOIN accounts a ON a.id=b.account_id LEFT JOIN groups g ON g.id=b.group_id
), classified AS (
 -- A group tariff is a local reference. Keep the recorded pre-rate amount
 -- across tariff changes and never multiply a fixed charge by a token rate.
 SELECT *,CASE WHEN host IS NULL THEN 'missingHost'
               WHEN NOT positive THEN 'missingPrice'
               WHEN flash_tariff IS NOT NULL THEN flash_tariff
               WHEN kind='token' AND declared_rate IS NOT NULL THEN origin
               WHEN kind='token' THEN coalesce(reason,'unavailable')
               WHEN kind='unsupported' THEN 'unsupportedMode'
               WHEN units>0 AND group_price*units=line_price THEN 'groupPrice'
               WHEN missing_account_price THEN 'recordPrice'
               ELSE 'accountPrice' END AS source
 FROM tariffs
), factors AS (
 SELECT *,CASE WHEN source IN ('groupPrice','recordPrice','accountPrice') THEN conversion
               WHEN source IN ('history','snapshot','neighbor','fluxFlash') THEN declared_rate*conversion END AS factor
 FROM classified
), report AS (
 SELECT day,host,account_id,account_name,group_id,group_name,requested,model,scope,
        rate,user_rate,declared_rate,conversion,factor,source,kind,tier,
        coalesce(units,0)*requests AS quantity,
        CASE WHEN units>0 THEN round(line_price/units,10)::text END AS unit_price,
        group_price::text AS group_price,
        requests,tokens,CASE WHEN missing_account_price AND source<>'groupPrice' THEN requests ELSE 0 END AS fallback,
        charged::text,base::text,(local_base*rate)::text AS original,
        CASE WHEN factor IS NULL THEN requests ELSE 0 END AS unchecked,
        coalesce(base*factor,0)::text AS cost,
        CASE WHEN factor IS NOT NULL THEN charged ELSE 0 END::text AS matched
 FROM factors
)
SELECT json_build_object(
 'as_of',now(),'since',(SELECT (min(created_at) AT TIME ZONE 'Asia/Shanghai')::date FROM usage_logs),
 'overflow',(SELECT count(*)>10000 FROM buckets),
 'rows',CASE WHEN (SELECT count(*)<=10000 FROM buckets) THEN
     coalesce((SELECT json_agg(report) FROM report),'[]') ELSE '[]'::json END
)`

func (r *usageLogRepository) UpstreamCosts(ctx context.Context, start, end string) (json.RawMessage, error) {
	config, err := r.legacyCostAccounts(ctx)
	if err != nil {
		return nil, err
	}
	// Deployment-specific account IDs stay out of the repository. NULL disables the rule.
	var flashAccount any
	if id, err := strconv.ParseInt(os.Getenv("HY_FLUXAI_FLASH_ACCOUNT_ID"), 10, 64); err == nil && id > 0 {
		flashAccount = id
	}
	var data []byte
	err = scanSingleRow(ctx, r.sql, upstreamCostsSQL, []any{start, end, config, flashAccount}, &data)
	return json.RawMessage(data), err
}
