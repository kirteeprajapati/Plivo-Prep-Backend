# Call Manager - Complete Learning Guide

> Flight mein padhne ke liye complete documentation

---

## Project Overview

```
┌─────────────────────────────────────────────────────────────────┐
│                    CALL MANAGER SYSTEM                         │
│                                                                 │
│   Ek telephony system jo concurrent calls manage karta hai     │
│   Similar to: Plivo, Twilio, Exotel backend                    │
└─────────────────────────────────────────────────────────────────┘
```

---

## Architecture Map

```
┌─────────────────────────────────────────────────────────────────────────────┐
│                              HTTP Request                                    │
│                    POST /calls, GET /calls/{id}/answer                      │
└─────────────────────────────────────┬───────────────────────────────────────┘
                                      │
                                      ▼
┌─────────────────────────────────────────────────────────────────────────────┐
│                            api/handler.go                                    │
│  ┌─────────────────────────────────────────────────────────────────────┐    │
│  │  Handler struct                                                      │    │
│  │  ├── manager *call.Manager  ← Dependency Injection                  │    │
│  │  │                                                                   │    │
│  │  ├── handleCalls()      → POST/GET /calls                           │    │
│  │  ├── handleCallByID()   → GET/PUT/DELETE /calls/{id}                │    │
│  │  ├── createCall()       → New call banao                            │    │
│  │  ├── listCalls()        → Saari calls dikhao                        │    │
│  │  ├── getCall()          → Ek call dikhao                            │    │
│  │  ├── updateCall()       → State change (answer/hold/end)            │    │
│  │  └── endCall()          → Call khatam                               │    │
│  └─────────────────────────────────────────────────────────────────────┘    │
└─────────────────────────────────────┬───────────────────────────────────────┘
                                      │
                                      │ h.manager.Create()
                                      │ h.manager.Get()
                                      │ h.manager.Transition()
                                      ▼
┌─────────────────────────────────────────────────────────────────────────────┐
│                           call/manager.go                                    │
│  ┌─────────────────────────────────────────────────────────────────────┐    │
│  │  Manager struct                                                      │    │
│  │  ├── store sync.Map  ← Thread-safe storage (ID → *Call)             │    │
│  │  │                                                                   │    │
│  │  ├── Create(from, to)     → New call + store mein daalo             │    │
│  │  ├── Get(id)              → Call dhundo                              │    │
│  │  ├── List()               → Saari calls ke snapshots                 │    │
│  │  ├── Transition(id, state)→ State change + cleanup                   │    │
│  │  └── Count()              → Active calls count                       │    │
│  └─────────────────────────────────────────────────────────────────────┘    │
└─────────────────────────────────────┬───────────────────────────────────────┘
                                      │
                                      │ call.New()
                                      │ call.Transition()
                                      │ call.Snapshot()
                                      ▼
┌─────────────────────────────────────────────────────────────────────────────┐
│                            call/call.go                                      │
│  ┌─────────────────────────────────────────────────────────────────────┐    │
│  │  Call struct                                                         │    │
│  │  ├── ID        string      ← Unique identifier                      │    │
│  │  ├── From      string      ← Caller number                          │    │
│  │  ├── To        string      ← Receiver number                        │    │
│  │  ├── State     CallState   ← Current state (FSM)                    │    │
│  │  ├── StartTime time.Time   ← Call start time                        │    │
│  │  ├── EndTime   *time.Time  ← Call end time (nil if active)          │    │
│  │  └── mu        sync.RWMutex← Lock for thread-safety                 │    │
│  │                                                                      │    │
│  │  Methods:                                                            │    │
│  │  ├── New(from, to)    → Constructor                                 │    │
│  │  ├── GetState()       → Read state (RLock)                          │    │
│  │  ├── Transition(next) → Change state (Lock + validation)            │    │
│  │  └── Snapshot()       → Copy for JSON (RLock)                       │    │
│  └─────────────────────────────────────────────────────────────────────┘    │
└─────────────────────────────────────┬───────────────────────────────────────┘
                                      │
                                      │ CanTransition()
                                      │ CallState.String()
                                      ▼
┌─────────────────────────────────────────────────────────────────────────────┐
│                            call/state.go                                     │
│  ┌─────────────────────────────────────────────────────────────────────┐    │
│  │  CallState (int)                                                     │    │
│  │  ├── StateIdle         = 0                                          │    │
│  │  ├── StateRinging      = 1                                          │    │
│  │  ├── StateAnswered     = 2                                          │    │
│  │  ├── StateHeld         = 3                                          │    │
│  │  ├── StateTransferring = 4                                          │    │
│  │  └── StateEnded        = 5                                          │    │
│  │                                                                      │    │
│  │  validTransitions map[CallState][]CallState                         │    │
│  │  CanTransition(from, to) → bool                                     │    │
│  │  String() → "RINGING", "ANSWERED", etc.                             │    │
│  └─────────────────────────────────────────────────────────────────────┘    │
└─────────────────────────────────────────────────────────────────────────────┘
```

