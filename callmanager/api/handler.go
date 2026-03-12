package api

// ============================================================================
// API HANDLER - HTTP Requests handle karta hai
// ============================================================================
//
// Yeh file NET/HTTP package use karke API endpoints banati hai
// Beego framework ki jagah standard library use kar rahe hain
//
// NET/HTTP ka basic concept:
//
//   ┌─────────────────────────────────────────────────────────────────────────┐
//   │  http.HandleFunc("/path", handlerFunction)                             │
//   │                                                                         │
//   │  handlerFunction(w http.ResponseWriter, r *http.Request)               │
//   │                   │                        │                            │
//   │                   │                        └── Request (client ne kya   │
//   │                   │                            bheja: method, body,     │
//   │                   │                            headers, URL)            │
//   │                   │                                                     │
//   │                   └── ResponseWriter (client ko kya bhejna hai:         │
//   │                       status code, headers, body)                       │
//   └─────────────────────────────────────────────────────────────────────────┘
//

import (
	"encoding/json" // JSON encode/decode ke liye
	"net/http"      // HTTP server aur request handling
	"strings"       // String manipulation (TrimPrefix, Split)

	"github.com/plivo-prep/callmanager/call" // Humara call package
)

// ╔══════════════════════════════════════════════════════════════════════════════╗
// ║                     BEEGO vs NET/HTTP COMPARISON                             ║
// ╠══════════════════════════════════════════════════════════════════════════════╣
// ║  BEEGO (Sherlock)              │  NET/HTTP (This project)                    ║
// ╠══════════════════════════════════════════════════════════════════════════════╣
// ║  beego.Controller              │  Custom Handler struct                      ║
// ║  @router annotation            │  http.HandleFunc()                          ║
// ║  c.Ctx.Input.Param()           │  strings.TrimPrefix() + Split()             ║
// ║  c.Ctx.Output.Json()           │  json.NewEncoder().Encode()                 ║
// ║  c.SetStatus()                 │  w.WriteHeader() / http.Error()             ║
// ║  c.GetString()                 │  r.URL.Query().Get()                        ║
// ║  c.Ctx.Input.RequestBody       │  r.Body                                     ║
// ║  json.Unmarshal(c.Ctx...)      │  json.NewDecoder(r.Body).Decode()           ║
// ╚══════════════════════════════════════════════════════════════════════════════╝
//
// BEEGO = Furnished flat (sab ready milta hai)
// NET/HTTP = Empty plot (khud ghar banana padega, but full control)

// ============================================================================
// HANDLER STRUCT
// ============================================================================
//
// Handler struct HTTP requests handle karta hai
// Isme manager inject hota hai (Dependency Injection pattern)
//
// ┌─────────────────────────────────────────────────────────────────────────┐
// │ BEEGO (Sherlock) - Automatic:                                           │
// │                                                                         │
// │   type ContactRouter struct {                                           │
// │       BaseApiRouter         // Beego controller inherit karta hai       │
// │   }                                                                     │
// │                                                                         │
// │   // BaseApiRouter mein FREE milta hai:                                 │
// │   // - c.Ctx (context with request/response)                            │
// │   // - c.GetString(), c.GetInt() - query params                         │
// │   // - c.BindJSON() - automatic JSON parsing                            │
// │   // - c.ServeJSON() - automatic JSON response                          │
// └─────────────────────────────────────────────────────────────────────────┘
//
// ┌─────────────────────────────────────────────────────────────────────────┐
// │ NET/HTTP (This project) - Manual:                                       │
// │                                                                         │
// │   type Handler struct {                                                 │
// │       manager *call.Manager   // Khud inject karna padta hai            │
// │   }                                                                     │
// │                                                                         │
// │   // Sab kuch MANUALLY karna padta hai:                                 │
// │   // - json.NewDecoder().Decode() - JSON parsing                        │
// │   // - json.NewEncoder().Encode() - JSON response                       │
// │   // - w.WriteHeader() - status code                                    │
// │   // - strings.Split() - URL parsing                                    │
// └─────────────────────────────────────────────────────────────────────────┘
//
// Visual:
//   handler ──► ┌─────────────────────────┐
//               │      Handler            │
//               │  ┌───────────────────┐  │
//               │  │  manager: ────────┼──┼──► Call Manager
//               │  └───────────────────┘  │    (business logic)
//               └─────────────────────────┘
//
type Handler struct {
	manager *call.Manager // Call manager ka pointer (injected dependency)
}

