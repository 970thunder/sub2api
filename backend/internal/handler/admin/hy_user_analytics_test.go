package admin

import (
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"net/http/httptest"
	"testing"
	"time"
)

func TestUserAnalyticsParams(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, userAnalyticsZone)
	for _, tt := range []struct {
		view, query string
		valid       bool
	}{
		{"ranking", "metric=tokens&page=2&size=50", true}, {"ranking", "metric=amount%20DESC", false},
		{"ranking", "start_date=2024-01-01", false}, {"ranking", "size=51", false}, {"ranking", "page=-1", false},
		{"detail", "user_id=0", false}, {"detail", "user_id=5", true},
		{"trends", "start_date=2025-12-31&end_date=2026-01-01", true}, {"trends", "end_date=2026-01-02", false},
		{"insights", "start_date=invalid", false}, {"overview", "", true},
	} {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest("GET", "/?"+tt.query, nil)
		q, ok := analyticsQuery(c, tt.view, now)
		require.Equal(t, tt.valid, ok, tt.query)
		require.False(t, q.IncludeAdmin)
		require.False(t, q.Combined)
		if tt.view == "overview" {
			require.Equal(t, "2025-01-02", q.Start)
		}
	}
}
