package todosync_test

import (
	"fmt"
	"strings"
	"testing"

	"telebrain/domain/todosync"
)

// Feature: AI 建議試抓選項
//
//	Scenario: Names judged for sampling
//
// spectra-scenario: todo-connector-params / Names judged for sampling
// spectra-scenario: todo-connector-params / Names judged for sampling / tool names
func Test_RemoteTool_ReadOnly_NamesWithoutAnnotations(t *testing.T) {
	cases := []struct {
		name string
		want bool
	}{
		{"list_projects", true},
		{"listProjects", true},
		{"get-teams", true},
		{"listings", false},
		{"getAndDelete", false},
		{"fetch_and_archive", false},
		{"list_sync_targets", false},
		{"sync_projects", false},
		{"list", true},
		{"GET", true},
		{"List_Projects", true},
		{"search.issues", true},
		{"searchIssues", true},
		{"find_x", true},
		{"query_x", true},
		{"fetch_x", true},
		{"getter", false},
		{"finder_x", false},
		{"get_user_and_reset_password", false},
		{"list_Delete_all", false},
		{"queryAndPurge", false},
		{"list-and-drop", false},
		{"list.put", false},
		{"fetchPost", false},
		{"create_task", false},
		{"", false},
	}
	for _, c := range cases {
		if got := (todosync.RemoteTool{Name: c.name}).ReadOnly(); got != c.want {
			t.Errorf("%q ReadOnly = %v, want %v", c.name, got, c.want)
		}
	}
}

// Feature: AI 建議試抓選項
//
//	Scenario: Explicit read-only hint wins
//
// spectra-scenario: todo-connector-params / Explicit read-only hint wins
func Test_RemoteTool_ReadOnly_Annotations(t *testing.T) {
	cases := []struct {
		tool todosync.RemoteTool
		want bool
	}{
		{todosync.RemoteTool{Name: "export_projects", ReadOnlyHint: true}, true},
		{todosync.RemoteTool{Name: "sync_projects", ReadOnlyHint: true}, true},
		{todosync.RemoteTool{Name: "export_projects"}, false},
		{todosync.RemoteTool{Name: "list_projects", DestructiveHint: new(true)}, false},
		{todosync.RemoteTool{Name: "list_projects", DestructiveHint: new(false)}, true},
		{todosync.RemoteTool{Name: "export_projects", DestructiveHint: new(false)}, false},
	}
	for _, c := range cases {
		if got := c.tool.ReadOnly(); got != c.want {
			t.Errorf("%+v ReadOnly = %v, want %v", c.tool, got, c.want)
		}
	}
}

// Feature: AI 建議試抓選項
//
//	Scenario: Shape carries no values
func Test_ResultShape_HasPathsTypesAndKeysButNoValues(t *testing.T) {
	result := todosync.ToolResult{Structured: map[string]any{"result": map[string]any{
		"items": []any{map[string]any{"key": "MIR", "title": "MIR 專案", "count": 3.0, "done": true}},
		"total": 1.0,
	}}}

	shape := todosync.ResultShape(result)

	for _, want := range []string{"result (object)", "result.items (array)", "result.items[].key (string)", "result.items[].title (string)", "result.items[].count (number)", "result.items[].done (boolean)", "result.total (number)"} {
		if !strings.Contains(shape, want) {
			t.Errorf("shape lacks %q:\n%s", want, shape)
		}
	}
	for _, value := range []string{"MIR", "專案"} {
		if strings.Contains(shape, value) {
			t.Errorf("shape holds the value %q:\n%s", value, shape)
		}
	}
}

// Feature: AI 建議試抓選項
//
//	Scenario: Shape carries no values
func Test_ResultShape_ReadsTheTextJSONWhenThereIsNoStructuredContent(t *testing.T) {
	shape := todosync.ResultShape(todosync.ToolResult{Content: `{"projects":[{"id":"1","name":"秘密"}]}`})

	if !strings.Contains(shape, "projects[].id (string)") || strings.Contains(shape, "秘密") {
		t.Fatalf("shape:\n%s", shape)
	}
}

// Feature: AI 建議試抓選項
//
//	Scenario: Shape carries no values
func Test_ResultShape_IsBoundedInDepthAndKeys(t *testing.T) {
	deep := map[string]any{"a": map[string]any{"b": map[string]any{"c": map[string]any{"d": "x"}}}}
	if shape := todosync.ResultShape(todosync.ToolResult{Structured: deep}); !strings.Contains(shape, "a.b.c (object)") || strings.Contains(shape, "a.b.c.d") {
		t.Fatalf("depth is not bounded:\n%s", shape)
	}

	wide := map[string]any{}
	for index := range 80 {
		wide[fmt.Sprintf("key%02d", index)] = "v"
	}
	if lines := strings.Count(todosync.ResultShape(todosync.ToolResult{Structured: wide}), "\n") + 1; lines != 50 {
		t.Fatalf("%d lines for 80 keys, want 50", lines)
	}
}

// Feature: AI 建議試抓選項
//
//	Scenario: Shape carries no values
func Test_ResultShape_IsEmptyWithoutAnObject(t *testing.T) {
	for _, result := range []todosync.ToolResult{{}, {Content: "plain text"}, {Structured: []any{1.0}}} {
		if shape := todosync.ResultShape(result); shape != "" {
			t.Errorf("%+v gives %q", result, shape)
		}
	}
}

// Feature: AI 建議試抓選項
//
//	Scenario: Shape carries no values
func Test_BuildOptionsPathsPrompt_HoldsTheShapeInsideAnUntrustedBlock(t *testing.T) {
	prompt := todosync.BuildOptionsPathsPrompt(todosync.Param{Name: "project", Label: "專案"}, "list_projects", "result (object)\nresult.items (array)")

	for _, want := range []string{"result.items (array)", "list_projects", "project", "<UNTRUSTED_RESULT_SHAPE>", "</UNTRUSTED_RESULT_SHAPE>", "list_path", "value_path", "label_path"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("prompt lacks %q:\n%s", want, prompt)
		}
	}
}

// Feature: AI 建議試抓選項
//
//	Scenario: Paths come from the real result
func Test_ParseOptionsPaths(t *testing.T) {
	cases := []struct {
		name   string
		answer string
		want   [3]string
		fails  bool
	}{
		{"plain", `{"list_path":"result.items","value_path":"key","label_path":"title"}`, [3]string{"result.items", "key", "title"}, false},
		{"fenced and chatty", "好的\n```json\n{\"list_path\":\"a\",\"value_path\":\"b\",\"label_path\":\"c\"}\n```", [3]string{"a", "b", "c"}, false},
		{"padded", `{"list_path":" a ","value_path":"b","label_path":"c"}`, [3]string{"a", "b", "c"}, false},
		{"missing key", `{"list_path":"a","value_path":"b"}`, [3]string{}, true},
		{"empty path", `{"list_path":"","value_path":"b","label_path":"c"}`, [3]string{}, true},
		{"empty segment", `{"list_path":"a..b","value_path":"b","label_path":"c"}`, [3]string{}, true},
		{"not text", `{"list_path":1,"value_path":"b","label_path":"c"}`, [3]string{}, true},
		{"extra key", `{"list_path":"a","value_path":"b","label_path":"c","tool":"x"}`, [3]string{}, true},
		{"no object", `沒有答案`, [3]string{}, true},
	}
	for _, c := range cases {
		list, value, label, err := todosync.ParseOptionsPaths(c.answer)
		if (err != nil) != c.fails || [3]string{list, value, label} != c.want {
			t.Errorf("%s: got %q %q %q, err %v", c.name, list, value, label, err)
		}
	}
}
