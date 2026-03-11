package main

import (
	"fmt"

	beego "github.com/beego/beego/v2/server/web"
	"github.com/plivo-prep/smsqueue/controllers"
	"github.com/plivo-prep/smsqueue/queue"
	"github.com/plivo-prep/smsqueue/worker"
)

// ============================================================================
// SMS QUEUE SYSTEM - PLIVO STYLE
// ============================================================================
//
// Architecture:
//
//   ┌─────────────┐     ┌─────────────┐     ┌─────────────┐
//   │   API       │────►│   Queue     │────►│  Workers    │
//   │  (Beego)    │     │ (Buffered)  │     │  (Pool)     │
//   └─────────────┘     └─────────────┘     └─────────────┘
//        │                    │                    │
//   POST /api/sms      Backpressure          Send to Provider
//                      if full
//
// ============================================================================

func main() {
	// Enable request body copy for JSON parsing (Sherlock style)
	beego.BConfig.CopyRequestBody = true

	fmt.Println("╔══════════════════════════════════════════════════════════════╗")
	fmt.Println("║              SMS QUEUE SYSTEM - PLIVO STYLE                  ║")
	fmt.Println("╠══════════════════════════════════════════════════════════════╣")
	fmt.Println("║  Features:                                                   ║")
	fmt.Println("║    - Bounded queue with backpressure                         ║")
	fmt.Println("║    - Worker pool (concurrent processing)                     ║")
	fmt.Println("║    - 503 when queue full (tells client to slow down)         ║")
	fmt.Println("║                                                              ║")
	fmt.Println("║  Endpoints:                                                  ║")
	fmt.Println("║    POST /api/sms       - Send single SMS                     ║")
	fmt.Println("║    POST /api/sms/bulk  - Send bulk SMS                       ║")
	fmt.Println("║    GET  /api/stats     - Queue statistics                    ║")
	fmt.Println("╚══════════════════════════════════════════════════════════════╝")
	fmt.Println("")

	// ┌─────────────────────────────────────────────────────────────────────┐
	// │ Step 1: Create bounded queue                                        │
	// │                                                                     │
	// │ Capacity = 100 means:                                               │
	// │   - Max 100 SMS can wait in queue                                   │
	// │   - 101st SMS will get 503 (backpressure)                           │
	// └─────────────────────────────────────────────────────────────────────┘

	smsQueue := queue.NewQueue(100)
	controllers.SetQueue(smsQueue)

	fmt.Println("📦 Queue created (capacity: 100)")

	// ┌─────────────────────────────────────────────────────────────────────┐
	// │ Step 2: Create and start worker pool                                │
	// │                                                                     │
	// │ 5 workers = 5 concurrent SMS sends                                  │
	// └─────────────────────────────────────────────────────────────────────┘

	pool := worker.NewWorkerPool(smsQueue, 5)
	pool.Start()

	// ┌─────────────────────────────────────────────────────────────────────┐
	// │ Step 3: Register Beego routes                                       │
	// │                                                                     │
	// │ Sherlock style:                                                     │
	// │   beego.NSRouter("/sms", &api.SMSController{})                     │
	// └─────────────────────────────────────────────────────────────────────┘

	beego.Router("/api/sms", &controllers.SMSController{}, "post:SendSMS")
	beego.Router("/api/sms/bulk", &controllers.SMSController{}, "post:BulkSMS")
	beego.Router("/api/stats", &controllers.SMSController{}, "get:GetStats")

	// ┌─────────────────────────────────────────────────────────────────────┐
	// │ Step 4: Start server                                                │
	// └─────────────────────────────────────────────────────────────────────┘

	fmt.Println("")
	fmt.Println("🌐 Server: http://localhost:8082")
	fmt.Println("")

	beego.Run(":8082")
}
