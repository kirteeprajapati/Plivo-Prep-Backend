package worker

import (
	"fmt"
	"math/rand"
	"sync"
	"time"

	"github.com/plivo-prep/smsqueue/queue"
)

// ============================================================================
// WORKER POOL - CONSUMER PATTERN
// ============================================================================
//
// Multiple workers process messages concurrently:
//
//   Queue ──┬──► Worker 1 ──► Send SMS
//           ├──► Worker 2 ──► Send SMS
//           ├──► Worker 3 ──► Send SMS
//           └──► Worker N ──► Send SMS
//
// Benefits:
//   - Parallel processing
//   - Better throughput
//   - Fault tolerance (one worker fails, others continue)
//
// ============================================================================

// Worker processes SMS from queue
type Worker struct {
	id     int
	queue  *queue.Queue
	stop   chan struct{}
	wg     *sync.WaitGroup
}

// WorkerPool manages multiple workers
type WorkerPool struct {
	workers []*Worker
	queue   *queue.Queue
	wg      sync.WaitGroup
	running bool
	mu      sync.Mutex
}

// NewWorkerPool creates a pool of workers
func NewWorkerPool(q *queue.Queue, numWorkers int) *WorkerPool {
	pool := &WorkerPool{
		workers: make([]*Worker, numWorkers),
		queue:   q,
	}

	for i := 0; i < numWorkers; i++ {
		pool.workers[i] = &Worker{
			id:    i + 1,
			queue: q,
			stop:  make(chan struct{}),
			wg:    &pool.wg,
		}
	}

	return pool
}

// Start starts all workers
func (p *WorkerPool) Start() {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.running {
		return
	}

	p.running = true
	for _, w := range p.workers {
		p.wg.Add(1)
		go w.run()
	}

	fmt.Printf("🚀 Started %d workers\n", len(p.workers))
}

// Stop stops all workers gracefully
func (p *WorkerPool) Stop() {
	p.mu.Lock()
	defer p.mu.Unlock()

	if !p.running {
		return
	}

	// Close queue first (workers will exit when queue is empty)
	p.queue.Close()

	// Wait for all workers to finish
	p.wg.Wait()
	p.running = false

	fmt.Println("🛑 All workers stopped")
}

// run is the worker's main loop
func (w *Worker) run() {
	defer w.wg.Done()

	fmt.Printf("  Worker %d started\n", w.id)

	for {
		sms, ok := w.queue.Dequeue()
		if !ok {
			// Queue closed, exit
			fmt.Printf("  Worker %d exiting (queue closed)\n", w.id)
			return
		}

		result := w.processSMS(sms)
		w.queue.ReportResult(result)
	}
}

// processSMS simulates sending SMS
func (w *Worker) processSMS(sms *queue.SMS) queue.SMSResult {
	start := time.Now()

	// Simulate API call to SMS provider (50-200ms)
	delay := time.Duration(50+rand.Intn(150)) * time.Millisecond
	time.Sleep(delay)

	// Simulate 95% success rate
	success := rand.Float32() < 0.95

	result := queue.SMSResult{
		SMS:      sms,
		Success:  success,
		SentAt:   time.Now(),
		Duration: time.Since(start),
		WorkerID: w.id,
	}

	if success {
		sms.Status = "sent"
		fmt.Printf("  ✅ Worker %d sent SMS %s to %s (%v)\n", w.id, sms.ID, sms.To, result.Duration)
	} else {
		sms.Status = "failed"
		result.Error = "simulated failure"
		fmt.Printf("  ❌ Worker %d failed SMS %s (%v)\n", w.id, sms.ID, result.Duration)
	}

	return result
}

// GetWorkerCount returns number of workers
func (p *WorkerPool) GetWorkerCount() int {
	return len(p.workers)
}
