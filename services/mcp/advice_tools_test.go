package mcp_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"telebrain/application/inbox/command"
	"telebrain/domain/inbox"
	"telebrain/domain/memory"
	"telebrain/services/mcp"
)

type proposerFake struct {
	err   error
	input command.ProposeAdviceInput
}

func (fake *proposerFake) Handle(_ context.Context, input command.ProposeAdviceInput) error {
	fake.input = input
	return fake.err
}

type idActionFake struct{ err error }

func (fake idActionFake) Handle(context.Context, int64) error { return fake.err }

// Feature: 建議討論工具
//
//	Scenario: inbox_advice_propose、inbox_advice_adopt_draft、inbox_advice_dismiss 的回覆文字與 Rust 相同，錯誤都以「錯誤：」開頭（go-inbox-advice-thread: Advice discussion parity）
//	  Given 可編排結果的提議、採用、略過
//	  When 逐一呼叫成功與各種失敗
//	  Then 成功為「已為建議 A-7 記錄草稿提議與已回答問題。」「已採用建議 A-7 的新草稿。」「已略過建議 A-7，可在收件匣的「已略過」還原。」；找不到、狀態非 sent（目前為 ready）、問題序號無效、無待處理提議、至少需提供其中一項、目前無法略過各有固定文字；提議的參數原樣交給指令
func Test_AdviceTools_Texts(t *testing.T) {
	draft := "B"
	proposer := &proposerFake{}
	tools := &mcp.AdviceTools{Propose: proposer, Adopt: idActionFake{}, Dismiss: idActionFake{}}
	arguments := mcp.AdviceProposeArguments{AdviceID: 7, ReplyDraft: &draft, Answers: []mcp.AdviceAnswer{{Index: 1, Answer: "週五"}}}

	proposed := tools.AdvicePropose(t.Context(), arguments)
	adopted := tools.AdviceAdoptDraft(t.Context(), mcp.AdviceArguments{AdviceID: 7})
	dismissed := tools.AdviceDismiss(t.Context(), mcp.AdviceArguments{AdviceID: 7})

	if proposed != "已為建議 A-7 記錄草稿提議與已回答問題。" || adopted != "已採用建議 A-7 的新草稿。" || dismissed != "已略過建議 A-7，可在收件匣的「已略過」還原。" {
		t.Fatalf("success texts: %q / %q / %q", proposed, adopted, dismissed)
	}
	if proposer.input.AdviceID != 7 || proposer.input.ReplyDraft == nil || *proposer.input.ReplyDraft != "B" || len(proposer.input.Answers) != 1 || proposer.input.Answers[0] != (command.QuestionAnswer{Index: 1, Answer: "週五"}) {
		t.Fatalf("input = %+v", proposer.input)
	}

	failures := []struct {
		name string
		call func(err error) string
		err  error
		want string
	}{
		{"propose missing", func(err error) string {
			return (&mcp.AdviceTools{Propose: &proposerFake{err: err}}).AdvicePropose(t.Context(), arguments)
		}, inbox.ErrAdviceNotFound, "錯誤：找不到建議 A-7。"},
		{"propose not sent", func(err error) string {
			return (&mcp.AdviceTools{Propose: &proposerFake{err: err}}).AdvicePropose(t.Context(), arguments)
		}, &inbox.NotSentError{ID: 7, Status: inbox.AdviceReady}, "錯誤：建議 A-7 狀態非 sent（目前為 ready）。"},
		{"propose bad index", func(err error) string {
			return (&mcp.AdviceTools{Propose: &proposerFake{err: err}}).AdvicePropose(t.Context(), arguments)
		}, &inbox.QuestionIndexError{ID: 7, Index: 5, Count: 2}, "錯誤：無效的問題序號 5（建議 A-7 共有 2 道待釐清問題）。"},
		{"propose empty", func(err error) string {
			return (&mcp.AdviceTools{Propose: &proposerFake{err: err}}).AdvicePropose(t.Context(), arguments)
		}, inbox.ErrProposalEmpty, "錯誤：至少需提供 reply_draft、summary、facts、next_step、questions 或 answers 其中一項。"},
		{"adopt without a proposal", func(err error) string {
			return (&mcp.AdviceTools{Adopt: idActionFake{err}}).AdviceAdoptDraft(t.Context(), mcp.AdviceArguments{AdviceID: 7})
		}, inbox.ErrNoProposal, "錯誤：建議 A-7 無待處理的草稿提議。"},
		{"adopt bad proposal", func(err error) string {
			return (&mcp.AdviceTools{Adopt: idActionFake{err}}).AdviceAdoptDraft(t.Context(), mcp.AdviceArguments{AdviceID: 7})
		}, inbox.ErrProposalFormat, "錯誤：建議 A-7 的提議格式無效。"},
		{"dismiss closed", func(err error) string {
			return (&mcp.AdviceTools{Dismiss: idActionFake{err}}).AdviceDismiss(t.Context(), mcp.AdviceArguments{AdviceID: 7})
		}, inbox.ErrAdviceInvalidState, "錯誤：建議 A-7 目前無法略過。"},
		{"dismiss missing", func(err error) string {
			return (&mcp.AdviceTools{Dismiss: idActionFake{err}}).AdviceDismiss(t.Context(), mcp.AdviceArguments{AdviceID: 7})
		}, inbox.ErrAdviceNotFound, "錯誤：找不到建議 A-7。"},
		{"dismiss database error", func(err error) string {
			return (&mcp.AdviceTools{Dismiss: idActionFake{err}}).AdviceDismiss(t.Context(), mcp.AdviceArguments{AdviceID: 7})
		}, errors.New("database is locked"), "錯誤：database is locked"},
	}
	for _, failure := range failures {
		if got := failure.call(failure.err); got != failure.want {
			t.Errorf("%s: %q, want %q", failure.name, got, failure.want)
		}
	}
	for _, name := range []string{"inbox_advice_propose", "inbox_advice_adopt_draft", "inbox_advice_dismiss"} {
		if !slices.Contains(mcp.ToolNames(), name) {
			t.Errorf("ToolNames lacks %s", name)
		}
	}
}

