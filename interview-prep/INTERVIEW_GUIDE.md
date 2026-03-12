# Plivo Backend Interview Preparation Guide

## Overview
This guide covers the key patterns and concepts you need for a 2-hour Plivo backend coding interview. Based on analysis of their expected patterns and industry-standard practices.

---

## 1. LRU Cache (Most Asked Question)

### Algorithm: HashMap + Doubly Linked List
```
Time Complexity: O(1) for all operations
Space Complexity: O(n)
```

### Key Points to Explain:
1. **Why Doubly Linked List?** O(1) removal when we have a pointer to the node
2. **Why HashMap?** O(1) lookup by key
3. **MoveToFront** operation maintains LRU order
4. **Thread Safety** with `sync.RWMutex`

### Interview Script:
```
"I'll implement an LRU cache using a hashmap for O(1) lookups
and a doubly linked list for O(1) removal and insertion.

When we access an item, we move it to the front of the list.
When we need to evict, we remove from the back - that's the
least recently used item.

For thread safety, I'll use a mutex. In Go, I could use
sync.RWMutex if reads are more common than writes."
```

### Code Location: `lru_cache/cache.go`

---

## 2. Queue-Based Job Scheduler with Backpressure

### Key Concepts:
1. **Bounded Queues** - Prevent memory exhaustion
2. **Backpressure** - Reject requests when overwhelmed
3. **Worker Pool** - Concurrent processing
4. **Priority Queues** - High priority first
5. **Graceful Shutdown** - Drain queue before stopping

### Backpressure Pattern (CRITICAL):
```go
// Non-blocking send = backpressure
select {
case queue <- job:
    return nil  // Accepted
default:
    return ErrQueueFull  // Backpressure applied
}
```

### Interview Script:
```
"For a job scheduler, I'll use bounded channels for memory control.
When the queue is full, I apply backpressure by returning an error
immediately rather than blocking - this prevents cascading failures.

The client receives a 503 and knows to retry later. This protects
the system from being overwhelmed."
```

### HTTP Status Codes:
- `202 Accepted` - Job queued successfully (async)
- `503 Service Unavailable` - Backpressure applied, retry later
- `429 Too Many Requests` - Rate limited

### Code Location: `job_scheduler/scheduler.go`

---

## 3. Rate Limiting Algorithms

### Token Bucket (Most Common)
```
Use when: You want to allow controlled bursts
Example: 10 req/sec sustained, but burst up to 50
```

### Sliding Window Counter (Production Standard)
```
Use when: You need accuracy without high memory
Combines fixed window simplicity with sliding window accuracy
```

### Interview Script:
```
"I'll implement token bucket for rate limiting. It allows
controlled bursts while maintaining an average rate.

Tokens are added at a fixed rate. Each request consumes
a token. If no tokens available, request is rejected.

The bucket capacity determines burst size, and the refill
rate determines sustained throughput."
```

### Code Location: `rate_limiter/limiter.go`

---

## 4. Concurrency Patterns (Know These Cold!)

### Pattern 1: sync.Mutex (Exclusive Access)
```go
type Counter struct {
    mu    sync.Mutex
    value int
}

func (c *Counter) Inc() {
    c.mu.Lock()
    defer c.mu.Unlock()
    c.value++
}
```
**Use when:** Write-heavy workloads

### Pattern 2: sync.RWMutex (Multiple Readers)
```go
type Cache struct {
    mu   sync.RWMutex
    data map[string]string
}

func (c *Cache) Get(key string) string {
    c.mu.RLock()
    defer c.mu.RUnlock()
    return c.data[key]
}
```
**Use when:** Read-heavy workloads

### Pattern 3: sync.Map (Concurrent Map)
```go
var store sync.Map

store.Store("key", value)
val, ok := store.Load("key")
```
**Use when:** Many goroutines accessing disjoint keys

### Pattern 4: Atomic Operations (Counters)
```go
var counter int64
atomic.AddInt64(&counter, 1)
current := atomic.LoadInt64(&counter)
```
**Use when:** Simple counters, no complex state

### Pattern 5: Channels (Producer-Consumer)
```go
jobs := make(chan Job, 100)  // Buffered

// Producer
go func() {
    jobs <- job
}()

// Consumer
go func() {
    for job := range jobs {
        process(job)
    }
}()
```

### Pattern 6: WaitGroup (Graceful Shutdown)
```go
var wg sync.WaitGroup

for i := 0; i < numWorkers; i++ {
    wg.Add(1)
    go func() {
        defer wg.Done()
        worker()
    }()
}

wg.Wait()  // Wait for all workers
```

---

## 5. Error Handling Best Practices

### Define Errors at Package Level
```go
var (
    ErrNotFound     = errors.New("not found")
    ErrRateLimited  = errors.New("rate limit exceeded")
    ErrQueueFull    = errors.New("queue is full")
)
```

### Wrap Errors with Context
```go
if err != nil {
    return fmt.Errorf("failed to process job %s: %w", jobID, err)
}
```

### Check Error Types
```go
if errors.Is(err, ErrNotFound) {
    // Handle not found
}
```

---

## 6. HTTP API Best Practices

### Status Codes to Use:
| Code | When to Use |
|------|-------------|
| 200 | Synchronous success |
| 201 | Resource created |
| 202 | Async job accepted |
| 400 | Bad request (client error) |
| 401 | Unauthorized |
| 404 | Not found |
| 422 | Validation error |
| 429 | Rate limited |
| 500 | Server error |
| 503 | Service unavailable (backpressure) |

