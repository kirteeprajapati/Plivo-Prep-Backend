package main

import (
	"fmt"
	"log"
	"net/http"

	"github.com/plivo-prep/callmanager/api"
	"github.com/plivo-prep/callmanager/call"
)

func main() {
	// Step 1: Manager banao (calls store karega)
	manager := call.NewManager()

	// Step 2: Handler banao (manager inject karo)
	handler := api.NewHandler(manager)

	// Step 3: Routes register karo
	handler.RegisterRoutes()

	// Step 4: Server start karo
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

	log.Fatal(http.ListenAndServe(port, nil))
}
