package ratelimiter

import (
	"sync"
	"time"
)

// ============================================================================
// TOKEN BUCKET - Ek account ka bucket
// ============================================================================
//
// Token Bucket Algorithm:
//
//     ┌─────────────┐
//     │ ○ ○ ○ ○ ○ ○ │  ← Bucket (max 10 tokens)
//     │ ○ ○ ○ ○     │
//     └─────────────┘
//           ▲
//           │ Har second 10 tokens add hote hain (refill)
//
//   Request aaya:
//     Token available? → Le lo → ✅ Allowed
//     Token nahi hai?  → ❌ Rejected (429 Too Many Requests)
//
//   Parameters:
//     - Capacity: Max kitne tokens store ho sakte hain (burst limit)
//     - RefillRate: Har second kitne tokens add hote hain (sustained rate)
//
//   Example:
//     capacity = 100, refillRate = 10
//     Burst: 100 requests ek saath allowed
//     Sustained: 10 requests/second continuously
//

// TokenBucket - Ek account ka token bucket
type TokenBucket struct {
	tokens     float64   // Current tokens (float kyunki partial refill hota hai)
	capacity   float64   // Maximum tokens (bucket size)
	refillRate float64   // Tokens per second
	lastRefill time.Time // Last refill timestamp
	mu         sync.Mutex
}

// NewTokenBucket - Naya bucket banao
func NewTokenBucket(capacity, refillRate float64) *TokenBucket {
	return &TokenBucket{
		tokens:     capacity, // Start with full bucket
		capacity:   capacity,
		refillRate: refillRate,
		lastRefill: time.Now(),
	}
}

// ============================================================================
// TAKE - Bucket se ek token lo
// ============================================================================
//
// Flow:
//   1. Lock lo (thread safety ke liye)
//   2. Pehle refill karo (time ke hisaab se tokens add)
//   3. Token available hai? → Le lo, return true
//   4. Token nahi hai? → return false
//
// Thread Safety kyun zaroori?
//   Multiple goroutines ek saath Take() call kar sakti hain
//   Bina lock ke data race ho jayega
//

func (b *TokenBucket) Take() bool {
	b.mu.Lock()
	defer b.mu.Unlock()

	// Step 1: Pehle tokens refill karo
	b.refill()

	// Step 2: Token available hai?
	if b.tokens >= 1 {
		b.tokens--
		return true // ✅ Allowed
	}

	return false // ❌ Rate limited
}

// ============================================================================
// REFILL - Time ke hisaab se tokens add karo
// ============================================================================
//
// Formula:
//   elapsed = current_time - last_refill_time
//   tokens_to_add = elapsed_seconds * refill_rate
//   new_tokens = min(current_tokens + tokens_to_add, capacity)
//
// Example:
//   Last refill: 10:00:00
//   Current time: 10:00:05 (5 seconds baad)
//   Refill rate: 10 tokens/second
//   Tokens to add: 5 * 10 = 50 tokens
//
// Note: Yeh method private hai (lowercase 'r')
//       Sirf Take() ke andar se call hota hai
//       Lock already liya hua hota hai
//

func (b *TokenBucket) refill() {
	now := time.Now()

	// Kitna time guzar gaya last refill ke baad
	elapsed := now.Sub(b.lastRefill).Seconds()

	// Tokens add karo
	b.tokens += elapsed * b.refillRate

	// Capacity se zyada nahi ho sakta (overflow protection)
	if b.tokens > b.capacity {
		b.tokens = b.capacity
	}

	// Last refill time update karo
	b.lastRefill = now
}

// ============================================================================
// HELPER METHODS
// ============================================================================

// GetTokens - Current tokens dekho (debugging/monitoring ke liye)
func (b *TokenBucket) GetTokens() float64 {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.refill() // Fresh value ke liye pehle refill karo
	return b.tokens
}

// GetCapacity - Bucket ki capacity
func (b *TokenBucket) GetCapacity() float64 {
	return b.capacity
}

// GetRefillRate - Refill rate
func (b *TokenBucket) GetRefillRate() float64 {
	return b.refillRate
}