// ============================================================================
// CONSTRUCTOR - NewHandler
// ============================================================================
//
// Constructor function jo Handler banata hai with injected Manager
//
// Dependency Injection kya hai?
//
//   ❌ BAD (Without DI):
//      func NewHandler() *Handler {
//          manager := call.NewManager()  // Handler KHUD banata hai
//          return &Handler{manager: manager}
//      }
//      Problems:
//      - Testing mushkil (fake manager kaise inject karein?)
//      - Tight coupling (Handler ko Manager banana aana chahiye)
//
//   ✅ GOOD (With DI):
//      func NewHandler(manager *call.Manager) *Handler {
//          return &Handler{manager: manager}  // BAHAR se aata hai
//      }
//      Benefits:
//      - Testing easy (mock manager pass kar sakte ho)
//      - Loose coupling (Handler ko sirf Manager USE karna aata hai)
//
// ┌─────────────────────────────────────────────────────────────────────────┐
// │ BEEGO: Constructor ki zaroorat nahi - Beego automatically create karta  │
// │        hai controller instance har request pe                           │
// └─────────────────────────────────────────────────────────────────────────┘
//
func NewHandler(manager *call.Manager) *Handler {
	return &Handler{manager: manager}
}

// ============================================================================
// ROUTE REGISTRATION - Routes register karo
// ============================================================================
//
// http.HandleFunc() Go ke default router (DefaultServeMux) mein route add karta hai
//
// "/calls" vs "/calls/" IMPORTANT difference:
//
//   "/calls" (bina trailing slash):
//   - EXACT match only
//   - Matches: GET /calls, POST /calls
//   - NOT matches: /calls/abc123, /calls/abc/answer
//
//   "/calls/" (trailing slash ke saath):
//   - PREFIX match (jo bhi /calls/ se start ho)
//   - Matches: /calls/abc123, /calls/abc/answer, /calls/xyz/hold
//
// Route Matching Flow:
//
//   Request: GET /calls
//   ┌─────────────────────────────────────────┐
//   │  DefaultServeMux checks:               │
//   │  "/calls" matches? ✅ YES              │
//   │  → h.handleCalls() call hota hai       │
//   └─────────────────────────────────────────┘
//
//   Request: GET /calls/abc123/answer
//   ┌─────────────────────────────────────────┐
//   │  DefaultServeMux checks:               │
//   │  "/calls" matches? ❌ NO (exact nahi)  │
//   │  "/calls/" matches? ✅ YES (prefix)    │
//   │  → h.handleCallByID() call hota hai    │
//   └─────────────────────────────────────────┘
//
// ┌─────────────────────────────────────────────────────────────────────────┐
// │ BEEGO mein routing AUTOMATIC hoti hai via @router annotations:          │
// │   // @router / [get]      → GetAll() automatically call                 │
// │   // @router / [post]     → Post() automatically call                   │
// │   // @router /:id [get]   → Get() automatically call                    │
// └─────────────────────────────────────────────────────────────────────────┘
//
func (h *Handler) RegisterRoutes() {
	http.HandleFunc("/calls", h.handleCalls)    // Exact match: /calls
	http.HandleFunc("/calls/", h.handleCallByID) // Prefix match: /calls/*
}

