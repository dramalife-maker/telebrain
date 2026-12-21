package inbox

import (
	"encoding/json"
	"strings"
	"time"

	"golang.org/x/text/unicode/norm"
)

// Reasons an advice is not asked about; they are for logs and tests, the owner never sees them.
const (
	AutoAskDisabled      = "disabled"
	AutoAskChatNotListed = "chat_not_allowed"
	AutoAskNotOpen       = "not_open"
	AutoAskNotAction     = "not_action"
	AutoAskNoQuestion    = "no_question"
	AutoAskHasTodo       = "todo"
	AutoAskHasMemory     = "memory"
	AutoAskEnough        = "enough_asked"
	AutoAskBotLoop       = "assistant_loop"
	AutoAskAttempted     = "attempted"
	AutoAskTooEarly      = "too_early"
	AutoAskOwnerActed    = "owner_acted"
	AutoAskOwnerSpoke    = "owner_spoke"
	AutoAskAwaitingOwner = "awaiting_owner"
	AutoAskSawOtherChats = "saw_other_chats"
	AutoAskUnaddressed   = "unaddressed"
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
	// OnlyUnaddressed is true when the advice is from a group and no inbound message it owns that the chat log holds is
	// addressed to the owner: every one is an unaddressed group message, or none could be found.
	OnlyUnaddressed bool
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
	case batch.AwaitingOwner():
		return AutoAskAwaitingOwner
	case result.Kind != "" && result.Kind != KindAction:
		return AutoAskNotAction
	case !asksSomething(result.ReplyDraft):
		return AutoAskNoQuestion
	case !batch.OwnChatDraft():
		return AutoAskSawOtherChats
	case batch.HasTodo():
		return AutoAskHasTodo
	case c.Facts.HasMemory:
		return AutoAskHasMemory
	case c.Facts.AutoSent >= AutoAskMaxPerAdvice:
		return AutoAskEnough
	case c.AssistantLoop:
		return AutoAskBotLoop
	case c.OnlyUnaddressed:
		return AutoAskUnaddressed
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

// asksSomething reports whether there is a reply draft that holds a question mark.
// The draft is read normalized, so a full-width mark counts.
func asksSomething(draft *string) bool {
	return draft != nil && strings.Contains(norm.NFKC.String(*draft), "?")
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
