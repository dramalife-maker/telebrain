package query_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	todofake "telebrain/application/todo/unit_test/fake"
	"telebrain/application/todosync/dto"
	"telebrain/application/todosync/query"
	"telebrain/application/todosync/unit_test/fake"
	"telebrain/domain/todo"
	"telebrain/domain/todosync"
)

func text(value string) *string { return &value }

func storedConnector(t *testing.T, store *fake.Connectors, mutate func(*todosync.Connector)) int64 {
	t.Helper()
	open, done := "未開始", "已完成"
	update := "update_task"
	connector := todosync.Connector{
		Name: "Notion", Enabled: true, URL: "http://a.example/mcp", Token: "secret-abcd", CreateTool: "create_task", IDPath: "id",
		CreateArgs: map[string]any{"name": "{{title}}", "due": "{{due_date}}", "project": "{{param.project}}", "status": "{{status}}"},
		UpdateTool: &update, UpdateArgs: map[string]any{"task_id": "{{external_id}}", "status": "{{status}}"},
		Statuses: todosync.StatusMap{Open: &open, Doing: &open, Done: &done},
		Params:   []todosync.Param{{Name: "project", Label: "專案", Default: text("MIR")}},
	}
	if mutate != nil {
		mutate(&connector)
	}
	id, err := store.Add(context.Background(), connector)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// Feature: 工具清單
//
//	Scenario: 儲存前讀工具清單的憑證規則：有填 token 就用；沒填時只有「帶 id 且網址沒變」才用已存的 token；網址不合格被拒絕；id 不存在回 ErrNotFound（go-todo-sync: Connector and parameter parity）
//	  Given 網址 a、token secret-abcd 的連接器 1
//	  When 探測：帶新 token、帶 id 且網址相同、帶 id 但網址不同、沒帶 id、ftp 網址、不存在的 id
//	  Then 送出的 token 依序是 typed、secret-abcd、（空）、（空）；ftp 回 *InvalidError 沒有呼叫；不存在的 id 回 ErrNotFound 沒有呼叫
func Test_ProbeTools_CredentialRules(t *testing.T) {
	store, remote := fake.NewConnectors(), &fake.Remote{Tools: []todosync.RemoteTool{{Name: "create_task"}}}
	id := storedConnector(t, store, nil)
	probe := query.NewProbeTools(store, remote)
	missing := int64(99)
	cases := []query.Probe{
		{URL: "http://a.example/mcp", Token: text("typed")},
		{URL: " http://a.example/mcp ", ID: &id},
		{URL: "http://b.example/mcp", ID: &id},
		{URL: "http://a.example/mcp"},
	}

	var tokens []string
	for _, input := range cases {
		tools, err := probe.Handle(t.Context(), input)
		if err != nil || len(tools) != 1 {
			t.Fatalf("probe %+v: %v %v", input, tools, err)
		}
	}
	for _, made := range remote.Calls() {
		tokens = append(tokens, made.Token)
	}
	_, ftpErr := probe.Handle(t.Context(), query.Probe{URL: "ftp://x"})
	_, missingErr := probe.Handle(t.Context(), query.Probe{URL: "http://a.example/mcp", Token: text("typed"), ID: &missing})

	var invalid *todosync.InvalidError
	if strings.Join(tokens, ",") != "typed,secret-abcd,," || !errors.As(ftpErr, &invalid) || !errors.Is(missingErr, todosync.ErrNotFound) || len(remote.Calls()) != 4 {
		t.Fatalf("tokens %q, ftp %v, missing %v, calls %d", tokens, ftpErr, missingErr, len(remote.Calls()))
	}
}

// Feature: 工具清單
//
//	Scenario: 外部伺服器失敗回 UpstreamError 且訊息不含 token（go-todo-sync: Connector and parameter parity）
//	  Given 連接器 1 與會失敗且錯誤文字帶 token 的伺服器
//	  When 讀工具清單與探測
//	  Then 都是 *UpstreamError，訊息沒有 secret-abcd
func Test_Tools_UpstreamFailureIsScrubbed(t *testing.T) {
	store, remote := fake.NewConnectors(), &fake.Remote{ListError: errors.New("denied for secret-abcd")}
	id := storedConnector(t, store, nil)

	_, listErr := query.NewListConnectorTools(store, remote).Handle(t.Context(), id)
	_, probeErr := query.NewProbeTools(store, remote).Handle(t.Context(), query.Probe{URL: "http://a.example/mcp", ID: &id})

	for _, err := range []error{listErr, probeErr} {
		var upstream *query.UpstreamError
		if !errors.As(err, &upstream) || strings.Contains(upstream.Message, "secret-abcd") {
			t.Errorf("err = %v", err)
		}
	}
}

// Feature: 連接器預覽
//
//	Scenario: 預覽不連外部伺服器；沒帶待辦用範例待辦，帶待辦用該待辦的欄位，沒有更新工具就沒有更新參數（go-todo-sync: Connector and parameter parity）
//	  Given 帶更新工具的連接器與一筆有標題、期限、狀態 done 的待辦；另一個沒有更新工具的連接器
//	  When 預覽範例、預覽該待辦、預覽不存在的待辦與不存在的連接器、預覽沒有更新工具的連接器
//	  Then 範例的 name 是「範例待辦」、due 是 null、status 是「未開始」；待辦的 name、due、status（已完成）與預設參數 MIR 對應；找不到待辦回 todo.ErrNotFound、找不到連接器回 ErrNotFound；沒有更新工具時 UpdateArgs 為 nil；全程沒有外部呼叫
func Test_PreviewConnector_Handle(t *testing.T) {
	store, remote, todos := fake.NewConnectors(), &fake.Remote{}, todofake.NewTodos()
	id := storedConnector(t, store, nil)
	plain := storedConnector(t, store, func(connector *todosync.Connector) {
		connector.Name, connector.UpdateTool, connector.UpdateArgs = "Plain", nil, nil
	})
	due, _ := todo.ParseWhen("2026-12-01 09:30")
	todoID := todos.Seed(todo.Todo{Title: "報價單", Status: todo.StatusDone, DueAt: &due})
	preview := query.NewPreviewConnector(store, todos)
	missingTodo := int64(99)

	sample, sampleErr := preview.Handle(t.Context(), id, nil)
	real, realErr := preview.Handle(t.Context(), id, &todoID)
	_, todoErr := preview.Handle(t.Context(), id, &missingTodo)
	_, connectorErr := preview.Handle(t.Context(), 99, nil)
	withoutUpdate, withoutErr := preview.Handle(t.Context(), plain, nil)

	if sampleErr != nil || sample.CreateArgs["name"] != "範例待辦" || sample.CreateArgs["due"] != nil || sample.CreateArgs["status"] != "未開始" || sample.UpdateArgs["status"] != "未開始" {
		t.Fatalf("sample %+v (%v)", sample, sampleErr)
	}
	if realErr != nil || real.CreateArgs["name"] != "報價單" || real.CreateArgs["due"] != "2026-12-01" || real.CreateArgs["status"] != "已完成" || real.CreateArgs["project"] != nil {
		t.Fatalf("real %+v (%v)", real, realErr)
	}
	if !errors.Is(todoErr, todo.ErrNotFound) || !errors.Is(connectorErr, todosync.ErrNotFound) || withoutErr != nil || withoutUpdate.UpdateArgs != nil || len(remote.Calls()) != 0 {
		t.Fatalf("todo %v, connector %v, without %+v %v, calls %v", todoErr, connectorErr, withoutUpdate, withoutErr, remote.Calls())
	}
}

// Feature: 連線測試推送
//
//	Scenario: 以「telebrain 連線測試」呼叫 create 工具一次，依結果分類並遮蔽 token（go-todo-sync: Connector and parameter parity）
//	  Given 回 {"id":"EXT-9"}、回非 JSON 文字、回 isError、呼叫失敗（錯誤文字帶 token）的伺服器
//	  When 各測試推送一次
//	  Then 依序是 PushRead（帶 external_id 與渲染後的 name）、PushUnreadable（帶原文與「無法讀取外部編號」）、PushToolError（帶文字）、PushUnreachable（訊息沒有 token）；每次都只呼叫 create_task 一次
func Test_TestPush_Outcomes(t *testing.T) {
	store := fake.NewConnectors()
	id := storedConnector(t, store, nil)
	tests := []struct {
		name    string
		remote  *fake.Remote
		want    query.PushOutcome
		check   func(query.PushResult) bool
		message string
	}{
		{name: "read", remote: &fake.Remote{Result: todosync.ToolResult{Text: `{"id":"EXT-9"}`}}, want: query.PushRead,
			check: func(result query.PushResult) bool {
				return result.ExternalID == "EXT-9" && result.Arguments["name"] == "telebrain 連線測試" && result.Result == `{"id":"EXT-9"}`
			}},
		{name: "unreadable", remote: &fake.Remote{Result: todosync.ToolResult{Text: "已建立任務"}}, want: query.PushUnreadable,
			check: func(result query.PushResult) bool {
				return result.Result == "已建立任務" && result.Error == "無法讀取外部編號"
			}},
		{name: "tool error", remote: &fake.Remote{Result: todosync.ToolResult{Text: "權限不足", IsError: true}}, want: query.PushToolError,
			check: func(result query.PushResult) bool {
				return result.Result == "權限不足" && result.Error == "權限不足"
			}},
		{name: "unreachable", remote: &fake.Remote{CallError: errors.New("refused secret-abcd")}, want: query.PushUnreachable,
			check: func(result query.PushResult) bool {
				return !strings.Contains(result.Error, "secret-abcd") && result.Error != ""
			}},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			result, err := query.NewTestPush(store, testCase.remote).Handle(t.Context(), id, nil)

			calls := testCase.remote.Calls()
			if err != nil || result.Outcome != testCase.want || !testCase.check(result) || len(calls) != 1 || calls[0].Tool != "create_task" || calls[0].Token != "secret-abcd" {
				t.Fatalf("result %+v (%v), calls %+v", result, err, calls)
			}
		})
	}
	if _, err := query.NewTestPush(store, &fake.Remote{}).Handle(t.Context(), 99, nil); !errors.Is(err, todosync.ErrNotFound) {
		t.Fatalf("missing connector: %v", err)
	}
}

