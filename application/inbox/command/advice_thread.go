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

// ProposeAdviceInput is what the brain proposes for an advice: new content fields, answers to its questions, or both.
// A nil or blank text is not proposed; an empty list proposes no items.
type ProposeAdviceInput struct {
	AdviceID   int64
	ReplyDraft *string
	// Title is cut to inbox.MaxTitleChars; a blank one is not proposed.
	Title     *string
	Summary   *string
	Facts     *[]string
	NextStep  *string
	Questions *[]string
	Answers   []QuestionAnswer
	// Memo replaces the whole memo of the advice; Kind is action, fyi or track.
	Memo *inbox.AdviceMemo
	Kind *inbox.AdviceKind
}

// proposedText is the trimmed text, nil when there is none.
func proposedText(text *string) *string {
	if text == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*text)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

// proposedList is the list without blank items, nil when the field was not given.
func proposedList(field string, items *[]string) (*[]string, error) {
	if items == nil {
		return nil, nil
	}
	cleaned := []string{}
	for _, item := range *items {
		if trimmed := strings.TrimSpace(item); trimmed != "" {
			cleaned = append(cleaned, trimmed)
		}
	}
	if len(cleaned) > inbox.MaxArrayItems {
		return nil, &inbox.TooManyItemsError{Field: field, Count: len(cleaned)}
	}
	return &cleaned, nil
}

func (input ProposeAdviceInput) proposal() (inbox.AdviceProposal, error) {
	facts, err := proposedList("facts", input.Facts)
	if err != nil {
		return inbox.AdviceProposal{}, err
	}
	questions, err := proposedList("questions", input.Questions)
	if err != nil {
		return inbox.AdviceProposal{}, err
	}
	proposal := inbox.AdviceProposal{
		Summary: proposedText(input.Summary), Facts: facts, NextStep: proposedText(input.NextStep),
		Questions: questions, ReplyDraft: proposedText(input.ReplyDraft),
	}
	if input.Title != nil {
		if title, ok := inbox.CleanTitle(*input.Title); ok {
			proposal.Title = &title
		}
	}
	if input.Memo != nil {
		memo, err := input.Memo.Clean()
		if err != nil {
			return inbox.AdviceProposal{}, err
		}
		proposal.Memo = &memo
	}
	if input.Kind != nil && *input.Kind != "" {
		if !input.Kind.Valid() {
			return inbox.AdviceProposal{}, inbox.ErrAdviceKind
		}
		proposal.Kind = input.Kind
	}
	return proposal, nil
}

// ProposeAdvice records the proposal and the answered questions of a delivered advice.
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

