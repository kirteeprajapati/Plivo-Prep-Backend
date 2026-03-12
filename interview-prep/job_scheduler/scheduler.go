// Package scheduler implements a queue-based job scheduler with backpressure handling.
//
// INTERVIEW TIP: This is a classic Plivo pattern - they handle millions of SMS/calls.
// Key concepts to discuss:
// 1. Bounded queues for memory control
// 2. Backpressure to prevent system overload
// 3. Worker pools for concurrent processing
// 4. Graceful shutdown with WaitGroup
// 5. Priority queues for job ordering
package scheduler

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"time"
)

// Common errors
var (
	ErrQueueFull      = errors.New("queue is full, backpressure applied")
	ErrSchedulerStopped = errors.New("scheduler has been stopped")
	ErrJobTimeout     = errors.New("job execution timed out")
)

// JobStatus represents the current state of a job
type JobStatus string

const (
	StatusPending   JobStatus = "pending"
	StatusRunning   JobStatus = "running"
	StatusCompleted JobStatus = "completed"
	StatusFailed    JobStatus = "failed"
	StatusRetrying  JobStatus = "retrying"
)

// Priority levels for job scheduling
// INTERVIEW TIP: Priority queues are essential for real systems
type Priority int

const (
	PriorityLow    Priority = 0
	PriorityNormal Priority = 1
	PriorityHigh   Priority = 2
)

// Job represents a unit of work to be processed
type Job struct {
	ID        string
	Type      string                 // e.g., "sms", "webhook", "transcription"
	Payload   map[string]interface{} // Flexible payload
	Priority  Priority
	CreatedAt time.Time
	Timeout   time.Duration // Max execution time

	// Retry configuration
	MaxRetries  int
	RetryCount  int
	RetryDelay  time.Duration

	// Internal tracking
	Status    JobStatus
	Error     error
	StartedAt time.Time
	EndedAt   time.Time
}

// JobResult represents the outcome of job processing
type JobResult struct {
	JobID     string
	Success   bool
	Error     error
	Duration  time.Duration
	Timestamp time.Time
}

// JobHandler is the function signature for job processors
// INTERVIEW TIP: Using context allows cancellation and timeouts
type JobHandler func(ctx context.Context, job *Job) error

// Scheduler manages job queuing and processing with backpressure
type Scheduler struct {
	// Configuration
	name       string
	queueSize  int
	numWorkers int
	handler    JobHandler

	// Queues - one per priority level for O(1) priority access
	// INTERVIEW TIP: Using separate channels per priority is simpler than heap
	highQueue   chan *Job
	normalQueue chan *Job
	lowQueue    chan *Job

	// Results channel for async result delivery
	results chan *JobResult

	// Stats (use atomic for lock-free counters)
	totalQueued    int64
	totalProcessed int64
	totalFailed    int64
	totalDropped   int64 // Jobs dropped due to backpressure

	// Lifecycle management
	ctx       context.Context
	cancel    context.CancelFunc
	wg        sync.WaitGroup
	stopped   atomic.Bool
	startOnce sync.Once
	stopOnce  sync.Once
}

// Config holds scheduler configuration
type Config struct {
	Name       string
	QueueSize  int           // Size of each priority queue
	NumWorkers int           // Number of concurrent workers
	Handler    JobHandler    // Function to process jobs
}

// New creates a new job scheduler
// INTERVIEW TIP: Always use configuration structs for flexibility
func New(cfg Config) *Scheduler {
	if cfg.QueueSize <= 0 {
		cfg.QueueSize = 1000
	}
	if cfg.NumWorkers <= 0 {
		cfg.NumWorkers = 10
	}

	ctx, cancel := context.WithCancel(context.Background())

	return &Scheduler{
		name:        cfg.Name,
		queueSize:   cfg.QueueSize,
		numWorkers:  cfg.NumWorkers,
		handler:     cfg.Handler,
		highQueue:   make(chan *Job, cfg.QueueSize),
		normalQueue: make(chan *Job, cfg.QueueSize),
		lowQueue:    make(chan *Job, cfg.QueueSize),
		results:     make(chan *JobResult, cfg.QueueSize*3),
		ctx:         ctx,
		cancel:      cancel,
	}
}

// Start begins processing jobs with the configured number of workers
// INTERVIEW TIP: sync.Once ensures Start is idempotent
func (s *Scheduler) Start() {
	s.startOnce.Do(func() {
		for i := 0; i < s.numWorkers; i++ {
			s.wg.Add(1)
			go s.worker(i)
		}
	})
}

// worker is the main processing loop for each worker goroutine
// INTERVIEW TIP: Priority is handled by checking high queue first
func (s *Scheduler) worker(id int) {
	defer s.wg.Done()

	for {
		// Priority selection: high > normal > low
		// INTERVIEW TIP: Explain this is "strict priority" - high always first
		select {
		case <-s.ctx.Done():
			return
		case job := <-s.highQueue:
			s.processJob(job)
		default:
			// High queue empty, try normal
			select {
			case <-s.ctx.Done():
				return
			case job := <-s.highQueue:
				s.processJob(job)
			case job := <-s.normalQueue:
				s.processJob(job)
			default:
				// High and normal empty, try low
				select {
				case <-s.ctx.Done():
					return
				case job := <-s.highQueue:
					s.processJob(job)
				case job := <-s.normalQueue:
					s.processJob(job)
				case job := <-s.lowQueue:
					s.processJob(job)
				}
			}
		}
	}
}

