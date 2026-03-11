# Rate Limiter - Complete Learning Guide

> Flight mein padhne ke liye complete documentation
Build Queue based Job scheduler, handle backpressure. this was asked previously by Plivo
---

## Project Overview

```
┌─────────────────────────────────────────────────────────────────┐
│                    RATE LIMITER SYSTEM                          │
│                                                                 │
│   API abuse se protection - Plivo/Twilio jaisi companies       │
│   use karti hain apne APIs protect karne ke liye               │
└─────────────────────────────────────────────────────────────────┘
```

---

## Real World Problem

```
┌─────────────────────────────────────────────────────────────────┐
│                    WITHOUT RATE LIMITING                        │
│                                                                 │
│   Customer A: 100 SMS/sec     ──┐                              │
│   Customer B: 100 SMS/sec     ──┼──► SERVER ──► 💥 CRASH!      │
│   Attacker:   100,000 SMS/sec ──┘    (overloaded)              │
│                                                                 │
└─────────────────────────────────────────────────────────────────┘

┌─────────────────────────────────────────────────────────────────┐
│                    WITH RATE LIMITING                           │
│                                                                 │
│   Customer A: 100 SMS/sec     ──► ✅ Allowed                   │
│   Customer B: 100 SMS/sec     ──► ✅ Allowed                   │
│   Attacker:   100,000 SMS/sec ──► ❌ 429 Too Many Requests     │
│                                                                 │
│   Server safe! Only legitimate traffic processed.              │
└─────────────────────────────────────────────────────────────────┘
```

---

## Architecture Map

```
┌─────────────────────────────────────────────────────────────────────────────┐
│                              HTTP Request                                    │
│                    GET /api/sms, POST /api/call                             │
│                    Header: X-API-Key: customer_123                          │
└─────────────────────────────────────────┬───────────────────────────────────┘
                                          │
                                          ▼
┌─────────────────────────────────────────────────────────────────────────────┐
│                        middleware/ratelimit.go                               │
│  ┌─────────────────────────────────────────────────────────────────────┐    │
│  │  RateLimitMiddleware                                                 │    │
│  │  ├── BeegoFilter()      → Beego InsertFilter compatible             │    │
│  │  ├── WrapHandler()      → net/http compatible                       │    │
│  │  │                                                                   │    │
│  │  │  Flow:                                                            │    │
│  │  │  1. Extract API Key from header                                   │    │
│  │  │  2. Call limiter.Allow(apiKey)                                    │    │
│  │  │  3. Allowed? → Continue to controller                            │    │
│  │  │  4. Rejected? → Return 429 + stop                                │    │
│  │  └─────────────────────────────────────────────────────────────────  │    │
│  └─────────────────────────────────────────────────────────────────────┘    │
└─────────────────────────────────────────┬───────────────────────────────────┘
                                          │
                                          │ limiter.Allow(apiKey)
                                          ▼
┌─────────────────────────────────────────────────────────────────────────────┐
│                           limiter/limiter.go                                 │
│  ┌─────────────────────────────────────────────────────────────────────┐    │
│  │  RateLimiter                                                         │    │
│  │  ├── buckets sync.Map      ← map[apiKey]*TokenBucket                │    │
│  │  ├── defaultCapacity       ← Default burst size                     │    │
│  │  ├── defaultRefillRate     ← Default sustained rate                 │    │
│  │  │                                                                   │    │
│  │  ├── Allow(key)            → Check if request allowed               │    │
│  │  ├── SetCustomLimit()      → Premium customer limits                │    │
│  │  └── GetRemainingTokens()  → For X-RateLimit-Remaining header       │    │
│  └─────────────────────────────────────────────────────────────────────┘    │
└─────────────────────────────────────────┬───────────────────────────────────┘
                                          │
                                          │ bucket.Allow()
                                          ▼
┌─────────────────────────────────────────────────────────────────────────────┐
│                        limiter/token_bucket.go                               │
│  ┌─────────────────────────────────────────────────────────────────────┐    │
│  │  TokenBucket                                                         │    │
│  │  ├── capacity      ← Max tokens (burst size)                        │    │
│  │  ├── tokens        ← Current available tokens                       │    │
│  │  ├── refillRate    ← Tokens added per second                        │    │
│  │  ├── lastRefill    ← Time of last refill                            │    │
│  │  ├── mu            ← Mutex for thread safety                        │    │
│  │  │                                                                   │    │
│  │  ├── Allow()       → Consume 1 token, return true/false             │    │
│  │  ├── refill()      → Add tokens based on elapsed time               │    │
│  │  └── GetTokens()   → Current token count                            │    │
│  └─────────────────────────────────────────────────────────────────────┘    │
└─────────────────────────────────────────────────────────────────────────────┘
```

