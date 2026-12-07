package inbox

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
)

// AdviceProposal is the pending change of an advice, stored as proposal_json; a nil field leaves the content as it is.
type AdviceProposal struct {
	Title    *string   `json:"title,omitempty"`
	Summary  *string   `json:"summary,omitempty"`
	Facts    *[]string `json:"facts,omitempty"`
	NextStep *string   `json:"next_step,omitempty"`
	// Questions replaces the whole list; adopting it clears the recorded answers.
	Questions  *[]string `json:"questions,omitempty"`
	ReplyDraft *string   `json:"reply_draft,omitempty"`
	// Memo replaces the whole memo; adopting it writes no long-term memory.
	Memo *AdviceMemo `json:"memo,omitempty"`
	Kind *AdviceKind `json:"kind,omitempty"`
	// BasedOn is the ContentFingerprint of the advice the proposal was made against; blank in an older proposal.
	BasedOn   string `json:"based_on,omitempty"`
	CreatedAt string `json:"created_at"`
}

// HasContent reports whether the proposal changes any field.
func (proposal AdviceProposal) HasContent() bool {
	return proposal.Title != nil || proposal.Summary != nil || proposal.Facts != nil || proposal.NextStep != nil || proposal.Questions != nil || proposal.ReplyDraft != nil ||
		proposal.Memo != nil || proposal.Kind != nil
}

// Apply writes the fields the proposal carries into content, the decoded result_json.
func (proposal AdviceProposal) Apply(content map[string]any) {
	if proposal.Title != nil {
		content["title"] = *proposal.Title
	}
	if proposal.Summary != nil {
		content["summary"] = *proposal.Summary
	}
	if proposal.Facts != nil {
		content["facts"] = *proposal.Facts
	}
	if proposal.NextStep != nil {
		content["next_step"] = *proposal.NextStep
	}
	if proposal.Questions != nil {
		content["questions"] = *proposal.Questions
	}
	if proposal.ReplyDraft != nil {
		content["reply_draft"] = *proposal.ReplyDraft
	}
	if proposal.Memo != nil {
		content["memo"] = *proposal.Memo
	}
	if proposal.Kind != nil {
		content["kind"] = *proposal.Kind
	}
}

// ContentFingerprint identifies what the operator reads in a result_json: title, summary, facts, next step, questions,
// reply draft, memo and kind. Two results with the same of these have the same fingerprint; no kind is the kind action.
func ContentFingerprint(resultJSON *string) string {
	var content struct {
		Title      any `json:"title,omitempty"`
		Summary    any `json:"summary"`
		Facts      any `json:"facts"`
		NextStep   any `json:"next_step"`
		Questions  any `json:"questions"`
		ReplyDraft any `json:"reply_draft"`
		Memo       any `json:"memo,omitempty"`
		Kind       any `json:"kind,omitempty"`
	}
	raw := ""
	if resultJSON != nil {
		raw = *resultJSON
	}
	encoded := []byte(raw)
	if err := json.Unmarshal(encoded, &content); err == nil {
		if content.Kind == string(KindAction) {
			content.Kind = nil
		}
		if canonical, err := json.Marshal(content); err == nil {
			encoded = canonical
		}
	}
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:8])
}

// CleanTitle is a proposed title as one line cut to MaxTitleChars; ok is false when it is blank.
func CleanTitle(title string) (string, bool) {
	cleaned, _ := cleanTitle(title)
	return cleaned, cleaned != ""
}