---

## File Creation Order (Step by Step)

```
Step 1: go.mod          ← Project identity
Step 2: call/state.go   ← States define karo (foundation)
Step 3: call/call.go    ← Single call struct (uses state.go)
Step 4: call/manager.go ← Multiple calls manage (uses call.go)
Step 5: api/handler.go  ← HTTP layer (uses manager.go)
Step 6: main.go         ← Entry point (connects everything)
```

### Why This Order?

```
state.go ──► call.go ──► manager.go ──► handler.go ──► main.go
   │            │            │              │             │
   │            │            │              │             └── Server start
   │            │            │              └── HTTP requests handle
   │            │            └── Multiple calls store
   │            └── Single call data
   └── State rules define

BOTTOM-UP approach: Pehle foundation, phir upar build karo
```

---

## Finite State Machine (FSM)

### What is FSM?

```
FSM = Rules that define:
1. Kaunsi states allowed hain
2. Kaunsi state se kaunsi state ja sakte ho
3. Kaunsi transitions INVALID hain
```

### Call States

```
┌──────────┐
│   IDLE   │  Call create hui, dial nahi hui
└────┬─────┘
     │ (auto on create)
     ▼
┌──────────┐
│ RINGING  │  Phone ring ho raha hai
└────┬─────┘
     │ answer              │ reject/timeout
     ▼                     ▼
┌──────────┐         ┌──────────┐
│ ANSWERED │         │  ENDED   │  ← Terminal (khatam)
└────┬─────┘         └──────────┘
     │
     ├── hold ──────► HELD ──────┐
     │                           │ resume
     │◄──────────────────────────┘
     │
     ├── transfer ──► TRANSFERRING ──► ENDED
     │
     └── hangup ──► ENDED
```

### Valid Transitions Map

```go
var validTransitions = map[CallState][]CallState{
    StateIdle:         {StateRinging},              // Idle → Ringing only
    StateRinging:      {StateAnswered, StateEnded}, // Ring → Answer OR End
    StateAnswered:     {StateHeld, StateTransferring, StateEnded},
    StateHeld:         {StateAnswered, StateEnded}, // Hold → Resume OR End
    StateTransferring: {StateAnswered, StateEnded}, // Transfer → Back OR End
    StateEnded:        {},                          // TERMINAL - nowhere to go
}
```

### Invalid Transitions (Blocked)

```
❌ Idle → Answered      (pehle ring toh karo!)
❌ Ringing → Held       (pehle answer toh karo!)
❌ Ended → Ringing      (khatam matlab khatam!)
❌ Held → Ringing       (nonsense transition)
```

---

## Concurrency Concepts

### Problem: Data Race

```
Goroutine 1: call.State = StateAnswered
Goroutine 2: call.State = StateHeld
                    │
                    ▼
            CRASH! Data Race!
```

### Solution 1: sync.RWMutex (for Call struct)

```go
type Call struct {
    State CallState
    mu    sync.RWMutex  // Lock
}

// READ operation (multiple readers allowed)
func (c *Call) GetState() CallState {
    c.mu.RLock()         // Read Lock
    defer c.mu.RUnlock()
    return c.State
}

// WRITE operation (exclusive access)
func (c *Call) Transition(next CallState) error {
    c.mu.Lock()          // Write Lock (blocks everyone)
    defer c.mu.Unlock()
    c.State = next
    return nil
}
```

