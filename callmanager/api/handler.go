package api

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/plivo-prep/callmanager/call"
)

// ╔══════════════════════════════════════════════════════════════════════════════╗
// ║                     BEEGO vs NET/HTTP COMPARISON                             ║
// ╠══════════════════════════════════════════════════════════════════════════════╣
// ║  BEEGO (Sherlock)              │  NET/HTTP (This project)                    ║
// ╠═══════════════════════════════════════════════════════════════════════════════╣
// ║  beego.Controller              │  Custom Handler struct                      ║
// ║  @router annotation            │  http.HandleFunc()                          ║
// ║  c.Ctx.Input.Param()           │  strings.TrimPrefix() + Split()             ║
// ║  c.Ctx.Output.Json()           │  json.NewEncoder().Encode()                 ║
// ║  c.SetStatus()                 │  w.WriteHeader() / http.Error()             ║
// ║  c.GetString()                 │  r.URL.Query().Get()                        ║
// ║  c.Ctx.Input.RequestBody       │  r.Body                                     ║
// ║  json.Unmarshal(c.Ctx...)      │  json.NewDecoder(r.Body).Decode()           ║
// ╚══════════════════════════════════════════════════════════════════════════════╝

// ============================================================================
// HANDLER STRUCT
// ============================================================================
//
// ┌─────────────────────────────────────────────────────────────────────────┐
// │ BEEGO (Sherlock):                                                       │
// │                                                                         │
// │   type ContactRouter struct {                                           │
// │       BaseApiRouter         // Inherits from Beego controller           │
// │   }                                                                     │
// │                                                                         │
// │   // BaseApiRouter has:                                                 │
// │   // - c.Ctx (context with request/response)                            │
// │   // - c.GetString(), c.GetInt() etc.                                   │
// │   // - Automatic JSON parsing                                           │
// └─────────────────────────────────────────────────────────────────────────┘
//
// ┌─────────────────────────────────────────────────────────────────────────┐
// │ NET/HTTP (This project):                                                │
// │                                                                         │
// │   type Handler struct {                                                 │
// │       manager *call.Manager   // Manual dependency injection            │
// │   }                                                                     │
// │                                                                         │
// │   // We manually handle:                                                │
// │   // - Request parsing                                                  │
// │   // - Response writing                                                 │
// │   // - JSON encoding/decoding                                           │
// └─────────────────────────────────────────────────────────────────────────┘

type Handler struct {
	manager *call.Manager
}

// ============================================================================
// CONSTRUCTOR
// ============================================================================
//
// ┌─────────────────────────────────────────────────────────────────────────┐
// │ BEEGO: Constructor ki zaroorat nahi - Beego automatically create karta  │
// │        hai controller instance har request pe                           │
// └─────────────────────────────────────────────────────────────────────────┘
//
// ┌─────────────────────────────────────────────────────────────────────────┐
// │ NET/HTTP: Manual constructor chahiye for dependency injection           │
// └─────────────────────────────────────────────────────────────────────────┘

func NewHandler(manager *call.Manager) *Handler {
	return &Handler{manager: manager}
}

// ============================================================================
// ROUTE REGISTRATION
// ============================================================================
//
// ┌─────────────────────────────────────────────────────────────────────────┐
// │ BEEGO (Sherlock router.go):                                             │
// │                                                                         │
// │   ns := beego.NewNamespace("/api/v1",                                   │
// │       beego.NSNamespace("/account",                                     │
// │           beego.NSNamespace("/contact",                                 │
// │               beego.NSRouter("/", &api.ContactRouter{}),                │
// │               beego.NSRouter("/:contactId", &api.ContactRouter{}),      │
// │           ),                                                            │
// │       ),                                                                │
// │   )                                                                     │
// │                                                                         │
// │   // Method mapping via annotations in controller:                      │
// │   // @router / [get]      → GetAll()                                    │
// │   // @router / [post]     → Post()                                      │
// │   // @router /:id [get]   → Get()                                       │
// └─────────────────────────────────────────────────────────────────────────┘
//
// ┌─────────────────────────────────────────────────────────────────────────┐
// │ NET/HTTP (This project):                                                │
// │                                                                         │
// │   http.HandleFunc("/calls", handler)   // Manual registration           │
// │   http.HandleFunc("/calls/", handler)  // Trailing slash for sub-paths  │
// │                                                                         │
// │   // Method checking inside handler function manually                   │
// └─────────────────────────────────────────────────────────────────────────┘

