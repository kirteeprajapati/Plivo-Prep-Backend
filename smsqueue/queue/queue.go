package queue

import (
	"errors"
	"sync"
	"sync/atomic"
	"time"
)

// ============================================================================
// SMS QUEUE WITH BACKPRESSURE
// ============================================================================
//
// Producer-Consumer Pattern:
//
//   API Request ──► Queue ──► Workers ──► SMS Provider (Plivo/Twilio)
//   (Producer)      (Buffer)  (Consumer)
//
// Backpressure:
//   - Queue full? Reject new messages (don't overwhelm system)
//   - Tells producer to slow down
//
// ============================================================================

// SMS represents a message to be sent
type SMS struct {
	ID        string
	From      string
	To        string
	Message   string
	Priority  int       // 1=high, 2=normal, 3=low
	CreatedAt time.Time
	Status    string    // "queued", "processing", "sent", "failed"
}

// SMSResult represents the result of sending an SMS
type SMSResult struct {
	SMS       *SMS
	Success   bool
	Error     string
	SentAt    time.Time
	Duration  time.Duration
	WorkerID  int
}

// Queue implements a bounded queue with backpressure
type Queue struct {
	messages    chan *SMS
	results     chan SMSResult
	capacity    int
	queued      int64        // Atomic counter
	processed   int64        // Atomic counter
	dropped     int64        // Rejected due to backpressure
	mu          sync.RWMutex
}

// NewQueue creates a queue with given capacity
// When queue is full, new messages are rejected (backpressure)
func NewQueue(capacity int) *Queue {
	return &Queue{
		messages: make(chan *SMS, capacity),
		results:  make(chan SMSResult, capacity),
		capacity: capacity,
	}
}

// ============================================================================
// BACKPRESSURE IMPLEMENTATION
// ============================================================================
//
// Two strategies:
//   1. Block: Producer waits until space available (can cause cascading delays)
//   2. Drop: Reject message immediately, return error (what we use)
//
// We use Drop strategy:
//   - API returns 503 Service Unavailable
//   - Client can retry later
//   - System stays healthy
//
// ============================================================================

var ErrQueueFull = errors.New("queue is full, try again later")

// Enqueue adds SMS to queue
// Returns error if queue is full (backpressure)
func (q *Queue) Enqueue(sms *SMS) error {
	sms.CreatedAt = time.Now()
	sms.Status = "queued"

	select {
	case q.messages <- sms:
		atomic.AddInt64(&q.queued, 1)
		return nil
	default:
		// Queue full - backpressure!
		atomic.AddInt64(&q.dropped, 1)
		return ErrQueueFull
	}
}

// EnqueueWithTimeout tries to enqueue with timeout
func (q *Queue) EnqueueWithTimeout(sms *SMS, timeout time.Duration) error {
	sms.CreatedAt = time.Now()
	sms.Status = "queued"

	select {
	case q.messages <- sms:
		atomic.AddInt64(&q.queued, 1)
		return nil
	case <-time.After(timeout):
		atomic.AddInt64(&q.dropped, 1)
		return ErrQueueFull
	}
}

// Dequeue gets next SMS from queue (blocks if empty)
func (q *Queue) Dequeue() (*SMS, bool) {
	sms, ok := <-q.messages
	if ok {
		sms.Status = "processing"
	}
	return sms, ok
}

// ReportResult sends result back
func (q *Queue) ReportResult(result SMSResult) {
	atomic.AddInt64(&q.processed, 1)
	select {
	case q.results <- result:
	default:
		// Results channel full, drop (just for monitoring anyway)
	}
}

// GetResults returns results channel for monitoring
func (q *Queue) GetResults() <-chan SMSResult {
	return q.results
}

// Close closes the queue
func (q *Queue) Close() {
	close(q.messages)
}

// Stats returns queue statistics
func (q *Queue) Stats() QueueStats {
	return QueueStats{
		Capacity:  q.capacity,
		Pending:   len(q.messages),
		Queued:    atomic.LoadInt64(&q.queued),
		Processed: atomic.LoadInt64(&q.processed),
		Dropped:   atomic.LoadInt64(&q.dropped),
	}
}

// QueueStats holds queue statistics
type QueueStats struct {
	Capacity  int
	Pending   int
	Queued    int64
	Processed int64
	Dropped   int64
}
