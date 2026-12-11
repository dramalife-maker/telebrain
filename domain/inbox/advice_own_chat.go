package inbox

import "encoding/json"

// The own_chat_draft key of result_json and what it holds; a string, so that SQLite's JSON functions carry it over
// unchanged. Adopting a proposal removes the key.
const (
	OwnChatDraftKey   = "own_chat_draft"
	OwnChatDraftValue = "yes"
)

// OwnChatDraft reports whether the stored reply draft comes from an analysis that knew of suggestions of its own source
// chat only. Only such a draft is sent automatically.
func (batch AdviceBatch) OwnChatDraft() bool {
	var mark struct {
		Value string `json:"own_chat_draft"`
	}
	return batch.ResultJSON != nil && json.Unmarshal([]byte(*batch.ResultJSON), &mark) == nil && mark.Value == OwnChatDraftValue
}
