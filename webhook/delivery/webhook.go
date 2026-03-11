package delivery

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"
)

// ============================================================================
// WEBHOOK DELIVERY SYSTEM
// ============================================================================
//
// Problem: Deliver events reliably to customer URLs
//
// Challenges:
//   - Customer server might be down
//   - Network failures
//   - Timeout issues
//
// Solution:
//   - Retry with exponential backoff
//   - Dead letter queue for failed webhooks
//   - Signature for security
//
// ============================================================================

// WebhookEvent represents an event to be delivered
type WebhookEvent struct {
	ID          string                 `json:"id"`
	Type        string                 `json:"type"`        // "sms.delivered", "call.ended"
	Timestamp   time.Time              `json:"timestamp"`
	Data        map[string]interface{} `json:"data"`
	URL         string                 `json:"-"`           // Target URL (not in payload)
	Secret      string                 `json:"-"`           // For signature
	Attempts    int                    `json:"-"`
	LastAttempt time.Time              `json:"-"`
	LastError   string                 `json:"-"`
}

// DeliveryResult represents the outcome of a delivery attempt
type DeliveryResult struct {
	EventID    string
	Success    bool
	StatusCode int
	Error      string
	Attempt    int
	Duration   time.Duration
}

// WebhookDelivery handles webhook delivery with retries
type WebhookDelivery struct {
	maxRetries     int
	baseDelay      time.Duration
	maxDelay       time.Duration
	timeout        time.Duration
	client         *http.Client
	deadLetterQueue []WebhookEvent
	mu             sync.Mutex
	results        []DeliveryResult
}

// NewWebhookDelivery creates a new webhook delivery system
func NewWebhookDelivery() *WebhookDelivery {
	return &WebhookDelivery{
		maxRetries: 5,                        // Max 5 attempts
		baseDelay:  1 * time.Second,          // Start with 1 second
		maxDelay:   32 * time.Second,         // Max 32 seconds between retries
		timeout:    10 * time.Second,         // HTTP timeout
		client: &http.Client{
			Timeout: 10 * time.Second,
		},
		deadLetterQueue: make([]WebhookEvent, 0),
		results:         make([]DeliveryResult, 0),
	}
}

// ============================================================================
// EXPONENTIAL BACKOFF
// ============================================================================
//
// Retry delays: 1s → 2s → 4s → 8s → 16s (doubles each time)
//
// Why?
//   - If server is down, immediate retry won't help
//   - Give server time to recover
//   - Prevent overwhelming a struggling server
//
// ============================================================================

// calculateBackoff returns delay for given attempt number
// Attempt 1: 1s, Attempt 2: 2s, Attempt 3: 4s, etc.
func (wd *WebhookDelivery) calculateBackoff(attempt int) time.Duration {
	delay := wd.baseDelay * (1 << uint(attempt-1)) // 2^(attempt-1) * baseDelay
	if delay > wd.maxDelay {
		delay = wd.maxDelay
	}
	return delay
}

// ============================================================================
// SIGNATURE GENERATION (Security)
// ============================================================================
//
// HMAC-SHA256 signature prevents:
//   - Fake webhooks from attackers
//   - Payload tampering
//
// Customer verifies: HMAC(payload, secret) == X-Webhook-Signature header
//
// ============================================================================

// generateSignature creates HMAC-SHA256 signature
func generateSignature(payload []byte, secret string) string {
	h := hmac.New(sha256.New, []byte(secret))
	h.Write(payload)
	return hex.EncodeToString(h.Sum(nil))
}

// ============================================================================
// DELIVERY WITH RETRY
// ============================================================================

