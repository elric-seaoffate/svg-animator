package web

import (
	"fmt"
	"net/http"
	"sync"
	"time"
)

const maxRateLimitBuckets = 4096

// APIRateLimiter provides a thread-safe per-client sliding-window request ceiling (Stage 25/29 security hardening).
type APIRateLimiter struct {
	mu         sync.Mutex
	maxReq     int
	window     time.Duration
	maxBuckets int
	isPinKey   func(string) bool
	buckets    map[string][]time.Time
}

// NewAPIRateLimiter constructs a rate limiter permitting maxReq requests per window per client key.
func NewAPIRateLimiter(maxReq int, window time.Duration) *APIRateLimiter {
	if maxReq <= 0 {
		maxReq = 300
	}
	if window <= 0 {
		window = time.Minute
	}
	return &APIRateLimiter{
		maxReq:     maxReq,
		window:     window,
		maxBuckets: maxRateLimitBuckets,
		buckets:    make(map[string][]time.Time),
	}
}

// Allow checks whether clientKey may perform a request now, returning (allowed, retryAfterSeconds).
func (rl *APIRateLimiter) Allow(clientKey string) (bool, int) {
	if rl == nil {
		return true, 0
	}
	now := time.Now()
	cutoff := now.Add(-rl.window)

	rl.mu.Lock()
	defer rl.mu.Unlock()

	maxB := rl.maxBuckets
	if maxB <= 0 {
		maxB = maxRateLimitBuckets
	}
	// Bounded memory: prune expired buckets first, then evict oldest unpinned bucket if still at ceiling
	if len(rl.buckets) >= maxB {
		for k, ts := range rl.buckets {
			if len(ts) == 0 || ts[len(ts)-1].Before(cutoff) {
				delete(rl.buckets, k)
			}
		}
		if len(rl.buckets) >= maxB {
			var oldestKey string
			var oldestTime time.Time
			for k, ts := range rl.buckets {
				if k == clientKey || (rl.isPinKey != nil && rl.isPinKey(k)) {
					continue
				}
				var last time.Time
				if len(ts) > 0 {
					last = ts[len(ts)-1]
				}
				if oldestKey == "" || last.Before(oldestTime) {
					oldestKey = k
					oldestTime = last
				}
			}
			if oldestKey != "" {
				delete(rl.buckets, oldestKey)
			} else if _, exists := rl.buckets[clientKey]; !exists {
				// ADV-B-03: All buckets are pinned and map is at capacity; fail closed to bound memory and lock CPU.
				waitSec := int(rl.window.Seconds())
				if waitSec < 1 {
					waitSec = 1
				}
				return false, waitSec
			}
		}
	}

	hist := rl.buckets[clientKey]
	kept := hist[:0]
	for _, t := range hist {
		if t.After(cutoff) {
			kept = append(kept, t)
		}
	}
	if len(kept) >= rl.maxReq {
		rl.buckets[clientKey] = kept
		waitSec := int(rl.window.Seconds() - now.Sub(kept[0]).Seconds())
		if waitSec < 1 {
			waitSec = 1
		}
		return false, waitSec
	}
	kept = append(kept, now)
	rl.buckets[clientKey] = kept
	return true, 0
}

// rateLimitClientKey keys on validated forwarded client IP only when arriving
// via an explicitly configured trusted_proxies peer without conflicting headers;
// otherwise it uses the direct socket peer IP so attackers cannot spoof headers
// to evade rate limits.
func rateLimitClientKey(r *http.Request) string {
	return "ip:" + effectiveClientIPForRateLimit(r)
}

func (rl *APIRateLimiter) enforceKey(w http.ResponseWriter, key string) bool {
	ok, retryAfter := rl.Allow(key)
	if !ok {
		w.Header().Set("Retry-After", fmt.Sprintf("%d", retryAfter))
		writeWFError(w, http.StatusTooManyRequests, "RATE_LIMITED", fmt.Sprintf("Too many API requests; retry after %ds", retryAfter))
		return false
	}
	return true
}

func (rl *APIRateLimiter) enforceHTTP(w http.ResponseWriter, r *http.Request) bool {
	return rl.enforceKey(w, rateLimitClientKey(r))
}
