package command

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"telebrain/domain/inbox"
)

// QuestionAnswer is the answer to a question of an advice; Index counts from 0.
type QuestionAnswer struct {
	Index  int
	Answer string
}

// ProposeAdviceInput is what the brain proposes for an advice: a new reply draft, answers to its questions, or both.
type ProposeAdviceInput struct {
	AdviceID   int64
	ReplyDraft *string
	Answers    []QuestionAnswer
}

// ProposeAdvice records a draft proposal and the answered questions of a delivered advice.
type ProposeAdvice struct {
	advice inbox.AdviceRepository
	now    func() time.Time
}

// NewProposeAdvice creates the command.
func NewProposeAdvice(advice inbox.AdviceRepository, now func() time.Time) *ProposeAdvice {
	return &ProposeAdvice{advice: advice, now: now}
}

// questionsOf are the questions of the stored result; a result that is not a valid suggestion still gives its
// questions array.
func questionsOf(resultJSON *string) []string {
	if resultJSON == nil {
		return nil
	}
	var result inbox.AdviceAnalysisResult
	if err := json.Unmarshal([]byte(*resultJSON), &result); err == nil {
		return result.Questions
	}
	var loose struct {
		Questions []any `json:"questions"`
	}
	if err := json.Unmarshal([]byte(*resultJSON), &loose); err != nil {
		return nil
	}
	var questions []string
	for _, item := range loose.Questions {
		if text, isText := item.(string); isText {
			questions = append(questions, text)
		}
	}
	return questions
}

// Handle records the proposal. The errors are inbox.ErrProposalEmpty, inbox.ErrAdviceNotFound, *inbox.NotSentError,
// *inbox.QuestionIndexError and database errors.
func (command *ProposeAdvice) Handle(ctx context.Context, input ProposeAdviceInput) error {
	draft := ""
	if input.ReplyDraft != nil {
		draft = strings.TrimSpace(*input.ReplyDraft)
	}
	if draft == "" && len(input.Answers) == 0 {
		return inbox.ErrProposalEmpty
	}
	batch, err := command.advice.Get(ctx, input.AdviceID)
	if err != nil {
		return err
	}
	if batch.Status != inbox.AdviceSent {
		return &inbox.NotSentError{ID: batch.ID, Status: batch.Status}
	}
	answersJSON := batch.AnswersJSON
	if len(input.Answers) > 0 {
		questions := questionsOf(batch.ResultJSON)
		for _, answer := range input.Answers {
			if answer.Index < 0 || answer.Index >= len(questions) {
				return &inbox.QuestionIndexError{ID: batch.ID, Index: answer.Index, Count: len(questions)}
			}
		}
		merged := map[string]string{}
		if batch.AnswersJSON != nil {
			_ = json.Unmarshal([]byte(*batch.AnswersJSON), &merged)
		}
		for _, answer := range input.Answers {
			merged[fmt.Sprint(answer.Index)] = answer.Answer
		}
		encoded, err := marshal(merged)
		if err != nil {
			return err
		}
		answersJSON = &encoded
	}
	proposalJSON := batch.ProposalJSON
	if draft != "" {
		encoded, err := marshal(map[string]string{"reply_draft": draft, "created_at": command.now().Format(time.RFC3339)})
		if err != nil {
			return err
		}
		proposalJSON = &encoded
	}
	written, err := command.advice.SetProposal(ctx, batch.ID, proposalJSON, answersJSON, command.now())
	if err != nil {
		return err
	}
	if !written {
		return &inbox.NotSentError{ID: batch.ID, Status: inbox.AdviceExpired}
	}
	return nil
}

// marshal encodes without escaping angle brackets, ampersands and non-ASCII text.
func marshal(value any) (string, error) {
	var buffer bytes.Buffer
	encoder := json.NewEncoder(&buffer)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(value); err != nil {
		return "", fmt.Errorf("encode JSON: %w", err)
	}
	return strings.TrimRight(buffer.String(), "\n"), nil
}

