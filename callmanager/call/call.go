package call

// ============================================================================
// CALL PACKAGE - Single Call ko represent karta hai
// ============================================================================
//
// CONCURRENCY PROBLEM:
//   1000+ concurrent calls ek saath chal sakti hain
//   Agar 2 goroutines ek saath write karein = DATA RACE = CRASH 💥
//
//   Goroutine 1: call.State = StateAnswered  ──┐
//                                               ├── CRASH!
//   Goroutine 2: call.State = StateHeld      ──┘
//
// SOLUTION:
//   sync.RWMutex use karo - Read-Write Lock
//   - Multiple readers allowed (RLock)
//   - Only 1 writer allowed (Lock) - sabko block karta hai
//
import (
	"crypto/rand"  // Secure random number generation (for unique IDs)
	"encoding/hex" // Bytes ko hex string mein convert karne ke liye
	"fmt"          // Formatting (errors, printing)
	"sync"         // Synchronization primitives (RWMutex)
	"time"         // Time handling (StartTime, EndTime)
)

// ============================================================================
// CALL STRUCT - Ek phone call ka data structure
// ============================================================================
//
// Visual Representation:
//   ┌────────────────────────────────────────────────────┐
//   │                    Call Struct                     │
//   ├────────────────────────────────────────────────────┤
//   │  ID        │ "a1b2c3d4e5f67890"                    │
//   │  From      │ "9876543210"                          │
//   │  To        │ "1234567890"                          │
//   │  State     │ StateRinging (1)                      │
//   │  StartTime │ 2024-01-15 10:30:00                   │
//   │  EndTime   │ nil (call abhi chal raha hai)         │
//   │  mu        │ 🔒 RWMutex (internal lock)            │
//   └────────────────────────────────────────────────────┘
//
type Call struct {
	ID        string       // Unique identifier (hex string)
	From      string       // Caller ka number
	To        string       // Receiver ka number
	State     CallState    // Current state (IDLE, RINGING, etc.)
	StartTime time.Time    // Call start time

	// EndTime *time.Time - POINTER kyun?
	//   Without pointer: EndTime time.Time
	//     Default value = "0001-01-01 00:00:00" (confusing!)
	//   With pointer: EndTime *time.Time
	//     Default value = nil (clear! call abhi khatam nahi hui)
	EndTime *time.Time

	// mu sync.RWMutex - READ-WRITE MUTEX
	//   📖 RLock() = Read Lock (Multiple readers allowed)
	//   ✏️ Lock()  = Write Lock (Only 1 writer, sabko block)
	//
	//   Lowercase 'mu' = private (JSON mein nahi jayega)
	mu sync.RWMutex
}

// ============================================================================
// generateID - Unique ID generate karo
// ============================================================================
//
// Lowercase 'g' = private function (sirf is package mein use ho sakti)
//
// Flow:
//   Step 1: make([]byte, 8)
//           bytes = [0, 0, 0, 0, 0, 0, 0, 0]
//
//   Step 2: rand.Read(bytes)  // crypto/rand = secure random
//           bytes = [142, 55, 201, 87, 12, 33, 189, 76]
//
//   Step 3: hex.EncodeToString(bytes)
//           142 → "8e", 55 → "37", 201 → "c9" ...
//           Result: "8e37c9570c21bd4c" (16 characters)
//
func generateID() string {
	bytes := make([]byte, 8) // 8 bytes ka slice banao (sab 0)
	rand.Read(bytes)         // Random values fill karo (0-255)
	return hex.EncodeToString(bytes)
}

// ============================================================================
// New - Constructor function (nayi Call banao)
// ============================================================================
//
// Go mein classes nahi hain, toh constructor function banate hain
//
// Kyun *Call (pointer) return karta hai?
//
//   OPTION 1 - Return by Value (BAD):
//     func New() Call { return Call{...} }
//     c1 := New()
//     c2 := c1      // COPY banti hai!
//     c2.State = X  // c1 change NAHI hoga!
//
//   OPTION 2 - Return Pointer (GOOD ✅):
//     func New() *Call { return &Call{...} }
//     c1 := New()
//     c2 := c1      // Same address!
//     c2.State = X  // c1 BHI change hoga!
//
func New(from, to string) *Call {
	return &Call{
		ID:        generateID(), // Unique ID generate karo
		From:      from,
		To:        to,
		State:     StateIdle, // Initially IDLE state
		StartTime: time.Now(),
		EndTime:   nil, // nil = call abhi khatam nahi hui
	}
}

