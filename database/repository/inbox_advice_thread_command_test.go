package repository

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"telebrain/application/inbox/command"
	"telebrain/domain/inbox"
)

func adviceClock() time.Time { return adviceNow }

// portFake is the running brain: it records what is sent and queued.
type portFake struct {
	busy        bool
	busyAdvice  map[int64]bool
	sendFailure error
	replies     []string
	replyTo     []int64
	queued      []string
	nextID      int64
}

func (port *portFake) Busy(adviceID int64) bool { return port.busy || port.busyAdvice[adviceID] }

func (port *portFake) WhileIdle(adviceID int64, act func() error) (bool, error) {
	if port.Busy(adviceID) {
		return false, nil
	}
	return true, act()
}

func (port *portFake) SendReply(_ context.Context, _ int64, _ *int64, replyTo int64, text string) (int64, error) {
	if port.sendFailure != nil {
		return 0, port.sendFailure
	}
	port.replies, port.replyTo = append(port.replies, text), append(port.replyTo, replyTo)
	port.nextID++
	return 8000 + port.nextID, nil
}

func (port *portFake) Enqueue(_ int64, _ *int64, _ int64, text string) error {
	port.queued = append(port.queued, text)
	return nil
}

// sentWithQuestions is a delivered advice whose suggestion has two questions.
func sentWithQuestions(ctx context.Context, t *testing.T, repository *InboxAdviceRepository) int64 {
	t.Helper()
	id := sentBatch(ctx, t, repository, 1, 900)
	result := `{"decision":"suggest","summary":"s","facts":[],"questions":["q0","q1"],"next_step":"n","reply_draft":"A"}`
	if ok, err := repository.db.WithContext(ctx).Exec(`UPDATE inbox_advice_batches SET result_json = ? WHERE id = ?`, result, id).RowsAffected, error(nil); ok != 1 || err != nil {
		t.Fatalf("store the result: %d %v", ok, err)
	}
	return id
}

func textOf(value string) *string { return &value }

// Feature: 建議草稿提議
//
//	Scenario: 大腦提議草稿並回答問題後，討論串看得到提議與答覆；採用後草稿寫進建議、提議清除（go-inbox-advice-thread: Advice discussion parity）
//	  Given 一個有兩道問題的已送出建議
//	  When 提議草稿 B 並回答問題 1，讀討論串，採用，再讀
//	  Then 討論串有提議（reply_draft B）與答覆 {"1":"…"}、reply_draft 仍為 A；採用後 reply_draft 為 B、提議為空；再採用回 ErrNoProposal
func Test_AdviceProposal_ProposeThenAdopt(t *testing.T) {
	ctx, _, advice := adviceDatabase(t)
	id := sentWithQuestions(ctx, t, advice)
	port := &portFake{}
	propose := command.NewProposeAdvice(advice, adviceClock)
	adopt := command.NewAdoptAdviceDraft(advice, nil, &noticesFake{}, adviceClock)
	thread := command.NewGetAdviceThread(advice, port)

	proposeErr := propose.Handle(ctx, command.ProposeAdviceInput{AdviceID: id, ReplyDraft: textOf(" B "), Answers: []command.QuestionAnswer{{Index: 1, Answer: "週五"}}})
	before, _ := thread.Handle(ctx, id)
	adoptErr := adopt.Handle(ctx, id)
	after, _ := thread.Handle(ctx, id)
	againErr := adopt.Handle(ctx, id)

	if proposeErr != nil || adoptErr != nil || !errors.Is(againErr, inbox.ErrNoProposal) {
		t.Fatalf("errors: %v %v %v", proposeErr, adoptErr, againErr)
	}
	var proposal map[string]string
	_ = json.Unmarshal(before.Proposal, &proposal)
	if proposal["reply_draft"] != "B" || string(before.Answers) != `{"1":"週五"}` || before.ReplyDraft == nil || *before.ReplyDraft != "A" {
		t.Fatalf("before = %+v / %s", before, before.Proposal)
	}
	if after.Proposal != nil || after.ReplyDraft == nil || *after.ReplyDraft != "B" || string(after.Answers) != `{"1":"週五"}` {
		t.Fatalf("after = %+v", after)
	}
}

