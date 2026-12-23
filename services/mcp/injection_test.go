package mcp

import (
	"context"
	"testing"

	tododto "telebrain/application/todo/dto"
	"telebrain/domain/inbox"
	"telebrain/domain/todo"
	"telebrain/domain/untrusted/untrustedtest"
)

// Feature: inbox MCP 工具擋得住偽造的標記
//
//	Scenario: AI 整理別人訊息寫成的摘要與聊天名稱放進 Payload，inbox_summary_get 與 inbox_summary_list 的回答沒有可被當真的偽造標記
//	  Given 摘要本文、聊天名稱與話題名稱都是 untrustedtest.Payload
//	  When 呼叫 inbox_summary_get 與 inbox_summary_list
//	  Then 沒有偽造的標籤，真區塊裡沒有角括號，區塊外沒有一行以偽造的標頭開頭
func Test_InboxTools_SummariesKeepForgedMarkersOut(t *testing.T) {
	payload := untrustedtest.Payload
	reader := &summariesFake{body: payload, entries: []inbox.SummaryEntry{{ChatID: -100, PeriodID: "20261221-1230-2000", ChatTitle: payload, ThreadTitle: payload}}}
	tools := NewInboxTools(loadedSettings(), nil, reader)

	untrustedtest.AssertNoForgery(t, "inbox_summary_get", tools.SummaryGet(t.Context(), InboxSummaryGetArguments{ChatID: -100, PeriodID: "p"}))
	untrustedtest.AssertNoForgery(t, "inbox_summary_list", tools.SummaryList(t.Context(), InboxSummaryListArguments{}))
}

// Feature: 待辦 MCP 工具擋得住偽造的標記
//
//	Scenario: 外部 client 與收件匣做成的待辦，標題與內文放進 Payload，mytodo_list、mytodo_get、mytodo_completed 的回答沒有可被當真的偽造標記
//	  Given client claude 新增的待辦、收件匣建議與收件匣訊息做成的待辦，標題與內文都是 untrustedtest.Payload
//	  When 協調者列出、讀取、完成後查完成
//	  Then 沒有偽造的標籤，真區塊裡沒有角括號，區塊外沒有一行以偽造的標頭開頭
//
// 擁有者或大腦自己新增的待辦照設計原樣列出，不在這張表裡。
func Test_TodoTools_UntrustedTodosKeepForgedMarkersOut(t *testing.T) {
	fixture := newToolsFixture(t, todo.ConnectorCatalog{})
	ctx := context.Background()
	payload := untrustedtest.Payload
	external, advice, candidate := tododto.SourceExternalMCP, tododto.SourceInboxAdvice, tododto.SourceInboxCandidate
	var ids []int64
	for _, source := range []*string{&external, &advice, &candidate} {
		id, err := fixture.todos.Create(ctx, todo.Draft{Title: payload, Content: payload, At: fixedNow, SourceType: source})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	fixture.tools.clients = clientList{}

	untrustedtest.AssertNoForgery(t, "mytodo_list", fixture.tools.List(ctx, ListArguments{}))
	for _, id := range ids {
		untrustedtest.AssertNoForgery(t, "mytodo_get", fixture.tools.Get(ctx, IDArguments{TodoID: id}))
		fixture.tools.Complete(ctx, IDArguments{TodoID: id})
	}
	untrustedtest.AssertNoForgery(t, "mytodo_completed", fixture.tools.Completed(ctx, CompletedArguments{From: "2026-11-06"}))
}
