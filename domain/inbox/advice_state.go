package inbox

// AdviceState is what a re-evaluation result is written against: the kind of the advice and, of a tracked one, whom and
// what it waits for, its due date and since when. The zero value is the state of an action.
type AdviceState struct {
	Kind       AdviceKind
	WaitingOn  string
	WaitingFor string
	DueDate    string
	Since      string
}

// StateOf is the state of a stored result_json.
func StateOf(resultJSON *string) AdviceState {
	state := AdviceState{Kind: StoredKind(resultJSON)}
	if tracking := StoredTracking(resultJSON); state.Kind == KindTrack && tracking != nil {
		state.WaitingOn, state.WaitingFor, state.DueDate, state.Since = tracking.WaitingOn, tracking.WaitingFor, tracking.DueDate, tracking.Since
	}
	return state
}

// CounterpartCommit is what a check of the replies sent elsewhere writes for a tracked advice: the keys of the records it
// checked and, when they changed the advice, its resolution or its new content. The watermark stays.
type CounterpartCommit struct {
	State    AdviceState
	Seen     []string
	Resolved bool
	Change   *ContentChange
}
