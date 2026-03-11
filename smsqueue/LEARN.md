# SMS Queue System - Complete Learning Guide

> Flight mein padhne ke liye complete documentation

---

## Project Overview

```
┌─────────────────────────────────────────────────────────────────┐
│                    SMS QUEUE SYSTEM                             │
│                                                                 │
│   Pattern: Producer-Consumer with Backpressure                  │
│   Framework: Beego (like Sherlock)                              │
│                                                                 │
│   Features:                                                     │
│   - Bounded queue (prevents memory overflow)                    │
│   - Backpressure (503 when queue full)                          │
│   - Worker pool (concurrent processing)                         │
│   - Async processing (non-blocking API)                         │
└─────────────────────────────────────────────────────────────────┘
```

---

## Why Queues?

```
┌─────────────────────────────────────────────────────────────────┐
│                    WITHOUT QUEUE                                │
│                                                                 │
│   API Request ──► Process SMS ──► Send to Provider ──► Response │
│                   (100ms)          (500ms)                      │
│                                                                 │
│   Problem: Client waits 600ms for response                      │
│   Problem: 1000 concurrent requests = 1000 connections to SMS   │
│            provider = OVERLOAD!                                 │
│                                                                 │
└─────────────────────────────────────────────────────────────────┘

┌─────────────────────────────────────────────────────────────────┐
│                    WITH QUEUE                                   │
│                                                                 │
│   API Request ──► Add to Queue ──► Response (Accepted)          │
│                   (1ms)             (instant!)                  │
│                                                                 │
│   Background: Queue ──► Workers ──► Send to Provider            │
│               (controlled rate)                                 │
│                                                                 │
│   Benefits:                                                     │
│   - Fast API response                                           │
│   - Controlled load on SMS provider                             │
│   - Handles traffic spikes                                      │
│                                                                 │
└─────────────────────────────────────────────────────────────────┘
```

---

## Architecture

```
┌─────────────────────────────────────────────────────────────────────────────┐
│                         SMS QUEUE ARCHITECTURE                               │
│                                                                              │
│   ┌─────────────┐     ┌─────────────────┐     ┌─────────────────────┐       │
│   │   Beego     │     │     Queue       │     │    Worker Pool      │       │
│   │   API       │────►│   (Buffered     │────►│                     │       │
│   │             │     │    Channel)     │     │  Worker 1 ──► Send  │       │
│   │ POST /sms   │     │                 │     │  Worker 2 ──► Send  │       │
│   │             │     │  Capacity: 100  │     │  Worker 3 ──► Send  │       │
│   └─────────────┘     └─────────────────┘     │  Worker 4 ──► Send  │       │
│         │                     │               │  Worker 5 ──► Send  │       │
│         │                     │               └─────────────────────┘       │
│         │                     │                                              │
│         ▼                     ▼                                              │
│   ┌─────────────┐     ┌─────────────────┐                                   │
│   │ 202 Accepted│     │ Full? 503 Error │  ← BACKPRESSURE                   │
│   │ (queued)    │     │ (try later)     │                                   │
│   └─────────────┘     └─────────────────┘                                   │
│                                                                              │
└─────────────────────────────────────────────────────────────────────────────┘
```

---

## Producer-Consumer Pattern

```
┌─────────────────────────────────────────────────────────────────┐
│                 PRODUCER-CONSUMER PATTERN                       │
│                                                                 │
│   Producer: Creates items (API adds SMS to queue)               │
│   Consumer: Processes items (Workers send SMS)                  │
│   Buffer: Queue between them (decouples producer from consumer) │
│                                                                 │
│   ┌──────────┐         ┌─────────┐         ┌──────────┐        │
│   │ Producer │────────►│  Queue  │────────►│ Consumer │        │
│   │ (API)    │   put   │ (Buffer)│   get   │ (Worker) │        │
│   └──────────┘         └─────────┘         └──────────┘        │
│                                                                 │
│   Go Implementation: Buffered Channel                           │
│                                                                 │
│   queue := make(chan *SMS, 100)  // Buffer size 100            │
│                                                                 │
│   // Producer                                                   │
│   queue <- sms  // Add to queue                                │
│                                                                 │
│   // Consumer                                                   │
│   sms := <-queue  // Get from queue (blocks if empty)          │
│                                                                 │
└─────────────────────────────────────────────────────────────────┘
```

---

## Backpressure

### What is Backpressure?