// AdoptAdviceDraft writes the reply draft of the pending proposal into the suggestion and clears the proposal.
type AdoptAdviceDraft struct {
	advice inbox.AdviceRepository
	now    func() time.Time
}

// NewAdoptAdviceDraft creates the command.
func NewAdoptAdviceDraft(advice inbox.AdviceRepository, now func() time.Time) *AdoptAdviceDraft {
	return &AdoptAdviceDraft{advice: advice, now: now}
}

// Handle adopts the draft. The errors are inbox.ErrAdviceNotFound, *inbox.NotSentError, inbox.ErrNoProposal,
// inbox.ErrProposalFormat, inbox.ErrProposalNoDraft and database errors.
func (command *AdoptAdviceDraft) Handle(ctx context.Context, id int64) error {
	batch, err := command.advice.Get(ctx, id)
	if err != nil {
		return err
	}
	if batch.Status != inbox.AdviceSent {
		return &inbox.NotSentError{ID: batch.ID, Status: batch.Status}
	}
	if batch.ProposalJSON == nil {
		return inbox.ErrNoProposal
	}
	var proposal map[string]json.RawMessage
	if err := json.Unmarshal([]byte(*batch.ProposalJSON), &proposal); err != nil {
		return inbox.ErrProposalFormat
	}
	var draft string
	if err := json.Unmarshal(proposal["reply_draft"], &draft); err != nil {
		return inbox.ErrProposalNoDraft
	}
	result := map[string]any{}
	if batch.ResultJSON != nil {
		_ = json.Unmarshal([]byte(*batch.ResultJSON), &result)
	}
	result["reply_draft"] = draft
	encoded, err := marshal(result)
	if err != nil {
		return err
	}
	written, err := command.advice.AdoptDraft(ctx, id, encoded, command.now())
	if err != nil {
		return err
	}
	if !written {
		return inbox.ErrNoProposal
	}
	return nil
}

// DiscardAdviceProposal drops the pending draft proposal of an advice.
type DiscardAdviceProposal struct {
	advice inbox.AdviceRepository
	now    func() time.Time
}

// NewDiscardAdviceProposal creates the command.
func NewDiscardAdviceProposal(advice inbox.AdviceRepository, now func() time.Time) *DiscardAdviceProposal {
	return &DiscardAdviceProposal{advice: advice, now: now}
}

// Handle discards the proposal; inbox.ErrAdviceNotFound or inbox.ErrNoProposal otherwise.
func (command *DiscardAdviceProposal) Handle(ctx context.Context, id int64) error {
	if _, err := command.advice.Get(ctx, id); err != nil {
		return err
	}
	cleared, err := command.advice.ClearProposal(ctx, id, command.now())
	if err != nil {
		return err
	}
	if !cleared {
		return inbox.ErrNoProposal
	}
	return nil
}

// AdviceThread is the discussion of an advice with its proposal, answers and draft.
type AdviceThread struct {
	Messages []inbox.AdviceDiscussionEntry
	// Proposal and Answers are the stored JSON; Proposal is nil without a readable proposal and Answers is {} then.
	Proposal   json.RawMessage
	Answers    json.RawMessage
	ReplyDraft *string
	// Busy is true while the brain answers in the home conversation of the advice.
	Busy bool
}

// GetAdviceThread reads the discussion of an advice.
type GetAdviceThread struct {
	advice inbox.AdviceRepository
	port   inbox.DiscussionPort
}

// NewGetAdviceThread creates the query; port may report the brain as not running.
func NewGetAdviceThread(advice inbox.AdviceRepository, port inbox.DiscussionPort) *GetAdviceThread {
	return &GetAdviceThread{advice: advice, port: port}
}

