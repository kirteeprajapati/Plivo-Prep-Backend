package call

type CallState int

const (
	StateIdle CallState = iota
	StateRinging
	StateAnswered
	StateHeld
	StateTransferring
	StateEnded
)
	

// Now we'll define valid transitions		// map[key]value key is CallState value is array/slice of CallState CallState: [CallState, CallState]
var validTransitions = map[CallState][]CallState{			// private variable only this folder/package(call) can use this
	StateIdle: {StateRinging},
	StateRinging: {StateAnswered, StateEnded},
	StateAnswered: {StateHeld, StateTransferring, StateEnded},
	StateHeld: {StateAnswered, StateEnded},
	StateTransferring: {StateAnswered, StateEnded},
	StateEnded:{},
}	

// Next function to check if transition if valid or not
func CanTransition(from, to CallState) bool{		// a public Function so that that I can use it from other packages or API folder
	allowedStates, exists := validTransitions[from]	// Map returns 2 values in go value to the key , if the key exist or not
	if !exists{	// the key is not found in the map
		return false
	}

	for _, state := range allowedStates{
		if state==to{
			return true		// returning false will terminate the loop same like continue in CPP
		}
	}
	return false
}

func (s CallState) String() string{	// this is a member function to the CallState can always call with CallState.String()	// this will help me to debug
	// method reciever se attached hai 
	// String is Magica fmt.Println(String) // OUTPUTS: RINGING
	switch s{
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
		return "UNKNOWN"
	}
}

