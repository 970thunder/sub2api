package service

import (
	"context"
	"encoding/json"
	"errors"
	"time"
)

// Limit cold report scans independently of forwarding and billing.
var upstreamScan = make(chan struct{}, 1)

func (s *DashboardService) UpstreamCosts(ctx context.Context, start, end string) (json.RawMessage, error) {
	repo, ok := s.usageRepo.(interface {
		UpstreamCosts(context.Context, string, string) (json.RawMessage, error)
	})
	if !ok {
		return nil, errors.New("upstream cost report unavailable")
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	select {
	case upstreamScan <- struct{}{}:
		defer func() { <-upstreamScan }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	return repo.UpstreamCosts(ctx, start, end)
}
