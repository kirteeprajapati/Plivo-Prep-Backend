package circuitbreaker

import (
	"errors"
	"sync"
	"time"
)

// ============================================================================
// CIRCUIT BREAKER PATTERN
// ============================================================================
//
// Problem:
//   ┌──────────────────────────────────────────────────────────────────────┐
//   │  Plivo ──── SMS bhejo ────► Carrier (DOWN) ❌                        │
//   │                                                                      │
//   │  Carrier down hai, but Plivo baar baar try kar raha hai:             │
//   │    Request 1: Timeout (5 sec wait)                                   │
//   │    Request 2: Timeout (5 sec wait)                                   │
//   │    Request 3: Timeout (5 sec wait)                                   │
//   │    ...                                                               │
//   │                                                                      │
//   │  Problems:                                                           │
//   │    - User ko slow response                                           │
//   │    - Resources waste ho rahe hain                                    │
//   │    - Carrier pe aur load pad raha hai                                │
//   └──────────────────────────────────────────────────────────────────────┘
//
// Solution: Circuit Breaker
//   ┌──────────────────────────────────────────────────────────────────────┐
//   │  Circuit Breaker = Electrical circuit breaker jaisa                  │
//   │                                                                      │
//   │  Ghar mein overload ho jaye → Circuit breaker TRIP karta hai         │
//   │  → Current flow band → Ghar safe                                     │
//   │                                                                      │
//   │  Similarly:                                                          │
//   │  Service down ho jaye → Circuit breaker OPEN karo                    │
//   │  → Requests band → Fast fail → Resources save                        │
//   └──────────────────────────────────────────────────────────────────────┘
//
// States:
//
//   ┌──────────────────────────────────────────────────────────────────────┐
//   │                                                                      │
//   │    ┌──────────┐                    ┌──────────┐                      │
//   │    │  CLOSED  │───── failures ────►│   OPEN   │                      │
//   │    │          │      exceed        │          │                      │
//   │    │ (normal) │      threshold     │ (block)  │                      │
//   │    └────▲─────┘                    └────┬─────┘                      │
//   │         │                               │                            │
//   │         │ success                       │ timeout                    │
//   │         │                               │ expires                    │
//   │         │         ┌────────────┐        │                            │
//   │         └─────────┤ HALF-OPEN  │◄───────┘                            │
//   │                   │            │                                     │
//   │                   │  (test 1   │─── fail ───► back to OPEN           │
//   │                   │   request) │                                     │
//   │                   └────────────┘                                     │
//   │                                                                      │
//   └──────────────────────────────────────────────────────────────────────┘
//
//   CLOSED:    Normal operation, requests allowed
//   OPEN:      Service down, requests immediately fail (fast fail)
//   HALF-OPEN: Testing mode, 1 request allowed to check if service recovered
//

// Errors
var (
	ErrCircuitOpen     = errors.New("circuit breaker is open")
	ErrTooManyRequests = errors.New("too many requests in half-open state")
)

// State - Circuit breaker states
type State int

const (
	StateClosed   State = iota // Normal operation
	StateOpen                  // Blocking requests
	StateHalfOpen              // Testing recovery
)

// String - State ko readable string mein convert karo
func (s State) String() string {
	switch s {
	case StateClosed:
		return "CLOSED"
	case StateOpen:
		return "OPEN"
	case StateHalfOpen:
		return "HALF-OPEN"
	default:
		return "UNKNOWN"
	}
}

// ============================================================================
// CIRCUIT BREAKER STRUCT
// ============================================================================

// CircuitBreaker - Main struct
type CircuitBreaker struct {
	name string // Circuit breaker ka naam (debugging ke liye)

	// Settings
	maxFailures   int           // Kitni failures ke baad OPEN karna hai
	timeout       time.Duration // OPEN state mein kitni der rehna hai
	halfOpenMax   int           // HALF-OPEN mein kitne requests allow
	resetInterval time.Duration // Failure count reset kab karna hai

	// Current state
	state         State     // Current state (CLOSED/OPEN/HALF-OPEN)
	failures      int       // Consecutive failures count
	successes     int       // Consecutive successes (HALF-OPEN mein)
	lastFailure   time.Time // Last failure ka time
	halfOpenCount int       // HALF-OPEN mein kitne requests aaye

	// Callbacks (optional)
	onStateChange func(from, to State)

	mu sync.Mutex
}

// Config - Circuit breaker configuration
type Config struct {
	Name          string        // Name for logging
	MaxFailures   int           // Failures before opening (default: 5)
	Timeout       time.Duration // Open state duration (default: 30s)
	HalfOpenMax   int           // Requests in half-open (default: 1)
	ResetInterval time.Duration // Reset failures after idle (default: 60s)
	OnStateChange func(from, to State)
}

// DefaultConfig - Sensible defaults
func DefaultConfig(name string) Config {
	return Config{
		Name:          name,
		MaxFailures:   5,
		Timeout:       30 * time.Second,
		HalfOpenMax:   1,
		ResetInterval: 60 * time.Second,
	}
}

// ============================================================================
// CONSTRUCTOR
// ============================================================================

