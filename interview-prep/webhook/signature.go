package webhook

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"time"
)

// ============================================================================
// WEBHOOK SIGNATURE - Security ke liye HMAC signing
// ============================================================================
//
// Problem:
//   ┌──────────────────────────────────────────────────────────────────────┐
//   │  Koi bhi customer ke webhook URL pe fake request bhej sakta hai!     │
//   │                                                                      │
//   │  Attacker ──── POST https://customer.com/webhook ────►               │
//   │               {"event": "sms.delivered", "message_id": "fake"}       │
//   │                                                                      │
//   │  Customer: "Yeh real hai ya fake? Kaise pata chalega?"               │
//   └──────────────────────────────────────────────────────────────────────┘
//
// Solution: HMAC Signature
//   ┌──────────────────────────────────────────────────────────────────────┐
//   │  Plivo:                                                              │
//   │    1. Payload + Secret se signature banao                            │
//   │    2. Header mein signature bhejo                                    │
//   │                                                                      │
//   │  Customer:                                                           │
//   │    1. Same calculation karo apni side pe                             │
//   │    2. Match kare? → Real hai ✅                                      │
//   │    3. Match nahi? → Fake hai ❌                                      │
//   └──────────────────────────────────────────────────────────────────────┘
//
// HMAC-SHA256:
//   HMAC = Hash-based Message Authentication Code
//   SHA256 = Secure Hash Algorithm (256-bit output)
//
//   signature = HMAC-SHA256(payload, secret)
//

// ============================================================================
// GENERATE SIGNATURE - Plivo side
// ============================================================================
//
// Algorithm:
//   1. Payload ko bytes mein convert karo
//   2. HMAC-SHA256 calculate karo with secret
//   3. Hex encode karo (readable string)
//
// Output: 64 character hex string
//   Example: "a1b2c3d4e5f6..." (64 chars)
//

func GenerateSignature(payload []byte, secret string) string {
	// HMAC object banao with SHA256 hash function
	mac := hmac.New(sha256.New, []byte(secret))

	// Payload write karo
	mac.Write(payload)

	// Hash calculate karo aur hex encode karo
	return hex.EncodeToString(mac.Sum(nil))
}

// ============================================================================
// VERIFY SIGNATURE - Customer side
// ============================================================================
//
// Customer apne server pe yeh check karega:
//
//   received_signature = request.Header["X-Webhook-Signature"]
//   expected_signature = HMAC-SHA256(request.Body, my_secret)
//
//   if received == expected:
//       # Valid webhook, process it
//   else:
//       # Fake webhook, reject it
//

func VerifySignature(payload []byte, receivedSignature, secret string) bool {
	// Expected signature calculate karo
	expectedSignature := GenerateSignature(payload, secret)

	// Constant-time comparison (timing attack se bachne ke liye)
	// Regular == use karna UNSAFE hai!
	return hmac.Equal([]byte(expectedSignature), []byte(receivedSignature))
}

// ============================================================================
// WHY CONSTANT-TIME COMPARISON?
// ============================================================================
//
// Timing Attack:
//   Regular string comparison:
//     "abcdef" == "xbcdef" → 1st char mismatch → FAST fail
//     "abcdef" == "abcxef" → 4th char mismatch → SLOWER fail
//
//   Attacker time measure karke guess kar sakta hai!
//
// hmac.Equal():
//   Har comparison same time leta hai
//   Attacker ko koi information nahi milti
//

// ============================================================================
// SIGNATURE WITH TIMESTAMP - Replay attack prevention
// ============================================================================
//
// Problem: Replay Attack
//   ┌──────────────────────────────────────────────────────────────────────┐
//   │  Attacker intercept karta hai valid webhook:                         │
//   │                                                                      │
//   │  Plivo ──── Webhook ────► Customer                                   │
//   │                  │                                                   │
//   │                  └─────► Attacker (copy kar liya)                    │
//   │                                                                      │
//   │  Later:                                                              │
//   │  Attacker ──── Same Webhook ────► Customer                           │
//   │  (Valid signature hai kyunki copy kiya tha!)                         │
//   └──────────────────────────────────────────────────────────────────────┘
//
// Solution: Timestamp include karo
//   1. Current timestamp signature mein include karo
//   2. Customer check kare: timestamp 5 minute se purana? → Reject
//

// SignedPayload - Timestamp ke saath signed payload
type SignedPayload struct {
	Payload   []byte
	Timestamp int64  // Unix timestamp
	Signature string // HMAC signature
}

// GenerateSignedPayload - Timestamp ke saath signature
func GenerateSignedPayload(payload []byte, secret string) SignedPayload {
	timestamp := time.Now().Unix()

	// Timestamp + Payload combine karo
	dataToSign := fmt.Sprintf("%d.%s", timestamp, string(payload))

	signature := GenerateSignature([]byte(dataToSign), secret)

	return SignedPayload{
		Payload:   payload,
		Timestamp: timestamp,
		Signature: signature,
	}
}

// VerifySignedPayload - Timestamp check ke saath verification
//
// maxAge: Maximum allowed age (e.g., 5 minutes)
//
func VerifySignedPayload(sp SignedPayload, secret string, maxAge time.Duration) error {
	// Step 1: Timestamp check karo
	webhookTime := time.Unix(sp.Timestamp, 0)
	age := time.Since(webhookTime)

	if age > maxAge {
		return fmt.Errorf("webhook too old: %v (max: %v)", age, maxAge)
	}

	// Future timestamp bhi reject karo (clock skew allowance ke saath)
	if age < -1*time.Minute {
		return fmt.Errorf("webhook timestamp in future")
	}

	// Step 2: Signature verify karo
	dataToSign := fmt.Sprintf("%d.%s", sp.Timestamp, string(sp.Payload))
	expectedSignature := GenerateSignature([]byte(dataToSign), secret)

	if !hmac.Equal([]byte(expectedSignature), []byte(sp.Signature)) {
		return fmt.Errorf("invalid signature")
	}

	return nil // ✅ Valid!
}

// ============================================================================
// WEBHOOK HEADERS - Standard headers bhejne ke liye
// ============================================================================

// WebhookHeaders - Headers jo webhook request mein jaate hain
type WebhookHeaders struct {
	WebhookID        string // X-Webhook-ID
	WebhookTimestamp string // X-Webhook-Timestamp
	WebhookSignature string // X-Webhook-Signature
	ContentType      string // Content-Type
	UserAgent        string // User-Agent
}

// GenerateHeaders - Webhook request ke liye headers banao
func GenerateHeaders(webhookID string, payload []byte, secret string) WebhookHeaders {
	sp := GenerateSignedPayload(payload, secret)

	return WebhookHeaders{
		WebhookID:        webhookID,
		WebhookTimestamp: fmt.Sprintf("%d", sp.Timestamp),
		WebhookSignature: sp.Signature,
		ContentType:      "application/json",
		UserAgent:        "Plivo-Webhook/1.0",
	}
}
