package mcp

import (
	"context"
	"errors"
	"testing"

	"telebrain/domain/todo"
)

// Feature: 協調者的唯讀工具
//
//	Scenario: 單一待辦回清單行、內文全文、依鍵排序的參數與連到的建議（coordinator-read-tools: Coordinator can read one todo in full）
//	  Given 一筆有多行內文、類型、期限、兩個參數且連到建議 17 與 20 的待辦
//	  When 以 T-1 呼叫 mytodo_get
//	  Then 依序回清單行（不含 params）、內容、參數每行一個、連到的建議
//
// spectra-scenario: coordinator-read-tools / Todo with content, params and linked advice
func Test_Handler_TodoGet_ReturnsEverythingOfATodo(t *testing.T) {
	served := newIDHandler(t)
	content, kind, due := "第一行\n第二行", "工作", "2026-11-10"
	served.todos.tools.Add(t.Context(), AddArguments{Title: "買菜", Content: &content, Type: &kind, DueAt: &due, Params: map[string]string{"b": "兩個", "a": "1"}})
	served.todos.advice.of[1] = []int64{17, 20}

	got, isError := served.call(t, "mytodo_get", `{"todo_id":"T-1"}`)

	want := "T-1 [open] 買菜 [類型 工作] (期限 2026-11-10)\n內容：\n第一行\n第二行\n參數：\na=1\nb=兩個\n連到的建議：A-17、A-20"
	if got != want || isError {
		t.Fatalf("mytodo_get =\n%q\nwant\n%q (isError %v)", got, want, isError)
	}
}

// Feature: 協調者的唯讀工具
//
//	Scenario: 沒有內文、參數與建議時只回清單行（coordinator-read-tools: Coordinator can read one todo in full）
//	  Given 一筆只有標題的待辦
//	  When 呼叫 mytodo_get
//	  Then 只有清單行
//
// spectra-scenario: coordinator-read-tools / Todo with content, params and linked advice
func Test_TodoTools_Get_OmitsEmptyFields(t *testing.T) {
	fixture := newToolsFixture(t, todo.ConnectorCatalog{})
	fixture.tools.Add(context.Background(), AddArguments{Title: "買菜", Params: map[string]string{}})

	if got := fixture.tools.Get(context.Background(), IDArguments{TodoID: 1}); got != "T-1 [open] 買菜" {
		t.Fatalf("mytodo_get = %q", got)
	}
}

// Feature: 協調者的唯讀工具
//
//	Scenario: 讀不成鍵值的參數原樣留在清單行（coordinator-read-tools: Coordinator can read one todo in full）
//	  Given 一筆參數不是 JSON 物件的待辦
//	  When 呼叫 mytodo_get
//	  Then 清單行帶著原本的參數文字
func Test_TodoTools_Get_KeepsUnreadableParams(t *testing.T) {
	fixture := newToolsFixture(t, todo.ConnectorCatalog{})
	params := "not json"
	id := fixture.todos.Seed(todo.Todo{Title: "買菜", Status: todo.StatusOpen, Params: &params})

	if got := fixture.tools.Get(context.Background(), IDArguments{TodoID: id}); got != "T-1 [open] 買菜 params=not json" {
		t.Fatalf("mytodo_get = %q", got)
	}
}

// Feature: 協調者的唯讀工具
//
//	Scenario: 不存在的待辦、別種編號與讀不到建議連結都回錯誤，不帶待辦資料（coordinator-read-tools: Coordinator can read one todo in full）
//	  Given 一筆待辦
//	  When 讀不存在的 99、以 S-1 讀、以及連結讀取失敗時讀 1
//	  Then 各回「錯誤：…」
//
// spectra-scenario: coordinator-read-tools / Unknown todo
func Test_Handler_TodoGet_ReportsErrors(t *testing.T) {
	served := newIDHandler(t)
	served.todos.tools.Add(t.Context(), AddArguments{Title: "買菜"})

	unknown, _ := served.call(t, "mytodo_get", `{"todo_id":99}`)
	wrongKind, isError := served.call(t, "mytodo_get", `{"todo_id":"S-1"}`)
	served.todos.advice.err = errors.New("讀不到")
	unlinked, _ := served.call(t, "mytodo_get", `{"todo_id":1}`)

	if unknown != "錯誤：找不到待辦 T-99。" {
		t.Errorf("unknown = %q", unknown)
	}
	if wrongKind != "錯誤：S-1 是排程編號，這裡要待辦編號（T-…）" || !isError {
		t.Errorf("wrong kind = %q (isError %v)", wrongKind, isError)
	}
	if unlinked != "錯誤：讀不到" {
		t.Errorf("failed link read = %q", unlinked)
	}
}
