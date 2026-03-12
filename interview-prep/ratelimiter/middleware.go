package ratelimiter

import (
	"fmt"
	"net/http"
	"strings"
)

// ============================================================================
// HTTP MIDDLEWARE - API ke saath rate limiting
// ============================================================================
//
// Middleware kya hai?
//
//   ┌─────────────────────────────────────────────────────────────────────┐
//   │  HTTP Request                                                       │
//   │      │                                                              │
//   │      ▼                                                              │
//   │  ┌─────────────────┐                                                │
//   │  │   MIDDLEWARE    │  ← Rate limit check                            │
//   │  │                 │                                                │
//   │  │  Allowed?       │                                                │
//   │  │  ├── YES ───────┼──► Handler (actual API logic)                  │
//   │  │  └── NO ────────┼──► 429 Too Many Requests                       │
//   │  └─────────────────┘                                                │
//   │                                                                      │
//   └─────────────────────────────────────────────────────────────────────┘
//
// Usage:
//   limiter := NewRateLimiter(100, 10)
//   handler := RateLimitMiddleware(limiter, myHandler)
//   http.Handle("/api/sms", handler)
//

// RateLimitMiddleware - Rate limiting middleware
//
// Parameters:
//   limiter - RateLimiter instance
//   next    - Actual handler (aage bhejne ke liye)
//
// Returns:
//   http.Handler - Wrapped handler
//
func RateLimitMiddleware(limiter *RateLimiter, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Step 1: Account ID extract karo
		accountID := extractAccountID(r)

		if accountID == "" {
			// No API key = Unauthorized
			http.Error(w, "Missing API key", http.StatusUnauthorized)
			return
		}

		// Step 2: Rate limit check karo
		if !limiter.Allow(accountID) {
			// ❌ Rate limited!
			handleRateLimited(w, limiter, accountID)
			return
		}

		// ✅ Allowed - Response headers add karo
		addRateLimitHeaders(w, limiter, accountID)

		// Step 3: Actual handler ko bhejo
		next.ServeHTTP(w, r)
	})
}

// ============================================================================
// EXTRACT ACCOUNT ID - Request se account identify karo
// ============================================================================
//
// Multiple ways to identify account:
//   1. Authorization header: "Bearer account_123"
//   2. X-API-Key header: "account_123"
//   3. Query parameter: "?api_key=account_123"
//
// Production mein:
//   - API key se database lookup karke account ID nikalo
//   - JWT token decode karke account ID nikalo
//

func extractAccountID(r *http.Request) string {
	// Option 1: Authorization header
	// Format: "Bearer <api_key>"
	auth := r.Header.Get("Authorization")
	if strings.HasPrefix(auth, "Bearer ") {
		return strings.TrimPrefix(auth, "Bearer ")
	}

	// Option 2: X-API-Key header
	if apiKey := r.Header.Get("X-API-Key"); apiKey != "" {
		return apiKey
	}

	// Option 3: Query parameter
	if apiKey := r.URL.Query().Get("api_key"); apiKey != "" {
		return apiKey
	}

	return ""
}

// ============================================================================
// HANDLE RATE LIMITED - 429 response bhejo
// ============================================================================
//
// Response Headers (standard practice):
//   X-RateLimit-Limit: Total allowed requests
//   X-RateLimit-Remaining: Remaining requests
//   X-RateLimit-Reset: When limit resets (Unix timestamp)
//   Retry-After: Seconds to wait before retry
//

func handleRateLimited(w http.ResponseWriter, limiter *RateLimiter, accountID string) {
	stats := limiter.GetStats(accountID)

	// Rate limit headers
	w.Header().Set("X-RateLimit-Limit", fmt.Sprintf("%.0f", stats["capacity"]))
	w.Header().Set("X-RateLimit-Remaining", "0")
	w.Header().Set("Retry-After", "1") // 1 second baad try karo

	// Content type for JSON error
	w.Header().Set("Content-Type", "application/json")

	// 429 Too Many Requests
	w.WriteHeader(http.StatusTooManyRequests)

	// Error response body
	w.Write([]byte(`{"error": "rate_limit_exceeded", "message": "Too many requests, please slow down"}`))
}

// ============================================================================
// ADD RATE LIMIT HEADERS - Success response mein headers add karo
// ============================================================================
//
// Client ko pata chale ki kitni requests bachi hain
// Toh wo apne aap slow down kar sakta hai
//

func addRateLimitHeaders(w http.ResponseWriter, limiter *RateLimiter, accountID string) {
	stats := limiter.GetStats(accountID)

	w.Header().Set("X-RateLimit-Limit", fmt.Sprintf("%.0f", stats["capacity"]))
	w.Header().Set("X-RateLimit-Remaining", fmt.Sprintf("%.0f", stats["tokens"]))
}

// ============================================================================
// RATE LIMIT MIDDLEWARE FUNCTION - Alternative style
// ============================================================================
//
// Agar tum chi router use kar rahe ho (like chi, gorilla mux)
// Toh function style middleware useful hai
//
// Usage with chi router:
//   r := chi.NewRouter()
//   r.Use(RateLimitFunc(limiter))
//   r.Get("/api/sms", smsHandler)
//

func RateLimitFunc(limiter *RateLimiter) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return RateLimitMiddleware(limiter, next)
	}
}

// ============================================================================
// IP-BASED RATE LIMITING - Account nahi hai toh IP se limit karo
// ============================================================================
//
// Use Case:
//   - Public endpoints (no auth required)
//   - Brute force protection
//   - DDoS mitigation
//

// IPRateLimitMiddleware - IP address based rate limiting
func IPRateLimitMiddleware(limiter *RateLimiter, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// IP address nikalo
		ip := extractIP(r)

		// Rate limit check
		if !limiter.Allow(ip) {
			handleRateLimited(w, limiter, ip)
			return
		}

		addRateLimitHeaders(w, limiter, ip)
		next.ServeHTTP(w, r)
	})
}

// extractIP - Client ka IP address nikalo
func extractIP(r *http.Request) string {
	// Check X-Forwarded-For header (load balancer ke peeche ho toh)
	xff := r.Header.Get("X-Forwarded-For")
	if xff != "" {
		// Multiple IPs ho sakte hain, pehla wala client ka hai
		ips := strings.Split(xff, ",")
		return strings.TrimSpace(ips[0])
	}

	// Check X-Real-IP header (nginx)
	if xri := r.Header.Get("X-Real-IP"); xri != "" {
		return xri
	}

	// Direct connection se IP nikalo
	// Format: "192.168.1.1:12345"
	ip := r.RemoteAddr
	if colonIndex := strings.LastIndex(ip, ":"); colonIndex != -1 {
		ip = ip[:colonIndex]
	}

	return ip
}
