package admin

import (
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"strconv"
	"time"
)

var userAnalyticsFast = newSnapshotCache(15 * time.Second)
var userAnalyticsHistory = newSnapshotCache(time.Minute)
var userAnalyticsZone = time.FixedZone("Asia/Shanghai", 8*3600)

func analyticsQuery(c *gin.Context, view string, now time.Time) (service.UserAnalyticsQuery, bool) {
	now = now.In(userAnalyticsZone)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, userAnalyticsZone)
	start, err := time.ParseInLocation(time.DateOnly, c.DefaultQuery("start_date", today.AddDate(0, 0, -364).Format(time.DateOnly)), userAnalyticsZone)
	end, e := time.ParseInLocation(time.DateOnly, c.DefaultQuery("end_date", today.Format(time.DateOnly)), userAnalyticsZone)
	q := service.UserAnalyticsQuery{View: view, Metric: c.DefaultQuery("metric", "amount"), IncludeAdmin: c.Query("include_admin") == "true", Combined: c.Query("combined") == "true"}
	if err != nil || e != nil || end.Before(start) || end.After(today) || start.Before(today.AddDate(0, 0, -729)) {
		return q, false
	}
	q.Start = start.Format(time.DateOnly)
	q.End = end.Format(time.DateOnly)
	switch view {
	case "overview":
		q.Start = today.AddDate(0, 0, -364).Format(time.DateOnly)
		q.End = today.Format(time.DateOnly)
	case "ranking":
		q.Page, _ = strconv.Atoi(c.DefaultQuery("page", "1"))
		q.Size, _ = strconv.Atoi(c.DefaultQuery("size", "10"))
		if q.Page < 1 || q.Page > 1000000 || (q.Size != 10 && q.Size != 20 && q.Size != 50) {
			return q, false
		}
		switch q.Metric {
		case "amount", "tokens", "requests", "balance":
		default:
			return q, false
		}
	case "detail":
		q.UserID, err = strconv.ParseInt(c.Query("user_id"), 10, 64)
		if err != nil || q.UserID <= 0 {
			return q, false
		}
	case "insights", "trends":
	default:
		return q, false
	}
	if view != "ranking" {
		q.Metric = ""
	}
	return q, true
}

func (h *DashboardHandler) UserAnalytics(view string) gin.HandlerFunc {
	return func(c *gin.Context) {
		now := time.Now()
		q, ok := analyticsQuery(c, view, now)
		if !ok {
			response.Error(c, 400, "Invalid user analytics parameters")
			return
		}
		cache := userAnalyticsFast
		if view == "trends" {
			cache = userAnalyticsHistory
		}
		key := now.In(userAnalyticsZone).Format(time.DateOnly) + mustMarshalDashboardCacheKey(q)
		cache.mu.Lock()
		if len(cache.items) >= 512 {
			clear(cache.items)
		}
		if c.Query("refresh") == "true" {
			delete(cache.items, key)
		}
		cache.mu.Unlock()
		entry, hit, err := cache.GetOrLoad(key, func() (any, error) { return h.dashboardService.UserAnalytics(c.Request.Context(), q) })
		if err != nil {
			_ = c.Error(err)
			response.Error(c, 503, "User analytics unavailable")
			return
		}
		c.Header("Cache-Control", "private, no-store")
		c.Header("X-Snapshot-Cache", cacheStatusValue(hit))
		response.Success(c, entry.Payload)
	}
}
