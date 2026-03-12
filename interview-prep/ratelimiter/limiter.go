package ratelimiter

import (
	"sync"
)

// ============================================================================
// RATE LIMITER - Multiple accounts ke buckets manage karta hai
// ============================================================================
//
// Architecture:
//
//   ┌─────────────────────────────────────────────────────────────────────┐
//   │                        RATE LIMITER                                 │
//   │                                                                      │
//   │   buckets map:                                                       │
//   │   ┌────────────────┬─────────────────────────────────────────────┐  │
//   │   │  account_123   │  → TokenBucket{capacity:100, rate:10}       │  │
//   │   │  account_456   │  → TokenBucket{capacity:100, rate:10}       │  │
//   │   │  premium_789   │  → TokenBucket{capacity:1000, rate:100}     │  │
//   │   └────────────────┴─────────────────────────────────────────────┘  │
//   │                                                                      │
//   │   Allow("account_123") → bucket dhundho → bucket.Take()             │
//   │                                                                      │
//   └─────────────────────────────────────────────────────────────────────┘
//
// Use Case:
//   - Har customer ka apna bucket hai
//   - Premium customers ko zyada limit mil sakti hai
//   - New account aaye toh default bucket ban jaye
//

// RateLimiter - Multiple accounts ke rate limiting
type RateLimiter struct {
	buckets map[string]*TokenBucket // accountID → bucket
	mu      sync.RWMutex            // Map access ke liye lock

	// Default settings (new accounts ke liye)
	defaultCapacity   float64
	defaultRefillRate float64
}

// NewRateLimiter - Naya rate limiter banao
//
// Parameters:
//   capacity = 100   → Ek account max 100 burst requests kar sakta hai
//   refillRate = 10  → Har second 10 tokens milte hain
//
// Example:
//   limiter := NewRateLimiter(100, 10)
//   // Burst: 100 requests ek saath
//   // Sustained: 10 requests/second
//
func NewRateLimiter(capacity, refillRate float64) *RateLimiter {
	return &RateLimiter{
		buckets:           make(map[string]*TokenBucket),
		defaultCapacity:   capacity,
		defaultRefillRate: refillRate,
	}
}

// ============================================================================
// ALLOW - Check karo request allowed hai ya nahi
// ============================================================================
//
// Flow:
//   1. Account ka bucket dhundho (ya naya banao)
//   2. bucket.Take() call karo
//   3. Token mila → true (allowed)
//   4. Token nahi mila → false (rate limited)
//
// Usage:
//   if limiter.Allow("account_123") {
//       // ✅ Process request
//       sendSMS(...)
//   } else {
//       // ❌ Return 429 Too Many Requests
//       return errors.New("rate limit exceeded")
//   }
//

func (r *RateLimiter) Allow(accountID string) bool {
	bucket := r.getBucket(accountID)
	return bucket.Take()
}

// ============================================================================
// GET BUCKET - Account ka bucket lo (ya naya banao)
// ============================================================================
//
// Two-phase locking pattern:
//   Phase 1: RLock (read lock) se check karo bucket exist karta hai
//   Phase 2: Nahi hai toh Lock (write lock) leke banao
//
// Kyun do phases?
//   - Read lock multiple goroutines le sakti hain (fast)
//   - Write lock sirf ek goroutine le sakti hai (slow)
//   - Mostly bucket exist karega, toh read lock se kaam chal jayega
//
// Double-check pattern:
//   Write lock lene ke baad dobara check karo
//   Kyunki koi aur goroutine ne bana diya ho tab tak
//

func (r *RateLimiter) getBucket(accountID string) *TokenBucket {
	// Phase 1: Read lock se check karo (fast path)
	r.mu.RLock()
	bucket, exists := r.buckets[accountID]
	r.mu.RUnlock()

	if exists {
		return bucket
	}

	// Phase 2: Write lock leke banao (slow path)
	r.mu.Lock()
	defer r.mu.Unlock()

	// Double-check: Koi aur ne bana diya ho
	if bucket, exists = r.buckets[accountID]; exists {
		return bucket
	}

	// Naya bucket banao with default settings
	bucket = NewTokenBucket(r.defaultCapacity, r.defaultRefillRate)
	r.buckets[accountID] = bucket

	return bucket
}

// ============================================================================
// SET LIMIT - Account ka custom limit set karo
// ============================================================================
//
// Use Case:
//   - Free tier: 10 requests/second
//   - Pro tier: 100 requests/second
//   - Enterprise: 1000 requests/second
//
// Example:
//   limiter.SetLimit("enterprise_account", 1000, 100)
//

func (r *RateLimiter) SetLimit(accountID string, capacity, refillRate float64) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.buckets[accountID] = NewTokenBucket(capacity, refillRate)
}

// ============================================================================
// HELPER METHODS
// ============================================================================

// GetTokens - Account ke current tokens (monitoring ke liye)
func (r *RateLimiter) GetTokens(accountID string) float64 {
	bucket := r.getBucket(accountID)
	return bucket.GetTokens()
}

// GetStats - Account ki stats
func (r *RateLimiter) GetStats(accountID string) map[string]float64 {
	bucket := r.getBucket(accountID)
	return map[string]float64{
		"tokens":      bucket.GetTokens(),
		"capacity":    bucket.GetCapacity(),
		"refill_rate": bucket.GetRefillRate(),
	}
}

// RemoveBucket - Account ka bucket delete karo (cleanup ke liye)
func (r *RateLimiter) RemoveBucket(accountID string) {
	r.mu.Lock()
	defer r.mu.Unlock()

	delete(r.buckets, accountID)
}

// BucketCount - Total buckets (monitoring ke liye)
func (r *RateLimiter) BucketCount() int {
	r.mu.RLock()
	defer r.mu.RUnlock()

	return len(r.buckets)
}