// New - Naya circuit breaker banao
func New(cfg Config) *CircuitBreaker {
	return &CircuitBreaker{
		name:          cfg.Name,
		maxFailures:   cfg.MaxFailures,
		timeout:       cfg.Timeout,
		halfOpenMax:   cfg.HalfOpenMax,
		resetInterval: cfg.ResetInterval,
		state:         StateClosed,
		onStateChange: cfg.OnStateChange,
	}
}

// ============================================================================
// EXECUTE - Protected function call karo
// ============================================================================
//
// Usage:
//   cb := circuitbreaker.New(config)
//
//   result, err := cb.Execute(func() (interface{}, error) {
//       return sendSMS(to, message)
//   })
//
//   if err == circuitbreaker.ErrCircuitOpen {
//       // Circuit open hai, fast fail karo
//       return fallbackResponse()
//   }
//

func (cb *CircuitBreaker) Execute(fn func() (interface{}, error)) (interface{}, error) {
	// Step 1: Check if we can execute
	if err := cb.beforeExecute(); err != nil {
		return nil, err
	}

	// Step 2: Execute the function
	result, err := fn()

	// Step 3: Record result
	cb.afterExecute(err)

	return result, err
}

// ============================================================================
// BEFORE EXECUTE - Check if request allowed
// ============================================================================

func (cb *CircuitBreaker) beforeExecute() error {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	now := time.Now()

	switch cb.state {
	case StateClosed:
		// Normal operation, allow request
		return nil

	case StateOpen:
		// Check if timeout expired
		if now.Sub(cb.lastFailure) > cb.timeout {
			// Timeout expired, move to half-open
			cb.setState(StateHalfOpen)
			cb.halfOpenCount = 1
			return nil
		}
		// Still in timeout, reject request
		return ErrCircuitOpen

	case StateHalfOpen:
		// Allow limited requests
		if cb.halfOpenCount < cb.halfOpenMax {
			cb.halfOpenCount++
			return nil
		}
		return ErrTooManyRequests
	}

	return nil
}

// ============================================================================
// AFTER EXECUTE - Record result and update state
// ============================================================================

func (cb *CircuitBreaker) afterExecute(err error) {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	if err != nil {
		cb.onFailure()
	} else {
		cb.onSuccess()
	}
}

// ============================================================================
// ON FAILURE - Failure handle karo
// ============================================================================
//
// Logic:
//   CLOSED:
//     - failures++
//     - failures >= maxFailures? → OPEN karo
//
//   HALF-OPEN:
//     - Ek bhi failure = Service abhi bhi down
//     - Wapas OPEN karo
//

func (cb *CircuitBreaker) onFailure() {
	cb.failures++
	cb.successes = 0
	cb.lastFailure = time.Now()

	switch cb.state {
	case StateClosed:
		if cb.failures >= cb.maxFailures {
			cb.setState(StateOpen)
		}

	case StateHalfOpen:
		// Single failure in half-open = back to open
		cb.setState(StateOpen)
	}
}

// ============================================================================
// ON SUCCESS - Success handle karo
// ============================================================================
//
// Logic:
//   CLOSED:
//     - Reset failure count
//
//   HALF-OPEN:
//     - Success = Service recovered!
//     - CLOSED state mein jao
//

func (cb *CircuitBreaker) onSuccess() {
	switch cb.state {
	case StateClosed:
		cb.failures = 0
		cb.successes++

	case StateHalfOpen:
		cb.successes++
		// Recovery successful, close the circuit
		cb.failures = 0
		cb.setState(StateClosed)
	}
}

// ============================================================================
// SET STATE - State change karo
// ============================================================================

func (cb *CircuitBreaker) setState(newState State) {
	if cb.state == newState {
		return
	}

	oldState := cb.state
	cb.state = newState

	// Reset counters on state change
	cb.halfOpenCount = 0

	// Callback (agar set hai)
	if cb.onStateChange != nil {
		cb.onStateChange(oldState, newState)
	}
}

// ============================================================================
// HELPER METHODS
// ============================================================================

// State - Current state
func (cb *CircuitBreaker) State() State {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	return cb.state
}

// Failures - Current failure count
func (cb *CircuitBreaker) Failures() int {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	return cb.failures
}

// IsOpen - Kya circuit open hai?
func (cb *CircuitBreaker) IsOpen() bool {
	return cb.State() == StateOpen
}

// IsClosed - Kya circuit closed hai?
func (cb *CircuitBreaker) IsClosed() bool {
	return cb.State() == StateClosed
}

// Reset - Manually reset karo (testing/admin ke liye)
func (cb *CircuitBreaker) Reset() {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	cb.failures = 0
	cb.successes = 0
	cb.halfOpenCount = 0
	cb.setState(StateClosed)
}

// ForceOpen - Manually open karo (maintenance ke liye)
func (cb *CircuitBreaker) ForceOpen() {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	cb.lastFailure = time.Now()
	cb.setState(StateOpen)
}

// Stats - Current stats
type Stats struct {
	Name      string
	State     string
	Failures  int
	Successes int
}

func (cb *CircuitBreaker) Stats() Stats {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	return Stats{
		Name:      cb.name,
		State:     cb.state.String(),
		Failures:  cb.failures,
		Successes: cb.successes,
	}
}