---

## File Creation Order

```
Step 1: go.mod                    ← Project identity
Step 2: limiter/token_bucket.go   ← Core algorithm (foundation)
Step 3: limiter/limiter.go        ← Per-account management
Step 4: middleware/ratelimit.go   ← HTTP middleware
Step 5: controllers/api.go        ← Test endpoints
Step 6: main.go                   ← Wire everything together

token_bucket.go ──► limiter.go ──► ratelimit.go ──► main.go
      │                 │               │              │
      │                 │               │              └── Start server
      │                 │               └── Check before every request
      │                 └── Manage per-account buckets
      └── Core algorithm (tokens + refill)
```

---

## Token Bucket Algorithm

### Visual Explanation

```
┌─────────────────────────────────────────────────────────────────┐
│                     TOKEN BUCKET                                 │
│                                                                 │
│   Imagine a bucket that holds tokens (permissions to make      │
│   requests). Tokens refill over time.                          │
│                                                                 │
│   ┌─────────────┐                                               │
│   │ ● ● ● ● ● ● │  Capacity: 10 tokens (max)                   │
│   │ ● ● ● ●     │  Current:  10 tokens                         │
│   └─────────────┘                                               │
│         ↑                                                       │
│   Refill: +2 tokens/second                                      │
│                                                                 │
└─────────────────────────────────────────────────────────────────┘
```

### Timeline Example

```
Time    Tokens    Event
─────────────────────────────────────────────────────
0.0s    10        Start (bucket full)
0.0s    9         Request 1 → ALLOWED (1 token used)
0.0s    8         Request 2 → ALLOWED
0.0s    7         Request 3 → ALLOWED
...
0.0s    0         Request 10 → ALLOWED (bucket empty)
0.0s    0         Request 11 → REJECTED (no tokens!)
0.5s    1         +1 token refilled (0.5s × 2 tokens/s)
0.5s    0         Request 12 → ALLOWED
1.0s    2         +2 tokens refilled
1.0s    1         Request 13 → ALLOWED
...
5.0s    10        Bucket full again (capped at capacity)
```

### Key Parameters

```
┌────────────────┬─────────────────────────────────────────────────┐
│ Parameter      │ Description                                     │
├────────────────┼─────────────────────────────────────────────────┤
│ capacity       │ Maximum burst size                              │
│                │ "How many requests can come at once?"           │
│                │ Example: 100 = allow burst of 100 requests      │
├────────────────┼─────────────────────────────────────────────────┤
│ refillRate     │ Sustained rate (tokens per second)              │
│                │ "What's the long-term average allowed?"         │
│                │ Example: 10 = 10 requests/second long-term      │
├────────────────┼─────────────────────────────────────────────────┤
│ tokens         │ Current available tokens                        │
│                │ Decreases with requests, increases with time    │
├────────────────┼─────────────────────────────────────────────────┤
│ lastRefill     │ When we last calculated token refill            │
│                │ Used to compute elapsed time                    │
└────────────────┴─────────────────────────────────────────────────┘
```

### Burst vs Sustained

