package service

import (
	"context"
	"regexp"
	"strings"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

type financeAdjustmentKey struct{}
type FinanceAdjustment struct {
	Actor                   int64
	Channel, Received, Note string
}

var validReceipt = regexp.MustCompile(`^[0-9]{1,10}([.][0-9]{1,2})?$`)

func (a *FinanceAdjustment) Validate(op string) error {
	invalid := infraerrors.BadRequest("FINANCE_RECEIPT_INVALID", "Invalid receipt amount or source")
	if op != "add" && (a.Channel != "" || a.Received != "") {
		return invalid
	}
	switch a.Channel {
	case "", "pending":
		if a.Received != "" {
			return invalid
		}
	case "gift", "compensation", "test", "correction":
		if a.Received != "" {
			return invalid
		}
		a.Received = "0"
	case "wechat", "alipay", "offline":
		if !validReceipt.MatchString(a.Received) || strings.Trim(a.Received, "0.") == "" {
			return invalid
		}
	default:
		return invalid
	}
	return nil
}
func WithFinanceAdjustment(ctx context.Context, a FinanceAdjustment) context.Context {
	return context.WithValue(ctx, financeAdjustmentKey{}, a)
}
func FinanceAdjustmentFrom(ctx context.Context) (FinanceAdjustment, bool) {
	a, ok := ctx.Value(financeAdjustmentKey{}).(FinanceAdjustment)
	return a, ok
}