// processJob executes a single job with timeout and retry handling
func (s *Scheduler) processJob(job *Job) {
	job.Status = StatusRunning
	job.StartedAt = time.Now()

	// Create timeout context if specified
	ctx := s.ctx
	if job.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(s.ctx, job.Timeout)
		defer cancel()
	}

	// Execute the handler
	err := s.handler(ctx, job)

	job.EndedAt = time.Now()
	duration := job.EndedAt.Sub(job.StartedAt)

	if err != nil {
		// Check if we should retry
		if job.RetryCount < job.MaxRetries {
			job.RetryCount++
			job.Status = StatusRetrying

			// Exponential backoff for retries
			// INTERVIEW TIP: Always mention exponential backoff
			delay := job.RetryDelay * time.Duration(1<<uint(job.RetryCount-1))
			go func() {
				time.Sleep(delay)
				s.Submit(job) // Re-queue the job
			}()
			return
		}

		job.Status = StatusFailed
		job.Error = err
		atomic.AddInt64(&s.totalFailed, 1)
	} else {
		job.Status = StatusCompleted
	}

	atomic.AddInt64(&s.totalProcessed, 1)

	// Send result (non-blocking)
	select {
	case s.results <- &JobResult{
		JobID:     job.ID,
		Success:   err == nil,
		Error:     err,
		Duration:  duration,
		Timestamp: time.Now(),
	}:
	default:
		// Results channel full, drop result (or log it)
	}
}

// Submit adds a job to the appropriate priority queue.
// Returns ErrQueueFull if backpressure is applied.
//
// INTERVIEW TIP: This is the BACKPRESSURE mechanism - key concept!
// Non-blocking send with select/default pattern
func (s *Scheduler) Submit(job *Job) error {
	if s.stopped.Load() {
		return ErrSchedulerStopped
	}

	if job.CreatedAt.IsZero() {
		job.CreatedAt = time.Now()
	}
	job.Status = StatusPending

	// Select the appropriate queue based on priority
	var queue chan *Job
	switch job.Priority {
	case PriorityHigh:
		queue = s.highQueue
	case PriorityNormal:
		queue = s.normalQueue
	default:
		queue = s.lowQueue
	}

	// Non-blocking send - THIS IS BACKPRESSURE
	// INTERVIEW TIP: Explain that blocking would cause cascading failures
	select {
	case queue <- job:
		atomic.AddInt64(&s.totalQueued, 1)
		return nil
	default:
		atomic.AddInt64(&s.totalDropped, 1)
		return ErrQueueFull
	}
}

// SubmitWithWait tries to submit with a timeout
// INTERVIEW TIP: Gives callers option to wait briefly before backpressure
func (s *Scheduler) SubmitWithWait(job *Job, timeout time.Duration) error {
	if s.stopped.Load() {
		return ErrSchedulerStopped
	}

	var queue chan *Job
	switch job.Priority {
	case PriorityHigh:
		queue = s.highQueue
	case PriorityNormal:
		queue = s.normalQueue
	default:
		queue = s.lowQueue
	}

	select {
	case queue <- job:
		atomic.AddInt64(&s.totalQueued, 1)
		return nil
	case <-time.After(timeout):
		atomic.AddInt64(&s.totalDropped, 1)
		return ErrQueueFull
	case <-s.ctx.Done():
		return ErrSchedulerStopped
	}
}

// Stop gracefully shuts down the scheduler
// INTERVIEW TIP: Graceful shutdown is CRITICAL for production systems
func (s *Scheduler) Stop() {
	s.stopOnce.Do(func() {
		s.stopped.Store(true)
		s.cancel()       // Signal all workers to stop
		s.wg.Wait()      // Wait for all workers to finish
		close(s.results) // Close results channel
	})
}

// DrainAndStop waits for queues to empty before stopping
// INTERVIEW TIP: Sometimes you need to process all pending work
func (s *Scheduler) DrainAndStop(timeout time.Duration) {
	deadline := time.Now().Add(timeout)

	// Wait for queues to drain
	for time.Now().Before(deadline) {
		if len(s.highQueue) == 0 && len(s.normalQueue) == 0 && len(s.lowQueue) == 0 {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}

	s.Stop()
}

// Stats returns current scheduler statistics
type Stats struct {
	Queued      int64
	Processed   int64
	Failed      int64
	Dropped     int64
	HighPending int
	NormPending int
	LowPending  int
}

func (s *Scheduler) Stats() Stats {
	return Stats{
		Queued:      atomic.LoadInt64(&s.totalQueued),
		Processed:   atomic.LoadInt64(&s.totalProcessed),
		Failed:      atomic.LoadInt64(&s.totalFailed),
		Dropped:     atomic.LoadInt64(&s.totalDropped),
		HighPending: len(s.highQueue),
		NormPending: len(s.normalQueue),
		LowPending:  len(s.lowQueue),
	}
}

// Results returns the results channel for async result consumption
func (s *Scheduler) Results() <-chan *JobResult {
	return s.results
}

// QueueDepth returns total pending jobs across all priorities
// INTERVIEW TIP: Use this for monitoring and auto-scaling decisions
func (s *Scheduler) QueueDepth() int {
	return len(s.highQueue) + len(s.normalQueue) + len(s.lowQueue)
}

// DropRate returns the percentage of jobs dropped due to backpressure
func (s *Scheduler) DropRate() float64 {
	queued := atomic.LoadInt64(&s.totalQueued)
	dropped := atomic.LoadInt64(&s.totalDropped)
	total := queued + dropped
	if total == 0 {
		return 0
	}
	return float64(dropped) / float64(total) * 100
}