func (h *Handler) RegisterRoutes() {
	http.HandleFunc("/calls", h.handleCalls)
	http.HandleFunc("/calls/", h.handleCallByID)
}

// ============================================================================
// LIST + CREATE HANDLER (/calls)
// ============================================================================

func (h *Handler) handleCalls(w http.ResponseWriter, r *http.Request) {
	// ┌─────────────────────────────────────────────────────────────────────┐
	// │ BEEGO: Method automatically routed via @router annotation           │
	// │                                                                     │
	// │   // @router / [get]                                                │
	// │   func (c *ContactRouter) GetAll() { ... }                          │
	// │                                                                     │
	// │   // @router / [post]                                               │
	// │   func (c *ContactRouter) Post() { ... }                            │
	// └─────────────────────────────────────────────────────────────────────┘
	//
	// ┌─────────────────────────────────────────────────────────────────────┐
	// │ NET/HTTP: Manual method checking with switch                        │
	// └─────────────────────────────────────────────────────────────────────┘

	switch r.Method {
	case http.MethodGet:
		h.listCalls(w, r)
	case http.MethodPost:
		h.createCall(w, r)
	default:
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	}
}

// ============================================================================
// GET /calls - LIST ALL CALLS
// ============================================================================
//
// ┌─────────────────────────────────────────────────────────────────────────┐
// │ BEEGO (Sherlock ContactRouter.GetAll):                                  │
// │                                                                         │
// │   // @router / [get]                                                    │
// │   func (c *ContactRouter) GetAll() {                                    │
// │       account := c.Ctx.Input.GetData("account").(models.Account)        │
// │       contacts, _ := models.AllContacts().Filter("account_id", a.Id)    │
// │       c.Ctx.Output.Json(&contacts, true, false)                         │
// │   }                                                                     │
// └─────────────────────────────────────────────────────────────────────────┘

func (h *Handler) listCalls(w http.ResponseWriter, _ *http.Request) {
	// ┌─────────────────────────────────────────────────────────────────────┐
	// │ BEEGO:   contacts := models.AllContacts()                           │
	// │ NET/HTTP: calls := h.manager.List()                                 │
	// └─────────────────────────────────────────────────────────────────────┘
	calls := h.manager.List()

	// ┌─────────────────────────────────────────────────────────────────────┐
	// │ BEEGO:   c.Ctx.Output.Json(&contacts, true, false)                  │
	// │                         ↓                                           │
	// │ NET/HTTP: w.Header().Set("Content-Type", "application/json")        │
	// │           json.NewEncoder(w).Encode(calls)                          │
	// └─────────────────────────────────────────────────────────────────────┘
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(calls)
}

// ============================================================================
// POST /calls - CREATE NEW CALL
// ============================================================================
//
// ┌─────────────────────────────────────────────────────────────────────────┐
// │ BEEGO (Sherlock ContactRouter.Post):                                    │
// │                                                                         │
// │   // @router / [post]                                                   │
// │   func (c *ContactRouter) Post() {                                      │
// │       var contact models.Contact                                        │
// │       json.Unmarshal(c.Ctx.Input.RequestBody, &contact)  // Auto parse  │
// │       // ... validation                                                 │
// │       models.AddContact(&contact)                                       │
// │       c.SetStatus(http.StatusCreated)                                   │
// │       c.Ctx.Output.Json(&contact, true, false)                          │
// │   }                                                                     │
// └─────────────────────────────────────────────────────────────────────────┘

func (h *Handler) createCall(w http.ResponseWriter, r *http.Request) {
	// Request body struct
	var req struct {
		From string `json:"from"`
		To   string `json:"to"`
	}

	// ┌─────────────────────────────────────────────────────────────────────┐
	// │ BEEGO:   json.Unmarshal(c.Ctx.Input.RequestBody, &req)              │
	// │ NET/HTTP: json.NewDecoder(r.Body).Decode(&req)                      │
	// └─────────────────────────────────────────────────────────────────────┘
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		// ┌─────────────────────────────────────────────────────────────────┐
		// │ BEEGO:   c.SetStatus(http.StatusBadRequest)                     │
		// │          c.Ctx.Output.Json(map[string]string{"error": "..."})   │
		// │ NET/HTTP: http.Error(w, "message", statusCode)                  │
		// └─────────────────────────────────────────────────────────────────┘
		http.Error(w, "Invalid JSON", http.StatusBadRequest)
		return
	}

	// Validation
	if req.From == "" || req.To == "" {
		http.Error(w, "from and to are required", http.StatusBadRequest)
		return
	}

	// Create call
	newCall := h.manager.Create(req.From, req.To)

	// ┌─────────────────────────────────────────────────────────────────────┐
	// │ BEEGO:   c.SetStatus(http.StatusCreated)                            │
	// │          c.Ctx.Output.Json(&newCall, true, false)                   │
	// │                         ↓                                           │
	// │ NET/HTTP: w.WriteHeader(http.StatusCreated)                         │
	// │           json.NewEncoder(w).Encode(newCall.Snapshot())             │
	// └─────────────────────────────────────────────────────────────────────┘
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(newCall.Snapshot())
}

