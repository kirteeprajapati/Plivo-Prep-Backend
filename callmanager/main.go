package main

// ============================================================================
// MAIN.GO - Application ka Entry Point
// ============================================================================
//
// package main = "Main bhai, main executable hoon!"
//
// Go Rules:
//   - Executable program ke liye package main chahiye
//   - package main mein func main() ZAROORI hai
//   - Yahi function sabse pehle run hota hai
//
// Application Architecture:
//
//   ┌──────────────────────────────────────────────────────────────────┐
//   │                          main.go                                 │
//   │                                                                  │
//   │     manager := call.NewManager()                                 │
//   │          │                                                       │
//   │          ▼                                                       │
//   │     handler := api.NewHandler(manager) ◄── Dependency Injection  │
//   │          │                                                       │
//   │          ▼                                                       │
//   │     handler.RegisterRoutes()                                     │
//   │          │                                                       │
//   │          ▼                                                       │
//   │     http.ListenAndServe(":8080", nil)  ◄── Server start!         │
//   └──────────────────────────────────────────────────────────────────┘
//

import (
	"fmt"      // Printing ke liye (fmt.Println)
	"log"      // Logging ke liye (log.Fatal)
	"net/http" // HTTP server ke liye

	// Local packages (humne banaye)
	"github.com/plivo-prep/callmanager/api"  // API handler
	"github.com/plivo-prep/callmanager/call" // Call manager
)

func main() {
	// ========================================================================
	// STEP 1: Manager banao
	// ========================================================================
	//
	// Manager = Saari calls ka storage + business logic
	//
	// Visual:
	//   manager ──► ┌─────────────────────────┐
	//               │      Manager            │
	//               │  ┌───────────────────┐  │
	//               │  │  store: sync.Map  │  │
	//               │  │  (empty)          │  │
	//               │  └───────────────────┘  │
	//               └─────────────────────────┘
	//
	manager := call.NewManager()

	// ========================================================================
	// STEP 2: Handler banao (Dependency Injection)
	// ========================================================================
	//
	// Dependency Injection = Dependencies bahar se dena, andar create nahi
	//
	// BAD (Without DI):
	//   func NewHandler() *Handler {
	//       manager := call.NewManager()  // Handler khud banata hai
	//       return &Handler{manager: manager}
	//   }
	//   - Testing mushkil
	//   - Tight coupling
	//
	// GOOD (With DI ✅):
	//   func NewHandler(manager *call.Manager) *Handler {
	//       return &Handler{manager: manager}  // Bahar se aata hai
	//   }
	//   - Testing easy (mock inject kar sakte ho)
	//   - Loose coupling
	//
	// Visual:
	//   handler ──► ┌─────────────────────────┐
	//               │      Handler            │
	//               │  ┌───────────────────┐  │
	//               │  │  manager: ────────┼──┼──► (Same Manager)
	//               │  └───────────────────┘  │
	//               └─────────────────────────┘
	//
	handler := api.NewHandler(manager)

	// ========================================================================
	// STEP 3: Routes register karo
	// ========================================================================
	//
	// Go ka Default Router (http.DefaultServeMux) mein register:
	//
	//   ┌─────────────────────────────────────────────────┐
	//   │  DefaultServeMux:                              │
	//   │  ┌───────────────┬────────────────────────┐    │
	//   │  │  "/calls"     │  → h.handleCalls       │    │
	//   │  │  "/calls/"    │  → h.handleCallByID    │    │
	//   │  └───────────────┴────────────────────────┘    │
	//   └─────────────────────────────────────────────────┘
	//
	// "/calls" vs "/calls/" difference:
	//   "/calls"  = Exact match (GET /calls, POST /calls)
	//   "/calls/" = Prefix match (/calls/abc123, /calls/abc/answer)
	//
	handler.RegisterRoutes()

	// ========================================================================
	// STEP 4: Server start karo
	// ========================================================================
	//
	// port := ":8080"
	//   ":8080"          = Listen on all interfaces, port 8080
	//   "localhost:8080" = Only localhost
	//   "192.168.1.5:8080" = Only specific IP
	//
	// http.ListenAndServe(port, nil)
	//   port = ":8080"
	//   nil  = Use default router (DefaultServeMux)
	//
	// Yeh function BLOCK karta hai (kabhi return nahi hota)
	// Iske baad ka code kabhi run NAHI hoga (unless server crash ho)
	//
	// log.Fatal(...):
	//   Agar ListenAndServe error return kare:
	//   - Error print karo
	//   - os.Exit(1) - program exit karo
	//
	// Common errors:
	//   "bind: address already in use" = Port pe koi aur chal raha
	//   "bind: permission denied"      = Port < 1024 ke liye root chahiye
	//
	port := ":8080"
	fmt.Println("========================================")
	fmt.Println("  Call Manager API Server")
	fmt.Println("========================================")
	fmt.Println("Server running on http://localhost" + port)
	fmt.Println("")
	fmt.Println("Endpoints:")
	fmt.Println("  POST   /calls              - Create call")
	fmt.Println("  GET    /calls              - List calls")
	fmt.Println("  GET    /calls/{id}         - Get call")
	fmt.Println("  PUT    /calls/{id}/answer  - Answer call")
	fmt.Println("  PUT    /calls/{id}/hold    - Hold call")
	fmt.Println("  PUT    /calls/{id}/end     - End call")
	fmt.Println("========================================")

	// Server start karo - yeh line pe program "hang" hoga (listening)
	log.Fatal(http.ListenAndServe(port, nil))
}
