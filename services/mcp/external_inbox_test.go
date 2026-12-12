package mcp

import (
	"context"
	"strings"
	"testing"

	tododto "telebrain/application/todo/dto"
	"telebrain/domain/mcpclient"
	"telebrain/domain/todo"
)

// Feature: 收件匣來源的待辦不給外部
//
//	Scenario: 收件匣建議、收件匣訊息做成的、或連到建議的待辦，外部列不到也讀不到；主 MCP 照舊（external-mcp-gateway: Inbox-derived todos are hidden from external clients）
//	  Given T-1 來自建議、T-2 來自收件匣訊息、T-3 手動但連到建議、T-4 一般，T-1～T-4 各有一筆完成的副本 T-5～T-8
//	  When 外部 client 與協調者各自列出、讀取、查完成
//	  Then 外部只看得到 T-4 與 T-8，其他回找不到；協調者全部看得到
//
// spectra-scenario: external-mcp-gateway / Advice todo is invisible outside
func Test_TodoTools_HidesInboxTodosFromOutsideClients(t *testing.T) {
	fixture := newToolsFixture(t, todo.ConnectorCatalog{})
	brain := context.Background()
	outside := WithExternalClient(brain, mcpclient.Client{ID: 1, Name: "claude"})
	sources := []string{tododto.SourceInboxAdvice, tododto.SourceInboxCandidate, tododto.SourceManual, tododto.SourceManual}
	for _, status := range []string{todo.StatusOpen, todo.StatusDone} {
		for index, source := range sources {
			id, err := fixture.todos.Create(brain, todo.Draft{Title: source, At: fixedNow, SourceType: &source})
			if err != nil {
				t.Fatal(err)
			}
			if index == 2 {
				fixture.advice.of[id] = []int64{3}
			}
			if status == todo.StatusDone {
				fixture.tools.Complete(brain, IDArguments{TodoID: id})
			}
		}
	}
	ids := func(answer string) string {
		var found []string
		for _, line := range strings.Split(answer, "\n") {
			found = append(found, strings.Fields(line)[0])
		}
		return strings.Join(found, " ")
	}
	day := CompletedArguments{From: "2026-11-06"}

	if got := ids(fixture.tools.List(outside, ListArguments{})); got != "T-4" {
		t.Errorf("outside list %s", got)
	}
	if got := ids(fixture.tools.Completed(outside, day)); got != "T-8" {
		t.Errorf("outside completed %s", got)
	}
	for id := int64(1); id <= 3; id++ {
		if got := fixture.tools.Get(outside, IDArguments{TodoID: id}); got != notFoundMessage(id) {
			t.Errorf("outside get %d: %s", id, got)
		}
	}
	if got := fixture.tools.Get(outside, IDArguments{TodoID: 4}); !strings.HasPrefix(got, "T-4 ") {
		t.Errorf("outside get 4: %s", got)
	}
	if got := ids(fixture.tools.List(brain, ListArguments{})); got != "T-1 T-2 T-3 T-4" {
		t.Errorf("brain list %s", got)
	}
	if got := fixture.tools.Get(brain, IDArguments{TodoID: 1}); !strings.HasPrefix(got, "T-1 ") {
		t.Errorf("brain get 1: %s", got)
	}
}

// Feature: 收件匣來源的待辦不給外部
//
//	Scenario: 外部讀收件匣待辦得到錯誤結果（external-mcp-gateway: Inbox-derived todos are hidden from external clients）
//	  Given 一件來自建議的待辦
//	  When 外部 client 呼叫 mytodo_list 與 mytodo_get
//	  Then 清單沒有它，get 的結果 isError
//
// spectra-scenario: external-mcp-gateway / Advice todo is invisible outside
func Test_External_AnswersAnInboxTodoAsNotFound(t *testing.T) {
	handler, todos, client := newExternalDatabaseFixture(t)
	source := tododto.SourceInboxAdvice
	if _, err := todos.Create(context.Background(), todo.Draft{Title: "回覆廠商報價", At: fixedNow, SourceType: &source}); err != nil {
		t.Fatal(err)
	}

	list := postExternal(t, handler, client, callRequest("mytodo_list", `{}`))
	got := postExternal(t, handler, client, callRequest("mytodo_get", `{"todo_id":1}`))

	if strings.Contains(list, "回覆廠商報價") || strings.Contains(got, "回覆廠商報價") || !strings.Contains(got, `"isError":true`) {
		t.Fatalf("list %s, get %s", list, got)
	}
}
