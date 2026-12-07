package inbox

import (
	"encoding/json"
	"strconv"
	"strings"
	"time"
)

// Reasons an advice is not asked about; they are for logs and tests, the owner never sees them.
const (
	AutoAskDisabled      = "disabled"
	AutoAskChatNotListed = "chat_not_allowed"
	AutoAskNotOpen       = "not_open"
	AutoAskNotAction     = "not_action"
	AutoAskNoQuestions   = "no_questions"
	AutoAskHasTodo       = "todo"
	AutoAskHasMemory     = "memory"
	AutoAskEnough        = "enough_asked"
	AutoAskBotLoop       = "assistant_loop"
	AutoAskAttempted     = "attempted"
	AutoAskTooEarly      = "too_early"
	AutoAskOwnerActed    = "owner_acted"
	AutoAskOwnerSpoke    = "owner_spoke"
)

// AutoAskCase is everything the decision to ask about an advice reads. Every field is data the caller has read; none of
// it is looked up here.
type AutoAskCase struct {
	// FeatureOn is features.advice_auto_ask; ChatAllowed is allow_auto_ask of the whitelist entry of the source chat.
	FeatureOn   bool
	ChatAllowed bool
	Now         time.Time
	Facts       AutoAskFacts
	// OwnerSpokeAt is when the owner last spoke in the source chat as themselves (automatic sends are not captured as that);
	// nil when they did not.
	OwnerSpokeAt *time.Time
	// AssistantLoop is true when an input of the advice starts with AutoAskPrefix.
	AssistantLoop bool
}

// AutoAskVerdict is the reason the advice is not asked about, or the empty string when it is eligible.
func AutoAskVerdict(c AutoAskCase) string {
	batch := c.Facts.Batch
	var result AdviceAnalysisResult
	if batch.ResultJSON != nil {
		_ = json.Unmarshal([]byte(*batch.ResultJSON), &result)
	}
	switch {
	case !c.FeatureOn:
		return AutoAskDisabled
	case !c.ChatAllowed:
		return AutoAskChatNotListed
	case !batch.Open():
		return AutoAskNotOpen
	case result.Kind != "" && result.Kind != KindAction:
		return AutoAskNotAction
	case !hasUnansweredQuestion(result.Questions, batch.AnswersJSON):
		return AutoAskNoQuestions
	case batch.TodoRef != nil:
		return AutoAskHasTodo
	case c.Facts.HasMemory:
		return AutoAskHasMemory
	case c.Facts.AutoSent >= AutoAskMaxPerAdvice:
		return AutoAskEnough
	case c.AssistantLoop:
		return AutoAskBotLoop
	case batch.AutoAskFingerprint != nil && *batch.AutoAskFingerprint == ContentFingerprint(batch.ResultJSON):
		return AutoAskAttempted
	case !c.Now.After(c.Facts.ContentAt.Add(AutoAskWait)):
		return AutoAskTooEarly
	case c.Facts.OwnerActedAt != nil && c.Facts.OwnerActedAt.After(c.Facts.ContentAt):
		return AutoAskOwnerActed
	case c.OwnerSpokeAt != nil && c.OwnerSpokeAt.After(c.Facts.ContentAt):
		return AutoAskOwnerSpoke
	}
	return ""
}

// hasUnansweredQuestion reports whether a non-blank question has no non-blank answer; answersJSON maps the index of a
// question, counted from 0, to its answer, and unreadable text answers nothing.
func hasUnansweredQuestion(questions []string, answersJSON *string) bool {
	var answers map[string]string
	if answersJSON != nil {
		_ = json.Unmarshal([]byte(*answersJSON), &answers)
	}
	for index, question := range questions {
		if strings.TrimSpace(question) != "" && strings.TrimSpace(answers[strconv.Itoa(index)]) == "" {
			return true
		}
	}
	return false
}

// AutoAskLimitReached names the limit that stops a send now, or is empty while none does. today counts the automatic sends
// of the Taiwan day, inChat those to the chat in the last 60 minutes; last is the latest automatic send, if any.
func AutoAskLimitReached(now time.Time, today, inChat int, last *time.Time) string {
	switch {
	case today >= AutoAskMaxPerDay:
		return "day"
	case inChat >= AutoAskMaxPerChatHour:
		return "chat_hour"
	case last != nil && now.Sub(*last) < AutoAskMinGap:
		return "gap"
	}
	return ""
}