```
RLock = Read Lock
├── Multiple goroutines can hold RLock simultaneously
├── Used for: GetState(), Snapshot()
└── Fast for read-heavy workloads

Lock = Write Lock
├── Only ONE goroutine can hold Lock
├── Blocks all readers AND writers
└── Used for: Transition()
```

### Solution 2: sync.Map (for Manager storage)

```go
// Normal map - NOT thread-safe
map[string]*Call  // ❌ Crash if concurrent write

// sync.Map - Thread-safe
sync.Map          // ✅ Safe for concurrent access
```

```go
// sync.Map methods
m.Store(key, value)  // Thread-safe write
m.Load(key)          // Thread-safe read
m.Delete(key)        // Thread-safe delete
m.Range(func...)     // Thread-safe iterate
```

---

## Snapshot Pattern

### Problem

```go
// ❌ BAD: Lock hold karke slow I/O
func (c *Call) ToJSON() []byte {
    c.mu.RLock()
    defer c.mu.RUnlock()

    data, _ := json.Marshal(c)  // SLOW! Lock still held
    return data
}
```

### Solution

```go
// ✅ GOOD: Copy data, release lock, then do I/O
type CallSnapshot struct {
    ID    string `json:"id"`
    State string `json:"state"`
    // ... other fields
}

func (c *Call) Snapshot() CallSnapshot {
    c.mu.RLock()
    defer c.mu.RUnlock()

    return CallSnapshot{      // Quick copy
        ID:    c.ID,
        State: c.State.String(),
    }
}

// Usage:
snapshot := call.Snapshot()     // Lock held briefly
json.Marshal(snapshot)          // Lock-free, safe
```

---

## HTTP API Design

### REST Principles

```
Resource: /calls

POST   /calls              → Create (नया बनाओ)
GET    /calls              → List   (सब दिखाओ)
GET    /calls/{id}         → Read   (एक दिखाओ)
PUT    /calls/{id}/action  → Update (बदलो)
DELETE /calls/{id}         → Delete (हटाओ)
```

### Handler Structure

```go
type Handler struct {
    manager *call.Manager  // Dependency Injection
}

// Route → Method → Action
// POST /calls → handleCalls() → createCall()
// GET /calls  → handleCalls() → listCalls()
// GET /calls/abc123 → handleCallByID() → getCall()
// PUT /calls/abc123/answer → handleCallByID() → updateCall()
```

### Request/Response Flow

```
Client                    Server
  │                         │
  │  POST /calls            │
  │  {"from":"X","to":"Y"}  │
  │ ───────────────────────►│
  │                         │ 1. Parse JSON
  │                         │ 2. Validate
  │                         │ 3. manager.Create()
  │                         │ 4. Return snapshot
  │  201 Created            │
  │  {"id":"abc","state":   │
  │   "RINGING"}            │
  │ ◄───────────────────────│
  │                         │
```

---

## Dependency Injection

### What is DI?

```
Dependencies INJECT karo, globally access mat karo
```

### Without DI (Bad)

```go
var globalManager = call.NewManager()  // ❌ Global

func createCall(w http.ResponseWriter, r *http.Request) {
    globalManager.Create(...)  // Hard to test, hidden dependency
}
```

### With DI (Good)

```go
type Handler struct {
    manager *call.Manager  // ✅ Explicit dependency
}

func NewHandler(m *call.Manager) *Handler {
    return &Handler{manager: m}  // Inject at construction
}

func (h *Handler) createCall(...) {
    h.manager.Create(...)  // Clear where it comes from
}
```

### Benefits

```
1. Testing easy   → Fake manager inject kar sakte ho
2. Code clear     → Dependencies visible hain
3. No global state→ Predictable behavior
4. Reusable       → Different managers inject kar sakte ho
```

---

## Data Flow Diagram

