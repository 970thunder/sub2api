package provider

import (
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/payment"
)

// AIPay routes a separate user-facing AI付 method through the existing Alipay
// gateway implementation while keeping its provider identity and orders isolated.
type AIPay struct {
	*Alipay
}

func NewAIPay(instanceID string, config map[string]string) (*AIPay, error) {
	isolatedConfig := make(map[string]string, len(config)+1)
	for key, value := range config {
		isolatedConfig[key] = value
	}
	if strings.TrimSpace(isolatedConfig["paymentMode"]) == "" {
		isolatedConfig["paymentMode"] = "redirect"
	}
	alipayProvider, err := NewAlipay(instanceID, isolatedConfig)
	if err != nil {
		return nil, err
	}
	return &AIPay{Alipay: alipayProvider}, nil
}

func (a *AIPay) Name() string        { return "AI付" }
func (a *AIPay) ProviderKey() string { return payment.TypeAIPay }
func (a *AIPay) SupportedTypes() []payment.PaymentType {
	return []payment.PaymentType{payment.TypeAIPay}
}

var (
	_ payment.Provider                 = (*AIPay)(nil)
	_ payment.CancelableProvider       = (*AIPay)(nil)
	_ payment.RefundQueryProvider      = (*AIPay)(nil)
	_ payment.MerchantIdentityProvider = (*AIPay)(nil)
)
