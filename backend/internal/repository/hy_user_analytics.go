package repository

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

// All sections share one statement snapshot. The historical half ends at
// midnight. Live rows cannot overlap a published bucket. An interrupted
// backfill only exposes the contiguous, complete suffix.
const analyticsBase = `
WITH params AS (
 SELECT $1::date lo,$2::date hi,$3::boolean admins,$4::boolean combined,
        $5::bigint uid,$6::int lim,$7::int off,
        (now() AT TIME ZONE 'Asia/Shanghai')::date today
), coverage AS MATERIALIZED (
 SELECT p.*,coalesce((SELECT max(today-i+1) FROM generate_series(1,729) i
    LEFT JOIN hy_user_days h ON h.day=today-i WHERE h.built_at IS NULL),today-729) AS since,
    (SELECT (min(created_at) AT TIME ZONE 'Asia/Shanghai')::date FROM usage_logs) AS raw_since
 FROM params p
), members AS MATERIALIZED (
 SELECT id,balance,frozen_balance,created_at,status,role,
        coalesce(nullif(btrim(username),''),CASE WHEN strpos(email,'@')>1 THEN left(email,1)||'***@'||split_part(email,'@',2) END,'#'||id) AS name
 FROM users WHERE deleted_at IS NULL AND (role='user' OR ($3 AND role='admin')) AND ($5=0 OR id=$5)
), months AS MATERIALIZED (
 -- Only use complete months inside the selected range. Recent 37 days
 -- always stay daily for rolling activity and operational alerts.
 SELECT m.day first_day,(m.day+interval '1 month')::date next_day
 FROM hy_user_months m CROSS JOIN coverage c
 WHERE m.day>=greatest(c.since,$1) AND (m.day+interval '1 month')::date<=least($2+1,c.today-36)
 AND NOT EXISTS(SELECT 1 FROM hy_user_days h WHERE h.day>=m.day AND h.day<m.day+interval '1 month'
  AND (h.built_at IS NULL OR h.built_at>m.built_at))
 AND ($8::boolean OR $2-$1>=90)
), facts AS NOT MATERIALIZED (
 SELECT u.day,u.user_id,u.billing_type,u.amount,u.inputs,u.outputs,u.writes,u.reads,u.requests,u.last_used
 FROM hy_user_monthly u JOIN months m ON m.first_day=u.day WHERE ($5=0 OR u.user_id=$5)
 UNION ALL
 SELECT u.day,u.user_id,u.billing_type,u.amount,u.inputs,u.outputs,u.writes,u.reads,u.requests,u.last_used
 FROM (SELECT today-i d FROM coverage CROSS JOIN generate_series(1,729) i
       WHERE today-i>=since AND NOT EXISTS(SELECT 1 FROM months WHERE first_day<=today-i AND next_day>today-i)) daily
 CROSS JOIN LATERAL (SELECT * FROM hy_user_daily WHERE day=d AND ($5=0 OR user_id=$5) OFFSET 0) u
 WHERE d>=CASE WHEN $8 THEN least($1,(SELECT today-36 FROM params)) ELSE
    CASE WHEN (SELECT since FROM coverage)<=$1-($2-$1+1) THEN $1-($2-$1+1) ELSE $1 END END
 UNION ALL
 SELECT (SELECT today FROM params),user_id,billing_type,sum(actual_cost),sum(input_tokens),
        sum(output_tokens),sum(cache_creation_tokens),sum(cache_read_tokens),count(*),max(created_at)
 FROM usage_logs
 WHERE created_at >= ((SELECT today FROM params)::timestamp AT TIME ZONE 'Asia/Shanghai')
 AND created_at <= now() AND ($5=0 OR user_id=$5)
 GROUP BY user_id,billing_type
), usage AS NOT MATERIALIZED (
 SELECT f.*,CASE WHEN billing_type=0 OR $4 THEN amount ELSE 0 END AS cost,
        inputs+outputs+writes+reads AS tokens
 FROM facts f
), totals AS NOT MATERIALIZED (
 SELECT user_id,sum(cost) amount,sum(tokens) tokens,sum(requests) requests,
    sum(inputs) inputs,sum(outputs) outputs,sum(writes) writes,sum(reads) reads,
    coalesce(sum(amount) FILTER(WHERE billing_type=1),0) subscription,
    coalesce(sum(amount) FILTER(WHERE billing_type=0),0) wallet,max(last_used) last_used
 FROM usage WHERE day BETWEEN $1 AND $2 GROUP BY user_id
), people AS NOT MATERIALIZED (
 SELECT m.id,m.name,m.balance,m.status,m.created_at,coalesce(t.amount,0) amount,
    coalesce(t.tokens,0) tokens,coalesce(t.requests,0) requests,t.last_used,
    coalesce(t.wallet,0) wallet,coalesce(t.subscription,0) subscription,
    coalesce(t.inputs,0) inputs,coalesce(t.outputs,0) outputs,coalesce(t.writes,0) writes,coalesce(t.reads,0) reads
 FROM members m LEFT JOIN totals t ON t.user_id=m.id
)
`

