package admin

import (
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestOpsTTFTAccountFilter(t *testing.T) {
	for _, window := range []string{"30m", "1h", "1d", "30d", "15d", ""} {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest("GET", "/?breakdown=account&group_id=46&platform=openai&time_range="+window, nil)
		filter, err := parseOpsOpenAITokenStatsFilter(c)
		switch window {
		case "1h", "30m", "1d":
			require.NoError(t, err)
			require.True(t, filter.ByAccount)
			require.Equal(t, int64(46), *filter.GroupID)
			require.Equal(t, "openai", filter.Platform)
		default:
			require.Error(t, err)
		}
	}
}
