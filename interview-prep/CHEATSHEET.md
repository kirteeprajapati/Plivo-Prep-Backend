# Plivo Interview Cheatsheet (Print This!)

## LRU Cache - O(1) All Operations
```go
// HashMap + Doubly Linked List
type LRUCache struct {
    capacity int
    items    map[string]*list.Element  // O(1) lookup
    order    *list.List                // O(1) removal
    mu       sync.RWMutex
}

// Key operations:
// Get: lookup + move to front
// Put: if full -> evict back, then push front
```

## Backpressure - Non-Blocking Select
```go
select {
case queue <- job:
    return nil
default:
    return ErrQueueFull  // 503 Service Unavailable
}
```

## Rate Limiter - Token Bucket
```go
func (tb *TokenBucket) Allow() bool {
    tb.mu.Lock()
    defer tb.mu.Unlock()

    tb.refill()  // Add tokens based on elapsed time
    if tb.tokens >= 1 {
        tb.tokens--
        return true
    }
    return false
}
```

## Concurrency Quick Reference
| Pattern | Use Case |
|---------|----------|
| `sync.Mutex` | Exclusive access, write-heavy |
| `sync.RWMutex` | Multiple readers, few writers |
| `sync.Map` | Concurrent map, disjoint keys |
| `atomic.AddInt64` | Simple counters |
| `chan` | Producer-consumer |
| `sync.WaitGroup` | Wait for goroutines |

## HTTP Status Codes
| Code | Meaning |
|------|---------|
| 202 | Accepted (async) |
| 429 | Rate limited |
| 503 | Backpressure (retry later) |

## Exponential Backoff
```go
delay := baseDelay * (1 << uint(attempt))  // 2^attempt
if delay > maxDelay { delay = maxDelay }
```

## HMAC Signature
```go
h := hmac.New(sha256.New, []byte(secret))
h.Write(payload)
signature := hex.EncodeToString(h.Sum(nil))
```

## Graceful Shutdown
```go
sigChan := make(chan os.Signal, 1)
signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
<-sigChan
// Drain queues, stop workers, close connections
```

## Interview Opening Lines

**LRU Cache:** "HashMap for O(1) lookup, doubly linked list for O(1) removal"

**Backpressure:** "Non-blocking send with select/default, return 503"

**Rate Limiter:** "Token bucket allows bursts, refills over time"

**Concurrency:** "Mutex for exclusive, RWMutex for read-heavy, sync.Map for concurrent"

## Questions to Ask Them
1. "What scale should this handle?"
2. "What latency requirements?"
3. "Persistence needed?"
4. "Monitoring expectations?"

## Red Flags to Avoid
- Don't use global variables
- Don't forget mutex unlock (use defer)
- Don't block on channel send
- Don't ignore errors
- Don't forget graceful shutdown
