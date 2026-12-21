package service

import (
	"context"

	"github.com/stretchr/testify/require"
	"sync"
	"testing"
	"time"
)

func TestModelTTFTScoring(t *testing.T) {
	for _, raw := range []string{"", "0", "2,invalid", "-1"} {
		require.Nil(t, newModelTTFTHistory(raw))
	}
	h := newModelTTFTHistory("10, 46")
	now := time.Now()
	id := int64(10)
	req := OpenAIAccountScheduleRequest{GroupID: &id, RequestedModel: "alias"}
	pool := []openAIAccountCandidateScore{}
	for _, i := range []int64{1, 2} {
		a := &Account{ID: i, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Credentials: map[string]any{"model_mapping": map[string]any{"alias": "gpt-6.2-sol"}}}
		pool = append(pool, openAIAccountCandidateScore{account: a, ttft: 8000, hasTTFT: true})
		for j := 0; j < 4; j++ {
			h.observe(i, "gpt-6.2-sol", int(i)*5000, now)
		}
		h.observe(i, "gpt-6.3-astra", 1000, now)
	}
	h.observe(1, "gpt-6.2-sol", 5000, now)
	h.apply(req, pool, now)
	require.Equal(t, 8000., pool[0].ttft)
	h.observe(2, "gpt-6.2-sol", 10000, now)
	id = 56
	h.apply(req, pool, now)
	require.Equal(t, 8000., pool[0].ttft)
	id = 10
	req.StickyAccountID = 1
	h.apply(req, pool, now)
	require.Equal(t, 8000., pool[0].ttft)
	req.StickyAccountID = 0
	h.apply(req, pool, now.Add(modelTTFTWindow))
	require.Equal(t, 8000., pool[0].ttft)
	h.apply(req, pool, now)
	require.Equal(t, 6500., pool[0].ttft)
	require.Equal(t, 9000., pool[1].ttft)
}

func TestModelTTFTBoundAndConcurrentUpdates(t *testing.T) {
	h := newModelTTFTHistory("10")
	now := time.Now()
	var wg sync.WaitGroup
	for i := 1; i <= 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 1; j <= modelTTFTCapacity+1; j++ {
				h.observe(int64(j), "test", 1500, now)
			}
		}()
	}
	wg.Wait()
	require.Len(t, h.samples, modelTTFTCapacity)
	h.observe(9000, "test", 1000, now.Add(time.Hour))
	require.Len(t, h.samples, 1)
}

func TestModelTTFTLoadPlan(t *testing.T) {
	id := int64(10)
	req := OpenAIAccountScheduleRequest{GroupID: &id, RequestedModel: "gpt-6.3-astra"}
	s := &defaultOpenAIAccountScheduler{service: &OpenAIGatewayService{}, stats: newOpenAIAccountRuntimeStats()}
	h := newModelTTFTHistory("10")
	var accounts []*Account
	for i := int64(1); i <= 2; i++ {
		accounts = append(accounts, &Account{ID: i, Type: AccountTypeAPIKey, Platform: PlatformOpenAI})
		for _, model := range []string{"gpt-6.3-astra", "gpt-6.2-sol"} {
			ms := 3000
			if (model == req.RequestedModel) == (i == 1) {
				ms = 30000
			}
			for j := 0; j < 12; j++ {
				s.ReportResult(i, true, &ms)
				h.observe(i, model, ms, time.Now())
			}
		}
	}
	before := s.buildOpenAIAccountLoadPlan(context.Background(), req, accounts, nil)
	s.modelTTFT = h
	after := s.buildOpenAIAccountLoadPlan(context.Background(), req, accounts, nil)
	require.Greater(t, before.candidates[0].score, before.candidates[1].score)
	require.Less(t, after.candidates[0].score, after.candidates[1].score)
	require.Len(t, after.candidates, 2)
	t.Logf("mixed accounts slow/fast scores %.2f/%.2f -> %.2f/%.2f", before.candidates[0].score, before.candidates[1].score, after.candidates[0].score, after.candidates[1].score)
}

func TestModelTTFTMedianWindow(t *testing.T) {
	h := newModelTTFTHistory("46")
	key, _ := openAIAccountModelTransientKey(3, "m")
	now := time.Now()
	for _, ms := range []int{100, 200, 300, 400, 500, 600, 700, 800, 120000} {
		h.observe(3, "m", ms, now)
	}
	require.Equal(t, 500., h.samples[key].median)
	h.observe(3, "m", 900, now)
	require.Equal(t, 600., h.samples[key].median)
	h.observe(3, "m", 40, now.Add(modelTTFTWindow))
	h.observe(3, "m", 41, now.Add(modelTTFTWindow))
	require.Equal(t, 40.5, h.samples[key].median)
	require.Equal(t, 2, h.samples[key].count)
}
