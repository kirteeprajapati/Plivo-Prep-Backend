package main

import (
	"fmt"

	beego "github.com/beego/beego/v2/server/web"
	"github.com/plivo-prep/ratelimiter/controllers"
	"github.com/plivo-prep/ratelimiter/limiter"
	"github.com/plivo-prep/ratelimiter/middleware"
)

// ============================================================================
// MAIN - APPLICATION ENTRY POINT
// ============================================================================
//
// Flow:
//   1. Create Rate Limiter (100 burst, 10 req/sec)
//   2. Create Middleware
//   3. Register Filter (runs before every /api/* request)
//   4. Register Routes
//   5. Start Server
//
// ============================================================================

func main() {
	// ┌─────────────────────────────────────────────────────────────────────┐
	// │ Step 1: Create Rate Limiter                                         │
	// │                                                                     │
	// │ Parameters:                                                         │
	// │   - capacity (100): Allow burst of 100 requests                     │
	// │   - refillRate (10): Long-term average of 10 req/sec                │
	// │                                                                     │
	// │ Real Plivo example:                                                 │
	// │   - SMS API: 100 messages/second per account                        │
	// │   - Voice API: 50 concurrent calls per account                      │
	// └─────────────────────────────────────────────────────────────────────┘

	rl := limiter.NewRateLimiter(100, 10)

	// Set custom limit for premium account (demo)
	rl.SetCustomLimit("premium_api_key_123", 1000, 100)

	// ┌─────────────────────────────────────────────────────────────────────┐
	// │ Step 2: Create Middleware                                           │
	// └─────────────────────────────────────────────────────────────────────┘

	rateLimitMiddleware := middleware.NewRateLimitMiddleware(rl)

	// ┌─────────────────────────────────────────────────────────────────────┐
	// │ Step 3: Register Filter                                             │
	// │                                                                     │
	// │ Sherlock style:                                                     │
	// │   beego.InsertFilter("/api/*", beego.BeforeRouter,                  │
	// │       middleware.APIAuthorizationFilter)                            │
	// │                                                                     │
	// │ Our rate limit filter:                                              │
	// │   - Runs before every /api/* request                                │
	// │   - Checks if request is within rate limit                          │
	// │   - Returns 429 if exceeded                                         │
	// └─────────────────────────────────────────────────────────────────────┘

	beego.InsertFilter("/api/*", beego.BeforeRouter, rateLimitMiddleware.BeegoFilter)

	// ┌─────────────────────────────────────────────────────────────────────┐
	// │ Step 4: Register Routes                                             │
	// │                                                                     │
	// │ Sherlock style (router.go):                                         │
	// │   beego.NSRouter("/", &api.ContactRouter{})                         │
	// │                                                                     │
	// │ Simpler direct routing:                                             │
	// └─────────────────────────────────────────────────────────────────────┘

	beego.Router("/api/test", &controllers.APIController{}, "get:Get")
	beego.Router("/api/sms", &controllers.APIController{}, "post:SendSMS")
	beego.Router("/api/call", &controllers.APIController{}, "post:MakeCall")

	// ┌─────────────────────────────────────────────────────────────────────┐
	// │ Step 5: Print info and start server                                 │
	// └─────────────────────────────────────────────────────────────────────┘

	fmt.Println("╔══════════════════════════════════════════════════════════════╗")
	fmt.Println("║              RATE LIMITER - PLIVO STYLE                      ║")
	fmt.Println("╠══════════════════════════════════════════════════════════════╣")
	fmt.Println("║  Server: http://localhost:8080                               ║")
	fmt.Println("║                                                              ║")
	fmt.Println("║  Rate Limits:                                                ║")
	fmt.Println("║    Default: 100 burst, 10 req/sec                            ║")
	fmt.Println("║    Premium: 1000 burst, 100 req/sec                          ║")
	fmt.Println("║                                                              ║")
	fmt.Println("║  Endpoints:                                                  ║")
	fmt.Println("║    GET  /api/test  - Test endpoint                           ║")
	fmt.Println("║    POST /api/sms   - Send SMS (simulated)                    ║")
	fmt.Println("║    POST /api/call  - Make call (simulated)                   ║")
	fmt.Println("║                                                              ║")
	fmt.Println("║  Headers:                                                    ║")
	fmt.Println("║    X-API-Key: your_api_key (for per-account limiting)        ║")
	fmt.Println("╚══════════════════════════════════════════════════════════════╝")
	fmt.Println("")

	// Start server on port 8080
	beego.Run(":8080")
}

// ============================================================================
// TEST COMMANDS
// ============================================================================
//
// 1. Simple test (uses IP-based limiting):
//    curl http://localhost:8080/api/test
//
// 2. With API key:
//    curl -H "X-API-Key: my_api_key" http://localhost:8080/api/test
//
// 3. Test rate limiting (run 15 times quickly):
//    for i in {1..15}; do curl -s http://localhost:8080/api/test; echo ""; done
//
// 4. Send SMS:
//    curl -X POST http://localhost:8080/api/sms \
//      -H "Content-Type: application/json" \
//      -H "X-API-Key: my_api_key" \
//      -d '{"to": "+1234567890", "from": "+0987654321", "message": "Hello!"}'
//
// 5. Premium API key (higher limit):
//    curl -H "X-API-Key: premium_api_key_123" http://localhost:8080/api/test
//
// ============================================================================