```
┌─────────────────────────────────────────────────────────────────┐
│                    BACKPRESSURE                                 │
│                                                                 │
│   Problem: Queue is full, new request arrives                   │
│                                                                 │
│   Option 1: Block (wait for space)                              │
│   - API hangs until queue has space                             │
│   - Bad: Client timeout, cascading delays                       │
│                                                                 │
│   Option 2: Drop + Error (what we do)                           │
│   - Return 503 Service Unavailable immediately                  │
│   - Client knows to retry later                                 │
│   - System stays healthy                                        │
│                                                                 │
│   Backpressure = Signal to producer: "Slow down!"               │
│                                                                 │
└─────────────────────────────────────────────────────────────────┘
```

### Implementation

```go
func (q *Queue) Enqueue(sms *SMS) error {
    select {
    case q.messages <- sms:
        // Successfully added to queue
        return nil
    default:
        // Queue is full - backpressure!
        return ErrQueueFull
    }
}
```

### API Response

```
Queue has space:
  HTTP 202 Accepted
  {"status": "queued", "message_id": "sms_123"}

Queue is full:
  HTTP 503 Service Unavailable
  Retry-After: 5
  {"error": "queue_full", "message": "Server busy, retry later"}
```

---

## Worker Pool

### Why Multiple Workers?

```
┌─────────────────────────────────────────────────────────────────┐
│                    SINGLE WORKER                                │
│                                                                 │
│   Queue: [SMS1, SMS2, SMS3, SMS4, SMS5]                        │
│                      │                                          │
│                      ▼                                          │
│              ┌──────────────┐                                   │
│              │   Worker 1   │ ← Process one by one              │
│              │   (100ms ea) │                                   │
│              └──────────────┘                                   │
│                                                                 │
│   Time to process 5 SMS: 500ms                                  │
│                                                                 │
└─────────────────────────────────────────────────────────────────┘

┌─────────────────────────────────────────────────────────────────┐
│                    WORKER POOL (5 workers)                      │
│                                                                 │
│   Queue: [SMS1, SMS2, SMS3, SMS4, SMS5]                        │
│            │     │     │     │     │                           │
│            ▼     ▼     ▼     ▼     ▼                           │
│          ┌───┐ ┌───┐ ┌───┐ ┌───┐ ┌───┐                         │
│          │W1 │ │W2 │ │W3 │ │W4 │ │W5 │  ← All process parallel │
│          └───┘ └───┘ └───┘ └───┘ └───┘                         │
│                                                                 │
│   Time to process 5 SMS: 100ms (5x faster!)                     │
│                                                                 │
└─────────────────────────────────────────────────────────────────┘
```

### Implementation

```go
type WorkerPool struct {
    workers []*Worker
    queue   *Queue
    wg      sync.WaitGroup
}

func (p *WorkerPool) Start() {
    for _, w := range p.workers {
        p.wg.Add(1)
        go w.run()  // Each worker is a goroutine
    }
}

func (w *Worker) run() {
    defer w.wg.Done()
    for {
        sms, ok := w.queue.Dequeue()  // Blocks until SMS available
        if !ok {
            return  // Queue closed
        }
        w.processSMS(sms)  // Send to provider
    }
}
```

---

## Beego Integration

### Controller (Sherlock Style)

```go
// Like Sherlock's ContactRouter
type SMSController struct {
    beego.Controller
}

// @router /sms [post]
func (c *SMSController) SendSMS() {
    var req struct {
        From    string `json:"from"`
        To      string `json:"to"`
        Message string `json:"message"`
    }

    // Sherlock style: json.Unmarshal
    json.Unmarshal(c.Ctx.Input.RequestBody, &req)

    // Add to queue
    sms := &queue.SMS{...}
    if err := smsQueue.Enqueue(sms); err != nil {
        // Backpressure - queue full
        c.Ctx.Output.SetStatus(503)
        c.Ctx.Output.Header("Retry-After", "5")
        c.Data["json"] = map[string]string{"error": "queue_full"}
        c.ServeJSON()
        return
    }

    // Success - async processing
    c.Ctx.Output.SetStatus(202)  // Accepted, not 200 OK
    c.Data["json"] = map[string]string{"status": "queued"}
    c.ServeJSON()
}
```

### Route Registration

```go
// main.go
beego.BConfig.CopyRequestBody = true  // Required for JSON parsing

beego.Router("/api/sms", &controllers.SMSController{}, "post:SendSMS")
beego.Router("/api/stats", &controllers.SMSController{}, "get:GetStats")
```

