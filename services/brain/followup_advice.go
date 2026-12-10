package brain

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strconv"

	domain "telebrain/domain/agent"
	"telebrain/domain/chat"
	"telebrain/domain/entityref"
	"telebrain/domain/followup"
	"telebrain/domain/inbox"
	"telebrain/domain/relay"
)

// belongsToDiscussion reports whether the result of row is for an advice discussion: row names an advice that still
// exists, or one that cannot be read now.
func (brain *Brain) belongsToDiscussion(ctx context.Context, row followup.Followup) bool {
	if row.AdviceID == nil || brain.options.Advice == nil {
		return false
	}
	_, found, err := brain.options.Advice.Find(ctx, *row.AdviceID)
	if err != nil {
		slog.WarnContext(ctx, "could not read the advice of a followup result", "id", row.ID, "advice", *row.AdviceID, "error", err)
		return true
	}
	return found
}

// resultsOfAdvice lists the pending results of the followups made in the discussion of an advice.
func (brain *Brain) resultsOfAdvice(ctx context.Context, adviceID int64) []followup.Followup {
	return slices.DeleteFunc(brain.pendingResults(ctx), func(row followup.Followup) bool { return row.AdviceID == nil || *row.AdviceID != adviceID })
}

// deliverAdviceResults gives each advice discussion that has pending results reporting to the conversation its results.
func (brain *Brain) deliverAdviceResults(ctx context.Context, chatID string, threadID *string) {
	if brain.options.Advice == nil {
		return
	}
	var advices []int64
	for _, row := range brain.pendingResults(ctx) {
		if row.AdviceID != nil && sameConversation(row, chatID, threadID) && !slices.Contains(advices, *row.AdviceID) {
			advices = append(advices, *row.AdviceID)
		}
	}
	for _, adviceID := range advices {
		brain.deliverToDiscussion(ctx, adviceID)
	}
}

// deliverToDiscussion gives the pending results of an advice to its discussion session, opened for this. A discussion
// that is answering is left alone: it gets them when its turn ends.
func (brain *Brain) deliverToDiscussion(ctx context.Context, adviceID int64) {
	if len(brain.resultsOfAdvice(ctx, adviceID)) == 0 {
		return
	}
	advice, found, err := brain.options.Advice.Find(ctx, adviceID)
	if err != nil || !found {
		return
	}
	run, leave := brain.joinAdvice(adviceID)
	defer leave()
	if !run.turn.TryLock() {
		return
	}
	defer run.turn.Unlock()

	active, agentName, done, err := brain.openAdviceTurn(ctx, adviceID)
	if err != nil {
		slog.WarnContext(ctx, "could not open the discussion of an advice for a followup result", "advice", adviceID, "error", err)
		return
	}
	defer done()
	brain.giveAdviceResults(ctx, active, advice)
	brain.storeAdviceSession(ctx, adviceID, agentName, active.session.ID())
}

// giveAdviceResults gives the discussion session of the advice each pending result of its followups as a silent turn
// and records it in the discussion; the caller holds the turn of the advice. A result whose turn failed stays pending.
func (brain *Brain) giveAdviceResults(ctx context.Context, active *slot, advice inbox.AdviceBatch) {
	chatID, replyThread := strconv.FormatInt(advice.HomeChatID, 10), relay.AdviceThread(advice.ID)
	for _, row := range brain.resultsOfAdvice(ctx, advice.ID) {
		prompt := Tag(chat.IncomingMessage{ConversationID: chatID, ThreadID: &replyThread}) +
			fmt.Sprintf("這是你在建議 %s 的討論中交辦的 followup 結果；需要更新建議時用 inbox_advice_propose。\n", entityref.Format(entityref.Advice, advice.ID)) +
			followup.ResultPrompt(*row.ResultSummary)
		if _, err := brain.silentTurn(domain.WithRunKind(ctx, domain.RunFollowupResult), active, chatID, &replyThread, prompt); err != nil {
			slog.WarnContext(ctx, "could not give a followup result to the discussion", "id", row.ID, "advice", advice.ID, "error", err)
			continue
		}
		brain.options.Advice.RecordFollowup(ctx, advice, fmt.Sprintf("followup %s 完成：%s", entityref.Format(entityref.Followup, row.ID), *row.ResultSummary))
		brain.markGiven(ctx, row.ID)
	}
}