// ============================================================================
// handleCalls - /calls endpoint handler (LIST + CREATE)
// ============================================================================
//
// Yeh function /calls pe aane wali requests handle karta hai
// GET = List all calls
// POST = Create new call
//
// Parameters explained:
//
//   w http.ResponseWriter
//   ├── Client ko response bhejne ke liye
//   ├── w.Header().Set() = Response headers
//   ├── w.WriteHeader()  = Status code (200, 201, 404, etc.)
//   └── w.Write()        = Response body
//
//   r *http.Request
//   ├── Client ne kya bheja
//   ├── r.Method  = "GET", "POST", "PUT", "DELETE"
//   ├── r.URL     = Request URL
//   ├── r.Body    = Request body (JSON data)
//   └── r.Header  = Request headers
//
// Flow:
//   ┌─────────────────────────────────────────────────────────────────────┐
//   │  Request: POST /calls {"from":"123","to":"456"}                    │
//   │      │                                                              │
//   │      ▼                                                              │
//   │  r.Method = "POST"                                                  │
//   │      │                                                              │
//   │      ▼                                                              │
//   │  switch r.Method                                                    │
//   │      │                                                              │
//   │      ├── case "GET"  → h.listCalls()                                │
//   │      ├── case "POST" → h.createCall() ◄── Yahan jaayega             │
//   │      └── default     → 405 Method Not Allowed                       │
//   └─────────────────────────────────────────────────────────────────────┘
//
// BEEGO mein yeh AUTOMATIC hota hai via @router annotations
//
func (h *Handler) handleCalls(w http.ResponseWriter, r *http.Request) {
	// r.Method = HTTP method (GET, POST, PUT, DELETE)
	// http.MethodGet = "GET" (constant)
	// http.MethodPost = "POST" (constant) 
	switch r.Method {
	case http.MethodGet:
		h.listCalls(w, r) // GET /calls → List all calls
	case http.MethodPost:
		h.createCall(w, r) // POST /calls → Create new call
	default:
		// 405 Method Not Allowed
		// http.Error = shortcut for error response
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	}
}

// ============================================================================
// GET /calls - LIST ALL CALLS
// ============================================================================
//
// Saari active calls ki list return karta hai
//
// Response format:
//   [
//     {"id":"abc123","from":"9876543210","to":"1234567890","state":"RINGING",...},
//     {"id":"def456","from":"1111111111","to":"2222222222","state":"ANSWERED",...}
//   ]
//
// _ *http.Request = Request use nahi kar rahe, toh _ se ignore
//
func (h *Handler) listCalls(w http.ResponseWriter, _ *http.Request) {
	// Step 1: Manager se saari calls ki list lo
	// List() returns []CallSnapshot (JSON-friendly format)
	calls := h.manager.List()

	// Step 2: JSON response bhejo
	//
	// w.Header().Set("Content-Type", "application/json")
	//   - Browser/client ko batao ki response JSON hai
	//   - Yeh WriteHeader() se PEHLE set karna zaroori hai
	//
	// json.NewEncoder(w).Encode(calls)
	//   - w pe encoder banao (ResponseWriter pe directly likhega)
	//   - calls ko JSON mein convert karke w pe likho
	//
	// BEEGO mein yeh ek line mein hota:
	//   c.Ctx.Output.Json(&contacts, true, false)
	//
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(calls)
}

