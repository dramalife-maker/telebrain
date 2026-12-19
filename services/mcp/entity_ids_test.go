package mcp

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"telebrain/domain/entityref"
	"telebrain/domain/followup"
	"telebrain/domain/relay"
	"telebrain/domain/todo"
)

// Feature: 實體編號輸入
//
//	Scenario: 前綴、#N、數字字串與整數都換成整數；空字串與 null 原樣；陣列逐項換；錯前綴與不是編號的回「錯誤：…」（entity-id-prefix: Id inputs accept prefixed and bare forms）
//	  Given 待辦、建議與記憶陣列的編號欄位
//	  When 正規化各種寫法
//	  Then 都得到整數（空字串與 null 不動）；S-3 給待辦、abc 都回錯誤訊息；不是 JSON 物件的輸入原樣交還
func Test_NormalizeIDs(t *testing.T) {
	fields := map[string]idField{
		"todo_id":   {kind: entityref.Todo},
		"advice_id": {kind: entityref.Advice},
		"ids":       {kind: entityref.Memory, isArray: true},
	}
	cases := []struct {
		name, input, want, refusal string
	}{
		{name: "prefixed", input: `{"todo_id":"T-42"}`, want: `{"todo_id":42}`},
		{name: "lower case", input: `{"todo_id":"t-42"}`, want: `{"todo_id":42}`},
		{name: "hash", input: `{"todo_id":"#42"}`, want: `{"todo_id":42}`},
		{name: "digit string", input: `{"todo_id":"42"}`, want: `{"todo_id":42}`},
		{name: "integer", input: `{"todo_id":42}`, want: `{"todo_id":42}`},
		{name: "empty string stays", input: `{"advice_id":""}`, want: `{"advice_id":""}`},
		{name: "null stays", input: `{"advice_id":null}`, want: `{"advice_id":null}`},
		{name: "other fields stay", input: `{"todo_id":"T-1","title":"T-9"}`, want: `{"title":"T-9","todo_id":1}`},
		{name: "array", input: `{"ids":["M-1","#2",3,"4"]}`, want: `{"ids":[1,2,3,4]}`},
		{name: "wrong prefix", input: `{"todo_id":"S-3"}`, refusal: "錯誤：S-3 是排程編號，這裡要待辦編號（T-…）"},
		{name: "wrong prefix in an array", input: `{"ids":["M-1","T-2"]}`, refusal: "錯誤：T-2 是待辦編號，這裡要記憶編號（M-…）"},
		{name: "not an id", input: `{"advice_id":"abc"}`, refusal: "錯誤：無法辨識的建議編號：abc"},
		{name: "zero", input: `{"todo_id":"T-0"}`, refusal: "錯誤：無法辨識的待辦編號：T-0"},
		{name: "not an object", input: `[1,2]`, want: `[1,2]`},
	}
	for _, test := range cases {
		got, refusal := normalizeIDs([]byte(test.input), fields)
		if refusal != test.refusal || (test.refusal == "" && string(got) != test.want) {
			t.Errorf("%s: normalizeIDs(%s) = %s, %q; want %s, %q", test.name, test.input, got, refusal, test.want, test.refusal)
		}
	}
}

// idHandler serves every tool that takes an id: the brain tools with followups 1 and 2, a todo, and the advice tools.
type idHandler struct {
	handler   http.Handler
	todos     toolsFixture
	followups *followupFixture
}

func newIDHandler(t *testing.T) idHandler {
	t.Helper()
	todos, followups := newToolsFixture(t, todo.ConnectorCatalog{}), newFollowupFixture(nil)
	for range 2 {
		followups.tools.Add(t.Context(), followupArguments())
	}
	memories, _, _ := newMemoryTools()
	inbox := NewInboxTools(loadedSettings(), nil, nil).WithAdvice(AdviceTools{})
	handler := NewHandler(todos.tools, NewMessageTools(relay.New()), memories, newScheduleFixture(nil).tools, inbox, nil, followups.tools, NewRunRegistry(), nil)
	return idHandler{handler: handler, todos: todos, followups: followups}
}