// Feature: 連線測試推送
//
//	Scenario: 範例待辦的參數值依序取 params 的非空值、連接器預設值、空白；沒定義的名稱忽略（todo-connector-params: Test push uses the default / Value chosen in the confirmation）
//	  Given 專案參數預設 MIR、備註參數沒有預設、create_args 帶 {{param.project}}
//	  When 測試推送帶 nil、{} 、project=TOP、project 空白、多帶沒定義的 other=x
//	  Then 呼叫 create 工具的 project 依序是 MIR、MIR、TOP、MIR、MIR；沒定義的名稱不出現在引數
func Test_TestPush_ParameterValues(t *testing.T) {
	store := fake.NewConnectors()
	id := storedConnector(t, store, func(connector *todosync.Connector) {
		connector.CreateArgs = map[string]any{"name": "{{title}}", "project": "{{param.project}}", "note": "{{param.note}}"}
		connector.Params = []todosync.Param{{Name: "project", Label: "專案", Default: text("MIR")}, {Name: "note", Label: "備註"}}
	})
	cases := []struct {
		params  map[string]string
		project string
	}{
		{nil, "MIR"}, {map[string]string{}, "MIR"}, {map[string]string{"project": "TOP"}, "TOP"},
		{map[string]string{"project": "  "}, "MIR"}, {map[string]string{"other": "x"}, "MIR"},
	}

	for _, input := range cases {
		remote := &fake.Remote{Result: todosync.ToolResult{Text: `{"id":"EXT-1"}`}}
		result, err := query.NewTestPush(store, remote).Handle(t.Context(), id, input.params)

		calls := remote.Calls()
		if err != nil || result.Outcome != query.PushRead || len(calls) != 1 || calls[0].Arguments["project"] != input.project {
			t.Fatalf("params %v: result %+v (%v), calls %+v", input.params, result, err, calls)
		}
		if _, leaked := calls[0].Arguments["other"]; leaked || calls[0].Arguments["note"] != nil {
			t.Fatalf("params %v: arguments %+v", input.params, calls[0].Arguments)
		}
	}
}

