package service

import (
	"context"
	"encoding/json"
	"errors"
	"time"
)

type UserAnalyticsQuery struct {
	View, Metric, Start, End string
	IncludeAdmin, Combined   bool
	Page, Size               int
	UserID                   int64
}

func (s *DashboardService) UserAnalytics(ctx context.Context, q UserAnalyticsQuery) (json.RawMessage, error) {
	repo, ok := s.usageRepo.(interface {
		UserAnalytics(context.Context, UserAnalyticsQuery) (json.RawMessage, error)
	})
	if !ok {
		return nil, errors.New("user analytics unavailable")
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return repo.UserAnalytics(ctx, q)
}
