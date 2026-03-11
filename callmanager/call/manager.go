package call

import (
	"fmt"
	"sync"
)

// option 1: map[string]*Call + sync.mutex
// type Manager struct {
// 	calls map[string]*Call // map of string agains call pointer
// 	mu    sync.RWMutex					// For everyoperation this lock will be applied
// }

//  Normal map thread-safe nahi hai:
//   // 2 goroutines ek saath write karein = CRASH!
//   m["key"] = value

//   sync.Map internally lock handle karta hai:
//   m.Store("key", value)    // Thread-safe write
//   m.Load("key")            // Thread-safe read
//   m.Delete("key")          // Thread-safe delete
//   m.Range(func...)         // Thread-safe iterate

// Option 2: sync.Map ✅
type Manager struct {
	store sync.Map // Built-in thread-safe map Go handles locking on it's own
}

// Constructor to create a NewManager
func NewManager() *Manager {
	return &Manager{}
}

func (m *Manager) Create(from, to string) *Call {
	// this function is to create a new call between from and to
	call := New(from, to)         // New Call banao (Idle State initially)
	call.Transition(StateRinging) // Since the call create so that means it should be ringing initially
	m.store.Store(call.ID, call)  // Created Call ko store mai dalo
	return call
}


func (m *Manager) Get(id string) (*Call, bool) {
	value, exist := m.store.Load(id)
	if !exist {
		return nil, false
	}
	return value.(*Call), true // Type assertion
	/// Map.sync can have any type of value to the key so while returning we have to make sure it is of correct datatype
}

func (m *Manager) List() []CallSnapshot {
	var Snapshot []CallSnapshot
	m.store.Range(func(key, value interface{}) bool {
		call := value.(*Call)
		Snapshot = append(Snapshot, call.Snapshot())
		return true // continue iterating
	})
	return Snapshot
}

func (m *Manager) Transition(id string, next CallState) error {
	call, exists := m.Get(id)
	if !exists {
		return fmt.Errorf("Call Not found: %s", id)
	}

	err := call.Transition(next)
	if err != nil {
		return err
	}

	// If call ended, remove from store
	if next == StateEnded {
		m.store.Delete(id)
	}

	return nil
}

func (m *Manager) Count() int {
	// this will return the count of active calls
	count := 0
	m.store.Range(func(key, value interface{}) bool {
		count++
		return true
	})
	return count
}