// ============================================================================
// POST /calls - CREATE NEW CALL
// ============================================================================
//
// Nayi call create karta hai
//
// Request format:
//   POST /calls
//   Content-Type: application/json
//   {"from": "9876543210", "to": "1234567890"}
//
// Response format (201 Created):
//   {"id":"abc123","from":"9876543210","to":"1234567890","state":"RINGING",...}
//
// Flow:
//   ┌─────────────────────────────────────────────────────────────────────┐
//   │  1. JSON body parse karo                                           │
//   │  2. Validation (from, to required)                                 │
//   │  3. Manager.Create() call karo                                     │
//   │  4. 201 Created + JSON response bhejo                              │
//   └─────────────────────────────────────────────────────────────────────┘
//
func (h *Handler) createCall(w http.ResponseWriter, r *http.Request) {
	// Anonymous struct - sirf yahan use hoga, alag define nahi kiya
	// JSON tags batate hain ki JSON mein key kya hogi
	var req struct {
		From string `json:"from"` // JSON: "from" → Go: From
		To   string `json:"to"`   // JSON: "to" → Go: To
	}

	// JSON body parse karo
	//
	// json.NewDecoder(r.Body) = r.Body pe decoder banao
	// .Decode(&req) = JSON parse karke req mein daalo
	//
	// &req = req ka address (pointer)
	// Kyun pointer? Decode ko req MODIFY karna hai
	// Bina pointer ke copy jayegi, original change nahi hoga
	//
	// r.Body = io.Reader (stream of bytes)
	// Isko directly read kar sakte ho, Unmarshal jaisa []byte nahi chahiye
	//
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		// JSON parse fail = Bad Request (400)
		// http.Error = shortcut function
		//   - Status code set karta hai
		//   - Content-Type: text/plain set karta hai
		//   - Message body mein likhta hai
		http.Error(w, "Invalid JSON", http.StatusBadRequest)
		return // Early return - aage mat jao
	}

	// Validation - from aur to required hain
	if req.From == "" || req.To == "" {
		http.Error(w, "from and to are required", http.StatusBadRequest)
		return
	}

	// Manager se nayi call create karo
	// Create() internally:
	//   1. New() se Call banata hai (IDLE)
	//   2. Transition(RINGING) karta hai
	//   3. sync.Map mein store karta hai
	newCall := h.manager.Create(req.From, req.To)

	// Response bhejo
	//
	// IMPORTANT ORDER:
	//   1. w.Header().Set() - Headers set karo
	//   2. w.WriteHeader()  - Status code set karo
	//   3. json.Encode()    - Body likho
	//
	// Agar order galat kiya toh headers set nahi honge!
	// 
	// http.StatusCreated = 201
	// 201 = "Resource created successfully"
	//
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated) // 201
	json.NewEncoder(w).Encode(newCall.Snapshot())
}

// ============================================================================
// handleCallByID - /calls/{id} aur /calls/{id}/{action} handler
// ============================================================================
//
// URL patterns:
//   GET    /calls/abc123         → Get single call
//   PUT    /calls/abc123/answer  → Answer call
//   PUT    /calls/abc123/hold    → Hold call
//   DELETE /calls/abc123         → End call
//
// URL Parsing (Manual karna padta hai NET/HTTP mein):
//
//   URL: /calls/abc123/answer
//        │
//        ▼
//   ┌─────────────────────────────────────────────────────────────────────┐
//   │  r.URL.Path = "/calls/abc123/answer"                               │
//   │      │                                                              │
//   │      ▼  strings.TrimPrefix("/calls/")                               │
//   │  path = "abc123/answer"                                             │
//   │      │                                                              │
//   │      ▼  strings.Split("/")                                          │
//   │  parts = ["abc123", "answer"]                                       │
//   │      │                                                              │
//   │      ▼                                                              │
//   │  id = parts[0] = "abc123"                                           │
//   │  action = parts[1] = "answer"                                       │
//   └─────────────────────────────────────────────────────────────────────┘
//
// BEEGO mein yeh AUTOMATIC hota hai:
//   id := c.Ctx.Input.Param(":id")
//   action := c.Ctx.Input.Param(":action")
//
func (h *Handler) handleCallByID(w http.ResponseWriter, r *http.Request) {
	// URL se ID aur action extract karo (manual parsing)
	//
	// strings.TrimPrefix(s, prefix)
	//   "/calls/abc123/answer" → "abc123/answer"
	//   Prefix hata deta hai
	//
	// strings.Split(s, sep)
	//   "abc123/answer" → ["abc123", "answer"]
	//   Separator se split karta hai
	//
	path := strings.TrimPrefix(r.URL.Path, "/calls/")
	parts := strings.Split(path, "/")
	id := parts[0] // First part = Call ID

	// ID required hai
	if id == "" {
		http.Error(w, "call ID required", http.StatusBadRequest)
		return
	}

	// Action extract karo (agar hai toh)
	// /calls/abc123 → action = "" (empty)
	// /calls/abc123/answer → action = "answer"
	action := ""
	if len(parts) > 1 {
		action = parts[1]
	}

	// Method ke hisaab se route karo
	// BEEGO mein separate functions hote with @router annotations
	// NET/HTTP mein manual switch lagana padta hai
	switch r.Method {
	case http.MethodGet:
		h.getCall(w, id) // GET /calls/{id}
	case http.MethodPut:
		h.updateCall(w, id, action) // PUT /calls/{id}/{action}
	case http.MethodDelete:
		h.endCall(w, id) // DELETE /calls/{id}
	default:
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	}
}

