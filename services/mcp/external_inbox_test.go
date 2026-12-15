package mcp

import (
	"context"
	"slices"
	"strings"
	"testing"

	tododto "telebrain/application/todo/dto"
	"telebrain/domain/mcpclient"
	"telebrain/domain/todo"
	"telebrain/domain/untrusted"
)

// Feature: 外部 client 讀收件匣來源的待辦
//
//	Scenario: 收件匣建議、收件匣訊息做成的、與連到建議的待辦，外部 client 讀到的跟協調者一樣
//	  Given 這三種待辦各一件未完成、一件已完成，內文帶原始訊息段
//	  When 外部 client 與協調者各自列出、查完成、逐一讀取
//	  Then 兩邊答案相同，內文完整；收件匣來源的內文消毒後包在 inbox_todo 區塊
func Test_TodoTools_GivesInboxTodosToOutsideClients(t *testing.T) {
	fixture := newToolsFixture(t, todo.ConnectorCatalog{})
	brain := context.Background()
	outside := WithExternalClient(brain, mcpclient.Client{ID: 1, Name: "claude"})
	const content = "回覆廠商報價\n\n原始訊息：\n小美：週五前要報價"
	sources := []string{tododto.SourceInboxAdvice, tododto.SourceInboxCandidate, tododto.SourceManual}
	var ids []int64
	for _, done := range []bool{false, true} {
		for index, source := range sources {
			id, err := fixture.todos.Create(brain, todo.Draft{Title: source, Content: content, At: fixedNow, SourceType: &source})
			if err != nil {
				t.Fatal(err)
			}
			if index == 2 {
				fixture.advice.of[id] = []int64{3}
			}
			if done {
				fixture.tools.Complete(brain, IDArguments{TodoID: id})
			}
			ids = append(ids, id)
		}
	}
	answers := func(ctx context.Context) []string {
		got := []string{
			fixture.tools.List(ctx, ListArguments{}),
			fixture.tools.Completed(ctx, CompletedArguments{From: "2026-11-06"}),
		}
		for _, id := range ids {
			got = append(got, fixture.tools.Get(ctx, IDArguments{TodoID: id}))
		}
		return got
	}

	seen, want := answers(outside), answers(brain)

	if !slices.Equal(seen, want) {
		t.Fatalf("outside %q\nbrain %q", seen, want)
	}
	if strings.Count(seen[0], "\n") != 2 || strings.Count(seen[1], "\n") != 2 {
		t.Errorf("list %q, completed %q", seen[0], seen[1])
	}
	for index, got := range seen[2:] {
		want := content
		if index%3 != 2 {
			want = untrusted.Block("inbox_todo", content)
		}
		if !strings.Contains(got+"\n", "\n"+want+"\n") {
			t.Errorf("content is not whole: %q", got)
		}
	}
}

// Feature: 外部 client 讀收件匣來源的待辦
//
//	Scenario: 經外部入口讀一件來自建議的待辦
//	  Given 一件來自建議、內文帶原始訊息段的待辦
//	  When 外部 client 呼叫 mytodo_list 與 mytodo_get
//	  Then 清單有它，get 回完整內文且不是錯誤
func Test_External_ReadsAnInboxTodo(t *testing.T) {
	handler, todos, client := newExternalDatabaseFixture(t)
	source := tododto.SourceInboxAdvice
	if _, err := todos.Create(context.Background(), todo.Draft{Title: "回覆廠商報價", Content: "原始訊息：小美要報價", At: fixedNow, SourceType: &source}); err != nil {
		t.Fatal(err)
	}

	list := postExternal(t, handler, client, callRequest("mytodo_list", `{}`))
	got := postExternal(t, handler, client, callRequest("mytodo_get", `{"todo_id":1}`))

	if !strings.Contains(list, "回覆廠商報價") || !strings.Contains(got, "原始訊息：小美要報價") || strings.Contains(got, `"isError":true`) {
		t.Fatalf("list %s, get %s", list, got)
	}
}
