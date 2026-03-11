package limiter

import (
	"sync"
	"time"
)

// ============================================================================
// TOKEN BUCKET ALGORITHM
// ============================================================================
//
// Real-life analogy: Paani ki Bucket
//
//   ┌─────────────┐
//   │ ● ● ● ● ● ● │  ← Tokens (max = capacity)
//   │ ● ● ● ●     │
//   └─────────────┘
//         ↑
//   Refill: +N tokens per second
//
// Request aaya → Token use karo → Allow
// Tokens = 0?  → Reject (429 Too Many Requests)
//
// ============================================================================

// TokenBucket implements the token bucket rate limiting algorithm
type TokenBucket struct {
	capacity   float64       // Maximum tokens bucket can hold
	tokens     float64       // Current available tokens
	refillRate float64       // Tokens added per second
	lastRefill time.Time     // Last time we refilled
	mu         sync.Mutex    // Thread-safe access
}

// NewTokenBucket creates a new token bucket
//
// Parameters:
//   - capacity: Maximum burst size (e.g., 10 = allow 10 requests at once)
//   - refillRate: Sustained rate (e.g., 2 = 2 requests/second long-term)
//
// Example:
//   bucket := NewTokenBucket(10, 2)
//   // Allows burst of 10 requests, then 2 requests/second sustained
func NewTokenBucket(capacity, refillRate float64) *TokenBucket {
	return &TokenBucket{
		capacity:   capacity,
		tokens:     capacity,    // Start with full bucket
		refillRate: refillRate,
		lastRefill: time.Now(),
	}
}

// Allow checks if a request should be allowed
//
// Returns:
//   - true:  Request allowed (token consumed)
//   - false: Request rejected (no tokens available)
//
// Thread-safe: Multiple goroutines can call this concurrently
func (tb *TokenBucket) Allow() bool {
	tb.mu.Lock()
	defer tb.mu.Unlock()

	// Step 1: Refill tokens based on time elapsed
	tb.refill()

	// Step 2: Check if we have tokens
	if tb.tokens >= 1 {
		tb.tokens--    // Consume 1 token
		return true    // Request allowed
	}

	return false       // No tokens, request rejected
}

// refill adds tokens based on time elapsed since last refill
//
// Formula: newTokens = timeSinceLastRefill * refillRate
//
// Example:
//   refillRate = 2 tokens/second
//   timeSinceLastRefill = 0.5 seconds
//   newTokens = 0.5 * 2 = 1 token
func (tb *TokenBucket) refill() {
	now := time.Now()
	elapsed := now.Sub(tb.lastRefill).Seconds()

	// Calculate new tokens
	// elapsed (seconds) * refillRate (tokens/second) = tokens to add
	newTokens := elapsed * tb.refillRate

	// Add tokens but don't exceed capacity
	tb.tokens = tb.tokens + newTokens
	if tb.tokens > tb.capacity {
		tb.tokens = tb.capacity
	}

	tb.lastRefill = now
}

// GetTokens returns current token count (for debugging/monitoring)
func (tb *TokenBucket) GetTokens() float64 {
	tb.mu.Lock()
	defer tb.mu.Unlock()
	tb.refill()
	return tb.tokens
}

// ============================================================================
// INTERVIEW TIPS
// ============================================================================
//
// Q: Why float64 for tokens?
// A: Allows fractional tokens. If refillRate=0.5, we add 0.5 tokens/second.
//    After 2 seconds, we have 1 full token.
//
// Q: Why refill on-demand instead of background goroutine?
// A: Simpler, no goroutine management. Works perfectly for most cases.
//    Background refill useful for very high-precision requirements.
//
// Q: What's the difference between capacity and refillRate?
// A: capacity = burst size (short-term spike allowed)
//    refillRate = sustained rate (long-term average)
//
//    Example: capacity=100, refillRate=10
//    - Can handle burst of 100 requests instantly
//    - But long-term average is 10 requests/second
//
// Q: Is this thread-safe?
// A: Yes! sync.Mutex ensures only one goroutine modifies tokens at a time.
//
// ============================================================================