// Feature: 建議討論
//
//	Scenario: 討論串的 busy 只屬於回答中的那則建議（inbox-advice-thread: Busy belongs to one advice）
//	  Given 兩則已送出的建議，大腦只在回答第一則
//	  When 分別讀兩則的討論串
//	  Then 第一則 busy 為 true、第二則為 false；沒有建議在回答時兩者都為 false
//
// spectra-scenario: inbox-advice-thread / Busy belongs to one advice
func Test_GetAdviceThread_BusyBelongsToOneAdvice(t *testing.T) {
	ctx, _, advice := adviceDatabase(t)
	answering := sentBatch(ctx, t, advice, 1, 900)
	other := sentBatch(ctx, t, advice, 2, 901)
	port := &portFake{busyAdvice: map[int64]bool{answering: true}}
	thread := command.NewGetAdviceThread(advice, port)

	first, firstErr := thread.Handle(ctx, answering)
	second, secondErr := thread.Handle(ctx, other)
	port.busyAdvice = nil
	idle, idleErr := thread.Handle(ctx, answering)

	if firstErr != nil || secondErr != nil || idleErr != nil || !first.Busy || second.Busy || idle.Busy {
		t.Fatalf("busy: answering %v, other %v, idle %v (errors %v %v %v)", first.Busy, second.Busy, idle.Busy, firstErr, secondErr, idleErr)
	}
}

// Feature: 建議草稿提議
//
//	Scenario: 提議的錯誤：兩者都沒有、問題序號超出、建議不存在、建議還沒送出（go-inbox-advice-thread: Advice discussion parity）
//	  Given 一個有兩道問題的已送出建議與一個 ready 建議
//	  When 提議沒有內容、回答第 5 題、對不存在與 ready 的建議提議，並在沒有提議時採用與捨棄
//	  Then 依序為 ErrProposalEmpty、序號錯誤（點名序號與共 2 題）、ErrAdviceNotFound、狀態錯誤（目前為 ready）、ErrNoProposal、ErrNoProposal；建議沒有被改動
//
// spectra-scenario: inbox-advice-thread / Invalid question index
func Test_AdviceProposal_Errors(t *testing.T) {
	ctx, _, advice := adviceDatabase(t)
	id := sentWithQuestions(ctx, t, advice)
	ready := readyBatch(ctx, t, advice, 2)
	propose := command.NewProposeAdvice(advice, adviceClock)

	empty := propose.Handle(ctx, command.ProposeAdviceInput{AdviceID: id, ReplyDraft: textOf("  ")})
	badIndex := propose.Handle(ctx, command.ProposeAdviceInput{AdviceID: id, Answers: []command.QuestionAnswer{{Index: 5, Answer: "x"}}})
	missing := propose.Handle(ctx, command.ProposeAdviceInput{AdviceID: 999, ReplyDraft: textOf("B")})
	notSent := propose.Handle(ctx, command.ProposeAdviceInput{AdviceID: ready, ReplyDraft: textOf("B")})
	adoptNothing := command.NewAdoptAdviceDraft(advice, nil, &noticesFake{}, adviceClock).Handle(ctx, id)
	discardNothing := command.NewDiscardAdviceProposal(advice, adviceClock).Handle(ctx, id)

	var indexErr *inbox.QuestionIndexError
	var statusErr *inbox.NotSentError
	if !errors.Is(empty, inbox.ErrProposalEmpty) || !errors.As(badIndex, &indexErr) || indexErr.Index != 5 || indexErr.Count != 2 ||
		!errors.Is(missing, inbox.ErrAdviceNotFound) || !errors.As(notSent, &statusErr) || statusErr.Status != inbox.AdviceReady ||
		!errors.Is(adoptNothing, inbox.ErrNoProposal) || !errors.Is(discardNothing, inbox.ErrNoProposal) {
		t.Fatalf("errors: %v | %v | %v | %v | %v | %v", empty, badIndex, missing, notSent, adoptNothing, discardNothing)
	}
	if got := statusOf(ctx, t, advice, id); got.ProposalJSON != nil || got.AnswersJSON != nil {
		t.Fatalf("advice = %+v", got)
	}
}

