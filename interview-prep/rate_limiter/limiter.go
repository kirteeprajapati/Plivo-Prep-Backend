// Package ratelimiter implements multiple rate limiting algorithms.
//
// INTERVIEW TIP: Plivo will likely ask about rate limiting because:
// 1. They deal with millions of API calls
// 2. They need to protect their infrastructure
// 3. They need to enforce customer usage limits
//
// Know these algorithms and when to use each:
// - Token Bucket: Allows bursts, smooth rate limiting
// - Sliding Window: More accurate than fixed window, prevents boundary issues
// - Fixed Window: Simple but has boundary problems
package ratelimiter

import (
	"errors"
	"sync"
	"time"
)

var (
	ErrRateLimited = errors.New("rate limit exceeded")
)

// RateLimiter interface for different algorithms
// INTERVIEW TIP: Use interfaces for flexibility
type RateLimiter interface {
	Allow(key string) bool
	AllowN(key string, n int) bool
	Reset(key string)
}

// ============================================================================
// TOKEN BUCKET ALGORITHM
// ============================================================================
// INTERVIEW TIP: Token bucket is ideal when you want to:
// - Allow controlled bursts of traffic
// - Have a smooth average rate
// - Example: Allow 10 req/sec sustained, but burst up to 50

// TokenBucket implements the token bucket algorithm
type TokenBucket struct {
	capacity   float64   // Maximum tokens (burst size)
	tokens     float64   // Current tokens
	refillRate float64   // Tokens per second
	lastRefill time.Time
	mu         sync.Mutex
}

// NewTokenBucket creates a token bucket
// capacity: maximum burst size
// rate: tokens added per second
func NewTokenBucket(capacity float64, rate float64) *TokenBucket {
	return &TokenBucket{
		capacity:   capacity,
		tokens:     capacity, // Start full
		refillRate: rate,
		lastRefill: time.Now(),
	}
}

// Allow checks if one token can be consumed
func (tb *TokenBucket) Allow() bool {
	return tb.AllowN(1)
}

// AllowN checks if n tokens can be consumed
func (tb *TokenBucket) AllowN(n int) bool {
	tb.mu.Lock()
	defer tb.mu.Unlock()

	tb.refill()

	if tb.tokens >= float64(n) {
		tb.tokens -= float64(n)
		return true
	}
	return false
}

// refill adds tokens based on elapsed time
func (tb *TokenBucket) refill() {
	now := time.Now()
	elapsed := now.Sub(tb.lastRefill).Seconds()

	// Add tokens based on time elapsed
	tb.tokens += elapsed * tb.refillRate

	// Cap at capacity
	if tb.tokens > tb.capacity {
		tb.tokens = tb.capacity
	}

	tb.lastRefill = now
}

// Remaining returns available tokens
func (tb *TokenBucket) Remaining() float64 {
	tb.mu.Lock()
	defer tb.mu.Unlock()
	tb.refill()
	return tb.tokens
}

// ============================================================================
// SLIDING WINDOW LOG ALGORITHM
// ============================================================================
// INTERVIEW TIP: Sliding window log is more accurate but uses more memory
// - Stores timestamp of each request
// - Counts requests in the sliding window
// - Ideal for: Precise rate limiting, security-sensitive endpoints

// SlidingWindowLog implements sliding window with request timestamps
type SlidingWindowLog struct {
	limit      int
	windowSize time.Duration
	requests   []time.Time // Timestamps of requests
	mu         sync.Mutex
}

// NewSlidingWindowLog creates a sliding window log limiter
func NewSlidingWindowLog(limit int, windowSize time.Duration) *SlidingWindowLog {
	return &SlidingWindowLog{
		limit:      limit,
		windowSize: windowSize,
		requests:   make([]time.Time, 0),
	}
}

// Allow checks if request is allowed
func (sw *SlidingWindowLog) Allow() bool {
	sw.mu.Lock()
	defer sw.mu.Unlock()

	now := time.Now()
	windowStart := now.Add(-sw.windowSize)

	// Remove old requests outside the window
	// INTERVIEW TIP: This is O(n) - could optimize with circular buffer
	validStart := 0
	for i, t := range sw.requests {
		if t.After(windowStart) {
			validStart = i
			break
		}
		if i == len(sw.requests)-1 {
			validStart = len(sw.requests) // All expired
		}
	}
	sw.requests = sw.requests[validStart:]

	// Check if under limit
	if len(sw.requests) < sw.limit {
		sw.requests = append(sw.requests, now)
		return true
	}
	return false
}

