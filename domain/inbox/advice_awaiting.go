package inbox

import "encoding/json"

// AwaitingOwner reports whether a re-evaluation found the conversation of an automatically answered advice finished:
// the advice stays open, gets no further automatic send, and waits for the owner. The mark is the
// awaiting_owner_since key of result_json, which AdviceAnalysisResult does not carry.
func (batch AdviceBatch) AwaitingOwner() bool {
	var mark struct {
		Since string `json:"awaiting_owner_since"`
	}
	return batch.ResultJSON != nil && json.Unmarshal([]byte(*batch.ResultJSON), &mark) == nil && mark.Since != ""
}
