# Webhook Delivery System - Complete Learning Guide

> Flight mein padhne ke liye complete documentation

---

## Project Overview

```
┌─────────────────────────────────────────────────────────────────┐
│                 WEBHOOK DELIVERY SYSTEM                         │
│                                                                 │
│   Problem: Deliver events reliably to customer URLs             │
│   Solution: Retry with exponential backoff + Dead Letter Queue  │
└─────────────────────────────────────────────────────────────────┘
```

---

## Real World Use Case

```
┌─────────────────────────────────────────────────────────────────┐
│                    PLIVO WEBHOOK FLOW                           │
│                                                                 │
│   1. Customer sends SMS via Plivo API                           │
│   2. SMS gets delivered to recipient                            │
│   3. Plivo sends webhook to customer's URL:                     │
│      POST https://customer.com/webhook                          │
│      {"event": "sms.delivered", "message_id": "msg_123"}        │
│                                                                 │
│   Problem: What if customer's server is down?                   │
│   Solution: Retry with exponential backoff!                     │
│                                                                 │
└─────────────────────────────────────────────────────────────────┘
```

---

## Architecture

```
┌─────────────────────────────────────────────────────────────────────────────┐
│                         WEBHOOK DELIVERY FLOW                                │
│                                                                              │
│   Event Created                                                              │
│        │                                                                     │
│        ▼                                                                     │
│   ┌─────────────┐     Success?     ┌─────────────┐                          │
│   │   Deliver   │────── Yes ──────►│    Done     │                          │
│   │  Attempt 1  │                  └─────────────┘                          │
│   └─────────────┘                                                           │
│        │ No                                                                  │
│        ▼                                                                     │
│   Wait 1 second                                                              │
│        │                                                                     │
│        ▼                                                                     │
│   ┌─────────────┐     Success?     ┌─────────────┐                          │
│   │   Deliver   │────── Yes ──────►│    Done     │                          │
│   │  Attempt 2  │                  └─────────────┘                          │
│   └─────────────┘                                                           │
│        │ No                                                                  │
│        ▼                                                                     │
│   Wait 2 seconds (doubled!)                                                  │
│        │                                                                     │
│        ▼                                                                     │
│   ┌─────────────┐                                                           │
│   │   Deliver   │     ... continues until max retries ...                   │
│   │  Attempt 3  │                                                           │
│   └─────────────┘                                                           │
│        │                                                                     │
│        ▼ (All failed)                                                        │
│   ┌─────────────────┐                                                        │
│   │ Dead Letter     │  ← Failed webhooks stored for manual retry            │
│   │ Queue (DLQ)     │                                                        │
│   └─────────────────┘                                                        │
│                                                                              │
└─────────────────────────────────────────────────────────────────────────────┘
```

---

## Exponential Backoff

### What is it?

```
Retry delays that DOUBLE each time:

Attempt 1: Fail → Wait 1 second
Attempt 2: Fail → Wait 2 seconds
Attempt 3: Fail → Wait 4 seconds
Attempt 4: Fail → Wait 8 seconds
Attempt 5: Fail → Wait 16 seconds
Attempt 6: Give up → Move to Dead Letter Queue
```

### Why Exponential?

```
┌─────────────────────────────────────────────────────────────────┐
│                    WHY NOT FIXED DELAY?                         │
│                                                                 │
│   Fixed 1s delay:                                               │
│   Server down for 1 hour = 3600 requests (hammering!)           │
│                                                                 │
│   Exponential backoff:                                          │
│   1s + 2s + 4s + 8s + 16s = 31 seconds, then give up           │
│   Only 5 requests, not 3600!                                    │
│                                                                 │
│   Benefits:                                                     │
│   - Gives server time to recover                                │
│   - Doesn't overwhelm struggling server                         │
│   - Saves resources                                             │
│                                                                 │
└─────────────────────────────────────────────────────────────────┘
```

### Formula

```go
delay = baseDelay * (2 ^ (attempt - 1))

// With baseDelay = 1 second:
// Attempt 1: 1 * 2^0 = 1 second
// Attempt 2: 1 * 2^1 = 2 seconds
// Attempt 3: 1 * 2^2 = 4 seconds
// Attempt 4: 1 * 2^3 = 8 seconds
// Attempt 5: 1 * 2^4 = 16 seconds

func calculateBackoff(attempt int) time.Duration {
    delay := baseDelay * (1 << uint(attempt-1))  // 1 << n = 2^n
    if delay > maxDelay {
        delay = maxDelay
    }
    return delay
}
```