// call sends tools/call as the resident brain and returns the text and isError of the result.
func (served idHandler) call(t *testing.T, name, arguments string) (string, bool) {
	t.Helper()
	var decoded struct {
		Result struct {
			Content []struct {
				Text string `json:"text"`
			} `json:"content"`
			IsError bool `json:"isError"`
		} `json:"result"`
	}
	body := postAs(t, served.handler, "main-token", callRequest(name, arguments))
	if err := json.Unmarshal([]byte(body), &decoded); err != nil || len(decoded.Result.Content) == 0 {
		t.Fatalf("%s: body %s (%v)", name, body, err)
	}
	return decoded.Result.Content[0].Text, decoded.Result.IsError
}

// idProperties are the arguments that hold an id, with the kind of entity each names.
var idProperties = map[string]entityref.Kind{
	"todo_id": entityref.Todo, "schedule_id": entityref.Schedule, "advice_id": entityref.Advice,
	"followup_id": entityref.Followup, "memory_id": entityref.Memory, "ids": entityref.Memory,
}

// Feature: 實體編號輸入
//
//	Scenario: 每個帶編號的工具都用 ["string","integer"] 宣告編號參數，並拒絕別種前綴且不動作（entity-id-prefix: Id inputs accept prefixed and bare forms / Wrong prefix is rejected）
//	  Given 常駐大腦的全部工具
//	  When 逐一看有 todo_id、schedule_id、advice_id、followup_id、memory_id、ids 參數的工具，並以別種編號呼叫
//	  Then 這些參數的型別為字串或整數；每個都回 isError 的「錯誤：X 是…編號，這裡要…編號（…）」；清單恰是預期的二十個工具參數
//
// spectra-scenario: entity-id-prefix / Wrong prefix is rejected
func Test_Handler_EveryIDArgumentRefusesAnotherKind(t *testing.T) {
	served := newIDHandler(t)
	var listed struct {
		Result struct {
			Tools []struct {
				Name        string `json:"name"`
				InputSchema struct {
					Properties map[string]struct {
						Type  any `json:"type"`
						Items struct {
							Type any `json:"type"`
						} `json:"items"`
					} `json:"properties"`
				} `json:"inputSchema"`
			} `json:"tools"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(postAs(t, served.handler, "main-token", listRequest)), &listed); err != nil {
		t.Fatal(err)
	}
	var covered []string
	for _, tool := range listed.Result.Tools {
		for name, property := range tool.InputSchema.Properties {
			kind, isID := idProperties[name]
			if !isID {
				continue
			}
			types := property.Type
			value, other := `"`, entityref.Todo
			if kind == entityref.Todo {
				other = entityref.Schedule
			}
			given := entityref.Format(other, 3)
			if name == "ids" {
				types = property.Items.Type
				value = `["` + given + `"]`
			} else {
				value = `"` + given + `"`
			}
			if !slices.Equal(typeNames(types), []string{"string", "integer"}) {
				t.Errorf("%s.%s is declared as %v", tool.Name, name, types)
			}
			text, isError := served.call(t, tool.Name, `{"`+name+`":`+value+`}`)
			want := given + " 是" + other.Name() + "編號，這裡要" + kind.Name() + "編號（" + kind.Letter() + "-…）"
			if !isError || text != "錯誤："+want {
				t.Errorf("%s with %s %s = %q (isError %v), want 錯誤：%s", tool.Name, name, given, text, isError, want)
			}
			covered = append(covered, tool.Name+"."+name)
		}
	}
	slices.Sort(covered)
	want := []string{
		"followup_cancel.followup_id", "followup_complete.followup_id", "inbox_advice_adopt_draft.advice_id", "inbox_advice_dismiss.advice_id", "inbox_advice_get.advice_id",
		"inbox_advice_propose.advice_id", "memory_get.ids", "memory_remove.memory_id", "memory_update.memory_id", "mytodo_add.advice_id",
		"mytodo_cancel.todo_id", "mytodo_complete.todo_id", "mytodo_get.todo_id", "mytodo_start.todo_id", "mytodo_update.advice_id", "mytodo_update.todo_id",
		"schedule_edit.schedule_id", "schedule_execute.schedule_id", "schedule_get.schedule_id", "schedule_pause.schedule_id",
		"schedule_remove.schedule_id", "schedule_resume.schedule_id",
	}
	if !slices.Equal(covered, want) {
		t.Fatalf("tools with an id argument = %v, want %v", covered, want)
	}
}

// typeNames reads the JSON schema type of a property: a name or an array of names.
func typeNames(value any) []string {
	switch typed := value.(type) {
	case string:
		return []string{typed}
	case []any:
		var names []string
		for _, item := range typed {
			names = append(names, item.(string))
		}
		return names
	}
	return nil
}