// ============================================================================
// GetState - Thread-safe tarike se state padhho
// ============================================================================
//
// Method Receiver: (c *Call)
//   Matlab yeh method Call struct pe attached hai
//   Usage: call.GetState()
//
// RLock vs Lock:
//   RLock() = Read Lock (Multiple readers allowed simultaneously)
//   Lock()  = Write Lock (Only 1, sabko block karta hai)
//
// defer kya hai?
//   defer = "Function khatam hone pe automatically execute karo"
//
//   Example:
//     func example() {
//         fmt.Println("1")
//         defer fmt.Println("2")  // Stack mein push
//         defer fmt.Println("3")  // Stack mein push
//         fmt.Println("4")
//     }
//     Output: 1, 4, 3, 2  (LIFO - Last In First Out)
//
// Kyun defer use karte hain?
//   WITHOUT defer (RISKY! ❌):
//     c.mu.RLock()
//     if someError {
//         return 0  // 💀 UNLOCK BHOOL GAYE! DEADLOCK!
//     }
//     c.mu.RUnlock()
//
//   WITH defer (SAFE ✅):
//     c.mu.RLock()
//     defer c.mu.RUnlock()  // Guaranteed unlock!
//     if someError {
//         return 0  // defer automatically unlock karega
//     }
//
func (c *Call) GetState() CallState {
	c.mu.RLock()         // Read lock lagao
	defer c.mu.RUnlock() // Function end pe unlock (BHOOLNA MAT! 💀)
	return c.State
}

// ============================================================================
// Transition - Call ki state change karo (with validation)
// ============================================================================
//
// Return type: error
//   - nil = Success (state change ho gaya)
//   - error = Failure (invalid transition)
//
// Flow:
//   1. Write Lock lagao (Lock, not RLock)
//   2. Check karo transition valid hai ya nahi
//   3. Agar valid, state update karo
//   4. Agar StateEnded, EndTime set karo
//   5. Unlock (via defer)
//
// Example:
//   call.Transition(StateAnswered)
//   - Current: RINGING
//   - Next: ANSWERED
//   - Valid? RINGING → ANSWERED ✅ YES
//   - State updated!
//
func (c *Call) Transition(next CallState) error {
	c.mu.Lock()         // WRITE lock (exclusive - koi read/write nahi kar sakta)
	defer c.mu.Unlock() // BHOOLNA MAT! Warna DEADLOCK 💀

	// State machine validation - CanTransition() call karo
	if !CanTransition(c.State, next) {
		// Invalid transition - error return karo
		// fmt.Errorf = formatted error message
		// %s = String() method call hoga (RINGING, not 1)
		return fmt.Errorf("invalid Transition: %s->%s", c.State, next)
	}

	// Valid hai, state update karo
	c.State = next

	// Agar call end ho gayi, EndTime set karo
	if next == StateEnded {
		now := time.Now()
		c.EndTime = &now // Pointer to time (&now = address of now)
	}

	return nil // nil = no error = success!
}

// ============================================================================
// CallSnapshot - JSON Response ke liye clean struct
// ============================================================================
//
// Kyun alag struct chahiye?
//
//   Call struct mein problems:
//   - mu sync.RWMutex  → JSON mein nahi chahiye!
//   - State CallState  → int hai (1, 2, 3), string chahiye ("RINGING")
//
//   CallSnapshot struct:
//   - Clean JSON representation
//   - State string hai (human-readable)
//   - No internal fields (mu nahi hai)
//
// JSON Tags explained:
//   `json:"id"`           → JSON mein "id" key hogi
//   `json:"end_time,omitempty"` → Agar nil hai toh JSON mein include mat karo
//
// Example JSON output:
//   {
//     "id": "abc123",
//     "from": "9876543210",
//     "to": "1234567890",
//     "state": "RINGING",
//     "start_time": "2024-01-15T10:30:00Z"
//     // end_time nahi hai kyunki nil hai (omitempty)
//   }
//
type CallSnapshot struct {
	ID        string     `json:"id"`
	From      string     `json:"from"`
	To        string     `json:"to"`
	State     string     `json:"state"`      // String, not CallState
	StartTime time.Time  `json:"start_time"`
	EndTime   *time.Time `json:"end_time,omitempty"` // omitempty = nil ho toh skip
}

// ============================================================================
// Snapshot - Call ka JSON-friendly copy banao
// ============================================================================
//
// Thread-safe copy banata hai jo JSON mein bhej sakte ho
//
// RLock use kar rahe hain kyunki sirf read kar rahe hain
//
func (c *Call) Snapshot() CallSnapshot {
	c.mu.RLock()         // Read lock (multiple readers OK)
	defer c.mu.RUnlock()

	return CallSnapshot{
		ID:        c.ID,
		From:      c.From,
		To:        c.To,
		State:     c.State.String(), // int → string ("RINGING")
		StartTime: c.StartTime,
		EndTime:   c.EndTime,
	}
}