// ============================================================================
// GET /calls/{id} - GET SINGLE CALL
// ============================================================================
//
// Ek specific call ki details return karta hai
//
// Request: GET /calls/abc123
//
// Response (200 OK):
//   {"id":"abc123","from":"9876543210","to":"1234567890","state":"ANSWERED",...}
//
// Response (404 Not Found):
//   "Call not found"
//
func (h *Handler) getCall(w http.ResponseWriter, id string) {
	// Manager se call dhundho
	// Get() returns (*Call, bool)
	//   - *Call = call pointer (ya nil)
	//   - bool = mili ya nahi
	c, exists := h.manager.Get(id)

	if !exists {
		// Call nahi mili = 404 Not Found
		// http.StatusNotFound = 404
		http.Error(w, "Call not found", http.StatusNotFound)
		return // Early return
	}

	// Call mili = JSON response bhejo
	// c.Snapshot() = JSON-friendly copy
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(c.Snapshot())
}

// ============================================================================
// PUT /calls/{id}/{action} - UPDATE CALL STATE
// ============================================================================
//
// Call ki state change karta hai
//
// Available actions:
//   PUT /calls/abc123/answer   → RINGING → ANSWERED
//   PUT /calls/abc123/hold     → ANSWERED → HELD
//   PUT /calls/abc123/resume   → HELD → ANSWERED
//   PUT /calls/abc123/transfer → ANSWERED → TRANSFERRING
//   PUT /calls/abc123/end      → Any → ENDED
//
// Response (200 OK):
//   {"id":"abc123","state":"ANSWERED",...}
//
// Response (400 Bad Request):
//   "Invalid action" ya "invalid Transition"
//
// State Machine Flow:
//
//   RINGING ──answer──► ANSWERED ──hold──► HELD
//      │                    │                │
//      │                    │◄───resume──────┘
//      │                    │
//      │                    ├──transfer──► TRANSFERRING
//      │                    │                    │
//      └────end─────────────┴────────────────────┴───► ENDED
//
func (h *Handler) updateCall(w http.ResponseWriter, id string, action string) {
	// Action se next state determine karo
	var nextState call.CallState

	switch action {
	case "answer":
		nextState = call.StateAnswered // Call pick karo
	case "hold":
		nextState = call.StateHeld // Call hold pe daalo
	case "resume":
		nextState = call.StateAnswered // Hold se wapas laao
	case "transfer":
		nextState = call.StateTransferring // Call transfer karo
	case "end":
		nextState = call.StateEnded // Call khatam karo
	default:
		// Invalid action
		http.Error(w, "Invalid action. Use: answer, hold, resume, transfer, end", http.StatusBadRequest)
		return
	}

	// Manager se state transition karo
	// Transition() internally:
	//   1. Call dhundhta hai
	//   2. CanTransition() se validate karta hai
	//   3. State update karta hai
	//   4. Agar ENDED, toh store se delete karta hai
	err := h.manager.Transition(id, nextState)
	if err != nil {
		// Error = Call not found ya Invalid transition
		// err.Error() = error message string
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	// Updated call return karo
	// Agar ENDED, toh call store se delete ho chuki hogi
	c, exists := h.manager.Get(id)
	if !exists {
		// Call ended = special response
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{
			"status":  "ended",
			"call_id": id,
		})
		return
	}

	// Call abhi active hai = updated snapshot return karo
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(c.Snapshot())
}

