package call

// 1000+ concurrent calls can work all together so we have to make sure writes are done exclusivesly otherwise DATA RACE = CRASH 💥
import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"sync"
	"time"
)

type Call struct {
	ID        string
	From      string
	To        string
	State     CallState
	StartTime time.Time
	EndTime   *time.Time   // Pointer because it can be nil (call not ended yet) to avoid 0 value which can create confusion
	mu        sync.RWMutex // lock for thread safe access	 Read-write mutex only 1 writer exclusive no goroutine can read or write that time
}

// Go do not have constructor so we write factory function
func generateID() string {
	bytes := make([]byte, 8)         // bytes = [0, 0, 0, 0, 0, 0, 0, 0]
	rand.Read(bytes)                 // this will fill the bytes with random integer in the range 0-255
	return hex.EncodeToString(bytes) // it will convert all the digits to 2 char hex code and contate them and return unique ID
	// bytes → "a1b2c3d4e5f67890"
}

// Another constructor to create a New call
func New(from, to string) *Call { // pointer to call
	return &Call{ // creates a struct and returns the adderss	// can return Nil if there is any error
		ID:        generateID(),
		From:      from,
		To:        to,
		State:     StateIdle,
		StartTime: time.Now(),
		EndTime:   nil, // Not ended yet so the poiter value can be nil for the moment
	}
}

func (c *Call) GetState() CallState { //  A read operation so we need to make Lock so that concurrently can be handled without crash
	// A member function as we can only get state of Call in reference

	c.mu.RLock()         // ReadyLock while reading
	defer c.mu.RUnlock() // Fuunction should mark unlock at the end automatically
	// VERY IMPORTANT not to forget this OtherWISE :  DEADLOCK 💀
	// defer keyword : always execute at the end of the function
	return c.State
}

func (c *Call) Transition(next CallState) error { // either it will return error or change the state with Write Lock and validation to correct state
	c.mu.Lock()         // read-write both are locked plain lock
	defer c.mu.Unlock() // Very IMPORTANT do not forget

	// check if transition is valid
	if !CanTransition(c.State, next) {
		return fmt.Errorf("invalid Transition: %s->%s", c.State, next)
	}

	// Update state
	c.State = next

	if next == StateEnded {
		now := time.Now()
		c.EndTime = &now
	}

	return nil
}

type CallSnapshot struct {			// this is for JSON.Marshal() to understand what should be the field name in the JSON Response
	ID        string     `json:"id"`
	From      string     `json:"from"`
	To        string     `json:"to"`
	State     string     `json:"state"`
	StartTime time.Time  `json:"start_time"`
	EndTime   *time.Time `json:"end_time,omitempty"` // when the value to this field will be empty do not include in response
}

func (c *Call) Snapshot() CallSnapshot {
	c.mu.RLock()
	defer c.mu.RUnlock()

	return CallSnapshot{
		ID:        c.ID,
		From:      c.From,
		To:        c.To,
		State:     c.State.String(), // return in string so that debugging can be easy
		StartTime: c.StartTime,
		EndTime:   c.EndTime,
	}
}
