package service

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestCaptureUpstreamCost(t *testing.T) {
	at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	data := map[string]any{"billing_scope": "token", "resolved_rate_multiplier": 0.035, "peak_rate_enabled": true, "peak_start": "08:00", "peak_end": "09:00", "peak_rate_multiplier": 1.2, "timezone": "Asia/Shanghai", "effective_rate_multiplier": 9}
	probe := map[string]any{"status": "ok", "data": data, "received_at": at.Add(-time.Hour), "fresh_until": at.Add(2 * time.Hour)}
	a := &Account{Type: AccountTypeAPIKey, Platform: PlatformOpenAI, Extra: map[string]any{UpstreamBillingProbeExtraKey: probe}, Credentials: map[string]any{"base_url": "https://EXAMPLE.org:443/api?private"}}
	mode := "token"
	log := &UsageLog{ActualCost: 1.75, BillingMode: &mode}
	check := func(when time.Time, expected float64) {
		t.Helper()
		captureUpstreamCost(log, a, when)
		require.Equal(t, expected, log.HyDeclaredRate)
		require.Equal(t, 1.75, log.ActualCost)
	}
	check(at, 0.042)
	require.Equal(t, "example.org", log.HyUpstreamHost)
	raw, err := json.Marshal(log)
	require.NoError(t, err)
	require.NotContains(t, string(raw), "example.org")
	require.NotContains(t, string(raw), "0.042")
	check(at.Add(-time.Second), 0.035)
	check(at.Add(time.Hour), 0.035)
	check(at.Add(2*time.Hour), 0)
	check(at.Add(-2*time.Hour), 0)
	for k, v := range map[string]any{"timezone": "bad/zone", "billing_scope": "image", "resolved_rate_multiplier": 0, "peak_rate_multiplier": -1, "peak_start": "20:00", "peak_rate_enabled": "false"} {
		old := data[k]
		data[k] = v
		check(at, 0)
		data[k] = old
	}
	mode = "per_request"
	check(at, 0)
	mode = "token"
	probe["status"] = "failed"
	check(at, 0)
	probe["status"] = "ok"
	delete(probe, "fresh_until")
	check(at, 0)
	a.Extra = nil
	check(at, 0)
}

func TestUpstreamCostRoute(t *testing.T) {
	urls := map[string]any{APIProtocolChatCompletions: "https://hubway.cc/", APIProtocolAnthropic: "https://HUBWAY.cc:443/v1", APIProtocolResponses: "https://hubway.cc.example/path"}
	a := &Account{Platform: PlatformKimi, Type: AccountTypeAPIKey, Credentials: map[string]any{"api_protocol": "adaptive", "api_base_urls": urls}}
	host, ok := a.CostRoute(APIProtocolAnthropic)
	require.True(t, ok)
	require.Equal(t, "hubway.cc", host)
	host, ok = a.CostRoute(APIProtocolResponses)
	require.False(t, ok)
	require.Equal(t, "hubway.cc.example", host)
	_, ok = a.CostRoute("")
	require.False(t, ok)
	urls[APIProtocolResponses] = "https://hubway.cc:1234/"
	_, ok = a.CostRoute(APIProtocolResponses)
	require.False(t, ok)
}