const analyticsWrap = `
SELECT json_build_object('since',since,'raw_since',raw_since,'as_of',now(),
 'partial',lo<since,'result',(SELECT payload FROM result))
FROM coverage`

const analyticsRanking = `
, ranked AS (
 SELECT *,sum(amount) OVER() total_amount, count(*) OVER() n
 FROM people %s
), page AS (
 SELECT id,name,balance,amount,tokens,requests,wallet,subscription,last_used,
    coalesce(amount/nullif(total_amount,0),0) share
 FROM ranked ORDER BY %s DESC,id LIMIT $6 OFFSET $7
), result AS (
 SELECT json_build_object('rows',coalesce((SELECT json_agg(page ORDER BY %s DESC,id) FROM page),'[]'),
  'total',coalesce((SELECT n FROM ranked LIMIT 1),0),
  'amount',coalesce((SELECT total_amount FROM ranked LIMIT 1),0)) payload
)`

const analyticsOverview = `
, assets AS (
 SELECT count(*) users,coalesce(sum(balance),0) balance,
    coalesce(sum(greatest(balance,0)),0) positive,coalesce(sum(least(balance,0)),0) negative,
    coalesce(sum(frozen_balance),0) frozen,count(*) FILTER(WHERE balance<0) debtors,
    count(*) FILTER(WHERE balance=0) zeros,count(*) FILTER(WHERE balance>0) funded,
    coalesce(avg(balance),0) average,
    coalesce((SELECT avg(balance) FROM (SELECT balance,row_number() OVER(ORDER BY balance) i,count(*) OVER() n FROM members) a
     WHERE i IN ((n+1)/2,(n+2)/2)),0) median,
    (SELECT coalesce(sum(balance),0) FROM users WHERE deleted_at IS NULL AND role='admin') admin_balance
 FROM members
), period AS (
 SELECT *,date_trunc('month',today)::date AS first_day FROM coverage
), per_user AS (
 SELECT user_id,sum(cost) annual,sum(cost) FILTER(WHERE day>=date_trunc('month',$2::date)::date) monthly,
   sum(cost) FILTER(WHERE day>=date_trunc('month',$2::date)::date-interval '1 month'
     AND day<date_trunc('month',$2::date)::date
     AND extract(day from day)<=extract(day from $2::date)) previous_month,
   bool_or(day>=$2::date-29) active
 FROM usage WHERE day BETWEEN $1 AND $2 GROUP BY user_id
), spend AS (
 SELECT coalesce(sum(annual),0) annual,coalesce(sum(monthly),0) monthly,
    coalesce(sum(previous_month),0) previous_month,count(*) FILTER(WHERE active) active
 FROM per_user JOIN members ON id=user_id
), line AS (
 SELECT day,sum(cost) amount,count(distinct user_id) active FROM usage JOIN members ON id=user_id
 WHERE day>=$2::date-13 GROUP BY day
), result AS (
 SELECT json_build_object('assets',row_to_json(assets),'spend',row_to_json(spend),
    'monthly_complete',since<=first_day,'previous_complete',since<=first_day-interval '1 month',
    'active_complete',since<=today-29,
    'spark',(SELECT json_agg(json_build_object('amount',coalesce(amount,0),'active',coalesce(active,0)) ORDER BY i DESC)
      FROM generate_series(0,13) i LEFT JOIN line ON day=today-i WHERE today-i>=since)) payload
 FROM assets,spend,period
)`

