package call

// ============================================================================
// CALL STATE - Call ki different states define karta hai
// ============================================================================
//
// CallState ek custom type hai jo int pe based hai
// Kyun int use kiya string nahi?
//   - Memory efficient (int = 8 bytes, string = zyada)
//   - Comparison fast hota hai (0 == 0 vs "IDLE" == "IDLE")
//   - String() method se human-readable bana sakte ho
//
type CallState int

// ============================================================================
// CONSTANTS - iota se auto-increment values
// ============================================================================
//
// iota = Go ka auto-increment magic number
//
//   StateIdle        = iota  →  0
//   StateRinging              →  1  (auto)
//   StateAnswered             →  2  (auto)
//   StateHeld                 →  3  (auto)
//   StateTransferring         →  4  (auto)
//   StateEnded                →  5  (auto)
//
const (
	StateIdle         CallState = iota // 0 - Call create hui but ring nahi hui
	StateRinging                       // 1 - Call ring ho rahi hai
	StateAnswered                      // 2 - Call pick ho gayi
	StateHeld                          // 3 - Call hold pe hai
	StateTransferring                  // 4 - Call transfer ho rahi hai
	StateEnded                         // 5 - Call khatam ho gayi
)
	

// ============================================================================
// VALID TRANSITIONS - State Machine Rules
// ============================================================================
//
// Yeh map batata hai ki kaunsi state se kaunsi state pe ja sakte ho
//
// STATE MACHINE DIAGRAM:
//
//                        ┌─────────┐
//                        │  IDLE   │
//                        └────┬────┘
//                             │ Create Call
//                             ▼
//                        ┌─────────┐
//                   ┌────│ RINGING │────┐
//                   │    └─────────┘    │
//             Answer│                   │Reject/Timeout
//                   ▼                   ▼
//              ┌──────────┐        ┌─────────┐
//        ┌────►│ ANSWERED │◄──┐    │  ENDED  │
//        │     └────┬─────┘   │    └─────────┘
//        │          │         │         ▲
//  Resume│     Hold │   Transfer        │
//        │          │   Complete        │ End Call
//        │          ▼         │         │
//   ┌────┴───┐  ┌───┴─────────┴──┐      │
//   │  HELD  │  │ TRANSFERRING   │──────┘
//   └────────┘  └────────────────┘
//
// map[key]value format:
//   key = Current State (CallState)
//   value = Allowed Next States ([]CallState slice)
//
// Private variable (lowercase 'v') - sirf is package mein accessible
//
var validTransitions = map[CallState][]CallState{
	StateIdle:         {StateRinging},                             // Idle se sirf Ringing pe ja sakte
	StateRinging:      {StateAnswered, StateEnded},                // Ringing se Answer ya End
	StateAnswered:     {StateHeld, StateTransferring, StateEnded}, // Answered se Hold, Transfer ya End
	StateHeld:         {StateAnswered, StateEnded},                // Held se wapas Answer ya End
	StateTransferring: {StateAnswered, StateEnded},                // Transferring se Answer ya End
	StateEnded:        {},                                         // Ended se kahin nahi ja sakte (empty slice)
}	

// ============================================================================
// CanTransition - Check karo ki state change valid hai ya nahi
// ============================================================================
//
// Public Function (Capital 'C') - doosre packages bhi use kar sakte hain
//
// Example:
//   CanTransition(StateRinging, StateAnswered) → true  ✅
//   CanTransition(StateRinging, StateHeld)     → false ❌ (Invalid!)
//
// Flow:
//   1. validTransitions map mein current state dhundho
//   2. Agar milti hai, toh allowed states ki list milegi
//   3. Check karo ki 'to' state us list mein hai ya nahi
//
func CanTransition(from, to CallState) bool {
	// Map se value nikalo
	// Go mein map 2 values return karta hai:
	//   - allowedStates = value (allowed states ki slice)
	//   - exists = key mili ya nahi (bool)
	allowedStates, exists := validTransitions[from]

	// Agar current state map mein nahi hai
	if !exists {
		return false
	}

	// Allowed states mein 'to' state dhundho
	// range = Python ke "for x in list" jaisa
	// _ = index ignore kar rahe hain (hume sirf value chahiye)
	for _, state := range allowedStates {
		if state == to {
			return true // Mil gaya! Transition valid hai
		}
	}

	// Loop khatam, nahi mila = Invalid transition
	return false
}

// ============================================================================
// String() Method - CallState ko human-readable string mein convert karo
// ============================================================================
//
// Yeh "Stringer" interface implement karta hai
//
// Go ka Magic:
//   state := StateRinging  // Actually value is 1 (int)
//   fmt.Println(state)     // Prints: "RINGING" (not 1!)
//
// Go automatically String() method call karta hai jab print karte ho
//
// Method Receiver:
//   (s CallState) = Yeh method CallState type pe attached hai
//   Matlab: state.String() call kar sakte ho
//
func (s CallState) String() string {
	switch s {
	case StateIdle:
		return "IDLE"
	case StateRinging:
		return "RINGING"
	case StateAnswered:
		return "ANSWERED"
	case StateHeld:
		return "HOLD"
	case StateTransferring:
		return "TRANSFERRING"
	case StateEnded:
		return "ENDED"
	default:
		return "UNKNOWN" // Koi unknown value aayi toh
	}
}