---

## Dead Letter Queue (DLQ)

### What is it?

```
┌─────────────────────────────────────────────────────────────────┐
│                    DEAD LETTER QUEUE                            │
│                                                                 │
│   Storage for webhooks that failed ALL retry attempts           │
│                                                                 │
│   Purpose:                                                      │
│   - Don't lose important events                                 │
│   - Allow manual investigation                                  │
│   - Retry later when server is fixed                            │
│                                                                 │
│   Contents:                                                     │
│   ┌─────────────────────────────────────────────────────────┐  │
│   │ Event ID: evt_001                                        │  │
│   │ Type: sms.delivered                                      │  │
│   │ URL: https://customer.com/webhook                        │  │
│   │ Attempts: 5                                              │  │
│   │ Last Error: Connection refused                           │  │
│   │ Last Attempt: 2024-01-15 10:30:00                       │  │
│   └─────────────────────────────────────────────────────────┘  │
│                                                                 │
└─────────────────────────────────────────────────────────────────┘
```

---

## HMAC Signature (Security)

### Problem

```
Attacker sends fake webhook to customer:
POST https://customer.com/webhook
{"event": "payment.received", "amount": 1000000}

Customer thinks it's from Plivo, processes fake payment!
```

### Solution: HMAC-SHA256 Signature

```
┌─────────────────────────────────────────────────────────────────┐
│                    SIGNATURE FLOW                               │
│                                                                 │
│   Plivo Side:                                                   │
│   1. payload = {"event": "sms.delivered", ...}                  │
│   2. signature = HMAC-SHA256(payload, customer_secret)          │
│   3. Send with header: X-Webhook-Signature: abc123...           │
│                                                                 │
│   Customer Side:                                                │
│   1. Receive webhook                                            │
│   2. Compute: expected = HMAC-SHA256(body, my_secret)           │
│   3. Compare: if signature == expected → Valid!                 │
│                                                                 │
│   Attacker can't generate valid signature without secret!       │
│                                                                 │
└─────────────────────────────────────────────────────────────────┘
```

### Code

```go
import (
    "crypto/hmac"
    "crypto/sha256"
    "encoding/hex"
)

func generateSignature(payload []byte, secret string) string {
    h := hmac.New(sha256.New, []byte(secret))
    h.Write(payload)
    return hex.EncodeToString(h.Sum(nil))
}

// Customer verification:
func verifySignature(payload []byte, signature, secret string) bool {
    expected := generateSignature(payload, secret)
    return hmac.Equal([]byte(signature), []byte(expected))
}
```

---

## Data Flow

```
┌─────────────────────────────────────────────────────────────────────────────┐
│                         DELIVERY FLOW                                        │
└─────────────────────────────────────────────────────────────────────────────┘

Create WebhookEvent
    │
    ├── ID: "evt_001"
    ├── Type: "sms.delivered"
    ├── Data: {"message_id": "msg_123", "status": "delivered"}
    ├── URL: "https://customer.com/webhook"
    └── Secret: "customer_secret_key"
    │
    ▼
WebhookDelivery.Deliver(event)
    │
    ▼
┌─────────────────────────────────────────┐
│ attemptDelivery()                        │
│                                          │
│ 1. JSON encode event                     │
│ 2. Create HTTP POST request              │
│ 3. Set headers:                          │
│    - Content-Type: application/json      │
│    - X-Webhook-ID: evt_001               │
│    - X-Webhook-Signature: abc123...      │
│    - X-Webhook-Attempt: 1                │
│ 4. Send request                          │
│ 5. Check response (2xx = success)        │
└─────────────────┬───────────────────────┘
                  │
        ┌─────────┴─────────┐
        ▼                   ▼
   ┌─────────┐         ┌─────────┐
   │ Success │         │ Failed  │
   │ (2xx)   │         │         │
   └────┬────┘         └────┬────┘
        │                   │
        ▼                   ▼
   ┌─────────┐         ┌─────────────────┐
   │  Done!  │         │ Wait backoff    │
   └─────────┘         │ Retry...        │
                       │ Until max tries │
                       └────────┬────────┘
                                │
                                ▼
                       ┌─────────────────┐
                       │ Dead Letter     │
                       │ Queue           │
                       └─────────────────┘
```

---

## Code Quick Reference

### WebhookEvent Structure

