package inbox

import (
	"context"
	"errors"
	"fmt"

	"telebrain/domain/entityref"
)

// Errors of the discussion actions.
var (
	// ErrProposalEmpty is a proposal with neither a field nor an answer.
	ErrProposalEmpty = errors.New("至少需提供 reply_draft、summary、facts、next_step、questions 或 answers 其中一項")
	// ErrQuestionsWithAnswers is a proposal that replaces the questions and answers them in one call.
	ErrQuestionsWithAnswers = errors.New("questions 與 answers 不可同時提供")
	// ErrNoProposal is an adopt or a discard of an advice that has no pending draft proposal.
	ErrNoProposal = errors.New("無待處理的草稿提議")
	// ErrProposalFormat is a stored proposal that is not a JSON object.
	ErrProposalFormat = errors.New("提議格式無效")
	// ErrProposalNoDraft is a stored proposal without a reply_draft.
	ErrProposalNoDraft = errors.New("提議無 reply_draft")
	// ErrMessageLength is a discussion message that is empty or longer than MaxDiscussionChars.
	ErrMessageLength = fmt.Errorf("訊息文字須介於 1 到 %d 字元", MaxDiscussionChars)
	// ErrAdviceBusy is a session reset of an advice whose session is answering.
	ErrAdviceBusy = errors.New("這則建議的討論回覆中，請等回覆完成再重開")
	// ErrDiscussionUnavailable is a discussion while the brain is not running.
	ErrDiscussionUnavailable = errors.New("建議討論服務未在執行中")
	// ErrNoReplyTarget is an advice whose notice was never sent to Telegram.
	ErrNoReplyTarget = errors.New("建議尚未在 Telegram 送出")
	// ErrTelegramSend is a discussion message Telegram did not take.
	ErrTelegramSend = errors.New("訊息送出 Telegram 失敗")
)

// NotSentError is an action that needs a delivered advice, on an advice in another state.
type NotSentError struct {
	ID     int64
	Status AdviceStatus
}

// Error implements error.
func (err *NotSentError) Error() string {
	return fmt.Sprintf("建議 %s 狀態非 sent（目前為 %s）", entityref.Format(entityref.Advice, err.ID), err.Status)
}

// QuestionIndexError is an answer to a question the advice does not have.
type QuestionIndexError struct {
	ID    int64
	Index int
	Count int
}

// Error implements error.
func (err *QuestionIndexError) Error() string {
	return fmt.Sprintf("無效的問題序號 %d（建議 %s 共有 %d 道待釐清問題）", err.Index, entityref.Format(entityref.Advice, err.ID), err.Count)
}

// DiscussionPort is the running brain as the discussion sees it.
type DiscussionPort interface {
	// Busy reports whether the brain is answering a message of the advice, or has one waiting.
	Busy(adviceID int64) bool
	// WhileIdle runs act while no message of the advice is being answered or waits, and starts none until act returns;
	// idle is false, and act does not run, when there is one.
	WhileIdle(adviceID int64, act func() error) (idle bool, err error)
	// SendReply sends text to the conversation as a reply to a message and returns the id of the new message; it fails with
	// ErrDiscussionUnavailable while the brain is not running.
	SendReply(ctx context.Context, chatID int64, threadID *int64, replyTo int64, text string) (int64, error)
	// Enqueue hands a message of the operator to the brain as if it had come from Telegram.
	Enqueue(chatID int64, threadID *int64, messageID int64, text string) error
}

// TooManyItemsError is a proposed list with more than MaxArrayItems items.
type TooManyItemsError struct {
	Field string
	Count int
}

// Error implements error.
func (err *TooManyItemsError) Error() string {
	return fmt.Sprintf("%s 超過 %d 項上限（目前 %d 項）", err.Field, MaxArrayItems, err.Count)
}
