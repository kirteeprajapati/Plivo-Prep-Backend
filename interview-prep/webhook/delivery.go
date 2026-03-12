// ============================================================================
// WEBHOOK DELIVERY SYSTEM
// ============================================================================
//
// Yeh package reliable webhook delivery implement karta hai with retries.
//
// PLIVO CONTEXT:
//   SMS deliver hua → Customer ke server ko notify karo
//   Call end hua → Customer ko batao
//
// KEY CONCEPTS:
//   1. Exponential Backoff - Retry delay badhta jata hai (1s, 2s, 4s, 8s...)
//   2. HMAC Signature - Security ke liye (fake webhooks se bachao)
//   3. Dead Letter Queue (DLQ) - Failed webhooks store karo for manual review
//   4. Worker Pool - Multiple goroutines parallel mein kaam karte hain
//
// ARCHITECTURE:
//
//   ┌──────────────┐     ┌─────────────┐     ┌──────────────┐
//   │   Submit()   │────►│   pending   │────►│   Workers    │
//   │              │     │   channel   │     │ (goroutines) │
//   └──────────────┘     └─────────────┘     └──────┬───────┘
//                                                   │
//                              ┌────────────────────┤
//                              │                    │
//                              ▼                    ▼
//                        ┌──────────┐        ┌───────────┐
//                        │   DLQ    │        │  Success  │
//                        │ (failed) │        │  Result   │
//                        └──────────┘        └───────────┘
//
package webhook

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync"
	"sync/atomic"
	"time"
)

var (
	ErrMaxRetriesExceeded = errors.New("max retries exceeded")
	ErrDeliveryFailed     = errors.New("webhook delivery failed")
)

// ============================================================================
// WEBHOOK STRUCT - Ek webhook request ka representation
// ============================================================================
//
// Har webhook mein yeh information hoti hai:
//   - URL: Customer ka callback URL (https://customer.com/webhook)
//   - Payload: Data jo bhejne ka hai (JSON format)
//   - Secret: HMAC signature ke liye
//   - RetryCount: Kitni baar try ho chuka
//
type Webhook struct {
	ID          string
	URL         string
	Payload     map[string]interface{}
	Secret      string // For HMAC signature
	MaxRetries  int
	RetryCount  int
	CreatedAt   time.Time
	LastAttempt time.Time
	StatusCode  int
	Error       string
}

// DeliveryResult represents the outcome of a delivery attempt
type DeliveryResult struct {
	WebhookID  string
	Success    bool
	StatusCode int
	Error      error
	Attempts   int
	Duration   time.Duration
}

// ============================================================================
// WEBHOOK DELIVERY SERVICE
// ============================================================================
//
// Main service jo webhooks deliver karta hai:
//   - pending channel: Queue mein webhooks wait karte hain
//   - dlq (Dead Letter Queue): Failed webhooks yahan jaate hain
//   - workers: Goroutines jo queue se uthake deliver karte hain
//
// Thread Safety:
//   - sync.Mutex: DLQ access ke liye
//   - atomic: Stats update ke liye (delivered, failed, retried)
//   - context: Graceful shutdown ke liye
//
type WebhookDelivery struct {
	client     *http.Client
	baseDelay  time.Duration
	maxDelay   time.Duration
	maxRetries int

	// Queues
	pending chan *Webhook
	dlq     []*Webhook // Dead Letter Queue
	results chan *DeliveryResult

	// Stats
	delivered int64
	failed    int64
	retried   int64

	// Concurrency control
	mu         sync.Mutex
	ctx        context.Context
	cancel     context.CancelFunc
	wg         sync.WaitGroup
	numWorkers int
}

// Config for webhook delivery
type Config struct {
	NumWorkers  int
	QueueSize   int
	BaseDelay   time.Duration // Starting retry delay
	MaxDelay    time.Duration // Maximum retry delay
	MaxRetries  int
	HTTPTimeout time.Duration
}

// DefaultConfig returns sensible defaults
func DefaultConfig() Config {
	return Config{
		NumWorkers:  5,
		QueueSize:   1000,
		BaseDelay:   time.Second,
		MaxDelay:    30 * time.Second,
		MaxRetries:  5,
		HTTPTimeout: 10 * time.Second,
	}
}

// New creates a webhook delivery system
func New(cfg Config) *WebhookDelivery {
	ctx, cancel := context.WithCancel(context.Background())

	return &WebhookDelivery{
		client: &http.Client{
			Timeout: cfg.HTTPTimeout,
		},
		baseDelay:  cfg.BaseDelay,
		maxDelay:   cfg.MaxDelay,
		maxRetries: cfg.MaxRetries,
		pending:    make(chan *Webhook, cfg.QueueSize),
		dlq:        make([]*Webhook, 0),
		results:    make(chan *DeliveryResult, cfg.QueueSize),
		numWorkers: cfg.NumWorkers,
		ctx:        ctx,
		cancel:     cancel,
	}
}

