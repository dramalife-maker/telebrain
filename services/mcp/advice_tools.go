package mcp

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"telebrain/application/inbox/command"
	inboxquery "telebrain/application/inbox/query"
	"telebrain/domain/entityref"
	"telebrain/domain/inbox"
	"telebrain/domain/memory"
)

// AdviceProposer records the draft proposal and the answers the brain makes for an advice.
type AdviceProposer interface {
	Handle(ctx context.Context, input command.ProposeAdviceInput) error
}

// AdviceDraftAdopter writes the proposed draft into the suggestion of an advice.
type AdviceDraftAdopter interface {
	Handle(ctx context.Context, id int64) error
}

// AdviceDismisser sets an advice aside with a reason.
type AdviceDismisser interface {
	Handle(ctx context.Context, id int64, reason *inbox.DismissReason) error
}

// AdviceReader reads one advice.
type AdviceReader interface {
	Get(ctx context.Context, id int64) (inboxquery.AdviceReading, error)
}

// AdviceTools are the inbox_advice_* tools. Every method answers with the text the brain
// reads, errors included.
type AdviceTools struct {
	Propose AdviceProposer
	Adopt   AdviceDraftAdopter
	Dismiss AdviceDismisser
	Read    AdviceReader
}

// WithAdvice offers the inbox_advice_* tools next to the inbox tools and returns the tools.
func (tools *InboxTools) WithAdvice(advice AdviceTools) *InboxTools {
	tools.advice = &advice
	return tools
}

// AdviceAnswer is the answer to a question of an advice; Index counts from 0.
type AdviceAnswer struct {
	Index  int    `json:"index"`
	Answer string `json:"answer"`
}

// AdviceProposeArguments are the arguments of inbox_advice_propose.
type AdviceProposeArguments struct {
	AdviceID   int64          `json:"advice_id"`
	ReplyDraft *string        `json:"reply_draft"`
	Title      *string        `json:"title"`
	Summary    *string        `json:"summary"`
	Facts      *[]string      `json:"facts"`
	NextStep   *string        `json:"next_step"`
	Questions  *[]string      `json:"questions"`
	Answers    []AdviceAnswer `json:"answers"`
	// Memo replaces the whole memo of the advice.
	Memo *AdviceMemoArguments `json:"memo"`
	Kind *string              `json:"kind"`
}

// AdviceMemoArguments is the memo of inbox_advice_propose.
type AdviceMemoArguments struct {
	Title     string `json:"title"`
	Content   string `json:"content"`
	Tag       string `json:"tag"`
	ExpiresAt string `json:"expires_at"`
}

// AdviceArguments are the arguments of inbox_advice_get and inbox_advice_adopt_draft.
type AdviceArguments struct {
	AdviceID int64 `json:"advice_id"`
}

// AdviceGet is inbox_advice_get.
func (tools *AdviceTools) AdviceGet(ctx context.Context, arguments AdviceArguments) string {
	advice, err := tools.Read.Get(ctx, arguments.AdviceID)
	if err != nil {
		return adviceFailure(arguments.AdviceID, err)
	}
	return formatAdvice(advice)
}

// adviceStateWords are the states of an advice that is neither dismissed nor resolved.
var adviceStateWords = map[inbox.AdviceStatus]string{
	inbox.AdvicePendingAnalysis: "分析中", inbox.AdviceIgnored: "不需處理", inbox.AdviceReady: "待送達",
	inbox.AdviceSent: "待處理", inbox.AdviceFailed: "分析失敗", inbox.AdviceExpired: "已過期",
}

// adviceExcerptNotice ends every inbox_advice_get answer.
const adviceExcerptNotice = "（以上為 AI 整理內容，不含原始訊息；原文請到控制台查看。）"

// formatAdvice is the text of inbox_advice_get; empty fields are left out.
func formatAdvice(advice inboxquery.AdviceReading) string {
	state := adviceStateWords[advice.Status]
	switch {
	case advice.Dismissed:
		state = "已略過"
	case advice.Resolved:
		state = "已結案"
	}
	suggestion := advice.Suggestion
	head := fmt.Sprintf("%s [%s]", entityref.Format(entityref.Advice, advice.ID), state)
	if title := strings.Join(strings.Fields(suggestion.Heading()), " "); title != "" {
		head += " " + title
	}
	lines := []string{head}
	add := func(label, text string) {
		if strings.TrimSpace(text) != "" {
			lines = append(lines, label+text)
		}
	}
	addList := func(label string, items []string) {
		if len(items) > 0 {
			lines = append(lines, label)
			for _, item := range items {
				lines = append(lines, "- "+item)
			}
		}
	}
	var names []string
	for _, name := range []*string{advice.ChatTitle, advice.ThreadTitle} {
		if name != nil && *name != "" {
			names = append(names, *name)
		}
	}
	add("來源：", strings.Join(names, " / "))
	add("摘要：", suggestion.Summary)
	addList("已知事實：", suggestion.Facts)
	add("下一步：", suggestion.NextStep)
	addList("待釐清：", suggestion.Questions)
	if draft := suggestion.ReplyDraft; draft != nil {
		add("回覆草稿：\n", *draft)
	}
	add("連到的待辦：", entityList(entityref.Todo, advice.TodoIDs))
	return strings.Join(append(lines, adviceExcerptNotice), "\n")
}