---

## Go Channels Deep Dive

### Buffered vs Unbuffered

```go
// Unbuffered channel
ch := make(chan int)
// Sender blocks until receiver is ready

// Buffered channel
ch := make(chan int, 100)
// Sender blocks only when buffer is full
```

### Select for Non-blocking

```go
select {
case ch <- value:
    // Sent successfully
default:
    // Channel full, would have blocked
    // This is how we implement backpressure!
}
```

### Range over Channel

```go
// Worker loop
for sms := range queue {
    // Process sms
    // Loop exits when channel is closed
}
```

---

## Data Flow

```
┌─────────────────────────────────────────────────────────────────────────────┐
│                         COMPLETE FLOW                                        │
└─────────────────────────────────────────────────────────────────────────────┘

POST /api/sms
{"from": "+91123", "to": "+91456", "message": "Hello"}
                    │
                    ▼
┌─────────────────────────────────────────┐
│ SMSController.SendSMS()                  │
│                                          │
│ 1. Parse JSON request                    │
│ 2. Validate fields                       │
│ 3. Create SMS struct                     │
│ 4. Try to enqueue                        │
└─────────────────┬───────────────────────┘
                  │
        ┌─────────┴─────────┐
        ▼                   ▼
   Queue has space      Queue full
        │                   │
        ▼                   ▼
┌───────────────┐   ┌───────────────────┐
│ smsQueue      │   │ Return 503        │
│  .Enqueue()   │   │ Retry-After: 5    │
│ return nil    │   │ "queue_full"      │
└───────┬───────┘   └───────────────────┘
        │
        ▼
┌───────────────┐
│ Return 202    │
│ "queued"      │
└───────┬───────┘
        │
        ▼
┌─────────────────────────────────────────┐
│ Background: Worker.run()                 │
│                                          │
│ 1. sms := <-queue.messages (blocks)      │
│ 2. Send to SMS provider (simulated)      │
│ 3. Report result                         │
│ 4. Loop back to 1                        │
└─────────────────────────────────────────┘
```

---

## Code Quick Reference

### Queue Structure

```go
type Queue struct {
    messages  chan *SMS     // Buffered channel
    capacity  int           // Max size
    queued    int64         // Atomic counter
    processed int64         // Atomic counter
    dropped   int64         // Backpressure counter
}

func NewQueue(capacity int) *Queue {
    return &Queue{
        messages: make(chan *SMS, capacity),
        capacity: capacity,
    }
}
```

### Enqueue with Backpressure

```go
var ErrQueueFull = errors.New("queue is full")

func (q *Queue) Enqueue(sms *SMS) error {
    select {
    case q.messages <- sms:
        atomic.AddInt64(&q.queued, 1)
        return nil
    default:
        atomic.AddInt64(&q.dropped, 1)
        return ErrQueueFull
    }
}
```

### Worker Pool

```go
func NewWorkerPool(q *Queue, numWorkers int) *WorkerPool {
    pool := &WorkerPool{
        workers: make([]*Worker, numWorkers),
        queue:   q,
    }
    for i := 0; i < numWorkers; i++ {
        pool.workers[i] = &Worker{id: i+1, queue: q}
    }
    return pool
}

func (p *WorkerPool) Start() {
    for _, w := range p.workers {
        p.wg.Add(1)
        go w.run()
    }
}
```

---

## Interview Questions & Answers

### Q1: Why use a queue instead of processing directly?

```
A: Decouples API response from SMS sending.

   Without queue: Client waits 500ms for SMS to be sent
   With queue: Client gets response in 1ms, SMS sent in background

   Also:
   - Handles traffic spikes (queue absorbs burst)
   - Controlled load on SMS provider
   - Can retry failed sends
```

### Q2: What is backpressure?

```
A: Signal to producer that consumer can't keep up.

   Implementation: Return error when queue is full
   Response: HTTP 503 with Retry-After header

   Why important:
   - Prevents memory overflow (unbounded queue = OOM)
   - Client knows to slow down
   - System stays healthy under load
```

### Q3: Why buffered channel vs unbuffered?

```
A: Buffered allows async producer-consumer.

   Unbuffered: Producer blocks until consumer ready (tight coupling)
   Buffered: Producer can add multiple items without waiting

   Our case: Buffered with capacity 100
   - Can handle burst of 100 SMS
   - Workers process at their pace
```

### Q4: How would you scale this?

