package service

import (
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Bounded, process-local observations. No extra DB/Redis calls on the request path.
// An upstream account may serve many models with very different latency profiles.
const (
	modelTTFTMinSamples = 5
	modelTTFTWindow     = 30 * time.Minute
	modelTTFTCapacity   = 4096
)

type modelTTFTSample struct {
	last   time.Time
	recent [9]int
	count  int
	next   int
	median float64
}
type modelTTFTHistory struct {
	groups    map[int64]bool
	mu        sync.RWMutex
	lastSweep time.Time
	samples   map[openAIAccountModelKey]modelTTFTSample
}

func newModelTTFTHistory(raw string) *modelTTFTHistory {
	groups := make(map[int64]bool)
	for _, item := range strings.Split(raw, ",") {
		id, err := strconv.ParseInt(strings.TrimSpace(item), 10, 64)
		if err != nil || id <= 0 {
			return nil
		}
		groups[id] = true
	}
	return &modelTTFTHistory{groups: groups, samples: make(map[openAIAccountModelKey]modelTTFTSample)}
}

func (h *modelTTFTHistory) observe(id int64, model string, ms int, now time.Time) {
	key, ok := openAIAccountModelTransientKey(id, model)
	if !ok || ms <= 0 {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	point, exists := h.samples[key]
	if !exists && len(h.samples) >= modelTTFTCapacity {
		if now.Sub(h.lastSweep) < time.Minute {
			return
		}
		h.lastSweep = now
		// Drop expired entries. Keep hot keys under high model-name churn.
		for k, x := range h.samples {
			if now.Sub(x.last) >= modelTTFTWindow {
				delete(h.samples, k)
			}
		}
		if len(h.samples) >= modelTTFTCapacity {
			return
		}
	}
	if point.count == 0 || now.Sub(point.last) >= modelTTFTWindow {
		point = modelTTFTSample{}
	}
	point.last = now
	point.recent[point.next] = ms
	point.next = (point.next + 1) % len(point.recent)
	if point.count < len(point.recent) {
		point.count++
	}
	sorted := point.recent
	sort.Ints(sorted[:point.count])
	point.median = (float64(sorted[(point.count-1)/2]) + float64(sorted[point.count/2])) / 2
	h.samples[key] = point
}

// Use model history only for an unpinned load-balance choice with comparable
// observations. Never add, drop or reorder eligibility tiers, or replay a request.
func (h *modelTTFTHistory) apply(req OpenAIAccountScheduleRequest, pool []openAIAccountCandidateScore, now time.Time) {
	if req.GroupID == nil || !h.groups[*req.GroupID] || len(pool) < 2 || req.RequestedModel == "" ||
		req.StickyAccountID > 0 || req.StickyPreviousAccountID > 0 || req.PreviousResponseID != "" ||
		req.GuardianParentAccountID > 0 || req.PreserveStickyBinding || req.DisableStickyEscape || req.RequireCompact {
		return
	}
	type observation struct {
		index int
		mean  float64
	}
	var matches []observation
	for i, c := range pool {
		a := c.account
		if a == nil || !a.IsOpenAI() || a.Type != AccountTypeAPIKey {
			continue
		}
		model := ResolveOpenAIAccountUpstreamModelForRequest(a, req.RequestedModel, false)
		key, ok := openAIAccountModelTransientKey(a.ID, model)
		if !ok {
			continue
		}
		h.mu.RLock()
		sample := h.samples[key]
		h.mu.RUnlock()
		if sample.count >= modelTTFTMinSamples && now.Sub(sample.last) < modelTTFTWindow {
			// Retain the account-wide response to recent congestion. Median
			// prevents one unusually long generation dominating the model estimate.
			estimate := sample.median
			if c.hasTTFT {
				estimate = (estimate + c.ttft) / 2
			}
			matches = append(matches, observation{i, estimate})
		}
	}
	if len(matches) < 2 {
		return
	}
	for _, m := range matches {
		pool[m.index].ttft = m.mean
		pool[m.index].hasTTFT = true
	}
}