// Feature: 連線測試推送
//
//	Scenario: 必填參數仍是空白時回 InvalidError 列出顯示名稱，不呼叫外部服務（todo-connector-params: Missing required parameter）
//	  Given 必填的專案參數（顯示名稱「專案」）沒有預設值，另一個必填的備註已有預設
//	  When 測試推送帶 nil 與帶專案空白；再帶專案 TOP
//	  Then 前兩次是 *InvalidError 且訊息含「專案」不含「備註」、沒有外部呼叫；第三次成功呼叫一次
func Test_TestPush_RequiredParameterMissing(t *testing.T) {
	store, remote := fake.NewConnectors(), &fake.Remote{Result: todosync.ToolResult{Text: `{"id":"EXT-1"}`}}
	id := storedConnector(t, store, func(connector *todosync.Connector) {
		connector.Params = []todosync.Param{{Name: "project", Label: "專案", Required: true}, {Name: "note", Label: "備註", Required: true, Default: text("無")}}
	})
	push := query.NewTestPush(store, remote)

	for _, params := range []map[string]string{nil, {"project": " "}} {
		var invalid *todosync.InvalidError
		_, err := push.Handle(t.Context(), id, params)
		if !errors.As(err, &invalid) || !strings.Contains(invalid.Message, "專案") || strings.Contains(invalid.Message, "備註") || len(remote.Calls()) != 0 {
			t.Fatalf("params %v: %v, calls %+v", params, err, remote.Calls())
		}
	}
	if _, err := push.Handle(t.Context(), id, map[string]string{"project": "TOP"}); err != nil || len(remote.Calls()) != 1 {
		t.Fatalf("with a value: %v, calls %+v", err, remote.Calls())
	}
}