const analyticsInsights = `
, ordered AS (
 SELECT amount,row_number() OVER(ORDER BY amount DESC,id) rn FROM people
), concentration AS (
 SELECT coalesce(sum(amount),0) total,
  coalesce(sum(amount) FILTER(WHERE rn<=1),0) top1,coalesce(sum(amount) FILTER(WHERE rn<=5),0) top5,
  coalesce(sum(amount) FILTER(WHERE rn<=10),0) top10 FROM ordered
), bands AS (
 SELECT ARRAY[count(*) FILTER(WHERE balance<0),count(*) FILTER(WHERE balance=0),
 count(*) FILTER(WHERE balance>0 AND balance<5),count(*) FILTER(WHERE balance>=5 AND balance<20),
 count(*) FILTER(WHERE balance>=20 AND balance<100),count(*) FILTER(WHERE balance>=100)] counts,
 coalesce(sum(least(balance,0)),0) debt FROM members
), recent AS (
 SELECT user_id,sum(amount) FILTER(WHERE billing_type=0 AND day>=(SELECT today-6 FROM params)) week_wallet,
  sum(cost) FILTER(WHERE day<(SELECT today-6 FROM params)) earlier,
  sum(requests) FILTER(WHERE day>=(SELECT today-6 FROM params)) calls
 FROM usage WHERE day>=(SELECT today-36 FROM params) GROUP BY user_id
), spikes AS (
 SELECT user_id,sum(actual_cost) FILTER(WHERE created_at>=now()-interval '24 hours') cur,
  coalesce(sum(actual_cost) FILTER(WHERE created_at<now()-interval '24 hours'),0) prior
 FROM usage_logs WHERE created_at>=now()-interval '192 hours' AND created_at<=now() AND (billing_type=0 OR $4)
 GROUP BY user_id
), alerts AS (
 SELECT m.id,m.name,m.balance,r.week_wallet,r.calls,r.earlier,s.cur,s.prior,m.created_at,
  row_number() OVER (ORDER BY r.earlier DESC NULLS LAST,m.id) rn
 FROM members m LEFT JOIN recent r ON r.user_id=m.id LEFT JOIN spikes s ON s.user_id=m.id
), flags AS (
 SELECT id,name,balance,category,value FROM alerts CROSS JOIN coverage CROSS JOIN LATERAL
 (VALUES ('debt',balance<0,balance),
 ('low',since<=today-6 AND balance>=0 AND week_wallet>0 AND balance*7<week_wallet*3,balance*7/nullif(week_wallet,0)),
 ('quiet',since<=today-36 AND earlier>0 AND rn<=10 AND calls IS NULL,earlier),
 ('new',since<=today-6 AND created_at>=((today-6)::timestamp AT TIME ZONE 'Asia/Shanghai') AND calls>0,calls),
 ('surge',raw_since<=today-8 AND cur>5 AND cur*7>prior*3,cur)) AS x(category,flag,value)
 WHERE flag
), result AS (
 SELECT json_build_object('bands',counts,'debt',debt,'concentration',row_to_json(concentration),
 'alerts',coalesce((SELECT json_agg(flags ORDER BY category,value DESC,id) FROM flags),'[]')) payload
 FROM concentration,bands
)`

