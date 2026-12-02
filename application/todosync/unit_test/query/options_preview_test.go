package query_test

import (
	"errors"
	"strings"
	"testing"

	"telebrain/application/todosync/query"
	"telebrain/application/todosync/unit_test/fake"
	"telebrain/domain/todosync"
)

func projectsSource() map[string]any {
	return map[string]any{
		"tool": "list_projects", "args": map[string]any{"archived": false},
		"list_path": "projects", "value_path": "key", "label_path": "name",
	}
}

func projectsResult() todosync.ToolResult {
	return todosync.ToolResult{Structured: map[string]any{"projects": []any{
		map[string]any{"key": "MIR", "name": "鏡"},
		map[string]any{"key": "TOP", "name": "頂\n端"},
		map[string]any{"key": "MIR", "name": "重複"},
	}}}
}

// Feature: 存檔前抓選項
//
//	Scenario: 用對話框目前的網址與選項來源抓選項，整理規則與快取抓取相同，不動連接器（todo-connector-params: Parameter options can be fetched before saving）
//	  Given 沒有任何已存連接器與回三個專案（其中一個值重複、一個標籤含換行）的伺服器
//	  When 以網址、token typed 與選項來源預覽
//	  Then 回兩個選項（重複值保留第一個、換行變空白）、沒有錯誤；只呼叫 list_projects 一次並帶 typed token 與來源 args；沒有連接器被建立
func Test_PreviewOptions_ReadsAndCleansTheChoices(t *testing.T) {
	store, remote := fake.NewConnectors(), &fake.Remote{Result: projectsResult()}

	preview, err := query.NewPreviewOptions(store, remote).Handle(t.Context(), query.Probe{URL: "http://a.example/mcp", Token: text("typed")}, projectsSource())

	calls := remote.Calls()
	listed, listErr := store.List(t.Context())
	want := []todosync.Option{{Value: "MIR", Label: "鏡"}, {Value: "TOP", Label: "頂 端"}}
	if err != nil || preview.Error != "" || len(preview.Options) != 2 || preview.Options[0] != want[0] || preview.Options[1] != want[1] {
		t.Fatalf("preview %+v (%v)", preview, err)
	}
	if len(calls) != 1 || calls[0].Tool != "list_projects" || calls[0].Token != "typed" || calls[0].Arguments["archived"] != false || listErr != nil || len(listed) != 0 {
		t.Fatalf("calls %+v, connectors %d (%v)", calls, len(listed), listErr)
	}
}

// Feature: 存檔前抓選項
//
//	Scenario: 沒填 token 時用的憑證規則與工具清單相同：帶 id 且網址沒變才用已存的 token；呼叫後已存連接器不變（todo-connector-params: Parameter options can be fetched before saving）
//	  Given 網址 a、token secret-abcd 的連接器 1
//	  When 帶 id 預覽同網址、帶 id 預覽不同網址
//	  Then 送出的 token 依序是 secret-abcd 與空；連接器 1 的網址、token 與選項來源都沒變
func Test_PreviewOptions_UsesTheStoredTokenOnlyForTheSameURL(t *testing.T) {
	store, remote := fake.NewConnectors(), &fake.Remote{Result: projectsResult()}
	id := storedConnector(t, store, nil)
	before, _ := store.Get(t.Context(), id)
	preview := query.NewPreviewOptions(store, remote)

	if _, err := preview.Handle(t.Context(), query.Probe{URL: "http://a.example/mcp", ID: &id}, projectsSource()); err != nil {
		t.Fatal(err)
	}
	if _, err := preview.Handle(t.Context(), query.Probe{URL: "http://b.example/mcp", ID: &id}, projectsSource()); err != nil {
		t.Fatal(err)
	}

	calls := remote.Calls()
	after, _ := store.Get(t.Context(), id)
	if len(calls) != 2 || calls[0].Token != "secret-abcd" || calls[1].Token != "" {
		t.Fatalf("calls %+v", calls)
	}
	if after.URL != before.URL || after.Token != before.Token || len(after.Params) != len(before.Params) {
		t.Fatalf("connector changed: %+v", after)
	}
}

// Feature: 存檔前抓選項
//
//	Scenario: 外部失敗不是錯誤：回空選項與遮蔽 token 的原因（todo-connector-params: Failed preview fetch）
//	  Given 呼叫失敗（錯誤文字帶 token）與回 isError（文字帶 token）的伺服器
//	  When 以 token typed-secret 預覽
//	  Then 兩次都沒有 error、選項為空、Error 有文字且不含 typed-secret
func Test_PreviewOptions_FailureIsReportedWithoutTheToken(t *testing.T) {
	for name, remote := range map[string]*fake.Remote{
		"unreachable": {CallError: errors.New("refused typed-secret")},
		"tool error":  {Result: todosync.ToolResult{Text: "denied typed-secret", IsError: true}},
		"bad list":    {Result: todosync.ToolResult{Structured: map[string]any{"other": []any{}}}},
	} {
		t.Run(name, func(t *testing.T) {
			preview, err := query.NewPreviewOptions(fake.NewConnectors(), remote).Handle(t.Context(), query.Probe{URL: "http://a.example/mcp", Token: text("typed-secret")}, projectsSource())

			if err != nil || len(preview.Options) != 0 || preview.Error == "" || strings.Contains(preview.Error, "typed-secret") {
				t.Fatalf("preview %+v (%v)", preview, err)
			}
		})
	}
}

// Feature: 存檔前抓選項
//
//	Scenario: 不合法的網址或選項來源回 InvalidError，不存在的 id 回 ErrNotFound，都不呼叫外部（todo-connector-params: Parameter options can be fetched before saving）
//	  Given 一個已存連接器 1
//	  When 預覽 ftp 網址、缺工具名稱的來源、args 含佔位符的來源、不是物件的來源、不存在的 id
//	  Then 前四個是 *InvalidError、最後是 ErrNotFound；沒有任何外部呼叫
func Test_PreviewOptions_RefusesInvalidInput(t *testing.T) {
	store, remote := fake.NewConnectors(), &fake.Remote{Result: projectsResult()}
	storedConnector(t, store, nil)
	preview := query.NewPreviewOptions(store, remote)
	missing := int64(99)
	noTool, placeholder := projectsSource(), projectsSource()
	delete(noTool, "tool")
	placeholder["args"] = map[string]any{"q": "{{title}}"}

	cases := []struct {
		probe  query.Probe
		source any
	}{
		{query.Probe{URL: "ftp://x"}, projectsSource()},
		{query.Probe{URL: "http://a.example/mcp"}, noTool},
		{query.Probe{URL: "http://a.example/mcp"}, placeholder},
		{query.Probe{URL: "http://a.example/mcp"}, "list_projects"},
	}
	for _, input := range cases {
		var invalid *todosync.InvalidError
		if _, err := preview.Handle(t.Context(), input.probe, input.source); !errors.As(err, &invalid) {
			t.Fatalf("%+v: %v", input, err)
		}
	}
	if _, err := preview.Handle(t.Context(), query.Probe{URL: "http://a.example/mcp", ID: &missing}, projectsSource()); !errors.Is(err, todosync.ErrNotFound) {
		t.Fatalf("missing id: %v", err)
	}
	if len(remote.Calls()) != 0 {
		t.Fatalf("calls %+v", remote.Calls())
	}
}
