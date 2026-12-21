package routes

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/handler"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestHyReleaseProtection(t *testing.T) {
	r := gin.New()
	// Nil update service ensures rejected requests never reach the updater.
	registerSystemRoutes(r.Group("/admin"), &handler.Handlers{Admin: &handler.AdminHandlers{}})
	for _, tc := range []struct{ method, path, body string }{
		{"POST", "update", ""}, {"POST", "rollback", ""}, {"POST", "rollback", `{"version":"0.2.30"}`}, {"GET", "rollback-versions", ""},
	} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(tc.method, "/admin/system/"+tc.path, strings.NewReader(tc.body)))
		require.Equal(t, http.StatusForbidden, w.Code)
		require.Contains(t, w.Body.String(), "HYMODEL_RELEASE_PROTECTED")
	}
}