// Align the previous equal-length interval on the selected calendar.
// Never extrapolate uncovered dates. For single days use hourly detail only
// while the corresponding request logs are still available.
const analyticsTrends = `
, bounds AS (
 SELECT *,hi-lo+1 span,
 CASE WHEN hi=lo AND lo>=raw_since THEN 'hour' WHEN hi-lo>=90 THEN 'month' ELSE 'day' END unit
 FROM coverage
), windows AS (
 SELECT *,CASE WHEN unit='hour' THEN greatest(raw_since,since) ELSE since END first_date,
  CASE WHEN unit='hour' THEN interval '1 hour' WHEN unit='month' THEN interval '1 month' ELSE interval '1 day' END step
 FROM bounds
), series AS (
 SELECT unit,stamp,lo,hi,span,first_date,today
 FROM windows CROSS JOIN LATERAL generate_series(date_trunc(unit,lo::timestamp),
  date_trunc(unit,hi::timestamp)+CASE WHEN unit='hour' THEN interval '23 hours' ELSE interval '0' END,step) stamp
 WHERE stamp<=(now() AT TIME ZONE 'Asia/Shanghai')
), base AS (
 SELECT day::timestamp stamp,user_id,cost,tokens,requests
 FROM usage WHERE (SELECT unit FROM windows)<>'hour' AND day BETWEEN $1::date-($2::date-$1::date+1) AND $2
 UNION ALL
 SELECT created_at AT TIME ZONE 'Asia/Shanghai',user_id,
  CASE WHEN billing_type=0 OR $4 THEN actual_cost ELSE 0 END,
  input_tokens::bigint+output_tokens+cache_creation_tokens+cache_read_tokens,1
 FROM usage_logs WHERE (SELECT unit FROM windows)='hour'
 AND created_at >= (($1::date-1)::timestamp AT TIME ZONE 'Asia/Shanghai')
 AND created_at < (($2::date+1)::timestamp AT TIME ZONE 'Asia/Shanghai') AND created_at<=now()
), grouped AS (
 SELECT date_trunc(unit,stamp+CASE WHEN stamp<lo THEN span ELSE 0 END*interval '1 day') bucket,stamp<lo prev,
 sum(cost) amount,sum(tokens) tokens,sum(requests) requests,count(distinct user_id) active
 FROM base JOIN members ON id=user_id CROSS JOIN windows GROUP BY 1,2
), signups AS (
 SELECT date_trunc(unit,registered+CASE WHEN registered<lo THEN span ELSE 0 END*interval '1 day') bucket,
 registered<lo prev,count(*) AS joined
 FROM (SELECT created_at AT TIME ZONE 'Asia/Shanghai' registered FROM members) m CROSS JOIN windows
 WHERE registered>=lo-span AND registered<hi+1 GROUP BY 1,2
), points AS (
 SELECT to_char(stamp,CASE unit WHEN 'hour' THEN 'HH24:MI' WHEN 'month' THEN 'YYYY-MM' ELSE 'YYYY-MM-DD' END) label,
  CASE WHEN greatest(lo,stamp::date)>=first_date OR (unit='month' AND (stamp+interval '1 month')::date>first_date)
    THEN json_build_object('amount',coalesce(a.amount,0),'tokens',coalesce(a.tokens,0),'requests',coalesce(a.requests,0),'active',coalesce(a.active,0),'joined',coalesce(n.joined,0))
  END current_values,
  CASE WHEN lo-span>=first_date THEN json_build_object('amount',coalesce(b.amount,0),'tokens',coalesce(b.tokens,0),'requests',coalesce(b.requests,0),'active',coalesce(b.active,0),'joined',coalesce(o.joined,0)) END previous_values,stamp
 FROM series LEFT JOIN grouped a ON a.bucket=stamp AND NOT a.prev LEFT JOIN grouped b ON b.bucket=stamp AND b.prev
 LEFT JOIN signups n ON n.bucket=stamp AND NOT n.prev LEFT JOIN signups o ON o.bucket=stamp AND o.prev
), result AS (
 SELECT json_build_object('unit',unit,'compare',lo-span>=first_date,
  'points',(SELECT json_agg(points ORDER BY stamp) FROM points)) payload FROM windows
)`

func (r *usageLogRepository) UserAnalytics(ctx context.Context, q service.UserAnalyticsQuery) (json.RawMessage, error) {
	var section string
	switch q.View {
	case "overview":
		section = analyticsOverview
	case "trends":
		section = analyticsTrends
	case "insights":
		section = analyticsInsights
	case "detail":
		section = ", result AS (SELECT row_to_json(people) payload FROM people)"
	case "ranking":
		filter := "WHERE requests>0"
		switch q.Metric {
		case "balance":
			filter = ""
		case "amount", "requests", "tokens":
		default:
			return nil, fmt.Errorf("unsupported ranking metric")
		}
		section = fmt.Sprintf(analyticsRanking, filter, q.Metric, q.Metric)
	default:
		return nil, fmt.Errorf("unsupported analytics view")
	}
	var payload []byte
	err := scanSingleRow(ctx, r.sql, analyticsBase+section+analyticsWrap, []any{q.Start, q.End, q.IncludeAdmin, q.Combined, q.UserID, q.Size, (q.Page - 1) * q.Size, q.View != "trends"}, &payload)
	return json.RawMessage(payload), err
}