// Feature: 實體編號輸入
//
//	Scenario: 帶前綴的編號操作到對應的資料；舊寫法 42、"42"、"#42" 仍可用（entity-id-prefix: Id inputs accept prefixed and bare forms / Prefixed todo id, Legacy forms still work）
//	  Given 每種寫法各一筆 open 待辦
//	  When 以 "T-N"、"t-N"、整數、"N"、"#N" 呼叫 mytodo_complete，再以 "F-1" 取消 followup 1、以 "S-9" 呼叫 schedule_get、以 advice_id "A-5" 新增待辦
//	  Given 結果
//	  Then 五筆待辦都是 done；followup 1 被取消而 2 還在；不存在的排程回「錯誤：找不到排程 S-9。」；不存在的建議 A-5 回「錯誤：找不到建議 A-5。」（前綴已被讀成 5）
//
// spectra-scenario: entity-id-prefix / Ids given in prompts round-trip
// spectra-scenario: entity-id-prefix / Prefixed todo id
// spectra-scenario: entity-id-prefix / Legacy forms still work
func Test_Handler_PrefixedAndBareIDsOperateTheSameRow(t *testing.T) {
	served := newIDHandler(t)
	forms := []string{`"T-1"`, `"t-2"`, `3`, `"4"`, `"#5"`}
	for _, title := range []string{"a", "b", "c", "d", "e"} {
		served.todos.tools.Add(t.Context(), AddArguments{Title: title})
	}

	for index, form := range forms {
		text, isError := served.call(t, "mytodo_complete", `{"todo_id":`+form+`}`)
		if isError || !strings.HasPrefix(text, "✔️ 已完成待辦 T-") {
			t.Errorf("complete %s = %q (isError %v)", form, text, isError)
		}
		row, err := served.todos.todos.Get(t.Context(), int64(index+1))
		if err != nil || row.Status != todo.StatusDone {
			t.Errorf("todo %d after completing with %s: %+v %v", index+1, form, row, err)
		}
	}
	cancelled, _ := served.call(t, "followup_cancel", `{"followup_id":"F-1"}`)
	gone, _ := served.followups.repository.Get(t.Context(), 1)
	kept, _ := served.followups.repository.Get(t.Context(), 2)
	missing, _ := served.call(t, "schedule_get", `{"schedule_id":"S-9"}`)
	unknownAdvice, _ := served.call(t, "mytodo_add", `{"title":"x","advice_id":"A-5"}`)

	if cancelled != "followup F-1 已取消。" || gone != nil || kept == nil || kept.Status != followup.StatusActive {
		t.Fatalf("cancelled %q, followup 1 %+v, followup 2 %+v", cancelled, gone, kept)
	}
	if missing != "錯誤：找不到排程 S-9。" || unknownAdvice != "錯誤：找不到建議 A-5。" {
		t.Fatalf("schedule_get S-9 = %q, mytodo_add with advice A-5 = %q", missing, unknownAdvice)
	}
}

// Feature: 實體編號輸入
//
//	Scenario: 帶錯前綴時不動任何資料（entity-id-prefix: Id inputs accept prefixed and bare forms / Wrong prefix is rejected）
//	  Given 一筆 open 待辦與兩筆 active followup
//	  When 以 "S-1" 完成待辦 1、以 "T-2" 取消 followup 2
//	  Then 都回「錯誤：…」；待辦仍 open、followup 2 仍在
func Test_Handler_WrongPrefixChangesNothing(t *testing.T) {
	served := newIDHandler(t)
	served.todos.tools.Add(t.Context(), AddArguments{Title: "a"})

	completed, completedError := served.call(t, "mytodo_complete", `{"todo_id":"S-1"}`)
	cancelled, cancelledError := served.call(t, "followup_cancel", `{"followup_id":"T-2"}`)

	row, _ := served.todos.todos.Get(t.Context(), 1)
	kept, _ := served.followups.repository.Get(t.Context(), 2)
	if !completedError || !strings.HasPrefix(completed, "錯誤：S-1 是排程編號") || !cancelledError || !strings.HasPrefix(cancelled, "錯誤：T-2 是待辦編號") {
		t.Fatalf("complete %q (%v), cancel %q (%v)", completed, completedError, cancelled, cancelledError)
	}
	if row.Status != todo.StatusOpen || kept == nil {
		t.Fatalf("todo %+v, followup %+v", row, kept)
	}
}