// Deliver attempts to deliver webhook with retries
func (wd *WebhookDelivery) Deliver(event WebhookEvent) DeliveryResult {
	var lastResult DeliveryResult

	for attempt := 1; attempt <= wd.maxRetries; attempt++ {
		event.Attempts = attempt
		event.LastAttempt = time.Now()

		result := wd.attemptDelivery(event, attempt)
		lastResult = result

		wd.mu.Lock()
		wd.results = append(wd.results, result)
		wd.mu.Unlock()

		if result.Success {
			return result
		}

		// Don't wait after last attempt
		if attempt < wd.maxRetries {
			backoff := wd.calculateBackoff(attempt)
			fmt.Printf("  Retry %d failed, waiting %v before next attempt...\n", attempt, backoff)
			time.Sleep(backoff)
		}
	}

	// All retries failed - add to dead letter queue
	event.LastError = lastResult.Error
	wd.mu.Lock()
	wd.deadLetterQueue = append(wd.deadLetterQueue, event)
	wd.mu.Unlock()

	fmt.Printf("  ❌ Event %s moved to dead letter queue after %d attempts\n", event.ID, wd.maxRetries)
	return lastResult
}

// attemptDelivery makes a single delivery attempt
func (wd *WebhookDelivery) attemptDelivery(event WebhookEvent, attempt int) DeliveryResult {
	start := time.Now()

	// Prepare payload
	payload, err := json.Marshal(event)
	if err != nil {
		return DeliveryResult{
			EventID: event.ID,
			Success: false,
			Error:   fmt.Sprintf("JSON marshal error: %v", err),
			Attempt: attempt,
		}
	}

	// Create request
	req, err := http.NewRequest("POST", event.URL, bytes.NewBuffer(payload))
	if err != nil {
		return DeliveryResult{
			EventID: event.ID,
			Success: false,
			Error:   fmt.Sprintf("Request creation error: %v", err),
			Attempt: attempt,
		}
	}

	// Set headers
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Webhook-ID", event.ID)
	req.Header.Set("X-Webhook-Attempt", fmt.Sprintf("%d", attempt))
	req.Header.Set("X-Webhook-Timestamp", event.Timestamp.Format(time.RFC3339))

	// Add signature if secret provided
	if event.Secret != "" {
		signature := generateSignature(payload, event.Secret)
		req.Header.Set("X-Webhook-Signature", signature)
	}

	// Send request
	resp, err := wd.client.Do(req)
	duration := time.Since(start)

	if err != nil {
		return DeliveryResult{
			EventID:  event.ID,
			Success:  false,
			Error:    fmt.Sprintf("HTTP error: %v", err),
			Attempt:  attempt,
			Duration: duration,
		}
	}
	defer resp.Body.Close()

	// Check response - 2xx is success
	success := resp.StatusCode >= 200 && resp.StatusCode < 300

	result := DeliveryResult{
		EventID:    event.ID,
		Success:    success,
		StatusCode: resp.StatusCode,
		Attempt:    attempt,
		Duration:   duration,
	}

	if !success {
		result.Error = fmt.Sprintf("HTTP %d", resp.StatusCode)
	}

	return result
}

// DeliverAsync delivers webhook in background
func (wd *WebhookDelivery) DeliverAsync(event WebhookEvent) {
	go func() {
		result := wd.Deliver(event)
		if result.Success {
			fmt.Printf("✅ Event %s delivered successfully (attempt %d)\n", event.ID, result.Attempt)
		} else {
			fmt.Printf("❌ Event %s failed: %s\n", event.ID, result.Error)
		}
	}()
}

// GetDeadLetterQueue returns failed webhooks for manual retry
func (wd *WebhookDelivery) GetDeadLetterQueue() []WebhookEvent {
	wd.mu.Lock()
	defer wd.mu.Unlock()
	return append([]WebhookEvent{}, wd.deadLetterQueue...)
}

// GetResults returns all delivery results
func (wd *WebhookDelivery) GetResults() []DeliveryResult {
	wd.mu.Lock()
	defer wd.mu.Unlock()
	return append([]DeliveryResult{}, wd.results...)
}

// ClearDeadLetterQueue clears the dead letter queue
func (wd *WebhookDelivery) ClearDeadLetterQueue() {
	wd.mu.Lock()
	defer wd.mu.Unlock()
	wd.deadLetterQueue = make([]WebhookEvent, 0)
}
