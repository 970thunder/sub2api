package admin_test

import (
	"database/sql"
	"encoding/json"
	"github.com/Wei-Shaw/sub2api/internal/handler/admin"
	"github.com/Wei-Shaw/sub2api/internal/repository"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"net/http/httptest"
	"os"
	"testing"
	"time"
)

func TestUserAnalyticsHTTPVolume(t *testing.T) {
	if os.Getenv("HY_VOLUME_TEST") != "1" {
		t.Skip("requires isolated synthetic PostgreSQL fixture")
	}
	db, e := sql.Open("postgres", os.Getenv("HY_ANALYTICS_TEST_DSN"))
	require.NoError(t, e)
	defer db.Close()
	h := admin.NewDashboardHandler(service.NewDashboardService(repository.NewUsageLogRepository(nil, db), nil, nil, nil), nil)
	for _, view := range []string{"overview", "ranking", "insights", "trends", "detail"} {
		for _, status := range []string{"miss", "hit"} {
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest("GET", "/api/v1/admin/dashboard/user-"+view+"?user_id=3", nil)
			start := time.Now()
			h.UserAnalytics(view)(c)
			t.Logf("HTTP %s %s elapsed=%v", view, status, time.Since(start))
			require.Equal(t, 200, w.Code)
			require.Equal(t, status, w.Header().Get("X-Snapshot-Cache"))
			require.True(t, json.Valid(w.Body.Bytes()))
			if path := os.Getenv("HY_SYNTHETIC_PREVIEW"); path != "" && status == "hit" {
				require.NoError(t, os.WriteFile(path+"/hy7-"+view+".json", w.Body.Bytes(), 0600))
			}
		}
	}
}