// Count returns current request count in window
func (sw *SlidingWindowLog) Count() int {
	sw.mu.Lock()
	defer sw.mu.Unlock()

	now := time.Now()
	windowStart := now.Add(-sw.windowSize)

	count := 0
	for _, t := range sw.requests {
		if t.After(windowStart) {
			count++
		}
	}
	return count
}

// ============================================================================
// SLIDING WINDOW COUNTER (OPTIMIZED)
// ============================================================================
// INTERVIEW TIP: This is the most common production algorithm
// - Combines fixed window simplicity with sliding window accuracy
// - Uses weighted average between current and previous window
// - Memory efficient: O(1) per key

// SlidingWindowCounter implements an efficient sliding window
type SlidingWindowCounter struct {
	limit        int
	windowSize   time.Duration
	prevCount    int
	currCount    int
	windowStart  time.Time
	mu           sync.Mutex
}

// NewSlidingWindowCounter creates a sliding window counter
func NewSlidingWindowCounter(limit int, windowSize time.Duration) *SlidingWindowCounter {
	return &SlidingWindowCounter{
		limit:       limit,
		windowSize:  windowSize,
		windowStart: time.Now().Truncate(windowSize),
	}
}

// Allow checks if request is allowed
func (sw *SlidingWindowCounter) Allow() bool {
	sw.mu.Lock()
	defer sw.mu.Unlock()

	now := time.Now()
	currentWindow := now.Truncate(sw.windowSize)

	// Check if we've moved to a new window
	if currentWindow.After(sw.windowStart) {
		windowsPassed := int(currentWindow.Sub(sw.windowStart) / sw.windowSize)
		if windowsPassed >= 2 {
			// More than one window passed, reset everything
			sw.prevCount = 0
			sw.currCount = 0
		} else {
			// Exactly one window passed
			sw.prevCount = sw.currCount
			sw.currCount = 0
		}
		sw.windowStart = currentWindow
	}

	// Calculate weighted count
	// INTERVIEW TIP: This is the clever part - weight by position in window
	elapsedInWindow := now.Sub(currentWindow)
	weight := float64(elapsedInWindow) / float64(sw.windowSize)

	// Weighted count: (1-weight)*prevCount + currCount
	weightedCount := float64(sw.prevCount)*(1-weight) + float64(sw.currCount)

	if weightedCount < float64(sw.limit) {
		sw.currCount++
		return true
	}
	return false
}

// ============================================================================
// MULTI-KEY RATE LIMITER
// ============================================================================
// INTERVIEW TIP: In production, you rate limit per customer/API key

// MultiKeyLimiter manages rate limiters per key (customer/API key)
type MultiKeyLimiter struct {
	limiters sync.Map // key -> *TokenBucket
	capacity float64
	rate     float64
}

// NewMultiKeyLimiter creates a limiter that tracks per-key limits
func NewMultiKeyLimiter(capacity, rate float64) *MultiKeyLimiter {
	return &MultiKeyLimiter{
		capacity: capacity,
		rate:     rate,
	}
}

// Allow checks if request from key is allowed
func (m *MultiKeyLimiter) Allow(key string) bool {
	return m.AllowN(key, 1)
}

// AllowN checks if n requests from key are allowed
func (m *MultiKeyLimiter) AllowN(key string, n int) bool {
	// Load or create bucket for this key
	value, _ := m.limiters.LoadOrStore(key, NewTokenBucket(m.capacity, m.rate))
	bucket := value.(*TokenBucket)
	return bucket.AllowN(n)
}

// Reset removes the limiter for a key
func (m *MultiKeyLimiter) Reset(key string) {
	m.limiters.Delete(key)
}

// SetCustomLimit sets a custom limit for a specific key (premium customers)
// INTERVIEW TIP: Show you understand business requirements
func (m *MultiKeyLimiter) SetCustomLimit(key string, capacity, rate float64) {
	m.limiters.Store(key, NewTokenBucket(capacity, rate))
}