// Start begins processing webhooks
func (wd *WebhookDelivery) Start() {
	for i := 0; i < wd.numWorkers; i++ {
		wd.wg.Add(1)
		go wd.worker()
	}
}

// worker processes webhooks from the queue
func (wd *WebhookDelivery) worker() {
	defer wd.wg.Done()

	for {
		select {
		case <-wd.ctx.Done():
			return
		case webhook := <-wd.pending:
			wd.deliver(webhook)
		}
	}
}

// ============================================================================
// DELIVER - Webhook bhejne ka main logic
// ============================================================================
//
// Flow:
//   1. Retry loop start karo (0 to MaxRetries)
//   2. HTTP POST request banao
//   3. HMAC signature add karo (agar secret hai)
//   4. Request bhejo
//   5. Response check karo:
//      - 2xx = Success ✅
//      - 5xx = Server error, RETRY karo
//      - 4xx = Client error, RETRY MAT KARO (wrong URL, invalid data)
//   6. Fail hua toh exponential backoff ke saath wait karo
//   7. Max retries exceed? → DLQ mein daalo
//
// IMPORTANT: 4xx pe retry NAHI karte!
//   Kyun? Agar customer ka URL galat hai ya data invalid hai,
//   toh 100 baar try karne se bhi kaam nahi banega.
//   Sirf server errors (5xx) pe retry karte hain.
//
func (wd *WebhookDelivery) deliver(webhook *Webhook) {
	startTime := time.Now()

	for attempt := 0; attempt <= webhook.MaxRetries; attempt++ {
		webhook.RetryCount = attempt
		webhook.LastAttempt = time.Now()

		// Create request
		payload, _ := json.Marshal(webhook.Payload)
		req, err := http.NewRequestWithContext(wd.ctx, "POST", webhook.URL, bytes.NewReader(payload))
		if err != nil {
			webhook.Error = err.Error()
			continue
		}

		// Set headers
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Webhook-ID", webhook.ID)
		req.Header.Set("X-Webhook-Timestamp", fmt.Sprintf("%d", time.Now().Unix()))

		// Add HMAC signature if secret is provided
		// INTERVIEW TIP: HMAC prevents fake webhooks
		if webhook.Secret != "" {
			signature := generateSignature(payload, webhook.Secret)
			req.Header.Set("X-Webhook-Signature", signature)
		}

		// Make request
		resp, err := wd.client.Do(req)
		if err != nil {
			webhook.Error = err.Error()
			atomic.AddInt64(&wd.retried, 1)

			// Calculate backoff delay
			delay := wd.calculateBackoff(attempt)
			select {
			case <-wd.ctx.Done():
				return
			case <-time.After(delay):
				continue
			}
		}

		webhook.StatusCode = resp.StatusCode
		io.Copy(io.Discard, resp.Body) // Drain body
		resp.Body.Close()

		// Success (2xx status code)
		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			atomic.AddInt64(&wd.delivered, 1)
			wd.sendResult(&DeliveryResult{
				WebhookID:  webhook.ID,
				Success:    true,
				StatusCode: resp.StatusCode,
				Attempts:   attempt + 1,
				Duration:   time.Since(startTime),
			})
			return
		}

		// Retry on 5xx errors
		if resp.StatusCode >= 500 {
			atomic.AddInt64(&wd.retried, 1)
			webhook.Error = fmt.Sprintf("server error: %d", resp.StatusCode)
			delay := wd.calculateBackoff(attempt)
			select {
			case <-wd.ctx.Done():
				return
			case <-time.After(delay):
				continue
			}
		}

		// Client error (4xx) - don't retry
		// INTERVIEW TIP: Know when NOT to retry
		webhook.Error = fmt.Sprintf("client error: %d", resp.StatusCode)
		break
	}

	// All retries exhausted - move to DLQ
	atomic.AddInt64(&wd.failed, 1)
	wd.addToDLQ(webhook)

	wd.sendResult(&DeliveryResult{
		WebhookID:  webhook.ID,
		Success:    false,
		StatusCode: webhook.StatusCode,
		Error:      errors.New(webhook.Error),
		Attempts:   webhook.RetryCount + 1,
		Duration:   time.Since(startTime),
	})
}

