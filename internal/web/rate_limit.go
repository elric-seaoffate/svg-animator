package web

import (
	"fmt"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

const maxRateLimitBuckets = 4096

// APIRateLimiter provides a thread-safe per-client sliding-window request ceiling (Stage 25/29 security hardening).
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

	// Bounded memory: prune expired buckets first, then evict oldest if still at ceiling
	if len(rl.buckets) >= maxRateLimitBuckets {
		for k, ts := range rl.buckets {
			if len(ts) == 0 || ts[len(ts)-1].Before(cutoff) {
				delete(rl.buckets, k)
			}
		}
		if len(rl.buckets) >= maxRateLimitBuckets {
			var oldestKey string
			var oldestTime time.Time
			for k, ts := range rl.buckets {
				if k == clientKey {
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

// rateLimitClientKey keys strictly on peer IP address so attackers cannot
// bypass rate limits or exhaust memory with random Authorization headers.
func rateLimitClientKey(r *http.Request) string {
	host, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr))
	if err != nil || host == "" {
		host = strings.TrimSpace(r.RemoteAddr)
	}
	if host == "" {
		host = "unknown"
	}
	return "ip:" + host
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
