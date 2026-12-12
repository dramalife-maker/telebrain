package mcp

import (
	"strings"
	"testing"

	"telebrain/domain/todo"
)

func pointerTo[T any](value T) *T { return &value }

// Feature: MCP 待辦確認卡
//
//	Scenario: 轉義 Rich Markdown 控制字元（go-todos-mcp-events: MCP todo tools parity）
//	  Given 含 Markdown 符號的文字
//	  When 呼叫 escapeRichMarkdown
//	  Then 每個控制字元前加反斜線，其他字元不變
func Test_EscapeRichMarkdown_EscapesControlCharacters_Table(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{name: "emphasis and underscore", input: "*急* 報價_v2", want: `\*急\* 報價\_v2`},
		{name: "every control character", input: "\\*_~`|[]()<>#", want: "\\\\\\*\\_\\~\\`\\|\\[\\]\\(\\)\\<\\>\\#"},
		{name: "plain text", input: "買牛奶 2026-12-01", want: "買牛奶 2026-12-01"},
		{name: "empty", input: "", want: ""},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			if got := escapeRichMarkdown(testCase.input); got != testCase.want {
				t.Fatalf("escapeRichMarkdown(%q) = %q, want %q", testCase.input, got, testCase.want)
			}
		})
	}
}

// Feature: MCP 待辦確認卡
//
//	Scenario: 空欄位全部省略（go-todos-mcp-events: MCP todo tools parity）
//	  Given 只有標題與狀態的待辦
//	  When 建立新增確認卡
//	  Then 卡片只有標題行、狀態行與回覆指示
func Test_BuildCard_OmitsEmptyFields(t *testing.T) {
	card := buildCard(actionAdd, "", todo.Todo{ID: 1, Title: "純待辦", Status: todo.StatusOpen}, nil)

	want := strings.Join([]string{"✅ 已新增待辦 T-1", "純待辦", "狀態：未開始", cardRelayInstruction}, "\n")
	if card != want {
		t.Fatalf("card:\n%s\nwant:\n%s", card, want)
	}
}

// Feature: MCP 待辦確認卡
//
//	Scenario: 各動作的圖示、文字與狀態標籤（go-todos-mcp-events: MCP todo tools parity）
//	  Given 五種動作與對應狀態
//	  When 建立確認卡
//	  Then 第一行與狀態行符合 Rust 版
//
// spectra-scenario: entity-id-prefix / Reply card heading
func Test_BuildCard_ActionHeaders_Table(t *testing.T) {
	tests := []struct {
		name   string
		action cardAction
		status string
		want   string
	}{
		{name: "add", action: actionAdd, status: todo.StatusOpen, want: "✅ 已新增待辦 T-7\n標題\n狀態：未開始"},
		{name: "update", action: actionUpdate, status: todo.StatusOpen, want: "✏️ 已更新待辦 T-7\n標題\n狀態：未開始"},
		{name: "start", action: actionStart, status: todo.StatusDoing, want: "▶️ 已開始待辦 T-7\n標題\n狀態：進行中"},
		{name: "complete", action: actionComplete, status: todo.StatusDone, want: "✔️ 已完成待辦 T-7\n標題\n狀態：已完成"},
		{name: "cancel", action: actionCancel, status: todo.StatusCancelled, want: "✖️ 已取消待辦 T-7\n標題\n狀態：已取消"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			card := buildCard(testCase.action, "", todo.Todo{ID: 7, Title: "標題", Status: testCase.status}, nil)

			if !strings.HasPrefix(card, testCase.want) || !strings.HasSuffix(card, cardRelayInstruction) {
				t.Fatalf("card:\n%s", card)
			}
		})
	}
}

// Feature: MCP 待辦確認卡
//
//	Scenario: 狀態行帶類型、開始與期限（go-todos-mcp-events: MCP todo tools parity）
//	  Given 有類型、開始與期限的待辦，標題為空而內文有字
//	  When 建立確認卡
//	  Then 標題行用內文、狀態行以「｜」串接並轉義標題
func Test_BuildCard_StatusLineSegments(t *testing.T) {
	row := todo.Todo{
		ID: 2, Title: " ", Content: "*內文*", Status: todo.StatusDoing,
		TypeName: pointerTo("工作"), StartAt: whenOf("2026-12-01 09:00"), DueAt: whenOf("2026-12-02"),
	}

	card := buildCard(actionStart, "", row, nil)

	want := "▶️ 已開始待辦 T-2\n\\*內文\\*\n狀態：進行中｜類型：工作｜開始：2026-12-01 09:00｜期限：2026-12-02\n" + cardRelayInstruction
	if card != want {
		t.Fatalf("card:\n%s\nwant:\n%s", card, want)
	}
}

// Feature: MCP 待辦確認卡
//
//	Scenario: 連接器參數行與缺少參數警告（go-todos-mcp-events: MCP todo tools parity）
//	  Given 連接器有必填無預設、選填、必填有預設三個參數
//	  When 待辦尚未填參數，再補上兩個參數
//	  Then 先出現缺少參數警告而沒有參數行；補齊後只有參數行且值被轉義
func Test_BuildCard_ConnectorParams(t *testing.T) {
	connector := &todo.Connector{ID: 1, Name: "TestConn", Params: []todo.ConnectorParam{
		{Name: "assignee", Label: "指派人", Required: true},
		{Name: "priority", Label: "優先級"},
		{Name: "project", Label: "專案", Required: true, Default: pointerTo("預設專案")},
	}}
	missing := buildCard(actionAdd, "", todo.Todo{ID: 1, Title: "報價單", Status: todo.StatusOpen}, connector)
	filled := buildCard(actionUpdate, "", todo.Todo{
		ID: 1, Title: "報價單", Status: todo.StatusOpen, Params: pointerTo(`{"assignee":"小_明","priority":"高"}`),
	}, connector)

	if !strings.Contains(missing, "⚠️ 缺少參數：指派人（補上後才會同步）") {
		t.Fatalf("missing card:\n%s", missing)
	}
	for _, line := range strings.Split(missing, "\n") {
		if strings.HasPrefix(line, "參數：") {
			t.Fatalf("parameter line without stored parameters:\n%s", missing)
		}
	}
	if !strings.Contains(filled, "\n參數：指派人 小\\_明、優先級 高\n") || strings.Contains(filled, "缺少參數") {
		t.Fatalf("filled card:\n%s", filled)
	}
}
