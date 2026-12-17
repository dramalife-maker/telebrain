package repository

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"telebrain/application/inbox/command"
	"telebrain/domain/inbox"
)

// noticesFake records the notices an adopt rewrites.
type noticesFake struct{ rewritten []inbox.AdviceAnalysisResult }

func (fake *noticesFake) RewriteNotice(_ context.Context, _ inbox.AdviceBatch, suggestion inbox.AdviceAnalysisResult) {
	fake.rewritten = append(fake.rewritten, suggestion)
}

type proposeFixture struct {
	t       *testing.T
	ctx     context.Context
	advice  *InboxAdviceRepository
	id      int64
	notices *noticesFake
	propose *command.ProposeAdvice
	adopt   *command.AdoptAdviceDraft
	thread  *command.GetAdviceThread
}

// newProposeFixture has a sent advice with summary "s", two questions, next step "n" and reply draft "A".
func newProposeFixture(t *testing.T) *proposeFixture {
	t.Helper()
	ctx, _, advice := adviceDatabase(t)
	notices := &noticesFake{}
	return &proposeFixture{
		t: t, ctx: ctx, advice: advice, id: sentWithQuestions(ctx, t, advice), notices: notices,
		propose: command.NewProposeAdvice(advice, adviceClock),
		adopt:   command.NewAdoptAdviceDraft(advice, nil, notices, adviceClock),
		thread:  command.NewGetAdviceThread(advice, &portFake{}),
	}
}

func (f *proposeFixture) content() inbox.AdviceAnalysisResult {
	f.t.Helper()
	var result inbox.AdviceAnalysisResult
	if err := json.Unmarshal([]byte(*statusOf(f.ctx, f.t, f.advice, f.id).ResultJSON), &result); err != nil {
		f.t.Fatal(err)
	}
	return result
}

// proposal is the proposal of the thread, nil when there is none.
func (f *proposeFixture) proposal() map[string]any {
	f.t.Helper()
	thread, err := f.thread.Handle(f.ctx, f.id)
	if err != nil {
		f.t.Fatal(err)
	}
	if thread.Proposal == nil {
		return nil
	}
	var proposal map[string]any
	if err := json.Unmarshal(thread.Proposal, &proposal); err != nil {
		f.t.Fatal(err)
	}
	return proposal
}

func (f *proposeFixture) input() command.ProposeAdviceInput {
	return command.ProposeAdviceInput{AdviceID: f.id}
}

// Feature: 建議的多欄位提議
//
//	Scenario: 提議摘要與事實後採用，只寫提議帶的欄位並改寫通知（inbox-advice-thread: Brain proposes drafts and answers）
//	  Given 摘要 s、下一步 n 的已送出建議
//	  When 提議摘要 B 與事實，讀討論串，採用
//	  Then 討論串的提議帶兩個欄位且 stale 為 false；採用後摘要與事實更新、下一步與草稿不變、提議清除，通知以新內容改寫一次
//
// spectra-scenario: inbox-advice-thread / Propose several fields
func Test_AdviceProposal_SeveralFields(t *testing.T) {
	f := newProposeFixture(t)
	input := f.input()
	input.Summary, input.Facts = textOf(" B "), &[]string{"已確認三款", "  "}

	proposeErr := f.propose.Handle(f.ctx, input)
	pending := f.proposal()
	before := f.content()
	adoptErr := f.adopt.Handle(f.ctx, f.id)

	want := map[string]any{"summary": "B", "facts": []any{"已確認三款"}, "created_at": pending["created_at"], "stale": false}
	if proposeErr != nil || adoptErr != nil || !reflect.DeepEqual(pending, want) || before.Summary != "s" {
		t.Fatalf("errors %v %v, proposal %v, before %+v", proposeErr, adoptErr, pending, before)
	}
	after := f.content()
	if after.Summary != "B" || !reflect.DeepEqual(after.Facts, []string{"已確認三款"}) || after.NextStep != "n" || after.ReplyDraft == nil || *after.ReplyDraft != "A" ||
		len(after.Questions) != 2 || f.proposal() != nil {
		t.Fatalf("after %+v", after)
	}
	if len(f.notices.rewritten) != 1 || f.notices.rewritten[0].Summary != "B" {
		t.Fatalf("rewritten %+v", f.notices.rewritten)
	}
}