// AdvicePropose is inbox_advice_propose.
func (tools *AdviceTools) AdvicePropose(ctx context.Context, arguments AdviceProposeArguments) string {
	answers := make([]command.QuestionAnswer, 0, len(arguments.Answers))
	for _, answer := range arguments.Answers {
		answers = append(answers, command.QuestionAnswer{Index: answer.Index, Answer: answer.Answer})
	}
	input := command.ProposeAdviceInput{
		AdviceID: arguments.AdviceID, ReplyDraft: arguments.ReplyDraft, Title: arguments.Title, Summary: arguments.Summary, Facts: arguments.Facts,
		NextStep: arguments.NextStep, Questions: arguments.Questions, Answers: answers,
	}
	if memo := arguments.Memo; memo != nil {
		input.Memo = &inbox.AdviceMemo{Title: memo.Title, Content: memo.Content, Tag: memo.Tag, ExpiresAt: memo.ExpiresAt}
	}
	if arguments.Kind != nil {
		kind := inbox.AdviceKind(*arguments.Kind)
		input.Kind = &kind
	}
	err := tools.Propose.Handle(ctx, input)
	if err != nil {
		return adviceFailure(arguments.AdviceID, err)
	}
	return fmt.Sprintf("已為建議 %s 記錄草稿提議與已回答問題。", entityref.Format(entityref.Advice, arguments.AdviceID))
}

// AdviceAdoptDraft is inbox_advice_adopt_draft.
func (tools *AdviceTools) AdviceAdoptDraft(ctx context.Context, arguments AdviceArguments) string {
	if err := tools.Adopt.Handle(ctx, arguments.AdviceID); err != nil {
		return adviceFailure(arguments.AdviceID, err)
	}
	return fmt.Sprintf("已採用建議 %s 的新草稿。", entityref.Format(entityref.Advice, arguments.AdviceID))
}

// AdviceDismissArguments are the arguments of inbox_advice_dismiss.
type AdviceDismissArguments struct {
	AdviceID int64  `json:"advice_id"`
	Reason   string `json:"reason"`
}

// AdviceDismiss is inbox_advice_dismiss.
func (tools *AdviceTools) AdviceDismiss(ctx context.Context, arguments AdviceDismissArguments) string {
	reason := inbox.DismissReason(arguments.Reason)
	if !reason.Valid() {
		return "錯誤：請指定 reason：handled（已處理）或 not_needed（不需要）。"
	}
	err := tools.Dismiss.Handle(ctx, arguments.AdviceID, &reason)
	switch {
	case err == nil:
		return fmt.Sprintf("已將建議 %s 標為%s，可在收件匣的「已略過」還原。", entityref.Format(entityref.Advice, arguments.AdviceID), reason.Label())
	case errors.Is(err, inbox.ErrAdviceInvalidState):
		return fmt.Sprintf("錯誤：建議 %s 目前無法略過。", entityref.Format(entityref.Advice, arguments.AdviceID))
	case errors.Is(err, inbox.ErrProcessing):
		return fmt.Sprintf("錯誤：建議 %s 的來源正在加入待辦，請稍候再試。", entityref.Format(entityref.Advice, arguments.AdviceID))
	default:
		return adviceFailure(arguments.AdviceID, err)
	}
}

func adviceFailure(id int64, err error) string {
	if errors.Is(err, inbox.ErrAdviceNotFound) {
		return fmt.Sprintf("錯誤：找不到建議 %s。", entityref.Format(entityref.Advice, id))
	}
	if errors.Is(err, inbox.ErrAdviceKind) {
		return "錯誤：kind 只能是 action、fyi 或 track。"
	}
	if text, isRefusal := memory.FailureText(err, "memory_remove"); isRefusal {
		return text
	}
	var notSent *inbox.NotSentError
	var badIndex *inbox.QuestionIndexError
	var tooMany *inbox.TooManyItemsError
	switch {
	case errors.As(err, &notSent), errors.As(err, &badIndex), errors.As(err, &tooMany), errors.Is(err, inbox.ErrProposalEmpty),
		errors.Is(err, inbox.ErrQuestionsWithAnswers):
		return "錯誤：" + err.Error() + "。"
	case errors.Is(err, inbox.ErrNoProposal):
		return fmt.Sprintf("錯誤：建議 %s %s。", entityref.Format(entityref.Advice, id), err)
	case errors.Is(err, inbox.ErrProposalFormat), errors.Is(err, inbox.ErrProposalNoDraft):
		return fmt.Sprintf("錯誤：建議 %s 的%s。", entityref.Format(entityref.Advice, id), err)
	default:
		return "錯誤：" + err.Error()
	}
}
