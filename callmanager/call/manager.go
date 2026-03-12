package call

import (
	"fmt"
	"sync"
)

// ============================================================================
// MANAGER - Saari calls ko manage karta hai
// ============================================================================
//
// Do options the:
//
// OPTION 1: Normal map + Manual locking (COMPLEX)
//   type Manager struct {
//       calls map[string]*Call
//       mu    sync.RWMutex  // Har operation pe lock lagana padega
//   }
//
// OPTION 2: sync.Map (SIMPLE ✅) - Yahi use kar rahe hain
//   type Manager struct {
//       store sync.Map  // Go automatically locking handle karta hai
//   }
//
// ============================================================================
// NORMAL MAP vs SYNC.MAP
// ============================================================================
//
// NORMAL MAP (NOT thread-safe ❌):
//   m := make(map[string]*Call)
//   Goroutine 1: m["id1"] = call1  ──┐
//                                     ├── CRASH! 💥
//   Goroutine 2: m["id2"] = call2  ──┘
//
// SYNC.MAP (Thread-safe ✅):
//   var m sync.Map
//   Goroutine 1: m.Store("id1", call1)  ──┐
//                                          ├── Safe! ✅
//   Goroutine 2: m.Store("id2", call2)  ──┘
//
// sync.Map Methods:
//   m.Store(key, value)         → map[key] = value
//   m.Load(key)                 → value, exists := map[key]
//   m.Delete(key)               → delete(map, key)
//   m.Range(func(k,v) bool)     → for k, v := range map
//
type Manager struct {
	store sync.Map // Thread-safe map, Go internally locking handle karta hai
}

// ============================================================================
// NewManager - Constructor (naya Manager banao)
// ============================================================================
//
// sync.Map ko initialize karne ki zaroorat nahi (zero value ready to use)
//
func NewManager() *Manager {
	return &Manager{} // Empty Manager, sync.Map automatically ready hai
}

// ============================================================================
// Create - Nayi call banao aur store mein daalo
// ============================================================================
//
// Flow:
//   1. New(from, to) → Nayi Call banao (IDLE state)
//   2. Transition(StateRinging) → IDLE → RINGING
//   3. store.Store(id, call) → Map mein save karo
//   4. return call
//
// Example:
//   call := manager.Create("9876543210", "1234567890")
//   // call.State = RINGING
//   // call stored in sync.Map
//
func (m *Manager) Create(from, to string) *Call {
	call := New(from, to)         // Step 1: Nayi Call (IDLE state)
	call.Transition(StateRinging) // Step 2: IDLE → RINGING
	m.store.Store(call.ID, call)  // Step 3: sync.Map mein store karo
	return call                   // Step 4: Caller ko call pointer do
}


// ============================================================================
// Get - ID se call dhundho
// ============================================================================
//
// Return: (*Call, bool)
//   - *Call = Call pointer (ya nil agar nahi mili)
//   - bool = Call mili ya nahi
//
// Type Assertion kya hai?
//   sync.Map stores interface{} (any type)
//   value, _ := m.store.Load("id")  // value is interface{}
//
//   Hume *Call chahiye, toh assert karo:
//   call := value.(*Call)           // interface{} → *Call
//
//   Safe type assertion:
//   call, ok := value.(*Call)
//   if !ok {
//       // Galat type thi!
//   }
//
func (m *Manager) Get(id string) (*Call, bool) {
	value, exist := m.store.Load(id) // sync.Map se load karo
	if !exist {
		return nil, false // Call nahi mili
	}
	return value.(*Call), true // Type assertion: interface{} → *Call
}

// ============================================================================
// List - Saari calls ki list do
// ============================================================================
//
// sync.Map.Range() kaise kaam karta hai:
//
//   m.store.Range(func(key, value interface{}) bool {
//       // Yeh function har entry ke liye call hota hai
//       // key = call ID (string)
//       // value = *Call
//
//       return true   // true = continue to next entry
//       return false  // false = stop iteration
//   })
//
// Visual:
//   store = {
//       "id1": Call1,
//       "id2": Call2,
//       "id3": Call3
//   }
//
//   Range() iterations:
//   ┌─────────────────────────────────────────┐
//   │  Iteration 1: key="id1", value=Call1   │
//   │      → Snapshot = [Call1.Snapshot()]    │
//   │      → return true (continue)           │
//   ├─────────────────────────────────────────┤
//   │  Iteration 2: key="id2", value=Call2   │
//   │      → Snapshot = [Snap1, Snap2]        │
//   │      → return true (continue)           │
//   ├─────────────────────────────────────────┤
//   │  Iteration 3: key="id3", value=Call3   │
//   │      → Snapshot = [Snap1, Snap2, Snap3] │
//   │      → return true (done)               │
//   └─────────────────────────────────────────┘
//
func (m *Manager) List() []CallSnapshot {
	var Snapshot []CallSnapshot // Empty slice

	// Range = iterate over all entries
	m.store.Range(func(key, value interface{}) bool {
		call := value.(*Call)                        // Type assertion
		Snapshot = append(Snapshot, call.Snapshot()) // Slice mein add karo
		return true                                  // true = continue iteration
	})

	return Snapshot
}

// ============================================================================
// Transition - Call ki state change karo
// ============================================================================
//
// Flow:
//   1. ID se call dhundho
//   2. Call nahi mili → error return
//   3. Call.Transition() call karo (validates + updates)
//   4. Agar StateEnded, call ko store se delete karo
//   5. Success → nil return
//
// Example:
//   manager.Transition("abc123", StateAnswered)
//   // Call abc123 ab ANSWERED state mein hai
//
//   manager.Transition("abc123", StateEnded)
//   // Call abc123 ENDED aur store se DELETE ho gayi
//
func (m *Manager) Transition(id string, next CallState) error {
	// Step 1: Call dhundho
	call, exists := m.Get(id)
	if !exists {
		return fmt.Errorf("Call Not found: %s", id)
	}

	// Step 2: Call ki state change karo
	err := call.Transition(next)
	if err != nil {
		return err // Invalid transition
	}

	// Step 3: Agar call end ho gayi, store se delete karo
	// Ended calls ki zaroorat nahi - memory free karo
	if next == StateEnded {
		m.store.Delete(id)
	}

	return nil // Success!
}

// ============================================================================
// Count - Active calls kitni hain?
// ============================================================================
//
// Range se iterate karke count karo
// (sync.Map mein direct Len() method nahi hai)
//
func (m *Manager) Count() int {
	count := 0
	m.store.Range(func(key, value interface{}) bool {
		count++ // Har entry pe increment
		return true
	})
	return count
}