// Handle records the proposal: proposed fields replace the pending proposal, answers merge into the answered questions.
// The errors are inbox.ErrProposalEmpty, inbox.ErrQuestionsWithAnswers, *inbox.TooManyItemsError, inbox.ErrAdviceKind, the
// memory errors of a refused memo,
// inbox.ErrAdviceNotFound, *inbox.NotSentError, *inbox.QuestionIndexError and database errors.
func (command *ProposeAdvice) Handle(ctx context.Context, input ProposeAdviceInput) error {
	proposal, err := input.proposal()
	if err != nil {
		return err
	}
	switch {
	case !proposal.HasContent() && len(input.Answers) == 0:
		return inbox.ErrProposalEmpty
	case input.Questions != nil && len(input.Answers) > 0:
		return inbox.ErrQuestionsWithAnswers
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
	if proposal.HasContent() {
		proposal.BasedOn, proposal.CreatedAt = inbox.ContentFingerprint(batch.ResultJSON), command.now().Format(time.RFC3339)
		encoded, err := marshal(proposal)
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

// AdviceNotices rewrites the delivered notice of an advice with new content; a failure is its own to log.
type AdviceNotices interface {
	RewriteNotice(ctx context.Context, batch inbox.AdviceBatch, suggestion inbox.AdviceAnalysisResult)
}

// AdoptAdviceDraft writes the fields of the pending proposal into the suggestion, clears the proposal and rewrites the
// delivered notice.
type AdoptAdviceDraft struct {
	advice  inbox.AdviceRepository
	records inbox.RecordFinder
	notices AdviceNotices
	now     func() time.Time
}

// NewAdoptAdviceDraft creates the command.
func NewAdoptAdviceDraft(advice inbox.AdviceRepository, records inbox.RecordFinder, notices AdviceNotices, now func() time.Time) *AdoptAdviceDraft {
	return &AdoptAdviceDraft{advice: advice, records: records, notices: notices, now: now}
}

// Handle adopts the proposal; fields it does not carry stay as they currently are. A proposed kind track makes an open
// advice tracked as SetAdviceKind does. The errors are
// inbox.ErrAdviceNotFound, *inbox.NotSentError, inbox.ErrNoProposal, inbox.ErrProposalFormat,
// inbox.ErrProposalNoDraft (a proposal without any field) and database errors.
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
	var proposal inbox.AdviceProposal
	if err := json.Unmarshal([]byte(*batch.ProposalJSON), &proposal); err != nil {
		return inbox.ErrProposalFormat
	}
	if !proposal.HasContent() {
		return inbox.ErrProposalNoDraft
	}
	track := proposal.Kind != nil && *proposal.Kind == inbox.KindTrack
	if track {
		proposal.Kind = nil
	}
	result := map[string]any{}
	if batch.ResultJSON != nil {
		_ = json.Unmarshal([]byte(*batch.ResultJSON), &result)
	}
	proposal.Apply(result)
	// a proposal is written in a discussion that knows of every chat
	delete(result, inbox.OwnChatDraftKey)
	encoded, err := marshal(result)
	if err != nil {
		return err
	}
	now := command.now()
	// the tracking starts in the write that adopts, so its parts come from the result being adopted
	var start *inbox.TrackingStart
	if track && inbox.StoredKind(&encoded) != inbox.KindTrack {
		adopted := batch
		adopted.ResultJSON = &encoded
		started, err := trackingStartOf(ctx, command.advice, command.records, adopted, now)
		if err != nil {
			return err
		}
		start = &started
	}
	written, err := command.advice.AdoptDraft(ctx, id, encoded, proposal.Questions != nil, start, now)
	if err != nil {
		return err
	}
	if !written {
		return inbox.ErrNoProposal
	}
	// an ended advice keeps the notice that says so
	if batch.DismissedAt != nil || batch.ResolvedAt != nil {
		return nil
	}
	if start != nil {
		if batch, err = command.advice.Get(ctx, id); err != nil {
			return err
		}
		encoded = ""
		if batch.ResultJSON != nil {
			encoded = *batch.ResultJSON
		}
	}
	var suggestion inbox.AdviceAnalysisResult
	if json.Unmarshal([]byte(encoded), &suggestion) == nil {
		command.notices.RewriteNotice(context.WithoutCancel(ctx), batch, suggestion)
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
	// Proposal is the pending proposal with "stale" in place of its fingerprint, nil without a readable one; Answers is the
	// stored JSON, {} when there is none.
	Proposal   json.RawMessage
	Answers    json.RawMessage
	ReplyDraft *string
	// Busy is true while the session of this advice is answering.
	Busy bool
	// Outbound are the messages sent from the owner's account for the advice, oldest first; empty without a record.
	Outbound []inbox.OutboundRecord
	// Send says where a send would go; nil while sending from the owner's account is off.
	Send *AdviceSendTarget
	// Destination names the source chat and topic the sends of the advice went to.
	Destination string
}

// AdviceSendTarget is what the owner confirms before a message goes out: the chat with its id, the topic and the start of
// the message the send replies to.
type AdviceSendTarget struct {
	ChatID      int64
	ChatTitle   string
	ThreadTitle *string
	// ReplyToText is the start of the counterpart's latest message; nil when there is none or it is no longer kept.
	ReplyToText *string
}

// replyQuoteChars is how many characters of the replied-to message the confirmation shows.
const replyQuoteChars = 60

// GetAdviceThread reads the discussion of an advice.
type GetAdviceThread struct {
	advice   inbox.AdviceRepository
	port     inbox.DiscussionPort
	outbound inbox.OutboundRepository
	records  inbox.RecordFinder
}

// NewGetAdviceThread creates the query; port may report the brain as not running.
func NewGetAdviceThread(advice inbox.AdviceRepository, port inbox.DiscussionPort) *GetAdviceThread {
	return &GetAdviceThread{advice: advice, port: port}
}

// WithSend makes the thread carry the sends from the owner's account and where a send would go.
func (query *GetAdviceThread) WithSend(outbound inbox.OutboundRepository, records inbox.RecordFinder) *GetAdviceThread {
	query.outbound, query.records = outbound, records
	return query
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
		thread.Proposal = shownProposal(*batch.ProposalJSON, batch.ResultJSON)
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
	thread.Busy = query.port.Busy(batch.ID)
	if err := query.addSends(ctx, batch, &thread); err != nil {
		return AdviceThread{}, err
	}
	return thread, nil
}

// addSends fills the sends of the advice and the target of the next one.
func (query *GetAdviceThread) addSends(ctx context.Context, batch inbox.AdviceBatch, thread *AdviceThread) error {
	if query.outbound == nil {
		return nil
	}
	records, err := query.outbound.ListForAdvice(ctx, batch.ID)
	if err != nil {
		return err
	}
	thread.Outbound = records
	chatTitle := fmt.Sprintf("Chat %d", batch.SourceChatID)
	if batch.SourceChatTitle != nil {
		chatTitle = *batch.SourceChatTitle
	}
	thread.Destination = chatTitle
	if batch.SourceThreadTitle != nil && *batch.SourceThreadTitle != "" {
		thread.Destination += " / " + *batch.SourceThreadTitle
	}
	thread.Send = &AdviceSendTarget{ChatID: batch.SourceChatID, ChatTitle: chatTitle, ThreadTitle: batch.SourceThreadTitle}
	source, owned, err := query.advice.LatestOwnedInbound(ctx, batch.ID)
	if err != nil || !owned || query.records == nil {
		return err
	}
	var topic *string
	if source.ThreadKey != "" {
		topic = &source.ThreadKey
	}
	record, found, err := query.records.Find(source.ChatID, topic, source.MessageID)
	if err != nil {
		slog.WarnContext(ctx, "could not read the message a send replies to", "advice", batch.ID, "error", err)
		return nil
	}
	if !found || record.Text == nil {
		return nil
	}
	runes := []rune(strings.TrimSpace(*record.Text))
	quote := string(runes[:min(len(runes), replyQuoteChars)])
	thread.Send.ReplyToText = &quote
	return nil
}

// shownProposal is the stored proposal with stale telling whether the content changed since it was made.
func shownProposal(stored string, resultJSON *string) json.RawMessage {
	var fields map[string]any
	if err := json.Unmarshal([]byte(stored), &fields); err != nil || fields == nil {
		return json.RawMessage(stored)
	}
	basedOn, _ := fields["based_on"].(string)
	delete(fields, "based_on")
	fields["stale"] = basedOn != "" && basedOn != inbox.ContentFingerprint(resultJSON)
	encoded, err := marshal(fields)
	if err != nil {
		return json.RawMessage(stored)
	}
	return json.RawMessage(encoded)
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