type runState bool

func (state runState) IsRunning() bool { return bool(state) }

// Feature: 同步狀態
//
//	Scenario: 每個連接器顯示最近一輪的時間（台灣時間、YYYY-MM-DD HH:MM）、成功失敗數、最後錯誤與待處理數；沒跑過的沒有時間（go-todo-sync: Sync engine parity）
//	  Given 兩個連接器，第一個有一輪（+08:00 的 09:30 到 09:31、成功 2、失敗 1、有錯誤）與 3 個待處理，第二個沒跑過
//	  When 取狀態（RunState 為執行中與未執行）
//	  Then 時間顯示 09:30 與 09:31（台灣時間）；running 照 RunState；第二個連接器的時間為 nil、數字為 0
func Test_GetStatus_FormatsTimesInTaiwanTime(t *testing.T) {
	store := fake.NewConnectors()
	first := storedConnector(t, store, nil)
	second := storedConnector(t, store, func(connector *todosync.Connector) { connector.Name = "Second" })
	message := "boom"
	links := &fake.Links{
		RunRows:      map[int64]todosync.Run{first: {ConnectorID: first, StartedAt: fake.At(2026, 11, 22, 9, 30, 8), EndedAt: fake.At(2026, 11, 22, 9, 31, 8), Successes: 2, Failures: 1, LastError: &message}},
		PendingCount: map[int64]int64{first: 3},
	}

	taipei, taipeiErr := query.NewGetStatus(store, links, runState(true)).Handle(t.Context())
	idleRun, _ := query.NewGetStatus(store, links, runState(false)).Handle(t.Context())

	if taipeiErr != nil || !taipei.Running || len(taipei.Connectors) != 2 || *taipei.Connectors[0].StartedAt != "2026-11-22 09:30" || *taipei.Connectors[0].EndedAt != "2026-11-22 09:31" ||
		taipei.Connectors[0].Successes != 2 || taipei.Connectors[0].Failures != 1 || *taipei.Connectors[0].LastError != "boom" || taipei.Connectors[0].Pending != 3 {
		t.Fatalf("taipei %+v (%v)", taipei, taipeiErr)
	}
	idle := taipei.Connectors[1]
	if idle.ID != second || idle.StartedAt != nil || idle.EndedAt != nil || idle.Successes != 0 || idle.Pending != 0 || idleRun.Running {
		t.Fatalf("idle %+v, not running %+v", idle, idleRun)
	}
}

// Feature: todo-sync-connectors（external sync card）
//
//	Scenario: 狀態帶出每個連接器因缺參數而暫緩的待辦數，並依參數名稱分項
//	  Given 第一個連接器有三則暫緩訊息：缺「專案」、缺「專案、指派人」、一則不是暫緩訊息；第二個連接器沒有
//	  When 取狀態
//	  Then 第一個 MissingTodos 為 2、專案 2 筆、指派人 1 筆（依首次出現的順序）；第二個為 0 且沒有分項
func Test_GetStatus_CountsTodosHeldForMissingParameters(t *testing.T) {
	store := fake.NewConnectors()
	first := storedConnector(t, store, nil)
	storedConnector(t, store, func(connector *todosync.Connector) { connector.Name = "Second" })
	links := &fake.Links{Held: map[int64][]string{first: {"缺少參數：專案", "缺少參數：專案、指派人", "連線逾時"}}}

	status, err := query.NewGetStatus(store, links, runState(false)).Handle(t.Context())

	if err != nil || len(status.Connectors) != 2 {
		t.Fatalf("status %+v, err %v", status, err)
	}
	held, none := status.Connectors[0], status.Connectors[1]
	if held.MissingTodos != 2 || len(held.MissingParams) != 2 || held.MissingParams[0] != (dto.MissingParam{Label: "專案", Todos: 2}) ||
		held.MissingParams[1] != (dto.MissingParam{Label: "指派人", Todos: 1}) {
		t.Fatalf("held %+v", held)
	}
	if none.MissingTodos != 0 || len(none.MissingParams) != 0 {
		t.Fatalf("none %+v", none)
	}
}