```
┌─────────────────────────────────────────────────────────────────┐
│              BURST vs SUSTAINED RATE                            │
│                                                                 │
│   capacity=100, refillRate=10                                   │
│                                                                 │
│   Scenario 1: Burst Traffic                                     │
│   ─────────────────────────────────────────                     │
│   Time 0: 100 requests arrive simultaneously                    │
│   Result: All 100 ALLOWED (used all tokens)                     │
│   Time 0.1s: 10 more requests                                   │
│   Result: Only 1 allowed (1 token refilled)                     │
│                                                                 │
│   Scenario 2: Steady Traffic                                    │
│   ─────────────────────────────────────────                     │
│   10 requests every second, continuously                        │
│   Result: All ALLOWED (matches refill rate)                     │
│                                                                 │
│   Scenario 3: Over Limit                                        │
│   ─────────────────────────────────────────                     │
│   20 requests every second, continuously                        │
│   Result: 10 allowed, 10 rejected each second                   │
│                                                                 │
└─────────────────────────────────────────────────────────────────┘
```

---

## Rate Limiting Algorithms Comparison

```
┌─────────────────────────────────────────────────────────────────┐
│                  ALGORITHM COMPARISON                           │
├─────────────────┬───────────────────────────────────────────────┤
│ Token Bucket    │ ✅ Allows bursts                              │
│ (We use this)   │ ✅ Simple to implement                        │
│                 │ ✅ Memory efficient                           │
│                 │ ✅ Most popular in industry                   │
├─────────────────┼───────────────────────────────────────────────┤
│ Leaky Bucket    │ ❌ No bursts (constant rate only)             │
│                 │ ✅ Very smooth output                         │
│                 │ Use: When you need constant rate              │
├─────────────────┼───────────────────────────────────────────────┤
│ Fixed Window    │ ⚠️ Edge case: 2x burst at window boundary    │
│                 │ ✅ Simple to understand                       │
│                 │ Use: Simple rate limiting                     │
├─────────────────┼───────────────────────────────────────────────┤
│ Sliding Window  │ ❌ More memory (store timestamps)             │
│                 │ ✅ More accurate                              │
│                 │ Use: When accuracy > simplicity               │
└─────────────────┴───────────────────────────────────────────────┘
```

---

## Per-Account Rate Limiting

### Problem

```
Different customers have different needs:

┌─────────────────┬────────────┬─────────────┐
│ Customer        │ Plan       │ Rate Limit  │
├─────────────────┼────────────┼─────────────┤
│ Startup ABC     │ Free       │ 10 req/sec  │
│ Company XYZ     │ Pro        │ 100 req/sec │
│ Enterprise Inc  │ Enterprise │ 1000 req/sec│
└─────────────────┴────────────┴─────────────┘
```

### Solution: Map of Buckets

```
┌─────────────────────────────────────────────────────────────────┐
│                    RateLimiter                                  │
│                                                                 │
│   buckets (sync.Map):                                          │
│   ┌─────────────────────────────────────────────────────────┐  │
│   │                                                          │  │
│   │   "api_key_abc" ──► TokenBucket{cap:10, rate:1}         │  │
│   │   "api_key_xyz" ──► TokenBucket{cap:100, rate:10}       │  │
│   │   "api_key_ent" ──► TokenBucket{cap:1000, rate:100}     │  │
│   │                                                          │  │
│   └─────────────────────────────────────────────────────────┘  │
│                                                                 │
│   New API key? → Create bucket with default limits              │
│   Custom limit? → SetCustomLimit() to override                  │
│                                                                 │
└─────────────────────────────────────────────────────────────────┘
```

---

## Thread Safety

### Why Needed?

```
┌─────────────────────────────────────────────────────────────────┐
│                    CONCURRENT REQUESTS                          │
│                                                                 │
│   Request 1 ──► Goroutine 1 ──┐                                │
│   Request 2 ──► Goroutine 2 ──┼──► TokenBucket.Allow()         │
│   Request 3 ──► Goroutine 3 ──┘                                │
│                                                                 │
│   Without mutex: tokens could go negative (data race!)          │
│   With mutex: only one goroutine modifies tokens at a time      │
│                                                                 │
└─────────────────────────────────────────────────────────────────┘
```

### Implementation

```go
type TokenBucket struct {
    tokens float64
    mu     sync.Mutex  // Protects tokens
}

func (tb *TokenBucket) Allow() bool {
    tb.mu.Lock()         // Acquire lock
    defer tb.mu.Unlock() // Release on return

    tb.refill()
    if tb.tokens >= 1 {
        tb.tokens--
        return true
    }
    return false
}
```