// ============================================================================
// CALL BY ID HANDLER (/calls/{id})
// ============================================================================

func (h *Handler) handleCallByID(w http.ResponseWriter, r *http.Request) {
	// ┌─────────────────────────────────────────────────────────────────────┐
	// │ BEEGO:   cid := c.Ctx.Input.Param(":contactId")                     │
	// │          // Beego automatically extracts :contactId from URL        │
	// │                         ↓                                           │
	// │ NET/HTTP: Manual parsing required                                   │
	// │          path := strings.TrimPrefix(r.URL.Path, "/calls/")          │
	// │          parts := strings.Split(path, "/")                          │
	// │          id := parts[0]                                             │
	// └─────────────────────────────────────────────────────────────────────┘
	path := strings.TrimPrefix(r.URL.Path, "/calls/")
	parts := strings.Split(path, "/")
	id := parts[0]

	if id == "" {
		http.Error(w, "call ID required", http.StatusBadRequest)
		return
	}

	// Action extract: /calls/abc123/answer → action = "answer"
	action := ""
	if len(parts) > 1 {
		action = parts[1]
	}

	// ┌─────────────────────────────────────────────────────────────────────┐
	// │ BEEGO: Separate methods with @router annotations                    │
	// │   // @router /:id [get]    → Get()                                  │
	// │   // @router /:id [put]    → Put()                                  │
	// │   // @router /:id [delete] → Delete()                               │
	// │                         ↓                                           │
	// │ NET/HTTP: Manual switch on r.Method                                 │
	// └─────────────────────────────────────────────────────────────────────┘
	switch r.Method {
	case http.MethodGet:
		h.getCall(w, id)
	case http.MethodPut:
		h.updateCall(w, id, action)
	case http.MethodDelete:
		h.endCall(w, id)
	default:
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	}
}

// ============================================================================
// GET /calls/{id} - GET SINGLE CALL
// ============================================================================
//
// ┌─────────────────────────────────────────────────────────────────────────┐
// │ BEEGO (Sherlock ContactRouter.Get):                                     │
// │                                                                         │
// │   // @router /:contactId [get]                                          │
// │   func (c *ContactRouter) Get() {                                       │
// │       account := c.Ctx.Input.GetData("account").(models.Account)        │
// │       cid := c.Ctx.Input.Param(":contactId")                            │
// │                                                                         │
// │       var contact models.Contact                                        │
// │       if err := models.AllContacts().Filter("id", cid).Filter(          │
// │           "account_id", account.Id).One(&contact); err != nil {         │
// │           c.SetStatus(http.StatusNotFound)                              │
// │           return                                                        │
// │       }                                                                 │
// │       c.Ctx.Output.Json(&contact, true, false)                          │
// │   }                                                                     │
// └─────────────────────────────────────────────────────────────────────────┘