// Feature: 建議的多欄位提議
//
//	Scenario: questions 與 answers 同時帶、超過 5 項、什麼都沒帶都被拒，建議不變（inbox-advice-thread: Brain proposes drafts and answers）
//	  Given 已送出建議
//	  When 送出三種不能接受的提議
//	  Then 各回對應錯誤；沒有提議、沒有答案、內容不變
//
// spectra-scenario: inbox-advice-thread / Questions and answers together are refused
func Test_AdviceProposal_RefusedFields(t *testing.T) {
	f := newProposeFixture(t)
	both := f.input()
	both.Questions, both.Answers = &[]string{"q"}, []command.QuestionAnswer{{Index: 0, Answer: "x"}}
	long := f.input()
	long.Facts = &[]string{"1", "2", "3", "4", "5", "6"}
	blank := f.input()
	blank.Summary, blank.NextStep = textOf(" "), textOf("")

	bothErr, longErr, blankErr := f.propose.Handle(f.ctx, both), f.propose.Handle(f.ctx, long), f.propose.Handle(f.ctx, blank)

	var tooMany *inbox.TooManyItemsError
	if !errors.Is(bothErr, inbox.ErrQuestionsWithAnswers) || !errors.As(longErr, &tooMany) || tooMany.Field != "facts" || !errors.Is(blankErr, inbox.ErrProposalEmpty) {
		t.Fatalf("errors %v / %v / %v", bothErr, longErr, blankErr)
	}
	batch := statusOf(f.ctx, t, f.advice, f.id)
	if batch.ProposalJSON != nil || batch.AnswersJSON != nil || f.content().Summary != "s" {
		t.Fatalf("batch %+v", batch)
	}
}

// Feature: 建議的多欄位提議
//
//	Scenario: 採用帶新問題清單的提議會清掉舊的已回答紀錄（inbox-advice-thread: Brain proposes drafts and answers）
//	  Given 第 0 題已回答的建議
//	  When 提議新的問題清單並採用
//	  Then 問題是新清單，沒有任何一題標為已回答
//
// spectra-scenario: inbox-advice-thread / New questions clear old answers
func Test_AdviceProposal_NewQuestionsClearAnswers(t *testing.T) {
	f := newProposeFixture(t)
	answered := f.input()
	answered.Answers = []command.QuestionAnswer{{Index: 0, Answer: "週五"}}
	questions := f.input()
	questions.Questions = &[]string{"要加入哪個 Game list？"}

	answerErr := f.propose.Handle(f.ctx, answered)
	questionErr := f.propose.Handle(f.ctx, questions)
	keptUntilAdopt := statusOf(f.ctx, t, f.advice, f.id).AnswersJSON != nil
	adoptErr := f.adopt.Handle(f.ctx, f.id)

	batch := statusOf(f.ctx, t, f.advice, f.id)
	if answerErr != nil || questionErr != nil || adoptErr != nil || !keptUntilAdopt || batch.AnswersJSON != nil ||
		!reflect.DeepEqual(f.content().Questions, []string{"要加入哪個 Game list？"}) {
		t.Fatalf("errors %v %v %v, kept %v, batch %+v", answerErr, questionErr, adoptErr, keptUntilAdopt, batch)
	}
}

// Feature: 建議的多欄位提議
//
//	Scenario: 提議之後內容被重新評估改過就是 stale；採用仍保留重新評估改的其他欄位（inbox-console: Adopt a proposed draft）
//	  Given 已提議下一步的建議
//	  When 重新評估改了摘要，讀討論串，再採用
//	  Then stale 由 false 變 true；摘要是重新評估的、下一步是提議的
//
// spectra-scenario: inbox-console / Stale proposal is marked
func Test_AdviceProposal_StaleAfterReevaluation(t *testing.T) {
	f := newProposeFixture(t)
	input := f.input()
	input.NextStep = textOf("先回覆日期")
	if err := f.propose.Handle(f.ctx, input); err != nil {
		t.Fatal(err)
	}
	fresh := f.proposal()["stale"]
	updated := `{"decision":"suggest","summary":"對方改了需求","facts":[],"questions":["q0","q1"],"next_step":"n","reply_draft":"A"}`
	if ok, err := f.advice.CommitReevalUpdate(f.ctx, f.id, inbox.AdviceState{}, updated, 30, nil, adviceNow); err != nil || !ok {
		t.Fatalf("re-evaluate: %v %v", ok, err)
	}
	stale := f.proposal()["stale"]

	err := f.adopt.Handle(f.ctx, f.id)

	after := f.content()
	if fresh != false || stale != true || err != nil || after.Summary != "對方改了需求" || after.NextStep != "先回覆日期" {
		t.Fatalf("stale %v then %v, err %v, after %+v", fresh, stale, err, after)
	}
}