### sync.Map for Per-Account

```go
type RateLimiter struct {
    buckets sync.Map  // Thread-safe map
}

// LoadOrStore handles race condition:
// If two goroutines create bucket for same key simultaneously,
// only one bucket is actually stored
actual, _ := rl.buckets.LoadOrStore(key, newBucket)
```

---

## HTTP Middleware Pattern

### Beego Filter

```go
// Registration (in main.go):
beego.InsertFilter("/api/*", beego.BeforeRouter, middleware.BeegoFilter)

// Filter function:
func (m *RateLimitMiddleware) BeegoFilter(ctx *context.Context) {
    apiKey := ctx.Input.Header("X-API-Key")

    if !m.limiter.Allow(apiKey) {
        ctx.Output.SetStatus(429)
        ctx.Output.Body([]byte(`{"error": "rate_limit_exceeded"}`))
        return  // Stop processing
    }

    // Continue to controller
}
```

### net/http Middleware

```go
// Wrapper pattern:
func (m *RateLimitMiddleware) WrapHandler(next http.Handler) http.Handler {
    return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        apiKey := r.Header.Get("X-API-Key")

        if !m.limiter.Allow(apiKey) {
            w.WriteHeader(429)
            w.Write([]byte(`{"error": "rate_limit_exceeded"}`))
            return
        }

        next.ServeHTTP(w, r)  // Continue to next handler
    })
}
```

---

## Response Headers

```
┌─────────────────────────────────────────────────────────────────┐
│                    RATE LIMIT HEADERS                           │
│                                                                 │
│   Standard headers (industry convention):                       │
│                                                                 │
│   X-RateLimit-Limit: 100        ← Max requests allowed          │
│   X-RateLimit-Remaining: 45     ← Requests left in window       │
│   X-RateLimit-Reset: 1623456789 ← Unix timestamp when reset     │
│   Retry-After: 1                ← Seconds to wait (on 429)      │
│                                                                 │
│   Client can use these to:                                      │
│   - Show remaining quota to user                                │
│   - Implement client-side throttling                            │
│   - Automatically retry after Retry-After seconds               │
│                                                                 │
└─────────────────────────────────────────────────────────────────┘
```

---

## Data Flow Diagram

```
┌─────────────────────────────────────────────────────────────────────────────┐
│                         REQUEST FLOW                                         │
└─────────────────────────────────────────────────────────────────────────────┘

POST /api/sms
Header: X-API-Key: customer_abc
Body: {"to": "+91...", "message": "Hello"}
                    │
                    ▼
┌─────────────────────────────────────────┐
│ BeegoFilter (middleware)                 │
│ 1. Extract API key: "customer_abc"       │
│ 2. Call limiter.Allow("customer_abc")    │
└─────────────────┬───────────────────────┘
                  │
                  ▼
┌─────────────────────────────────────────┐
│ RateLimiter.Allow()                      │
│ 1. Get bucket for "customer_abc"         │
│    └─ Not found? Create new bucket       │
│ 2. Call bucket.Allow()                   │
└─────────────────┬───────────────────────┘
                  │
                  ▼
┌─────────────────────────────────────────┐
│ TokenBucket.Allow()                      │
│ 1. Lock mutex                            │
│ 2. Refill tokens based on elapsed time   │
│    elapsed = now - lastRefill            │
│    newTokens = elapsed * refillRate      │
│    tokens = min(tokens + newTokens, cap) │
│ 3. Check if tokens >= 1                  │
│    └─ Yes: tokens--, return true         │
│    └─ No: return false                   │
│ 4. Unlock mutex                          │
└─────────────────┬───────────────────────┘
                  │
        ┌─────────┴─────────┐
        ▼                   ▼
┌───────────────┐   ┌───────────────┐
│ ALLOWED       │   │ REJECTED      │
│ return true   │   │ return false  │
└───────┬───────┘   └───────┬───────┘
        │                   │
        ▼                   ▼
┌───────────────┐   ┌───────────────┐
│ Continue to   │   │ Return 429    │
│ controller    │   │ Stop request  │
│ Process SMS   │   │               │
└───────────────┘   └───────────────┘
```

---

## Code Quick Reference

