package limiter

import (
	"sync"
)

// ============================================================================
// PER-ACCOUNT RATE LIMITER
// ============================================================================
//
// Problem: Plivo has thousands of customers, each needs own limit
//
//   Customer A (API Key: abc123) → 100 req/sec
//   Customer B (API Key: xyz789) → 50 req/sec
//   Customer C (API Key: def456) → 200 req/sec (premium plan)
//
// Solution: Map of API Key → TokenBucket
//
//   ┌─────────────────────────────────────────────────────────┐
//   │  RateLimiter                                            │
//   │  ┌─────────────────────────────────────────────────┐    │
//   │  │  buckets (sync.Map)                              │    │
//   │  │                                                  │    │
//   │  │  "abc123" → TokenBucket{capacity:100, rate:10}  │    │
//   │  │  "xyz789" → TokenBucket{capacity:50, rate:5}    │    │
//   │  │  "def456" → TokenBucket{capacity:200, rate:20}  │    │
//   │  └─────────────────────────────────────────────────┘    │
//   └─────────────────────────────────────────────────────────┘
//
// ============================================================================

// RateLimiter manages rate limits for multiple accounts/API keys
type RateLimiter struct {
	buckets    sync.Map  // map[string]*TokenBucket (thread-safe)

	// Default limits for new accounts
	defaultCapacity   float64
	defaultRefillRate float64
}

// NewRateLimiter creates a new rate limiter with default limits
//
// Parameters:
//   - defaultCapacity: Default burst size for new accounts
//   - defaultRefillRate: Default sustained rate for new accounts
//
// Example:
//   limiter := NewRateLimiter(100, 10)
//   // New accounts get: 100 burst, 10 req/sec sustained
func NewRateLimiter(defaultCapacity, defaultRefillRate float64) *RateLimiter {
	return &RateLimiter{
		defaultCapacity:   defaultCapacity,
		defaultRefillRate: defaultRefillRate,
	}
}

// Allow checks if request from given key should be allowed
//
// Parameters:
//   - key: Unique identifier (API key, user ID, IP address, etc.)
//
// Returns:
//   - true:  Request allowed
//   - false: Rate limit exceeded
//
// Note: Creates new bucket automatically if key not seen before
func (rl *RateLimiter) Allow(key string) bool {
	bucket := rl.getOrCreateBucket(key)
	return bucket.Allow()
}

// getOrCreateBucket returns existing bucket or creates new one
//
// Thread-safe: Uses sync.Map for concurrent access
func (rl *RateLimiter) getOrCreateBucket(key string) *TokenBucket {
	// Try to load existing bucket
	if value, exists := rl.buckets.Load(key); exists {
		return value.(*TokenBucket)
	}

	// Create new bucket with default limits
	newBucket := NewTokenBucket(rl.defaultCapacity, rl.defaultRefillRate)

	// Store it (LoadOrStore handles race condition)
	// If another goroutine created bucket between Load and Store,
	// LoadOrStore returns the existing one
	actual, _ := rl.buckets.LoadOrStore(key, newBucket)
	return actual.(*TokenBucket)
}

// SetCustomLimit sets custom rate limit for specific account
//
// Use case: Premium customers get higher limits
//
// Example:
//   limiter.SetCustomLimit("premium_customer_123", 1000, 100)
func (rl *RateLimiter) SetCustomLimit(key string, capacity, refillRate float64) {
	bucket := NewTokenBucket(capacity, refillRate)
	rl.buckets.Store(key, bucket)
}

// GetRemainingTokens returns available tokens for debugging
func (rl *RateLimiter) GetRemainingTokens(key string) float64 {
	if value, exists := rl.buckets.Load(key); exists {
		return value.(*TokenBucket).GetTokens()
	}
	return rl.defaultCapacity // Not created yet, would have full capacity
}

// RemoveKey removes a key's bucket (cleanup for deleted accounts)
func (rl *RateLimiter) RemoveKey(key string) {
	rl.buckets.Delete(key)
}

// ============================================================================
// USAGE EXAMPLE
// ============================================================================
//
//   // Create limiter: 100 burst, 10 req/sec
//   limiter := NewRateLimiter(100, 10)
//
//   // Check if request allowed
//   apiKey := "customer_abc123"
//   if limiter.Allow(apiKey) {
//       // Process request
//   } else {
//       // Return 429 Too Many Requests
//   }
//
//   // Premium customer gets higher limit
//   limiter.SetCustomLimit("premium_xyz", 1000, 100)
//
// ============================================================================