// Feature: 建議討論
//
//	Scenario: 主控台送出討論訊息：回覆討論裡最近一則帶 Telegram 訊息 id 的訊息（沒有就回覆通知），訊息加（控制台）前綴，記錄一次並交給大腦（go-inbox-advice-thread: Advice discussion parity）
//	  Given 一個已送出的建議（通知 900）
//	  When 送出「 舊版週五可以先給 」，再送一則；然後 Telegram 送出失敗時送第三則
//	  Then 第一則回覆通知 900、第二則回覆第一則送出的訊息；文字為「（控制台）舊版週五可以先給」；討論有兩則 user／console 且各帶 Telegram 訊息 id；大腦佇列收到去掉前後空白的原文；失敗的那則回 ErrTelegramSend 且沒有記錄
//
// spectra-scenario: inbox-advice-thread / Message from the panel
// spectra-scenario: inbox-advice-thread / Send failure
func Test_SendAdviceMessage(t *testing.T) {
	ctx, _, advice := adviceDatabase(t)
	id := sentBatch(ctx, t, advice, 1, 900)
	port := &portFake{}
	send := command.NewSendAdviceMessage(advice, port, adviceClock)

	first, firstErr := send.Handle(ctx, id, " 舊版週五可以先給 ")
	second, secondErr := send.Handle(ctx, id, "再補一句")
	port.sendFailure = errors.New("bot blocked")
	_, failedErr := send.Handle(ctx, id, "第三句")

	messages, _ := advice.ListDiscussion(ctx, id)
	if firstErr != nil || secondErr != nil || !errors.Is(failedErr, inbox.ErrTelegramSend) || first != 8001 || second != 8002 {
		t.Fatalf("sent %d %d, errors %v %v %v", first, second, firstErr, secondErr, failedErr)
	}
	if len(port.replies) != 2 || port.replies[0] != "（控制台）舊版週五可以先給" || port.replyTo[0] != 900 || port.replyTo[1] != 8001 || len(port.queued) != 2 || port.queued[0] != "舊版週五可以先給" {
		t.Fatalf("replies %q to %v, queued %q", port.replies, port.replyTo, port.queued)
	}
	if len(messages) != 2 || messages[0].Role != "user" || messages[0].Via != "console" || messages[0].TelegramMessageID == nil || *messages[0].TelegramMessageID != 8001 || messages[1].Text != "再補一句" {
		t.Fatalf("messages = %+v", messages)
	}
}

// Feature: 建議討論
//
//	Scenario: 送出討論訊息的拒絕條件：空白或超過 4000 字、建議不存在、建議不是 sent、大腦未執行（go-inbox-advice-thread: Advice discussion parity）
//	  Given 一個已送出與一個 ready 的建議
//	  When 送出空白、4001 字、對不存在與 ready 的建議送出、大腦未執行時送出
//	  Then 依序為 ErrMessageLength、ErrMessageLength、ErrAdviceNotFound、狀態錯誤、ErrDiscussionUnavailable；4000 字可以送出
func Test_SendAdviceMessage_Refusals(t *testing.T) {
	ctx, _, advice := adviceDatabase(t)
	id := sentBatch(ctx, t, advice, 1, 900)
	ready := readyBatch(ctx, t, advice, 2)
	port := &portFake{}
	send := command.NewSendAdviceMessage(advice, port, adviceClock)

	_, blank := send.Handle(ctx, id, "  ")
	_, long := send.Handle(ctx, id, strings.Repeat("字", 4001))
	_, missing := send.Handle(ctx, 999, "hi")
	_, notSent := send.Handle(ctx, ready, "hi")
	_, exact := send.Handle(ctx, id, strings.Repeat("字", 4000))
	port.sendFailure = inbox.ErrDiscussionUnavailable
	_, down := send.Handle(ctx, id, "hi")

	var statusErr *inbox.NotSentError
	if !errors.Is(blank, inbox.ErrMessageLength) || !errors.Is(long, inbox.ErrMessageLength) || !errors.Is(missing, inbox.ErrAdviceNotFound) ||
		!errors.As(notSent, &statusErr) || exact != nil || !errors.Is(down, inbox.ErrDiscussionUnavailable) {
		t.Fatalf("errors: %v | %v | %v | %v | %v | %v", blank, long, missing, notSent, exact, down)
	}
}