### 1. Token Bucket Core

```go
type TokenBucket struct {
    capacity   float64
    tokens     float64
    refillRate float64
    lastRefill time.Time
    mu         sync.Mutex
}

func (tb *TokenBucket) Allow() bool {
    tb.mu.Lock()
    defer tb.mu.Unlock()

    tb.refill()

    if tb.tokens >= 1 {
        tb.tokens--
        return true
    }
    return false
}

func (tb *TokenBucket) refill() {
    elapsed := time.Since(tb.lastRefill).Seconds()
    tb.tokens = min(tb.tokens + elapsed*tb.refillRate, tb.capacity)
    tb.lastRefill = time.Now()
}
```

### 2. Per-Account Limiter

```go
type RateLimiter struct {
    buckets           sync.Map
    defaultCapacity   float64
    defaultRefillRate float64
}

func (rl *RateLimiter) Allow(key string) bool {
    bucket := rl.getOrCreateBucket(key)
    return bucket.Allow()
}

func (rl *RateLimiter) SetCustomLimit(key string, cap, rate float64) {
    bucket := NewTokenBucket(cap, rate)
    rl.buckets.Store(key, bucket)
}
```

### 3. Beego Middleware

```go
func (m *RateLimitMiddleware) BeegoFilter(ctx *context.Context) {
    apiKey := ctx.Input.Header("X-API-Key")
    if apiKey == "" {
        apiKey = ctx.Input.IP()
    }

    if !m.limiter.Allow(apiKey) {
        ctx.Output.SetStatus(429)
        ctx.Output.Header("Retry-After", "1")
        ctx.Output.Body([]byte(`{"error": "rate_limit_exceeded"}`))
        return
    }

    // Add remaining tokens header
    remaining := m.limiter.GetRemainingTokens(apiKey)
    ctx.Output.Header("X-RateLimit-Remaining", fmt.Sprintf("%.0f", remaining))
}
```

### 4. Setup in main.go

```go
func main() {
    // Create limiter
    rl := limiter.NewRateLimiter(100, 10)

    // Premium customer
    rl.SetCustomLimit("premium_key", 1000, 100)

    // Register middleware
    middleware := middleware.NewRateLimitMiddleware(rl)
    beego.InsertFilter("/api/*", beego.BeforeRouter, middleware.BeegoFilter)

    // Routes
    beego.Router("/api/sms", &controllers.APIController{}, "post:SendSMS")

    // Start
    beego.Run(":8080")
}
```

---

## Interview Questions & Answers

### Q1: Why Token Bucket over other algorithms?

```
A: Token Bucket allows BURSTS which is important for real traffic.

   Real scenario: User opens app, 10 API calls fire at once.
   - Token Bucket: All 10 succeed (uses burst capacity)
   - Leaky Bucket: Only 1-2 succeed, rest wait

   Token Bucket = Better user experience for bursty traffic
```

### Q2: What happens when tokens run out?

```
A: Request is REJECTED immediately with 429 status.

   No queueing (that would be Leaky Bucket).
   Client should:
   1. Check Retry-After header
   2. Wait specified seconds
   3. Retry request
```

### Q3: How do you handle distributed rate limiting?

```
A: For single server: In-memory (what we built)
   For multiple servers: Redis-based rate limiting

   Redis approach:
   - Store tokens in Redis (shared state)
   - Use MULTI/EXEC for atomic operations
   - Or use Redis + Lua script for atomic check-and-decrement

   Example: redis.GET("tokens:api_key_123")
```

### Q4: Why float64 for tokens instead of int?

```
A: Allows fractional refill.

   Example: refillRate = 0.5 tokens/second
   - After 1 second: 0.5 tokens
   - After 2 seconds: 1.0 tokens (now can make request)

   With int, we'd lose precision.
```

### Q5: Why sync.Map instead of map + mutex?

```
A: sync.Map optimized for:
   1. Keys written once, read many times
   2. Different goroutines access different keys

   Our use case matches perfectly:
   - Each API key written once (bucket creation)
   - Read many times (Allow() calls)
   - Different requests → different API keys
```

### Q6: How would you implement tiered rate limits?

