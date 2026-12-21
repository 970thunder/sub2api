package admin

import (
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestUpstreamPeriod(t *testing.T) {
	now := time.Date(2025, 12, 31, 16, 0, 0, 0, time.UTC)
	for _, pair := range []struct {
		query string
		ok    bool
	}{
		{"", true}, {"start_date=2025-12-02", true}, {"start_date=2025-12-01", false},
		{"end_date=2026-01-02", false}, {"start_date=invalid", false}, {"end_date=2025-12-31", false},
	} {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest("GET", "/?"+pair.query, nil)
		start, end, ok := upstreamPeriod(c, now)
		require.Equal(t, pair.ok, ok, pair.query)
		if pair.query == "" {
			require.Equal(t, "2026-01-01", start)
			require.Equal(t, start, end)
		}
	}
}