// ============================================================================
// EXPONENTIAL BACKOFF - Retry delay calculate karo
// ============================================================================
//
// Formula: delay = baseDelay * 2^attempt
//
//   Attempt 0: 1 sec  * 2^0 = 1 sec
//   Attempt 1: 1 sec  * 2^1 = 2 sec
//   Attempt 2: 1 sec  * 2^2 = 4 sec
//   Attempt 3: 1 sec  * 2^3 = 8 sec
//   Attempt 4: 1 sec  * 2^4 = 16 sec
//
// Kyun Exponential?
//   - Server down hai toh turant retry karne se kya fayda?
//   - Thoda wait karo, server recover ho sakta hai
//   - Baar baar try karne se server pe aur load padega
//   - Exponential = Smart waiting
//
// MaxDelay cap:
//   Warna delay 1 hour ya 1 day ho jayega!
//   MaxDelay = 30 sec (usually)
//
// Bit Shifting:
//   1 << attempt = 2^attempt
//   1 << 0 = 1, 1 << 1 = 2, 1 << 2 = 4, 1 << 3 = 8
//
func (wd *WebhookDelivery) calculateBackoff(attempt int) time.Duration {
	delay := wd.baseDelay * time.Duration(1<<uint(attempt)) // 2^attempt

	if delay > wd.maxDelay {
		delay = wd.maxDelay
	}

	return delay
}

// generateSignature creates HMAC-SHA256 signature
// INTERVIEW TIP: HMAC allows receiver to verify sender authenticity
func generateSignature(payload []byte, secret string) string {
	h := hmac.New(sha256.New, []byte(secret))
	h.Write(payload)
	return hex.EncodeToString(h.Sum(nil))
}

// VerifySignature verifies a webhook signature
// INTERVIEW TIP: This is what the receiver uses
func VerifySignature(payload []byte, secret, signature string) bool {
	expected := generateSignature(payload, secret)
	return hmac.Equal([]byte(expected), []byte(signature))
}

// Submit adds a webhook for delivery
func (wd *WebhookDelivery) Submit(webhook *Webhook) error {
	if webhook.MaxRetries == 0 {
		webhook.MaxRetries = wd.maxRetries
	}
	webhook.CreatedAt = time.Now()

	select {
	case wd.pending <- webhook:
		return nil
	default:
		return errors.New("webhook queue is full")
	}
}

// ============================================================================
// DEAD LETTER QUEUE (DLQ) - Failed webhooks ka graveyard
// ============================================================================
//
// DLQ kya hai?
//   Jab webhook max retries ke baad bhi fail ho jaye,
//   toh use "dead" maan lete hain aur DLQ mein daaal dete hain.
//
// Kyun chahiye?
//   - Manual review ke liye (kya galat hua?)
//   - Customer support ke liye (debug karna ho)
//   - Later retry ke liye (RetryDLQ function)
//   - Audit trail (record rakho ki fail hua)
//
// Production mein:
//   - DLQ ko database mein store karo
//   - Alerting lagao (X webhooks fail? → Page on-call)
//   - Dashboard pe dikhao
//
func (wd *WebhookDelivery) addToDLQ(webhook *Webhook) {
	wd.mu.Lock()
	defer wd.mu.Unlock()
	wd.dlq = append(wd.dlq, webhook)
}

// GetDLQ returns failed webhooks for manual processing
func (wd *WebhookDelivery) GetDLQ() []*Webhook {
	wd.mu.Lock()
	defer wd.mu.Unlock()
	result := make([]*Webhook, len(wd.dlq))
	copy(result, wd.dlq)
	return result
}

// ClearDLQ empties the dead letter queue
func (wd *WebhookDelivery) ClearDLQ() {
	wd.mu.Lock()
	defer wd.mu.Unlock()
	wd.dlq = wd.dlq[:0]
}

// RetryDLQ moves all DLQ items back to pending
func (wd *WebhookDelivery) RetryDLQ() int {
	wd.mu.Lock()
	dlqCopy := make([]*Webhook, len(wd.dlq))
	copy(dlqCopy, wd.dlq)
	wd.dlq = wd.dlq[:0]
	wd.mu.Unlock()

	retried := 0
	for _, webhook := range dlqCopy {
		webhook.RetryCount = 0 // Reset retry count
		if err := wd.Submit(webhook); err == nil {
			retried++
		}
	}
	return retried
}

func (wd *WebhookDelivery) sendResult(result *DeliveryResult) {
	select {
	case wd.results <- result:
	default:
		// Results channel full, drop
	}
}

// Results returns the results channel
func (wd *WebhookDelivery) Results() <-chan *DeliveryResult {
	return wd.results
}

// Stats returns delivery statistics
type Stats struct {
	Delivered int64
	Failed    int64
	Retried   int64
	Pending   int
	DLQSize   int
}

func (wd *WebhookDelivery) Stats() Stats {
	wd.mu.Lock()
	dlqSize := len(wd.dlq)
	wd.mu.Unlock()

	return Stats{
		Delivered: atomic.LoadInt64(&wd.delivered),
		Failed:    atomic.LoadInt64(&wd.failed),
		Retried:   atomic.LoadInt64(&wd.retried),
		Pending:   len(wd.pending),
		DLQSize:   dlqSize,
	}
}

// Stop gracefully shuts down the delivery system
func (wd *WebhookDelivery) Stop() {
	wd.cancel()
	wd.wg.Wait()
	close(wd.results)
}
