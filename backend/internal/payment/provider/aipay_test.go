//go:build unit

package provider

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"net/url"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/payment"
	"github.com/smartwalle/alipay/v3"
	"github.com/smartwalle/nsign"
)

func TestNewAIPayKeepsIndependentProviderIdentity(t *testing.T) {
	config := map[string]string{
		"appId":      "app-test",
		"privateKey": "private-test",
	}
	provider, err := NewAIPay("instance-1", config)
	if err != nil {
		t.Fatalf("NewAIPay returned error: %v", err)
	}
	if provider.ProviderKey() != payment.TypeAIPay {
		t.Fatalf("ProviderKey() = %q, want %q", provider.ProviderKey(), payment.TypeAIPay)
	}
	if got := provider.SupportedTypes(); len(got) != 1 || got[0] != payment.TypeAIPay {
		t.Fatalf("SupportedTypes() = %v, want only %q", got, payment.TypeAIPay)
	}
	if provider.Name() != "AI付" {
		t.Fatalf("Name() = %q, want AI付", provider.Name())
	}
	if provider.Alipay.instanceID != "instance-1" {
		t.Fatalf("embedded Alipay instanceID = %q", provider.Alipay.instanceID)
	}
	if provider.Alipay.config["paymentMode"] != "redirect" {
		t.Fatalf("default paymentMode = %q, want page-pay redirect", provider.Alipay.config["paymentMode"])
	}
	if _, exists := config["paymentMode"]; exists {
		t.Fatal("NewAIPay mutated the caller's configuration")
	}
}

func TestNewAIPayPreservesExplicitPaymentMode(t *testing.T) {
	provider, err := NewAIPay("instance-1", map[string]string{
		"appId":       "app-test",
		"privateKey":  "private-test",
		"paymentMode": "qrcode",
	})
	if err != nil {
		t.Fatalf("NewAIPay returned error: %v", err)
	}
	if provider.Alipay.config["paymentMode"] != "qrcode" {
		t.Fatalf("paymentMode = %q, want qrcode", provider.Alipay.config["paymentMode"])
	}
}

func TestAIPayVerifiesRSA2NotificationAndRejectsTampering(t *testing.T) {
	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate RSA key: %v", err)
	}
	privatePEM := string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(privateKey)}))
	publicPEM := string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: mustMarshalPublicKey(t, &privateKey.PublicKey)}))
	provider, err := NewAIPay("aipay-notify", map[string]string{
		"appId": "aipay-app-test", "privateKey": privatePEM, "publicKey": publicPEM,
	})
	if err != nil {
		t.Fatalf("NewAIPay returned error: %v", err)
	}

	values := url.Values{
		"app_id":       {"aipay-app-test"},
		"out_trade_no": {"sub2_aipay_1001"},
		"trade_no":     {"2026121700001001"},
		"trade_status": {string(alipay.TradeStatusSuccess)},
		"total_amount": {"10.00"},
	}
	signer := nsign.New(
		nsign.WithMethod(nsign.NewRSAMethod(crypto.SHA256, privateKey, &privateKey.PublicKey)),
		nsign.WithEncoder(alipay.Encoder{}),
	)
	signature, err := signer.SignValues(values)
	if err != nil {
		t.Fatalf("sign notification: %v", err)
	}
	values.Set("sign_type", "RSA2")
	values.Set("sign", base64.StdEncoding.EncodeToString(signature))

	notification, err := provider.VerifyNotification(context.Background(), values.Encode(), nil)
	if err != nil {
		t.Fatalf("VerifyNotification rejected a signed notification: %v", err)
	}
	if notification.OrderID != "sub2_aipay_1001" || notification.TradeNo != "2026121700001001" || notification.Amount != 10 || notification.Status != payment.ProviderStatusSuccess {
		t.Fatalf("unexpected verified notification: %+v", notification)
	}

	tampered := values
	tampered.Set("total_amount", "0.01")
	if _, err := provider.VerifyNotification(context.Background(), tampered.Encode(), nil); err == nil {
		t.Fatal("VerifyNotification accepted a notification with a tampered amount")
	}

	if provider.ProviderKey() != payment.TypeAIPay {
		t.Fatalf("provider identity changed after verification: %s", provider.ProviderKey())
	}
}

func mustMarshalPublicKey(t *testing.T, publicKey *rsa.PublicKey) []byte {
	t.Helper()
	encoded, err := x509.MarshalPKIXPublicKey(publicKey)
	if err != nil {
		t.Fatalf("marshal public key: %v", err)
	}
	return encoded
}

func TestCreateProviderSupportsAIPay(t *testing.T) {
	provider, err := CreateProvider(payment.TypeAIPay, "aipay-1", map[string]string{
		"appId":      "app-test",
		"privateKey": "private-test",
	})
	if err != nil {
		t.Fatalf("CreateProvider returned error: %v", err)
	}
	if provider.ProviderKey() != payment.TypeAIPay {
		t.Fatalf("ProviderKey() = %q, want %q", provider.ProviderKey(), payment.TypeAIPay)
	}
}

func TestNewAIPayRequiresAlipayCredentials(t *testing.T) {
	if _, err := NewAIPay("aipay-1", map[string]string{"appId": "app-test"}); err == nil {
		t.Fatal("expected missing private key to be rejected")
	}
}
