package todosync_test

import (
	"strings"
	"testing"

	"telebrain/domain/todosync"
)

const validStatusMap = `{"open":"未開始","doing":"進行中","done":"已完成","cancelled":null}`

func input(t *testing.T, mutate func(*todosync.Input)) todosync.Input {
	t.Helper()
	base := todosync.Input{
		Name: "Notion 工作", Enabled: true, URL: "http://127.0.0.1:9/mcp", Token: "secret-abcd", CreateTool: "create_task",
		CreateArgs: decode(t, `{"name":"{{title}}","project":"{{param.project}}"}`), IDPath: "id", StatusMap: decode(t, validStatusMap),
		Params: decode(t, `[{"name":"project","label":"專案","description":"Notion 專案","required":true,"default":" MIR "}]`),
	}
	if mutate != nil {
		mutate(&base)
	}
	return base
}

// Feature: 連接器驗證
//
//	Scenario: 合法的連接器被整理後接受（名稱、網址去空白，預設值去空白，更新工具成對）（go-todo-sync: Connector and parameter parity）
//	  Given 帶參數定義與更新範本的連接器
//	  When 驗證
//	  Then 名稱與網址被整理、預設值為 MIR、更新工具與範本保留、token 原樣
func Test_Normalize_AcceptsAValidConnector(t *testing.T) {
	connector, err := todosync.Normalize(input(t, func(in *todosync.Input) {
		in.Name, in.URL = "  Notion 工作 ", " http://127.0.0.1:9/mcp "
		in.UpdateTool, in.UpdateArgs = text(" update_task "), decode(t, `{"task_id":"{{external_id}}","p":"{{param.project}}"}`)
	}))

	if err != nil || connector.Name != "Notion 工作" || connector.URL != "http://127.0.0.1:9/mcp" || connector.Token != "secret-abcd" ||
		connector.UpdateTool == nil || *connector.UpdateTool != "update_task" || len(connector.UpdateArgs) != 2 ||
		len(connector.Params) != 1 || connector.Params[0].Default == nil || *connector.Params[0].Default != "MIR" {
		t.Fatalf("connector %+v, err %v", connector, err)
	}
}

// Feature: 連接器驗證
//
//	Scenario: 不合格的連接器被拒絕，錯誤文字比照 Rust 版（go-todo-sync: Connector and parameter parity）
//	  Given 名稱太短或太長、網址不是 http(s)、沒有新增工具、未知佔位符、create 用 external_id、更新工具缺範本、範本缺工具、更新範本有未知佔位符、壞的狀態對應
//	  When 驗證
//	  Then 各自回對應的訊息
func Test_Normalize_RefusesInvalidConnectors_Table(t *testing.T) {
	tests := []struct {
		name    string
		mutate  func(*todosync.Input)
		wantErr string
	}{
		{name: "blank name", mutate: func(in *todosync.Input) { in.Name = "  " }, wantErr: "名稱需為 1 到 40 個字"},
		{name: "long name", mutate: func(in *todosync.Input) { in.Name = strings.Repeat("字", 41) }, wantErr: "名稱需為 1 到 40 個字"},
		{name: "ftp url", mutate: func(in *todosync.Input) { in.URL = "ftp://x" }, wantErr: "MCP 網址必須是 http 或 https"},
		{name: "no create tool", mutate: func(in *todosync.Input) { in.CreateTool = " " }, wantErr: "新增工具不可為空"},
		{name: "unknown placeholder", mutate: func(in *todosync.Input) { in.CreateArgs = decode(t, `{"name":"{{titel}}"}`) }, wantErr: "未知的佔位符 titel"},
		{name: "external id in create", mutate: func(in *todosync.Input) { in.CreateArgs = decode(t, `{"id":"{{external_id}}"}`) }, wantErr: "external_id"},
		{name: "create args not an object", mutate: func(in *todosync.Input) { in.CreateArgs = decode(t, `"x"`) }, wantErr: "參數範本必須是 JSON 物件"},
		{name: "undefined param", mutate: func(in *todosync.Input) {
			in.CreateArgs, in.Params = decode(t, `{"owner":"{{param.owner}}"}`), decode(t, `[]`)
		}, wantErr: "param.owner"},
		{name: "update tool without args", mutate: func(in *todosync.Input) { in.UpdateTool = text("u") }, wantErr: "有更新工具時必須提供更新參數範本"},
		{name: "update args without tool", mutate: func(in *todosync.Input) { in.UpdateArgs = decode(t, `{}`) }, wantErr: "未設定更新工具時不能有更新參數範本"},
		{name: "unknown placeholder in update", mutate: func(in *todosync.Input) {
			in.UpdateTool, in.UpdateArgs = text("u"), decode(t, `{"x":"{{nope}}"}`)
		}, wantErr: "未知的佔位符 nope"},
		{name: "status map", mutate: func(in *todosync.Input) { in.StatusMap = decode(t, `{"open":"a"}`) }, wantErr: "狀態對應缺少 doing"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			_, err := todosync.Normalize(input(t, testCase.mutate))

			var invalid *todosync.InvalidError
			if err == nil || !strings.Contains(err.Error(), testCase.wantErr) || !asInvalid(err, &invalid) {
				t.Fatalf("err = %v, want %q", err, testCase.wantErr)
			}
		})
	}
}