```
A: Already implemented! SetCustomLimit()

   limiter.SetCustomLimit("free_user", 10, 1)      // 10 burst, 1/sec
   limiter.SetCustomLimit("pro_user", 100, 10)    // 100 burst, 10/sec
   limiter.SetCustomLimit("enterprise", 1000, 100) // 1000 burst, 100/sec

   Lookup customer tier → Apply appropriate limit
```

### Q7: What if I want to rate limit by IP AND API key?

```
A: Composite key approach:

   key := fmt.Sprintf("%s:%s", apiKey, ipAddress)
   limiter.Allow(key)

   Or separate limiters:
   apiLimiter.Allow(apiKey)
   ipLimiter.Allow(ipAddress)

   Both must pass for request to proceed.
```

---

## Plivo/Twilio Real-World Examples

```
┌─────────────────────────────────────────────────────────────────┐
│                  PLIVO RATE LIMITS (Real)                       │
├──────────────────┬──────────────────────────────────────────────┤
│ SMS API          │ 50 messages/second per account               │
│ Voice API        │ 60 calls/minute per account                  │
│ Lookup API       │ 100 requests/second                          │
├──────────────────┴──────────────────────────────────────────────┤
│                                                                 │
│ Headers returned:                                               │
│   X-Plivo-Limit-Max: 50                                        │
│   X-Plivo-Limit-Remaining: 45                                  │
│   X-Plivo-Limit-Reset: 1623456789                              │
│                                                                 │
└─────────────────────────────────────────────────────────────────┘
```

---

## Testing Commands

```bash
# Start server
cd /Users/admin/go/src/github.com/plivo-prep/ratelimiter
go run main.go

# Test endpoint
curl http://localhost:8080/api/test

# With API key
curl -H "X-API-Key: my_company" http://localhost:8080/api/test

# Stress test (150 parallel requests)
seq 1 150 | xargs -P 50 -I {} curl -s -w "%{http_code}\n" -o /dev/null \
  -H "X-API-Key: stress_test" http://localhost:8080/api/test | sort | uniq -c

# Expected output:
#  ~100 200  (allowed)
#  ~50  429  (rate limited)
```

---

## Project Structure Summary

```
ratelimiter/
├── go.mod
├── main.go                    # Entry point
│   └── Creates limiter → middleware → routes → server
│
├── limiter/
│   ├── token_bucket.go        # Core algorithm
│   │   └── TokenBucket struct + Allow() + refill()
│   │
│   └── limiter.go             # Per-account management
│       └── RateLimiter struct + Allow(key) + SetCustomLimit()
│
├── middleware/
│   └── ratelimit.go           # HTTP middleware
│       └── BeegoFilter() + WrapHandler()
│
└── controllers/
    └── api.go                 # Test endpoints
        └── /api/test, /api/sms, /api/call
```

---

## Key Takeaways

```
1. TOKEN BUCKET = Burst + Sustained Rate
   - capacity = burst size
   - refillRate = long-term average

2. THREAD SAFETY
   - Mutex for single bucket
   - sync.Map for per-account buckets

3. MIDDLEWARE PATTERN
   - Check rate limit BEFORE controller
   - Return 429 if exceeded

4. RESPONSE HEADERS
   - X-RateLimit-Remaining
   - Retry-After

5. REAL-WORLD USE
   - Per API key limiting
   - Tiered limits (free/pro/enterprise)
   - IP-based fallback for anonymous requests
```

---

## Comparison with Call Manager

```
┌────────────────────┬─────────────────────┬─────────────────────┐
│ Aspect             │ Call Manager        │ Rate Limiter        │
├────────────────────┼─────────────────────┼─────────────────────┤
│ Core Pattern       │ Finite State Machine│ Token Bucket        │
│ Thread Safety      │ RWMutex + sync.Map  │ Mutex + sync.Map    │
│ HTTP Layer         │ Handlers            │ Middleware          │
│ Main Abstraction   │ Call lifecycle      │ Request quota       │
│ Plivo Relevance    │ Voice API backend   │ API protection      │
└────────────────────┴─────────────────────┴─────────────────────┘
```

---

Good luck with your interview! 🚀
