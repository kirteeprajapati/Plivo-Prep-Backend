# What to Study Before Plivo Interview

## Core Implementations (Code These by Heart)

### 1. LRU Cache (30 mins practice)
```
/interview-prep/lru_cache/cache.go
```
- [ ] Code from scratch without looking
- [ ] Explain time complexity for each operation
- [ ] Add TTL support if asked

### 2. Job Scheduler with Backpressure (30 mins practice)
```
/interview-prep/job_scheduler/scheduler.go
```
- [ ] Explain select/default pattern
- [ ] Code worker pool from scratch
- [ ] Implement priority queue selection

### 3. Rate Limiter (20 mins practice)
```
/interview-prep/rate_limiter/limiter.go
```
- [ ] Token bucket algorithm
- [ ] Sliding window counter
- [ ] Per-customer rate limiting

### 4. Webhook with Retries (20 mins practice)
```
/interview-prep/webhook/delivery.go
```
- [ ] Exponential backoff formula
- [ ] HMAC signature generation/verification
- [ ] Dead letter queue concept

---

## Patterns from ring4-org/sherlock to Know

### API Structure (Beego patterns)
```
routers/api/*.go       - Handler files
routers/middleware/    - Auth, rate limiting
models/*.go            - ORM models
modules/               - Services (oauth, notification)
```

### Key Patterns Used:
1. **BaseRouter inheritance** - Shared helper methods
2. **Context-based auth** - Store account in ctx.Input.GetData()
3. **Query builder pattern** - AllAccounts().Filter().One()
4. **Structured logging** - log.Fields{log.Event: "..."}
5. **Event batching** - Batch events before sending to queue

---

## Go Concurrency Patterns to Practice

### Pattern 1: Worker Pool
```go
for i := 0; i < numWorkers; i++ {
    wg.Add(1)
    go func() {
        defer wg.Done()
        for job := range jobs {
            process(job)
        }
    }()
}
```

### Pattern 2: Fan-Out/Fan-In
```go
// Fan-out: distribute to multiple workers
// Fan-in: collect results from multiple sources
```

### Pattern 3: Context Cancellation
```go
ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
defer cancel()

select {
case <-ctx.Done():
    return ctx.Err()
case result := <-resultChan:
    return result
}
```

### Pattern 4: sync.Once for Initialization
```go
var initOnce sync.Once
func Init() {
    initOnce.Do(func() {
        // Initialize only once
    })
}
```

---

## Database Patterns to Know

### ORM Query Patterns (Beego ORM style)
```go
// Filter chain
AllAccounts().Filter("id", id).Filter("is_deleted", false).One(&account)

// Multiple results with pagination
AllContacts().OrderBy("-created").Limit(limit).Offset(offset).All(&contacts)

// Count
count, _ := AllAccounts().Count()

// Raw SQL (when ORM isn't enough)
orm.NewOrm().Raw(query).QueryRows(&results)
```

---

## System Design Concepts

### What Plivo Cares About:
1. **Scale** - Millions of SMS/calls per day
2. **Reliability** - Messages must be delivered
3. **Latency** - Fast API response times
4. **Monitoring** - Know when things break

### Architecture Components:
```
API Gateway → Rate Limiter → Job Queue → Workers → External APIs
                                    ↓
                              Webhooks → DLQ
```

### Key Questions to Think About:
1. How would you handle 10x traffic spike?
2. What happens if downstream service is slow?
3. How do you ensure exactly-once delivery?
4. How do you monitor and alert?

---

## Practice Timeline

### Day Before Interview:
- [ ] Code LRU cache from scratch (3 times)
- [ ] Code job scheduler with backpressure
- [ ] Review concurrency patterns
- [ ] Read through CHEATSHEET.md

### Morning of Interview:
- [ ] Read CHEATSHEET.md again
- [ ] Review HTTP status codes
- [ ] Remember to ask clarifying questions

---

## Files in This Repo

```
interview-prep/
├── lru_cache/
│   ├── cache.go          # LRU implementation
│   └── cache_test.go     # Tests & benchmarks
├── job_scheduler/
│   ├── scheduler.go      # Job scheduler with backpressure
│   ├── handler.go        # HTTP handler
│   └── example/main.go   # Working example
├── rate_limiter/
│   ├── limiter.go        # Token bucket & sliding window
│   └── middleware.go     # HTTP middleware
├── webhook/
│   └── delivery.go       # Webhook with retries & DLQ
├── complete_example/
│   └── main.go           # SMS Gateway combining all
├── INTERVIEW_GUIDE.md    # Comprehensive guide
├── CHEATSHEET.md         # Quick reference (print this!)
├── STUDY_PLAN.md         # This file
└── go.mod
```

---

## Good Luck!

Remember: They want to see how you think, not just that you can code.

1. Ask questions before coding
2. Explain your approach
3. Handle edge cases
4. Discuss trade-offs
5. Stay calm and be confident!
