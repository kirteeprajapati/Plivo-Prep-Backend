package middleware

import (
	"fmt"
	"net/http"

	"github.com/beego/beego/v2/server/web/context"
	"github.com/plivo-prep/ratelimiter/limiter"
)

// ============================================================================
// RATE LIMIT MIDDLEWARE
// ============================================================================
//
// Middleware = Code that runs BEFORE every request
//
//   Request → [Rate Limit Check] → Controller → Response
//                    │
//                    ├─ Allowed? → Continue to controller
//                    └─ Rejected? → Return 429 immediately
//
// ============================================================================

// RateLimitMiddleware holds the rate limiter instance
type RateLimitMiddleware struct {
	limiter *limiter.RateLimiter
}

// NewRateLimitMiddleware creates middleware with given limiter
func NewRateLimitMiddleware(rl *limiter.RateLimiter) *RateLimitMiddleware {
	return &RateLimitMiddleware{limiter: rl}
}

// ============================================================================
// BEEGO FILTER (Sherlock style)
// ============================================================================
//
// Sherlock mein:
//   beego.InsertFilter("/api/*", beego.BeforeRouter, middleware.APIAuthorizationFilter)
//
// Same pattern:
//   beego.InsertFilter("/api/*", beego.BeforeRouter, rateLimitMiddleware.BeegoFilter)
//
// ============================================================================

// BeegoFilter is the Beego-compatible filter function
//
// Usage in main.go or router.go:
//
//	rl := limiter.NewRateLimiter(100, 10)
//	middleware := NewRateLimitMiddleware(rl)
//	beego.InsertFilter("/api/*", beego.BeforeRouter, middleware.BeegoFilter)
func (m *RateLimitMiddleware) BeegoFilter(ctx *context.Context) {
	// ┌─────────────────────────────────────────────────────────────────────┐
	// │ Step 1: Extract API Key from request                                │
	// │                                                                     │
	// │ Sherlock style:                                                     │
	// │   apiKey := ctx.Input.Header("X-Account-ApiKey")                    │
	// │                                                                     │
	// │ Other options:                                                      │
	// │   - Query param: ctx.Input.Query("api_key")                         │
	// │   - IP address:  ctx.Input.IP()                                     │
	// └─────────────────────────────────────────────────────────────────────┘

	apiKey := ctx.Input.Header("X-API-Key")

	// Fallback to IP if no API key (for public endpoints)
	if apiKey == "" {
		apiKey = ctx.Input.IP()
	}

	// ┌─────────────────────────────────────────────────────────────────────┐
	// │ Step 2: Check rate limit                                            │
	// └─────────────────────────────────────────────────────────────────────┘

	if !m.limiter.Allow(apiKey) {
		// ┌─────────────────────────────────────────────────────────────────┐
		// │ Step 3: Rate limit exceeded - Return 429                        │
		// │                                                                 │
		// │ Sherlock style: ctx.Output.SetStatus(http.StatusTooManyRequests)│
		// └─────────────────────────────────────────────────────────────────┘

		ctx.Output.SetStatus(http.StatusTooManyRequests)
		ctx.Output.Header("Content-Type", "application/json")
		ctx.Output.Header("X-RateLimit-Remaining", "0")
		ctx.Output.Header("Retry-After", "1") // Retry after 1 second

		ctx.Output.Body([]byte(`{
			"error": "rate_limit_exceeded",
			"message": "Too many requests. Please slow down.",
			"retry_after": 1
		}`))

		// Important: Stop further processing
		return
	}

	// ┌─────────────────────────────────────────────────────────────────────┐
	// │ Step 4: Allowed - Add rate limit headers (optional but nice)        │
	// └─────────────────────────────────────────────────────────────────────┘

	remaining := m.limiter.GetRemainingTokens(apiKey)
	ctx.Output.Header("X-RateLimit-Remaining", fmt.Sprintf("%.0f", remaining))

	// Request continues to controller
}

// ============================================================================
// NET/HTTP MIDDLEWARE (for comparison / if Beego not available)
// ============================================================================
//
// Usage:
//   handler := rateLimitMiddleware.WrapHandler(myHandler)
//   http.Handle("/api/", handler)
//
// ============================================================================

// WrapHandler wraps a standard http.Handler with rate limiting
func (m *RateLimitMiddleware) WrapHandler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Extract key (API key from header, fallback to IP)
		apiKey := r.Header.Get("X-API-Key")
		if apiKey == "" {
			apiKey = r.RemoteAddr
		}

		// Check rate limit
		if !m.limiter.Allow(apiKey) {
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("X-RateLimit-Remaining", "0")
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(http.StatusTooManyRequests)
			w.Write([]byte(`{"error": "rate_limit_exceeded", "message": "Too many requests"}`))
			return
		}

		// Add remaining tokens header
		remaining := m.limiter.GetRemainingTokens(apiKey)
		w.Header().Set("X-RateLimit-Remaining", fmt.Sprintf("%.0f", remaining))

		// Continue to next handler
		next.ServeHTTP(w, r)
	})
}

// WrapHandlerFunc wraps a standard http.HandlerFunc
func (m *RateLimitMiddleware) WrapHandlerFunc(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		m.WrapHandler(http.HandlerFunc(next)).ServeHTTP(w, r)
	}
}

// ============================================================================
// COMPARISON: BEEGO vs NET/HTTP
// ============================================================================
//
// ┌────────────────────────┬─────────────────────────────────────────────────┐
// │ BEEGO                  │ NET/HTTP                                        │
// ├────────────────────────┼─────────────────────────────────────────────────┤
// │ beego.InsertFilter()   │ WrapHandler() / middleware chain                │
// │ ctx.Input.Header()     │ r.Header.Get()                                  │
// │ ctx.Input.IP()         │ r.RemoteAddr                                    │
// │ ctx.Output.SetStatus() │ w.WriteHeader()                                 │
// │ ctx.Output.Body()      │ w.Write()                                       │
// │ ctx.Output.Header()    │ w.Header().Set()                                │
// └────────────────────────┴─────────────────────────────────────────────────┘
//
// ============================================================================
