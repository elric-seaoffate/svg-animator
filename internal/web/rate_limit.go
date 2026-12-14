package web

import (
	"fmt"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

// APIRateLimiter provides a thread-safe per-client sliding-window request ceiling (Stage 25 security hardening).
type APIRateLimiter struct {
	mu      sync.Mutex
	maxReq  int
	window  time.Duration
	buckets map[string][]time.Time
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
		maxReq:  maxReq,
		window:  window,
		buckets: make(map[string][]time.Time),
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

	// Opportunistic stale bucket pruning to bound memory usage
	if len(rl.buckets) > 1024 {
		for k, ts := range rl.buckets {
			if len(ts) == 0 || ts[len(ts)-1].Before(cutoff) {
				delete(rl.buckets, k)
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

func rateLimitClientKey(r *http.Request) string {
	if auth := strings.TrimSpace(r.Header.Get("Authorization")); auth != "" {
		// Group by prefix of auth header (avoid storing plaintext secrets in memory map keys)
		if len(auth) > 18 {
			return "tok:" + auth[:18]
		}
		return "tok:" + auth
	}
	host, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr))
	if err != nil || host == "" {
		host = strings.TrimSpace(r.RemoteAddr)
	}
	return "ip:" + host
}

func (rl *APIRateLimiter) enforceHTTP(w http.ResponseWriter, r *http.Request) bool {
	ok, retryAfter := rl.Allow(rateLimitClientKey(r))
	if !ok {
		w.Header().Set("Retry-After", fmt.Sprintf("%d", retryAfter))
		writeWFError(w, http.StatusTooManyRequests, "RATE_LIMITED", fmt.Sprintf("Too many API requests; retry after %ds", retryAfter))
		return false
	}
	return true
}
