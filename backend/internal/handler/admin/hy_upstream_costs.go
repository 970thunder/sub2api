package admin

import (
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/gin-gonic/gin"
)

var upstreamCostCache = newSnapshotCache(time.Minute)

func upstreamPeriod(c *gin.Context, now time.Time) (string, string, bool) {
	return dashboardPeriod(c, now, 31)
}

func dashboardPeriod(c *gin.Context, now time.Time, maxDays int) (string, string, bool) {
	today := now.In(userAnalyticsZone).Format(time.DateOnly)
	start, err := time.Parse(time.DateOnly, c.DefaultQuery("start_date", today))
	end, errEnd := time.Parse(time.DateOnly, c.DefaultQuery("end_date", today))
	if err != nil || errEnd != nil || start.After(end) || end.Sub(start) >= time.Duration(maxDays)*24*time.Hour || start.Year() < 1 || end.Format(time.DateOnly) > today {
		return "", "", false
	}
	return start.Format(time.DateOnly), end.Format(time.DateOnly), true
}

func (h *DashboardHandler) UpstreamCosts(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	start, end, ok := upstreamPeriod(c, time.Now())
	if !ok {
		response.Error(c, 400, "Invalid upstream cost range (maximum 31 days)")
		return
	}
	key := start + "/" + end
	cache := upstreamCostCache
	cache.mu.Lock()
	if len(cache.items) >= 8 {
		if _, exists := cache.items[key]; !exists {
			clear(cache.items)
		}
	}
	if c.Query("refresh") == "true" {
		delete(cache.items, key)
	}
	cache.mu.Unlock()
	entry, hit, err := cache.GetOrLoad(key, func() (any, error) {
		return h.dashboardService.UpstreamCosts(c.Request.Context(), start, end)
	})
	if err != nil {
		_ = c.Error(err)
		response.Error(c, 503, "Upstream cost report unavailable")
		return
	}
	c.Header("X-Snapshot-Cache", cacheStatusValue(hit))
	response.Success(c, entry.Payload)
}
