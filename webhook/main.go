package main

import (
	"fmt"
	"net/http"
	"time"

	"github.com/plivo-prep/webhook/delivery"
)

func main() {
	fmt.Println("╔══════════════════════════════════════════════════════════════╗")
	fmt.Println("║           WEBHOOK DELIVERY SYSTEM - PLIVO STYLE              ║")
	fmt.Println("╠══════════════════════════════════════════════════════════════╣")
	fmt.Println("║  Features:                                                   ║")
	fmt.Println("║    - Exponential backoff (1s → 2s → 4s → 8s → 16s)          ║")
	fmt.Println("║    - HMAC-SHA256 signature                                   ║")
	fmt.Println("║    - Dead letter queue for failed webhooks                   ║")
	fmt.Println("║    - Max 5 retry attempts                                    ║")
	fmt.Println("╚══════════════════════════════════════════════════════════════╝")
	fmt.Println("")

	// Create webhook delivery system
	wd := delivery.NewWebhookDelivery()

	// Start a simple test server to receive webhooks
	go startTestServer()
	time.Sleep(100 * time.Millisecond)

	// Test 1: Successful delivery
	fmt.Println("=== Test 1: Successful Delivery ===")
	event1 := delivery.WebhookEvent{
		ID:        "evt_001",
		Type:      "sms.delivered",
		Timestamp: time.Now(),
		Data: map[string]interface{}{
			"message_id": "msg_123456",
			"to":         "+919876543210",
			"status":     "delivered",
		},
		URL:    "http://localhost:9999/webhook",
		Secret: "my_secret_key",
	}

	result1 := wd.Deliver(event1)
	fmt.Printf("Result: Success=%v, Attempt=%d, Duration=%v\n\n", result1.Success, result1.Attempt, result1.Duration)

	// Test 2: Failed delivery (wrong URL)
	fmt.Println("=== Test 2: Failed Delivery (will retry) ===")
	event2 := delivery.WebhookEvent{
		ID:        "evt_002",
		Type:      "call.ended",
		Timestamp: time.Now(),
		Data: map[string]interface{}{
			"call_id":  "call_789",
			"duration": 120,
			"status":   "completed",
		},
		URL:    "http://localhost:9998/webhook", // Wrong port - will fail
		Secret: "secret123",
	}

	// Deliver with fewer retries for demo
	result2 := wd.Deliver(event2)
	fmt.Printf("Result: Success=%v, Attempts=%d, Error=%s\n\n", result2.Success, result2.Attempt, result2.Error)

	// Show dead letter queue
	fmt.Println("=== Dead Letter Queue ===")
	dlq := wd.GetDeadLetterQueue()
	fmt.Printf("Failed webhooks in DLQ: %d\n", len(dlq))
	for _, evt := range dlq {
		fmt.Printf("  - Event %s (%s): %s\n", evt.ID, evt.Type, evt.LastError)
	}
}

// Simple test server to receive webhooks
func startTestServer() {
	http.HandleFunc("/webhook", func(w http.ResponseWriter, r *http.Request) {
		fmt.Printf("  📥 Webhook received: %s\n", r.Header.Get("X-Webhook-ID"))
		fmt.Printf("     Signature: %s\n", r.Header.Get("X-Webhook-Signature")[:20]+"...")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"status": "received"}`))
	})
	http.ListenAndServe(":9999", nil)
}