### Response Headers:
```go
w.Header().Set("Content-Type", "application/json")
w.Header().Set("X-RateLimit-Limit", "100")
w.Header().Set("X-RateLimit-Remaining", "95")
w.Header().Set("Retry-After", "60")
```

### Standard Response Structure:
```go
type Response struct {
    Status  string      `json:"status"`
    Message string      `json:"message,omitempty"`
    Data    interface{} `json:"data,omitempty"`
    Errors  []string    `json:"errors,omitempty"`
}
```

---

## 7. Design Patterns to Know

### Finite State Machine (Call States)
```go
var validTransitions = map[State][]State{
    StateIdle:     {StateRinging},
    StateRinging:  {StateAnswered, StateEnded},
    StateAnswered: {StateHeld, StateEnded},
    StateHeld:     {StateAnswered, StateEnded},
}
```

### Exponential Backoff (Retries)
```go
func backoff(attempt int) time.Duration {
    delay := baseDelay * (1 << uint(attempt))  // 2^attempt
    if delay > maxDelay {
        delay = maxDelay
    }
    return delay
}
```

### Circuit Breaker (Resilience)
```go
type CircuitBreaker struct {
    failures   int
    threshold  int
    state      State  // Closed, Open, HalfOpen
    lastFailed time.Time
}
```

### Worker Pool
```go
func startWorkers(n int, jobs <-chan Job) {
    var wg sync.WaitGroup
    for i := 0; i < n; i++ {
        wg.Add(1)
        go func() {
            defer wg.Done()
            for job := range jobs {
                process(job)
            }
        }()
    }
    wg.Wait()
}
```

---

## 8. Testing Patterns

### Table-Driven Tests
```go
func TestAdd(t *testing.T) {
    tests := []struct {
        name     string
        a, b     int
        expected int
    }{
        {"positive", 1, 2, 3},
        {"negative", -1, -1, -2},
        {"zero", 0, 0, 0},
    }

    for _, tc := range tests {
        t.Run(tc.name, func(t *testing.T) {
            result := Add(tc.a, tc.b)
            if result != tc.expected {
                t.Errorf("expected %d, got %d", tc.expected, result)
            }
        })
    }
}
```

### Benchmark Tests
```go
func BenchmarkFunction(b *testing.B) {
    for i := 0; i < b.N; i++ {
        Function()
    }
}
```

### Concurrent Tests
```go
func TestConcurrent(t *testing.T) {
    var wg sync.WaitGroup
    for i := 0; i < 100; i++ {
        wg.Add(1)
        go func() {
            defer wg.Done()
            // Test concurrent access
        }()
    }
    wg.Wait()
}
```

---

## 9. Interview Checklist

### Before Starting:
- [ ] Clarify requirements (What scale? What guarantees?)
- [ ] Ask about constraints (Memory? Latency? Throughput?)
- [ ] Discuss trade-offs before coding

### While Coding:
- [ ] Add comments explaining WHY, not what
- [ ] Use meaningful variable names
- [ ] Handle errors properly
- [ ] Consider thread safety
- [ ] Think about edge cases

### After Coding:
- [ ] Walk through the code
- [ ] Discuss time/space complexity
- [ ] Mention possible improvements
- [ ] Discuss monitoring/observability

---

## 10. Common Interview Questions

### Q: "How would you scale this?"
```
"I would:
1. Add more workers (horizontal scaling)
2. Use distributed queues like Kafka/NSQ
3. Implement sharding by customer ID
4. Add caching for hot paths
5. Use read replicas for database"
```

### Q: "How would you handle failures?"
```
"I would implement:
1. Retries with exponential backoff
2. Dead letter queue for failed items
3. Circuit breaker for downstream services
4. Alerting on error rates
5. Graceful degradation"
```

### Q: "How would you monitor this?"
```
"I would track:
1. Queue depth (are we falling behind?)
2. Processing latency (p50, p95, p99)
3. Error rate
4. Throughput (jobs/second)
5. Memory usage
6. CPU utilization"
```

---

## 11. Quick Reference: Go Idioms

### Constructor Pattern
```go
func New(config Config) *Service {
    return &Service{...}
}
```

### Options Pattern
```go
type Option func(*Service)

func WithTimeout(d time.Duration) Option {
    return func(s *Service) {
        s.timeout = d
    }
}
```

### Interface-First Design
```go
type Store interface {
    Get(key string) (string, error)
    Set(key string, value string) error
}
```

### Defer for Cleanup
```go
func Process() error {
    mu.Lock()
    defer mu.Unlock()  // Always unlocks

    file, err := os.Open(path)
    if err != nil {
        return err
    }
    defer file.Close()  // Always closes

    // Process...
    return nil
}
```

---

## 12. Time Complexity Cheat Sheet

| Operation | Array | HashMap | LinkedList | Heap |
|-----------|-------|---------|------------|------|
| Access    | O(1)  | O(1)    | O(n)       | O(1) |
| Search    | O(n)  | O(1)    | O(n)       | O(n) |
| Insert    | O(n)  | O(1)    | O(1)       | O(log n) |
| Delete    | O(n)  | O(1)    | O(1)       | O(log n) |

### LRU Cache: O(1) for all operations
- HashMap for lookup
- Doubly linked list for order

### Rate Limiter: O(1) for all operations
- Token bucket: simple counter
- Sliding window: fixed overhead

---

## Good Luck!

Remember:
1. **Think out loud** - Show your thought process
2. **Ask clarifying questions** - Shows you think about requirements
3. **Start simple** - Get something working first
4. **Discuss trade-offs** - Shows senior-level thinking
5. **Stay calm** - It's a conversation, not an interrogation