// Handle returns the thread; inbox.ErrAdviceNotFound when the advice does not exist.
func (query *GetAdviceThread) Handle(ctx context.Context, id int64) (AdviceThread, error) {
	batch, err := query.advice.Get(ctx, id)
	if err != nil {
		return AdviceThread{}, err
	}
	messages, err := query.advice.ListDiscussion(ctx, id)
	if err != nil {
		return AdviceThread{}, err
	}
	thread := AdviceThread{Messages: messages, Answers: json.RawMessage("{}")}
	if batch.ProposalJSON != nil && json.Valid([]byte(*batch.ProposalJSON)) {
		thread.Proposal = json.RawMessage(*batch.ProposalJSON)
	}
	if batch.AnswersJSON != nil && json.Valid([]byte(*batch.AnswersJSON)) {
		thread.Answers = json.RawMessage(*batch.AnswersJSON)
	}
	if batch.ResultJSON != nil {
		var result struct {
			ReplyDraft *string `json:"reply_draft"`
		}
		if json.Unmarshal([]byte(*batch.ResultJSON), &result) == nil {
			thread.ReplyDraft = result.ReplyDraft
		}
	}
	thread.Busy = query.port.Busy(batch.HomeChatID, batch.HomeThreadID)
	return thread, nil
}

// SendAdviceMessage sends a message of the operator into the discussion of an advice: to the home conversation as a
// reply to the newest message of the discussion, recorded once, and handed to the brain.
type SendAdviceMessage struct {
	advice inbox.AdviceRepository
	port   inbox.DiscussionPort
	now    func() time.Time
}

// NewSendAdviceMessage creates the command.
func NewSendAdviceMessage(advice inbox.AdviceRepository, port inbox.DiscussionPort, now func() time.Time) *SendAdviceMessage {
	return &SendAdviceMessage{advice: advice, port: port, now: now}
}

// consolePrefix marks a message of the operator that came from the console.
const consolePrefix = "（控制台）"

// Handle sends the message and returns the id of the Telegram message. The errors are inbox.ErrMessageLength,
// inbox.ErrAdviceNotFound, *inbox.NotSentError, inbox.ErrNoReplyTarget, inbox.ErrDiscussionUnavailable and
// inbox.ErrTelegramSend.
func (command *SendAdviceMessage) Handle(ctx context.Context, id int64, text string) (int64, error) {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" || utf8.RuneCountInString(trimmed) > inbox.MaxDiscussionChars {
		return 0, inbox.ErrMessageLength
	}
	batch, err := command.advice.Get(ctx, id)
	if err != nil {
		return 0, err
	}
	if batch.Status != inbox.AdviceSent {
		return 0, &inbox.NotSentError{ID: batch.ID, Status: batch.Status}
	}
	replyTo, found, err := command.advice.LastTelegramMessageID(ctx, id)
	if err != nil {
		return 0, err
	}
	if !found {
		if batch.SentMessageID == nil {
			return 0, inbox.ErrNoReplyTarget
		}
		replyTo = *batch.SentMessageID
	}
	sent, err := command.port.SendReply(ctx, batch.HomeChatID, batch.HomeThreadID, replyTo, consolePrefix+trimmed)
	if errors.Is(err, inbox.ErrDiscussionUnavailable) {
		return 0, err
	}
	if err != nil {
		slog.ErrorContext(ctx, "could not send the console discussion message", "advice", id, "error", err)
		return 0, inbox.ErrTelegramSend
	}
	if _, err := command.advice.RecordDiscussionMessage(ctx, inbox.AdviceDiscussionMessage{
		AdviceID: id, Role: "user", Text: trimmed, Via: "console", ChatID: batch.HomeChatID, ThreadID: batch.HomeThreadID, TelegramMessageID: &sent,
	}, command.now()); err != nil {
		slog.ErrorContext(ctx, "could not record the console discussion message", "advice", id, "error", err)
	}
	if err := command.port.Enqueue(batch.HomeChatID, batch.HomeThreadID, sent, trimmed); err != nil {
		slog.ErrorContext(ctx, "could not queue the console discussion message for the brain", "advice", id, "error", err)
	}
	return sent, nil
}