```
┌─────────────────────────────────────────────────────────────────────────────┐
│                           CREATE CALL FLOW                                   │
└─────────────────────────────────────────────────────────────────────────────┘

POST /calls {"from": "+91-123", "to": "+91-456"}
                    │
                    ▼
┌─────────────────────────────────────────┐
│ handler.createCall()                     │
│ 1. Parse JSON body                       │
│ 2. Validate (from, to not empty)         │
│ 3. h.manager.Create(from, to)            │
└─────────────────┬───────────────────────┘
                  │
                  ▼
┌─────────────────────────────────────────┐
│ manager.Create()                         │
│ 1. call.New(from, to)                    │
│ 2. call.Transition(StateRinging)         │
│ 3. store.Store(call.ID, call)            │
│ 4. return call                           │
└─────────────────┬───────────────────────┘
                  │
                  ▼
┌─────────────────────────────────────────┐
│ call.New()                               │
│ 1. generateID() → "abc123def456"         │
│ 2. return &Call{                         │
│       ID: id,                            │
│       From: from,                        │
│       To: to,                            │
│       State: StateIdle,                  │
│       StartTime: time.Now(),             │
│    }                                     │
└─────────────────────────────────────────┘


┌─────────────────────────────────────────────────────────────────────────────┐
│                         TRANSITION FLOW                                      │
└─────────────────────────────────────────────────────────────────────────────┘

PUT /calls/abc123/answer
         │
         ▼
┌─────────────────────────────────────────┐
│ handler.updateCall()                     │
│ 1. Extract ID from URL → "abc123"        │
│ 2. Extract action → "answer"             │
│ 3. Map action to state:                  │
│    "answer" → StateAnswered              │
│ 4. h.manager.Transition(id, state)       │
└─────────────────┬───────────────────────┘
                  │
                  ▼
┌─────────────────────────────────────────┐
│ manager.Transition()                     │
│ 1. Get call from store                   │
│ 2. call.Transition(nextState)            │
│ 3. If ended → store.Delete(id)           │
└─────────────────┬───────────────────────┘
                  │
                  ▼
┌─────────────────────────────────────────┐
│ call.Transition()                        │
│ 1. Lock (exclusive)                      │
│ 2. CanTransition(current, next)?         │
│    └─ No? Return error                   │
│    └─ Yes? Continue                      │
│ 3. c.State = next                        │
│ 4. If ended → set EndTime                │
│ 5. Unlock                                │
└─────────────────────────────────────────┘
```

---

## Code Snippets Quick Reference

### 1. State Definition (state.go)

```go
type CallState int

const (
    StateIdle    CallState = iota  // 0
    StateRinging                    // 1
    StateAnswered                   // 2
    StateHeld                       // 3
    StateTransferring               // 4
    StateEnded                      // 5
)
```

### 2. Transition Validation (state.go)

```go
func CanTransition(from, to CallState) bool {
    allowed, exists := validTransitions[from]
    if !exists {
        return false
    }
    for _, state := range allowed {
        if state == to {
            return true
        }
    }
    return false
}
```

### 3. Call Struct (call.go)

```go
type Call struct {
    ID        string
    From      string
    To        string
    State     CallState
    StartTime time.Time
    EndTime   *time.Time
    mu        sync.RWMutex
}
```

### 4. Thread-safe Read (call.go)

```go
func (c *Call) GetState() CallState {
    c.mu.RLock()
    defer c.mu.RUnlock()
    return c.State
}
```

### 5. Thread-safe Write (call.go)

```go
func (c *Call) Transition(next CallState) error {
    c.mu.Lock()
    defer c.mu.Unlock()

    if !CanTransition(c.State, next) {
        return fmt.Errorf("invalid transition")
    }
    c.State = next
    return nil
}
```

### 6. Manager with sync.Map (manager.go)

```go
type Manager struct {
    store sync.Map
}

func (m *Manager) Create(from, to string) *Call {
    call := New(from, to)
    call.Transition(StateRinging)
    m.store.Store(call.ID, call)
    return call
}
```

### 7. HTTP Handler (handler.go)

