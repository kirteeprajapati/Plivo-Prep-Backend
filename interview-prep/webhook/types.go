package webhook

import (
	"time"
)

// ============================================================================
// WEBHOOK TYPES - Data structures
// ============================================================================
//
// Webhook kya hai?
//
//   ┌──────────────────────────────────────────────────────────────────────┐
//   │  PLIVO                              CUSTOMER                         │
//   │    │                                   │                             │
//   │    │──── SMS Delivered ────────────────│                             │
//   │    │                                   │                             │
//   │    │     "Bhai, tere SMS deliver       │                             │
//   │    │      ho gayi, yeh le details"     │                             │
//   │    │                                   │                             │
//   │    │──── POST https://customer.com ───►│                             │
//   │    │     {                             │                             │
//   │    │       "event": "sms.delivered",   │                             │
//   │    │       "message_id": "msg_123"     │                             │
//   │    │     }                             │                             │
//   │                                                                      │
//   └──────────────────────────────────────────────────────────────────────┘
//

// Webhook - Ek webhook request ka representation
type Webhook struct {
	ID          string                 `json:"id"`           // Unique identifier
	URL         string                 `json:"url"`          // Customer ka callback URL
	Payload     map[string]interface{} `json:"payload"`      // Data bhejne ka
	Status      WebhookStatus          `json:"status"`       // Current status
	Attempts    int                    `json:"attempts"`     // Kitni baar try kiya
	MaxAttempts int                    `json:"max_attempts"` // Maximum retries allowed
	NextRetry   time.Time              `json:"next_retry"`   // Kab retry karna hai
	LastError   string                 `json:"last_error"`   // Last error message
	CreatedAt   time.Time              `json:"created_at"`
	DeliveredAt *time.Time             `json:"delivered_at,omitempty"` // nil agar delivered nahi
}

// ============================================================================
// WEBHOOK STATUS - Possible states
// ============================================================================
//
// State Flow:
//
//   ┌─────────┐     ┌───────────┐     ┌───────────┐
//   │ PENDING │────►│ DELIVERED │     │  FAILED   │
//   └────┬────┘     └───────────┘     └───────────┘
//        │                                  ▲
//        │         ┌──────────┐             │
//        └────────►│ RETRYING │─────────────┘
//                  └────┬─────┘             (max attempts)
//                       │
//                       └───────────────────┘
//                         (success)
//

type WebhookStatus string

const (
	StatusPending   WebhookStatus = "pending"   // Queue mein hai
	StatusRetrying  WebhookStatus = "retrying"  // Retry scheduled hai
	StatusDelivered WebhookStatus = "delivered" // Successfully delivered
	StatusFailed    WebhookStatus = "failed"    // Permanently failed
)

// ============================================================================
// WEBHOOK CONFIG - Configuration options
// ============================================================================
//
// Parameters:
//   MaxAttempts  - Kitni baar retry karna hai (default: 5)
//   InitialDelay - Pehla retry kitni der baad (default: 1 sec)
//   MaxDelay     - Maximum delay between retries (default: 5 min)
//   Timeout      - HTTP request timeout (default: 10 sec)
//
// Exponential Backoff:
//   Attempt 1 fail: Wait 1 sec   (InitialDelay * 2^0)
//   Attempt 2 fail: Wait 2 sec   (InitialDelay * 2^1)
//   Attempt 3 fail: Wait 4 sec   (InitialDelay * 2^2)
//   Attempt 4 fail: Wait 8 sec   (InitialDelay * 2^3)
//   Attempt 5 fail: GIVE UP
//

type WebhookConfig struct {
	MaxAttempts     int           // Maximum retry attempts
	InitialDelay    time.Duration // First retry delay
	MaxDelay        time.Duration // Maximum delay cap
	Timeout         time.Duration // HTTP request timeout
	SignatureSecret string        // HMAC secret for signing webhooks
	QueueSize       int           // Job queue buffer size
	NumWorkers      int           // Number of worker goroutines
}

// DefaultConfig - Sensible defaults
func DefaultConfig() WebhookConfig {
	return WebhookConfig{
		MaxAttempts:     5,
		InitialDelay:    1 * time.Second,
		MaxDelay:        5 * time.Minute,
		Timeout:         10 * time.Second,
		SignatureSecret: "change-this-in-production",
		QueueSize:       1000,
		NumWorkers:      5,
	}
}

// ============================================================================
// WEBHOOK EVENTS - Common event types
// ============================================================================
//
// Plivo ke context mein commonly used events:
//

// Event types
const (
	// SMS Events
	EventSMSQueued    = "sms.queued"
	EventSMSSent      = "sms.sent"
	EventSMSDelivered = "sms.delivered"
	EventSMSFailed    = "sms.failed"

	// Call Events
	EventCallInitiated = "call.initiated"
	EventCallRinging   = "call.ringing"
	EventCallAnswered  = "call.answered"
	EventCallCompleted = "call.completed"
	EventCallFailed    = "call.failed"

	// WhatsApp Events
	EventWhatsAppSent      = "whatsapp.sent"
	EventWhatsAppDelivered = "whatsapp.delivered"
	EventWhatsAppRead      = "whatsapp.read"
)

// ============================================================================
// HELPER FUNCTIONS
// ============================================================================

// NewWebhook - Create a new webhook
func NewWebhook(url string, payload map[string]interface{}, config WebhookConfig) *Webhook {
	return &Webhook{
		ID:          generateID(),
		URL:         url,
		Payload:     payload,
		Status:      StatusPending,
		Attempts:    0,
		MaxAttempts: config.MaxAttempts,
		NextRetry:   time.Now(),
		CreatedAt:   time.Now(),
	}
}

// IsTerminal - Kya webhook final state mein hai?
func (w *Webhook) IsTerminal() bool {
	return w.Status == StatusDelivered || w.Status == StatusFailed
}

// CanRetry - Kya retry kar sakte hain?
func (w *Webhook) CanRetry() bool {
	return w.Attempts < w.MaxAttempts && w.Status != StatusDelivered
}
