package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"entgo.io/ent/dialect"
	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/ent/paymentorder"
	"github.com/Wei-Shaw/sub2api/ent/paymentproviderinstance"
	"github.com/Wei-Shaw/sub2api/ent/user"
	"github.com/Wei-Shaw/sub2api/internal/payment"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/shopspring/decimal"
)

func aiPayChannelDailyLimitError() error {
	return infraerrors.TooManyRequests("AIPAY_CHANNEL_DAILY_LIMIT", payment.ErrAIPayChannelDailyLimit.Error())
}

func aiPayChannelAmountError() error {
	return infraerrors.BadRequest("AIPAY_CHANNEL_AMOUNT_LIMIT", payment.ErrAIPayChannelAmount.Error())
}

// The load balancer only sees a snapshot. Serialize reservations for the
// selected user and instance and recheck pending capacity before insert.
func (s *PaymentService) lockAIPayCapacity(ctx context.Context, tx *dbent.Tx, uid int64, cfg *PaymentConfig, sel *payment.InstanceSelection, pay, credit float64) error {
	if !aiPayExactAmount(pay, pay) || !aiPayExactAmount(credit, credit) {
		return infraerrors.BadRequest("INVALID_AMOUNT", "invalid AI Pay charge or balance amount")
	}
	id, err := strconv.ParseInt(sel.InstanceID, 10, 64)
	if err != nil {
		return fmt.Errorf("invalid AI Pay instance")
	}
	iq := tx.PaymentProviderInstance.Query().Where(paymentproviderinstance.IDEQ(id), paymentproviderinstance.ProviderKeyEQ(payment.TypeAIPay), paymentproviderinstance.EnabledEQ(true))
	if paymentAuditDialect(s.entClient) == dialect.Postgres {
		if _, err := tx.User.Query().Where(user.IDEQ(uid)).ForUpdate().Only(ctx); err != nil {
			return fmt.Errorf("reserve AI Pay user: %w", err)
		}
		iq = iq.ForUpdate()
	}
	inst, err := iq.Only(ctx)
	if err != nil {
		return fmt.Errorf("reserve AI Pay instance: %w", err)
	}
	active, err := s.configService.decryptConfig(inst.Config)
	if err != nil || active["appId"] != sel.Config["appId"] || active["sellerId"] != sel.Config["sellerId"] || inst.SupportedTypes != payment.TypeAIPay {
		return infraerrors.Conflict("PAYMENT_PROVIDER_CHANGED", "AI Pay configuration changed")
	}
	var limits payment.InstanceLimits
	if inst.Limits != "" {
		if err := json.Unmarshal([]byte(inst.Limits), &limits); err != nil {
			return infraerrors.BadRequest("INVALID_LIMITS", "invalid AI Pay limits")
		}
	}
	cl := limits[payment.TypeAIPay]
	if (cl.SingleMin > 0 && pay < cl.SingleMin) || (cl.SingleMax > 0 && pay > cl.SingleMax) {
		return aiPayChannelAmountError()
	}
	now := time.Now()
	if cl.DailyLimit > 0 {
		start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
		q := tx.PaymentOrder.Query().Where(paymentorder.ProviderInstanceIDEQ(sel.InstanceID), paymentorder.CreatedAtGTE(start), paymentorder.Or(paymentorder.PaidAtNotNil(), paymentorder.StatusEQ(OrderStatusPending)))
		remaining, err := aiPayRemaining(ctx, q, cl.DailyLimit)
		if err != nil {
			return err
		}
		if remaining.LessThan(decimal.NewFromFloat(pay)) {
			return aiPayChannelDailyLimitError()
		}
	}
	if cfg.DailyLimit > 0 {
		start := psStartOfDayUTC(now)
		q := tx.PaymentOrder.Query().Where(paymentorder.UserIDEQ(uid), paymentorder.Or(paymentorder.PaidAtGTE(start), paymentorder.And(paymentorder.StatusEQ(OrderStatusPending), paymentorder.CreatedAtGTE(start))))
		remaining, err := aiPayRemaining(ctx, q, cfg.DailyLimit)
		if err != nil {
			return err
		}
		if remaining.LessThan(decimal.NewFromFloat(pay)) {
			return infraerrors.TooManyRequests("DAILY_LIMIT_EXCEEDED", "daily_limit_exceeded").
				WithMetadata(map[string]string{"remaining": decimal.Max(decimal.Zero, remaining).StringFixed(2)})
		}
	}
	return nil
}

func aiPayRemaining(ctx context.Context, q *dbent.PaymentOrderQuery, limit float64) (decimal.Decimal, error) {
	rows, err := q.Select(paymentorder.FieldPayAmount).All(ctx)
	if err != nil {
		return decimal.Zero, fmt.Errorf("read AI Pay reservations: %w", err)
	}
	remaining := decimal.NewFromFloat(limit)
	for _, r := range rows {
		remaining = remaining.Sub(decimal.NewFromFloat(r.PayAmount))
	}
	return remaining, nil
}