```go
func (h *Handler) handleCalls(w http.ResponseWriter, r *http.Request) {
    switch r.Method {
    case http.MethodGet:
        h.listCalls(w, r)
    case http.MethodPost:
        h.createCall(w, r)
    default:
        http.Error(w, "Method not allowed", 405)
    }
}
```

---

## Interview Questions & Answers

### Q1: Why use Finite State Machine?

```
A: Telephony mein invalid states dangerous hain.

   Example: Bina ring ke answer karna impossible hai.
   FSM ensures only valid transitions happen.

   Code: CanTransition() function validates before state change.
```

### Q2: Why sync.RWMutex instead of sync.Mutex?

```
A: Call state read-heavy hai (100 reads : 1 write).

   RWMutex allows multiple concurrent readers.
   Regular Mutex would block everyone.

   Result: Better performance for read-heavy workloads.
```

### Q3: Why sync.Map instead of map + Mutex?

```
A: Manager stores thousands of calls.

   sync.Map is optimized for:
   - Concurrent reads
   - Keys that are written once

   No manual lock management needed.
```

### Q4: What is Snapshot pattern?

```
A: Copy data inside lock, do I/O outside lock.

   Problem: json.Marshal() is slow, holding lock blocks others.
   Solution: Quick copy (Snapshot), then marshal without lock.
```

### Q5: Why Dependency Injection?

```
A: Handler needs Manager to work.

   Option 1: Global variable (bad - hidden, hard to test)
   Option 2: Inject via constructor (good - explicit, testable)

   We inject Manager into Handler at construction time.
```

### Q6: How does call lifecycle work?

```
A: Create → Ringing → Answered → (Hold/Transfer) → Ended

   1. POST /calls creates call in RINGING state
   2. PUT /calls/{id}/answer moves to ANSWERED
   3. PUT /calls/{id}/hold moves to HELD
   4. PUT /calls/{id}/end moves to ENDED and removes from store
```

### Q7: Why crypto/rand instead of math/rand?

```
A: Call IDs should be unpredictable.

   math/rand: Predictable if seed is known (security risk)
   crypto/rand: Cryptographically secure, unpredictable

   Prevents: ID guessing attacks
```

---

## Testing Commands

```bash
# Start server
go run main.go

# Create call
curl -X POST http://localhost:8080/calls \
  -H "Content-Type: application/json" \
  -d '{"from": "+91-9876543210", "to": "+91-1234567890"}'

# List calls
curl http://localhost:8080/calls

# Get single call
curl http://localhost:8080/calls/{id}

# Answer call
curl -X PUT http://localhost:8080/calls/{id}/answer

# Hold call
curl -X PUT http://localhost:8080/calls/{id}/hold

# Resume call
curl -X PUT http://localhost:8080/calls/{id}/resume

# End call
curl -X PUT http://localhost:8080/calls/{id}/end
```

---

## Project Structure Summary

```
callmanager/
├── go.mod                 # Module definition
├── main.go                # Entry point
│   └── Creates Manager → Handler → Starts server
│
├── call/
│   ├── state.go           # FSM (foundation)
│   │   └── CallState, validTransitions, CanTransition()
│   │
│   ├── call.go            # Single call (uses state.go)
│   │   └── Call struct, New(), Transition(), Snapshot()
│   │
│   └── manager.go         # Multiple calls (uses call.go)
│       └── Manager struct, Create(), Get(), List(), Transition()
│
└── api/
    └── handler.go         # HTTP layer (uses manager.go)
        └── Handler struct, routes, createCall(), listCalls(), etc.
```

---

## Key Takeaways

```
1. BUILD BOTTOM-UP
   state.go → call.go → manager.go → handler.go → main.go

2. THREAD-SAFETY FIRST
   RWMutex for Call, sync.Map for Manager

3. VALIDATE TRANSITIONS
   FSM prevents invalid state changes

4. SNAPSHOT FOR I/O
   Never hold locks during slow operations

5. DEPENDENCY INJECTION
   Inject Manager into Handler, don't use globals

6. REST CONVENTIONS
   Same endpoint, different HTTP methods
```

---

Good luck with your interview! 🚀