// ============================================================================
// DELETE /calls/{id} - END CALL
// ============================================================================
//
// Call ko end/terminate karta hai
//
// Request: DELETE /calls/abc123
//
// Response (200 OK):
//   {"status":"ended","call_id":"abc123"}
//
// Response (400 Bad Request):
//   "Call not found" ya "invalid Transition"
//
// Internally:
//   1. State = ENDED set hota hai
//   2. EndTime set hota hai
//   3. Call sync.Map se delete hoti hai
//
func (h *Handler) endCall(w http.ResponseWriter, id string) {
	// Call ko ENDED state mein transition karo
	// Yeh automatically:
	//   - EndTime set karega
	//   - Store se delete karega
	err := h.manager.Transition(id, call.StateEnded)
	if err != nil {
		// Call not found ya already ended
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	// Success response
	// map[string]string = inline map create kar rahe hain
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{
		"status":  "ended",
		"call_id": id,
	})
}

// ============================================================================
// QUICK REFERENCE: BEEGO vs NET/HTTP
// ============================================================================
//
// Yeh table quickly dekhne ke liye hai ki BEEGO mein kya karte the
// aur NET/HTTP mein kya karna padta hai
//
// ┌────────────────────────────┬─────────────────────────────────────────────┐
// │ TASK                       │ BEEGO              │ NET/HTTP               │
// ├────────────────────────────┼────────────────────┼────────────────────────┤
// │ URL param nikalna          │ c.Ctx.Input.       │ strings.TrimPrefix()   │
// │ (/:id se id nikalna)       │   Param(":id")     │   + Split()            │
// ├────────────────────────────┼────────────────────┼────────────────────────┤
// │ Query param nikalna        │ c.GetString("key") │ r.URL.Query().         │
// │ (?key=value)               │                    │   Get("key")           │
// ├────────────────────────────┼────────────────────┼────────────────────────┤
// │ JSON body parse            │ json.Unmarshal(    │ json.NewDecoder(       │
// │                            │   c.Ctx.Input.     │   r.Body).Decode(&x)   │
// │                            │   RequestBody, &x) │                        │
// ├────────────────────────────┼────────────────────┼────────────────────────┤
// │ JSON response bhejn       │ c.Ctx.Output.      │ json.NewEncoder(w).    │
// │                            │   Json(&data)      │   Encode(data)         │
// ├────────────────────────────┼────────────────────┼────────────────────────┤
// │ Status code set            │ c.SetStatus(code)  │ w.WriteHeader(code)    │
// ├────────────────────────────┼────────────────────┼────────────────────────┤
// │ Error response             │ c.SetStatus(code)  │ http.Error(w,          │
// │                            │ + return           │   msg, code)           │
// ├────────────────────────────┼────────────────────┼────────────────────────┤
// │ Route register             │ @router /path [get]│ http.HandleFunc(       │
// │                            │ (annotation)       │   "/path", handler)    │
// ├────────────────────────────┼────────────────────┼────────────────────────┤
// │ Method routing             │ Automatic via      │ Manual switch on       │
// │ (GET/POST/PUT/DELETE)      │ method name        │   r.Method             │
// ├────────────────────────────┼────────────────────┼────────────────────────┤
// │ Middleware                 │ beego.InsertFilter │ Wrapper function       │
// ├────────────────────────────┼────────────────────┼────────────────────────┤
// │ Auth data                  │ c.Ctx.Input.       │ r.Context().Value()    │
// │                            │   GetData("key")   │   or custom header     │
// └────────────────────────────┴────────────────────┴────────────────────────┘
//
// SUMMARY:
//   BEEGO = Bahut kuch automatic milta hai, easy hai
//   NET/HTTP = Sab kuch manually karna padta hai, but full control
//
// ============================================================================
