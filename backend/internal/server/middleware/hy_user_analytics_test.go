//go:build unit

package middleware

import (
	"context"
	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"net/http/httptest"
	"testing"
)

func TestUserAnalyticsRequiresAdmin(t *testing.T) {
	cfg := &config.Config{JWT: config.JWTConfig{Secret: "synthetic-analytics-test", ExpireHour: 1}}
	auth := service.NewAuthService(nil, nil, nil, nil, cfg, nil, nil, nil, nil, nil, nil, nil, nil)
	user := &service.User{ID: 34, Role: service.RoleUser, Status: service.StatusActive, Email: "user@example.test"}
	users := service.NewUserService(&stubUserRepo{getByID: func(ctx context.Context, id int64) (*service.User, error) { return user, nil }}, nil, nil, nil)
	token, err := auth.GenerateToken(context.Background(), user)
	require.NoError(t, err)
	r := gin.New()
	r.Use(gin.HandlerFunc(NewAdminAuthMiddleware(auth, users, nil, nil)))
	for _, key := range []string{"user-ranking", "user-overview", "user-insights", "user-trends", "user-detail", "upstream-costs"} {
		path := "/api/v1/admin/dashboard/" + key
		r.GET(path, func(c *gin.Context) { c.Status(200) })
		for _, code := range []int{401, 403} {
			w := httptest.NewRecorder()
			req := httptest.NewRequest("GET", path, nil)
			if code == 403 {
				req.Header.Set("Authorization", "Bearer "+token)
			}
			r.ServeHTTP(w, req)
			require.Equal(t, code, w.Code)
		}
	}
}
