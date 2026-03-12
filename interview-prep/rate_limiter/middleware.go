package ratelimiter

import (
	"net/http"
	"strconv"
)

// INTERVIEW TIP: Show how rate limiting integrates with HTTP

// RateLimitMiddleware creates HTTP middleware for rate limiting
func RateLimitMiddleware(limiter *MultiKeyLimiter, keyExtractor func(*http.Request) string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			key := keyExtractor(r)

			if !limiter.Allow(key) {
				// INTERVIEW TIP: Include helpful headers
				w.Header().Set("Retry-After", "1")
				w.Header().Set("X-RateLimit-Remaining", "0")
				http.Error(w, "Rate limit exceeded", http.StatusTooManyRequests)
				return
			}

			// Add rate limit info to response headers
			// INTERVIEW TIP: This helps API consumers understand their limits
			w.Header().Set("X-RateLimit-Limit", strconv.FormatFloat(limiter.capacity, 'f', 0, 64))

			next.ServeHTTP(w, r)
		})
	}
}

// APIKeyExtractor extracts API key from header
func APIKeyExtractor(r *http.Request) string {
	key := r.Header.Get("X-API-Key")
	if key == "" {
		// Fallback to IP-based limiting
		return r.RemoteAddr
	}
	return key
}

// AccountIDExtractor extracts account ID from header (Plivo pattern)
func AccountIDExtractor(r *http.Request) string {
	return r.Header.Get("X-Account-ID")
}