```go
type WebhookEvent struct {
    ID          string                 `json:"id"`
    Type        string                 `json:"type"`
    Timestamp   time.Time              `json:"timestamp"`
    Data        map[string]interface{} `json:"data"`
    URL         string                 // Target URL
    Secret      string                 // For signature
    Attempts    int                    // Retry count
    LastError   string                 // Last failure reason
}
```

### Exponential Backoff

```go
func (wd *WebhookDelivery) calculateBackoff(attempt int) time.Duration {
    delay := wd.baseDelay * (1 << uint(attempt-1))
    if delay > wd.maxDelay {
        delay = wd.maxDelay
    }
    return delay
}
```

### Delivery with Retry

```go
func (wd *WebhookDelivery) Deliver(event WebhookEvent) DeliveryResult {
    for attempt := 1; attempt <= wd.maxRetries; attempt++ {
        result := wd.attemptDelivery(event, attempt)

        if result.Success {
            return result  // Done!
        }

        // Wait before retry
        if attempt < wd.maxRetries {
            backoff := wd.calculateBackoff(attempt)
            time.Sleep(backoff)
        }
    }

    // All retries failed - add to DLQ
    wd.deadLetterQueue = append(wd.deadLetterQueue, event)
    return lastResult
}
```

---

## Interview Questions & Answers

### Q1: Why exponential backoff instead of fixed delay?

```
A: Prevents overwhelming a struggling server.

   Fixed 1s delay: Server down 1 hour = 3600 retry requests
   Exponential: 1s, 2s, 4s, 8s, 16s = only 5 requests, then give up

   Also gives server more time to recover between retries.
```

### Q2: What is a Dead Letter Queue?

```
A: Storage for messages that failed all delivery attempts.

   Purpose:
   - Don't lose important events
   - Manual investigation possible
   - Can retry later when customer fixes their server

   Real-world: AWS SQS has DLQ, Kafka has DLQ, RabbitMQ has DLQ
```

### Q3: Why HMAC-SHA256 for signature?

```
A: Prevents fake webhooks.

   Without signature: Attacker can send fake events to customer
   With signature: Only Plivo (with secret) can generate valid signature

   HMAC specifically because:
   - Resistant to length extension attacks
   - Widely supported
   - Fast computation
```

### Q4: What happens if webhook consistently fails?

```
A: After max retries, move to Dead Letter Queue.

   Options for DLQ items:
   1. Alert operations team
   2. Customer dashboard shows failed webhooks
   3. Manual retry button
   4. Automatic retry after longer delay (hours/days)
```

### Q5: How would you scale this?

```
A: Multiple strategies:

   1. Queue-based: Put events in Redis/Kafka queue, workers process
   2. Async: Don't block main request, fire-and-forget to queue
   3. Rate limiting: Per-customer delivery rate limits
   4. Circuit breaker: If customer consistently fails, pause deliveries
```

---

## Project Structure

```
webhook/
├── go.mod
├── main.go                 # Demo/test
└── delivery/
    └── webhook.go          # Core logic
        ├── WebhookEvent    # Event struct
        ├── WebhookDelivery # Delivery system
        ├── Deliver()       # Retry logic
        ├── attemptDelivery # Single attempt
        ├── calculateBackoff # Exponential delay
        └── generateSignature # HMAC-SHA256
```

---

## Key Takeaways

```
1. EXPONENTIAL BACKOFF
   - Delays double: 1s → 2s → 4s → 8s → 16s
   - Prevents overwhelming failing servers
   - Industry standard pattern

2. DEAD LETTER QUEUE
   - Store failed events for later
   - Don't lose important data
   - Allow manual retry

3. HMAC SIGNATURE
   - Proves webhook is from legitimate source
   - Customer verifies with shared secret
   - Prevents fake webhook attacks

4. RETRY LIMITS
   - Don't retry forever
   - Max attempts (e.g., 5)
   - Move to DLQ after max
```

---

## Comparison with Other Projects

```
┌────────────────────┬─────────────────────────────────────────────┐
│ Project            │ Key Concept                                 │
├────────────────────┼─────────────────────────────────────────────┤
│ Call Manager       │ State Machine (valid transitions)           │
│ Rate Limiter       │ Token Bucket (allow burst, limit rate)      │
│ Webhook Delivery   │ Exponential Backoff (reliable delivery)     │
│ SMS Queue          │ Producer-Consumer (async processing)        │
└────────────────────┴─────────────────────────────────────────────┘
```

---

Good luck with your interview! 🚀