func asInvalid(err error, target **todosync.InvalidError) bool {
	invalid, isInvalid := err.(*todosync.InvalidError)
	if isInvalid {
		*target = invalid
	}
	return isInvalid
}

// Feature: 連接器參數定義
//
//	Scenario: 名稱、顯示名稱、說明、必填與預設值的規則（go-todo-sync: Connector and parameter parity）
//	  Given 各種壞的參數定義
//	  When 驗證
//	  Then 各自回對應的訊息；空陣列、10 個與空白預設值（視為沒有）通過
func Test_NormalizeParams_Table(t *testing.T) {
	param := func(name, label, description string, required any, defaultValue any) map[string]any {
		return map[string]any{"name": name, "label": label, "description": description, "required": required, "default": defaultValue}
	}
	many := make([]any, 11)
	for index := range many {
		many[index] = param("p"+string(rune('a'+index)), "x", "", false, nil)
	}
	tests := []struct {
		name    string
		value   any
		wantErr string
	}{
		{name: "empty", value: []any{}},
		{name: "blank default is none", value: []any{param("a", "A", "", false, "   ")}},
		{name: "not an array", value: map[string]any{}, wantErr: "參數定義必須是陣列"},
		{name: "too many", value: many, wantErr: "參數最多 10 個"},
		{name: "not an object", value: []any{"x"}, wantErr: "參數定義必須是物件"},
		{name: "missing name", value: []any{map[string]any{}}, wantErr: "參數名稱不正確"},
		{name: "bad name", value: []any{param("Project-ID", "x", "", false, nil)}, wantErr: "參數名稱格式不正確"},
		{name: "duplicate", value: []any{param("a", "A", "", false, nil), param("a", "B", "", false, nil)}, wantErr: "參數名稱重複"},
		{name: "blank label", value: []any{param("a", " ", "", false, nil)}, wantErr: "參數顯示名稱需為 1 到 40 個字"},
		{name: "label type", value: []any{map[string]any{"name": "a", "label": 1}}, wantErr: "參數顯示名稱不正確"},
		{name: "long description", value: []any{param("a", "A", strings.Repeat("字", 201), false, nil)}, wantErr: "參數說明最多 200 個字"},
		{name: "required type", value: []any{param("a", "A", "", "yes", nil)}, wantErr: "參數是否必填必須是布林值"},
		{name: "long default", value: []any{param("a", "A", "", false, strings.Repeat("字", 501))}, wantErr: "參數預設值最多 500 個字"},
		{name: "default type", value: []any{param("a", "A", "", false, 5)}, wantErr: "參數預設值必須是字串或 null"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			params, err := todosync.NormalizeParams(testCase.value)

			if testCase.wantErr == "" && err != nil {
				t.Fatalf("err = %v", err)
			}
			if testCase.wantErr != "" && (err == nil || err.Error() != testCase.wantErr) {
				t.Fatalf("err = %v, want %q", err, testCase.wantErr)
			}
			if testCase.name == "blank default is none" && (len(params) != 1 || params[0].Default != nil) {
				t.Fatalf("params = %+v", params)
			}
		})
	}
}

// Feature: 同步設定
//
//	Scenario: 間隔必須是 1 到 24 小時（go-todo-sync: Connector and parameter parity）
//	  Given 間隔 0、1、24、25
//	  When 驗證
//	  Then 只有 0 與 25 被拒絕
func Test_ValidateSettings_Interval(t *testing.T) {
	for hours, wantErr := range map[int64]bool{0: true, 1: false, 24: false, 25: true, -3: true} {
		err := todosync.ValidateSettings(todosync.Settings{IntervalHours: hours})
		if (err != nil) != wantErr {
			t.Errorf("interval %d: err = %v", hours, err)
		}
	}
}