func (h *Handler) getCall(w http.ResponseWriter, id string) {
	c, exists := h.manager.Get(id)
	if !exists {
		// ┌─────────────────────────────────────────────────────────────────┐
		// │ BEEGO:   c.SetStatus(http.StatusNotFound)                       │
		// │          return                                                 │
		// │ NET/HTTP: http.Error(w, "Not found", http.StatusNotFound)       │
		// └─────────────────────────────────────────────────────────────────┘
		http.Error(w, "Call not found", http.StatusNotFound)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(c.Snapshot())
}

// ============================================================================
// PUT /calls/{id}/{action} - UPDATE CALL STATE
// ============================================================================
//
// ┌─────────────────────────────────────────────────────────────────────────┐
// │ BEEGO (Sherlock ContactRouter.Put):                                     │
// │                                                                         │
// │   // @router /:contactId [put]                                          │
// │   func (c *ContactRouter) Put() {                                       │
// │       cid := c.Ctx.Input.Param(":contactId")                            │
// │       var updateData models.Contact                                     │
// │       json.Unmarshal(c.Ctx.Input.RequestBody, &updateData)              │
// │       // ... update logic                                               │
// │       c.Ctx.Output.Json(&contact, true, false)                          │
// │   }                                                                     │
// └─────────────────────────────────────────────────────────────────────────┘

func (h *Handler) updateCall(w http.ResponseWriter, id string, action string) {
	var nextState call.CallState

	switch action {
	case "answer":
		nextState = call.StateAnswered
	case "hold":
		nextState = call.StateHeld
	case "resume":
		nextState = call.StateAnswered
	case "transfer":
		nextState = call.StateTransferring
	case "end":
		nextState = call.StateEnded
	default:
		http.Error(w, "Invalid action. Use: answer, hold, resume, transfer, end", http.StatusBadRequest)
		return
	}

	err := h.manager.Transition(id, nextState)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	// Return updated call (if not ended)
	c, exists := h.manager.Get(id)
	if !exists {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{
			"status":  "ended",
			"call_id": id,
		})
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(c.Snapshot())
}

// ============================================================================
// DELETE /calls/{id} - END CALL
// ============================================================================
//
// ┌─────────────────────────────────────────────────────────────────────────┐
// │ BEEGO (Sherlock ContactRouter.Delete):                                  │
// │                                                                         │
// │   // @router /:contactId [delete]                                       │
// │   func (c *ContactRouter) Delete() {                                    │
// │       cid := c.Ctx.Input.Param(":contactId")                            │
// │       models.DeleteContact(cid)                                         │
// │       c.SetStatus(http.StatusOK)                                        │
// │       c.Ctx.Output.Json(map[string]string{"status": "deleted"})         │
// │   }                                                                     │
// └─────────────────────────────────────────────────────────────────────────┘

func (h *Handler) endCall(w http.ResponseWriter, id string) {
	err := h.manager.Transition(id, call.StateEnded)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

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
// ┌────────────────────────────┬─────────────────────────────────────────────┐
// │ TASK                       │ BEEGO              │ NET/HTTP               │
// ├────────────────────────────┼────────────────────┼────────────────────────┤
// │ Get URL param              │ c.Ctx.Input.       │ strings.TrimPrefix()   │
// │                            │   Param(":id")     │   + Split()            │
// ├────────────────────────────┼────────────────────┼────────────────────────┤
// │ Get query param            │ c.GetString("key") │ r.URL.Query().         │
// │                            │                    │   Get("key")           │
// ├────────────────────────────┼────────────────────┼────────────────────────┤
// │ Parse JSON body            │ json.Unmarshal(    │ json.NewDecoder(       │
// │                            │   c.Ctx.Input.     │   r.Body).Decode(&x)   │
// │                            │   RequestBody, &x) │                        │
// ├────────────────────────────┼────────────────────┼────────────────────────┤
// │ Send JSON response         │ c.Ctx.Output.      │ json.NewEncoder(w).    │
// │                            │   Json(&data)      │   Encode(data)         │
// ├────────────────────────────┼────────────────────┼────────────────────────┤
// │ Set status code            │ c.SetStatus(code)  │ w.WriteHeader(code)    │
// ├────────────────────────────┼────────────────────┼────────────────────────┤
// │ Send error                 │ c.SetStatus(code)  │ http.Error(w,          │
// │                            │ + return           │   msg, code)           │
// ├────────────────────────────┼────────────────────┼────────────────────────┤
// │ Route registration         │ @router /path [get]│ http.HandleFunc(       │
// │                            │ (annotation)       │   "/path", handler)    │
// ├────────────────────────────┼────────────────────┼────────────────────────┤
// │ Method routing             │ Automatic via      │ Manual switch on       │
// │                            │ method name        │   r.Method             │
// ├────────────────────────────┼────────────────────┼────────────────────────┤
// │ Middleware                 │ beego.InsertFilter │ Wrapper function       │
// ├────────────────────────────┼────────────────────┼────────────────────────┤
// │ Get auth data              │ c.Ctx.Input.       │ r.Context().Value()    │
// │                            │   GetData("key")   │   or custom header     │
// └────────────────────────────┴────────────────────┴────────────────────────┘
//
// ============================================================================