// Feature: 建議討論工具
//
//	Scenario: inbox_advice_propose 收 memo 與 kind，規則錯誤回固定文字
//	  Given 記錄參數的提議指令
//	  When 帶 memo 與 kind 呼叫；指令回記憶規則錯誤與未知 kind
//	  Then 參數原樣交給指令；錯誤以「錯誤：」開頭
//
// spectra-scenario: inbox-advice-thread / Discussion proposes a new expiry
func Test_AdviceTools_ProposeMemoAndKind(t *testing.T) {
	proposer := &proposerFake{}
	kind := "action"
	arguments := mcp.AdviceProposeArguments{AdviceID: 7, Kind: &kind, Memo: &mcp.AdviceMemoArguments{Title: "t", Content: "c", Tag: "g", ExpiresAt: "2026-12-13"}}

	proposed := (&mcp.AdviceTools{Propose: proposer}).AdvicePropose(t.Context(), arguments)

	if proposed != "已為建議 A-7 記錄草稿提議與已回答問題。" || proposer.input.Kind == nil || *proposer.input.Kind != inbox.KindAction ||
		proposer.input.Memo == nil || *proposer.input.Memo != (inbox.AdviceMemo{Title: "t", Content: "c", Tag: "g", ExpiresAt: "2026-12-13"}) {
		t.Fatalf("%q %+v", proposed, proposer.input)
	}
	for _, failure := range []struct {
		err  error
		want string
	}{
		{memory.ErrTitleTooLong, "錯誤：標題最多 60 字。"},
		{memory.ErrExpiryFormat, "錯誤：有效期格式錯誤，請用 YYYY-MM-DD。"},
		{inbox.ErrAdviceKind, "錯誤：kind 只能是 action 或 fyi。"},
	} {
		if got := (&mcp.AdviceTools{Propose: &proposerFake{err: failure.err}}).AdvicePropose(t.Context(), arguments); got != failure.want {
			t.Errorf("%v: %q, want %q", failure.err, got, failure.want)
		}
	}
}