```
A: Multiple dimensions:

   1. More workers: Increase numWorkers (easy)
   2. Larger queue: Increase capacity (trades memory)
   3. Distributed: Redis/Kafka queue (multiple servers)
   4. Sharding: Route by phone number prefix

   For Plivo scale: Kafka + thousands of workers
```

### Q5: What if worker crashes while processing?

```
A: Message could be lost. Solutions:

   1. Acknowledgment: Only remove from queue after success
   2. Dead letter queue: Failed messages go to DLQ
   3. Persistent queue: Redis/Kafka persist to disk
   4. Idempotency: Safe to retry (no duplicate sends)
```

---

## Beego vs Sherlock Comparison

```
┌────────────────────────────────────────────────────────────────────────────┐
│                    SHERLOCK vs SMS QUEUE                                    │
├────────────────────────┬───────────────────────────────────────────────────┤
│ Sherlock               │ SMS Queue                                         │
├────────────────────────┼───────────────────────────────────────────────────┤
│ type ContactRouter     │ type SMSController                                │
│     struct {           │     struct {                                      │
│     BaseApiRouter      │     beego.Controller                              │
│ }                      │ }                                                 │
├────────────────────────┼───────────────────────────────────────────────────┤
│ json.Unmarshal(        │ json.Unmarshal(                                   │
│   c.Ctx.Input.         │   c.Ctx.Input.RequestBody,                        │
│   RequestBody, &req)   │   &req)                                           │
├────────────────────────┼───────────────────────────────────────────────────┤
│ c.Ctx.Output.Json()    │ c.Data["json"] = data                             │
│                        │ c.ServeJSON()                                     │
├────────────────────────┼───────────────────────────────────────────────────┤
│ c.SetStatus(code)      │ c.Ctx.Output.SetStatus(code)                      │
├────────────────────────┼───────────────────────────────────────────────────┤
│ @router /path [method] │ beego.Router("/path",                             │
│ (annotation)           │   &Controller{}, "method:Func")                   │
└────────────────────────┴───────────────────────────────────────────────────┘
```

---

## Project Structure

```
smsqueue/
├── go.mod
├── main.go                 # Beego server + worker pool start
│   ├── Create Queue
│   ├── Create Worker Pool
│   ├── Register Routes
│   └── beego.Run()
│
├── queue/
│   └── queue.go            # Queue + backpressure
│       ├── SMS struct
│       ├── Queue struct
│       ├── Enqueue() (with backpressure)
│       ├── Dequeue()
│       └── Stats()
│
├── worker/
│   └── worker.go           # Worker pool
│       ├── Worker struct
│       ├── WorkerPool struct
│       ├── Start()
│       ├── Stop()
│       └── processSMS()
│
└── controllers/
    └── sms.go              # Beego controllers
        ├── SendSMS()
        ├── BulkSMS()
        └── GetStats()
```

---

## Key Takeaways

```
1. PRODUCER-CONSUMER PATTERN
   - API produces, workers consume
   - Queue decouples them
   - Go channels = perfect for this

2. BACKPRESSURE
   - Return 503 when queue full
   - Don't block, don't crash
   - Client retries later

3. WORKER POOL
   - Multiple goroutines process concurrently
   - Scales with numWorkers
   - Fault tolerant (one fails, others continue)

4. ASYNC PROCESSING
   - API returns 202 Accepted immediately
   - Processing happens in background
   - Fast API response times

5. BEEGO INTEGRATION
   - Similar to Sherlock patterns
   - JSON parsing with RequestBody
   - Controllers + routing
```

---

## Test Commands

```bash
# Start server
cd /Users/admin/go/src/github.com/plivo-prep/smsqueue
go run main.go

# Send SMS
curl -X POST http://localhost:8082/api/sms \
  -H "Content-Type: application/json" \
  -d '{"from": "+91123", "to": "+91456", "message": "Hello"}'

# Get stats
curl http://localhost:8082/api/stats

# Bulk SMS
curl -X POST http://localhost:8082/api/sms/bulk \
  -H "Content-Type: application/json" \
  -d '{"from": "+91123", "to": ["+91111", "+91222", "+91333"], "message": "Bulk"}'

# Stress test (trigger backpressure)
for i in $(seq 1 150); do
  curl -s -X POST http://localhost:8082/api/sms \
    -H "Content-Type: application/json" \
    -d '{"from": "+91123", "to": "+91456", "message": "Test"}' &
done
wait
curl http://localhost:8082/api/stats
```

---

Good luck with your interview! 🚀