// Feature: 建議的短標題
//
//	Scenario: 提議可帶標題（超過 20 字截斷），採用後寫回；只給空白標題等於沒提議
//	  Given 沒有標題的已送出建議
//	  When 以空白標題提議、以 25 字標題提議後採用
//	  Then 空白的回「沒有提議內容」；提議帶前 20 字；採用後內容有標題
func Test_AdviceProposal_Title(t *testing.T) {
	f := newProposeFixture(t)
	blankTitle := f.input()
	blankTitle.Title = textOf("  ")
	titled := f.input()
	titled.Title = textOf(" " + strings.Repeat("標", 25))

	blankErr := f.propose.Handle(f.ctx, blankTitle)
	proposeErr := f.propose.Handle(f.ctx, titled)
	pending := f.proposal()
	adoptErr := f.adopt.Handle(f.ctx, f.id)
	content := f.content()

	want := strings.Repeat("標", 20)
	if !errors.Is(blankErr, inbox.ErrProposalEmpty) || proposeErr != nil || adoptErr != nil || pending["title"] != want || content.Title != want || content.Heading() != want || content.Summary != "s" {
		t.Fatalf("blank %v, propose %v, pending %v, adopt %v, content %+v", blankErr, proposeErr, pending, adoptErr, content)
	}
}

// Feature: 建議的短標題
//
//	Scenario: 重新評估的 update 沒給標題時保留原標題，給了就換掉；單則與群組寫入相同
//	  Given 標題「Paul 要新版 mock」的已送出建議
//	  When 以沒有標題的 update 寫入（單則），再以沒有標題的群組寫入，最後以帶新標題的 update 寫入
//	  Then 前兩次標題不變、摘要更新；最後一次是新標題
//
// spectra-scenario: inbox-proactive-advice / Update without a title keeps the title
func Test_CommitReeval_KeepsTheTitleUnlessANewOneIsGiven(t *testing.T) {
	f := newProposeFixture(t)
	titled := f.input()
	titled.Title = textOf("Paul 要新版 mock")
	if err := errors.Join(f.propose.Handle(f.ctx, titled), f.adopt.Handle(f.ctx, f.id)); err != nil {
		t.Fatal(err)
	}
	update := func(summary string) string {
		return `{"decision":"suggest","summary":"` + summary + `","facts":[],"questions":["q"],"next_step":"n"}`
	}

	single, singleErr := f.advice.CommitReevalUpdate(f.ctx, f.id, inbox.AdviceState{}, update("單則新摘要"), 20, nil, adviceNow)
	afterSingle := f.content()
	_, group, groupErr := f.advice.CommitGroupReeval(f.ctx, inbox.GroupCommit{MemberIDs: []int64{f.id}, Watermark: 21, Updates: []inbox.GroupMemberUpdate{{AdviceID: f.id, ResultJSON: update("群組新摘要")}}}, adviceNow)
	afterGroup := f.content()
	renamed, renamedErr := f.advice.CommitReevalUpdate(f.ctx, f.id, inbox.AdviceState{}, `{"decision":"suggest","title":"改成另一件事","summary":"x","facts":[],"questions":["q"],"next_step":"n"}`, 22, nil, adviceNow)
	afterRename := f.content()

	if singleErr != nil || groupErr != nil || renamedErr != nil || !single || !group || !renamed {
		t.Fatalf("writes %v %v %v, %v %v %v", single, group, renamed, singleErr, groupErr, renamedErr)
	}
	if afterSingle.Title != "Paul 要新版 mock" || afterSingle.Summary != "單則新摘要" || afterGroup.Title != "Paul 要新版 mock" || afterGroup.Summary != "群組新摘要" || afterRename.Title != "改成另一件事" {
		t.Fatalf("after single %+v, group %+v, rename %+v", afterSingle, afterGroup, afterRename)
	}
}
