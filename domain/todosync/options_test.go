package todosync_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"telebrain/domain/todosync"
)

const validSource = `{"tool":"list_projects","args":{"archived":false},"list_path":"projects","value_path":"id","label_path":"name"}`

func paramsWith(t *testing.T, source string) any {
	t.Helper()
	return decode(t, `[{"name":"project","label":"專案","description":"","required":false,"default":null,"options_source":`+source+`}]`)
}

// Feature: 參數選項來源
//
//	Scenario: 合法的 options_source 被保留，編碼再解碼不丟欄位
func Test_NormalizeParams_KeepsAValidOptionsSource(t *testing.T) {
	params, err := todosync.NormalizeParams(paramsWith(t, validSource))
	if err != nil || len(params) != 1 || params[0].OptionsSource == nil {
		t.Fatalf("params %+v, err %v", params, err)
	}
	want := todosync.OptionsSource{Tool: "list_projects", Args: map[string]any{"archived": false}, ListPath: "projects", ValuePath: "id", LabelPath: "name"}
	got := *params[0].OptionsSource
	if got.Tool != want.Tool || got.ListPath != want.ListPath || got.ValuePath != want.ValuePath || got.LabelPath != want.LabelPath || got.Args["archived"] != false {
		t.Fatalf("source %+v", got)
	}
	encoded, err := json.Marshal(params)
	if err != nil {
		t.Fatal(err)
	}
	var decoded []todosync.Param
	if err := json.Unmarshal(encoded, &decoded); err != nil || decoded[0].OptionsSource == nil || todosync.SourceHash(*decoded[0].OptionsSource) != todosync.SourceHash(got) {
		t.Fatalf("round trip %s -> %+v, err %v", encoded, decoded, err)
	}
}

func Test_NormalizeParams_OmitsAMissingOptionsSource(t *testing.T) {
	params, err := todosync.NormalizeParams(decode(t, `[{"name":"project","label":"專案","description":"","required":false,"default":null}]`))
	if err != nil || params[0].OptionsSource != nil {
		t.Fatalf("params %+v, err %v", params, err)
	}
	encoded, _ := json.Marshal(params)
	if strings.Contains(string(encoded), "options_source") {
		t.Fatalf("encoded %s", encoded)
	}
}

func Test_NormalizeParams_MissingArgsBecomeAnEmptyObject(t *testing.T) {
	params, err := todosync.NormalizeParams(paramsWith(t, `{"tool":"t","list_path":"a","value_path":"b","label_path":"c"}`))
	if err != nil || params[0].OptionsSource.Args == nil || len(params[0].OptionsSource.Args) != 0 {
		t.Fatalf("params %+v, err %v", params, err)
	}
}

func Test_NormalizeParams_RefusesInvalidOptionsSources(t *testing.T) {
	tests := []struct {
		name, source string
	}{
		{"not an object", `"list_projects"`},
		{"blank tool", `{"tool":" ","args":{},"list_path":"a","value_path":"b","label_path":"c"}`},
		{"tool not text", `{"tool":3,"args":{},"list_path":"a","value_path":"b","label_path":"c"}`},
		{"long tool", `{"tool":"` + strings.Repeat("t", 101) + `","args":{},"list_path":"a","value_path":"b","label_path":"c"}`},
		{"args not an object", `{"tool":"t","args":[],"list_path":"a","value_path":"b","label_path":"c"}`},
		{"placeholder in a value", `{"tool":"t","args":{"q":"{{title}}"},"list_path":"a","value_path":"b","label_path":"c"}`},
		{"placeholder nested", `{"tool":"t","args":{"q":{"r":["x","{{param.p}}"]}},"list_path":"a","value_path":"b","label_path":"c"}`},
		{"placeholder in a key", `{"tool":"t","args":{"{{x}}":1},"list_path":"a","value_path":"b","label_path":"c"}`},
		{"missing list path", `{"tool":"t","args":{},"value_path":"b","label_path":"c"}`},
		{"blank value path", `{"tool":"t","args":{},"list_path":"a","value_path":" ","label_path":"c"}`},
		{"empty segment", `{"tool":"t","args":{},"list_path":"a..b","value_path":"b","label_path":"c"}`},
		{"trailing dot", `{"tool":"t","args":{},"list_path":"a","value_path":"b.","label_path":"c"}`},
		{"label path not text", `{"tool":"t","args":{},"list_path":"a","value_path":"b","label_path":5}`},
		{"long path", `{"tool":"t","args":{},"list_path":"a","value_path":"` + strings.Repeat("p", 201) + `","label_path":"c"}`},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := todosync.NormalizeParams(paramsWith(t, test.source))
			var refused *todosync.InvalidError
			if err == nil || !asInvalid(err, &refused) || !strings.Contains(refused.Message, "選項來源") {
				t.Fatalf("err %v", err)
			}
		})
	}
}

func Test_SourceHash_ChangesWithEveryFieldAndIgnoresKeyOrder(t *testing.T) {
	base := todosync.OptionsSource{Tool: "t", Args: map[string]any{"a": 1.0, "b": "x"}, ListPath: "l", ValuePath: "v", LabelPath: "n"}
	same := base
	same.Args = map[string]any{"b": "x", "a": json.Number("1")}
	if todosync.SourceHash(base) != todosync.SourceHash(same) {
		t.Fatal("equal sources hash differently")
	}
	seen := map[string]string{todosync.SourceHash(base): "base"}
	for name, change := range map[string]func(*todosync.OptionsSource){
		"tool":  func(s *todosync.OptionsSource) { s.Tool = "u" },
		"args":  func(s *todosync.OptionsSource) { s.Args = map[string]any{"a": 2.0} },
		"list":  func(s *todosync.OptionsSource) { s.ListPath = "m" },
		"value": func(s *todosync.OptionsSource) { s.ValuePath = "w" },
		"label": func(s *todosync.OptionsSource) { s.LabelPath = "o" },
	} {
		changed := base
		change(&changed)
		hash := todosync.SourceHash(changed)
		if previous, duplicate := seen[hash]; duplicate {
			t.Fatalf("%s hashes like %s", name, previous)
		}
		seen[hash] = name
	}
}

var projectSource = todosync.OptionsSource{Tool: "list_projects", ListPath: "projects", ValuePath: "id", LabelPath: "name"}

func Test_ParseOptions_ReadsStructuredContent(t *testing.T) {
	result := todosync.ToolResult{Structured: decode(t, `{"projects":[{"id":"p-1","name":"Alpha"},{"id":2,"name":"Beta"}]}`)}
	options, err := todosync.ParseOptions(projectSource, result)
	if err != nil || len(options) != 2 || options[0] != (todosync.Option{Value: "p-1", Label: "Alpha"}) || options[1] != (todosync.Option{Value: "2", Label: "Beta"}) {
		t.Fatalf("options %+v, err %v", options, err)
	}
}

func Test_ParseOptions_ReadsTheFullContentTextWhenThereIsNoStructuredContent(t *testing.T) {
	var body strings.Builder
	body.WriteString(`{"projects":[`)
	for index := range 100 {
		if index > 0 {
			body.WriteString(",")
		}
		fmt.Fprintf(&body, `{"id":"project-%03d","name":"專案 %d"}`, index, index)
	}
	body.WriteString(`]}`)
	options, err := todosync.ParseOptions(projectSource, todosync.ToolResult{Text: body.String()[:todosync.ResultTextLimit], Content: body.String()})
	if err != nil || len(options) != 100 || options[99].Value != "project-099" {
		t.Fatalf("%d options, err %v", len(options), err)
	}
}

func Test_ParseOptions_ListMayBeTheWholeResultAtAnIndexPath(t *testing.T) {
	source := todosync.OptionsSource{Tool: "t", ListPath: "0.items", ValuePath: "k", LabelPath: "k"}
	options, err := todosync.ParseOptions(source, todosync.ToolResult{Structured: decode(t, `[{"items":[{"k":"x"}]}]`)})
	if err != nil || len(options) != 1 || options[0] != (todosync.Option{Value: "x", Label: "x"}) {
		t.Fatalf("options %+v, err %v", options, err)
	}
}

func Test_ParseOptions_Rules(t *testing.T) {
	items := func(count int) string {
		parts := make([]string, count)
		for index := range parts {
			parts[index] = fmt.Sprintf(`{"id":"p%d","name":"n%d"}`, index, index)
		}
		return `{"projects":[` + strings.Join(parts, ",") + `]}`
	}
	tests := []struct {
		name    string
		body    string
		want    []todosync.Option
		wantErr string
	}{
		{name: "200 items", body: items(200), want: nil},
		{name: "201 items", body: items(201), wantErr: "200"},
		{name: "empty list", body: `{"projects":[]}`, want: []todosync.Option{}},
		{name: "blank value", body: `{"projects":[{"id":"a","name":"A"},{"id":"  ","name":"B"}]}`, wantErr: "第 2 筆"},
		{name: "missing value", body: `{"projects":[{"name":"A"}]}`, wantErr: "第 1 筆"},
		{name: "value of 500", body: `{"projects":[{"id":"` + strings.Repeat("v", 500) + `","name":"A"}]}`, want: []todosync.Option{{Value: strings.Repeat("v", 500), Label: "A"}}},
		{name: "value of 501", body: `{"projects":[{"id":"` + strings.Repeat("v", 501) + `","name":"A"}]}`, wantErr: "500"},
		{name: "label cut to 100", body: `{"projects":[{"id":"a","name":"` + strings.Repeat("字", 101) + `"}]}`, want: []todosync.Option{{Value: "a", Label: strings.Repeat("字", 100)}}},
		{name: "blank label uses the value", body: `{"projects":[{"id":"a","name":" "},{"id":"b"}]}`, want: []todosync.Option{{Value: "a", Label: "a"}, {Value: "b", Label: "b"}}},
		{name: "duplicate keeps the first", body: `{"projects":[{"id":"a","name":"first"},{"id":"b","name":"B"},{"id":"a","name":"second"}]}`, want: []todosync.Option{{Value: "a", Label: "first"}, {Value: "b", Label: "B"}}},
		{name: "value is trimmed", body: `{"projects":[{"id":" a ","name":"A"}]}`, want: []todosync.Option{{Value: "a", Label: "A"}}},
		{name: "control characters and line separators become single spaces", body: `{"projects":[{"id":"a\nb\u0000c","name":"A\r\n\tB  C   D"}]}`, want: []todosync.Option{{Value: "a b c", Label: "A B C D"}}},
		{name: "value of control characters only", body: `{"projects":[{"id":"\n\t\u0000","name":"A"}]}`, wantErr: "第 1 筆"},
		{name: "label of control characters only uses the value", body: `{"projects":[{"id":"a","name":"\n "}]}`, want: []todosync.Option{{Value: "a", Label: "a"}}},
		{name: "duplicate after cleaning keeps the first", body: `{"projects":[{"id":"a b","name":"first"},{"id":"a\nb","name":"second"}]}`, want: []todosync.Option{{Value: "a b", Label: "first"}}},
		{name: "no list", body: `{"other":[]}`, wantErr: "找不到清單"},
		{name: "list is an object", body: `{"projects":{}}`, wantErr: "找不到清單"},
		{name: "not json", body: `not json`, wantErr: "不是 JSON"},
		{name: "item is not an object", body: `{"projects":["a"]}`, wantErr: "第 1 筆"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			options, err := todosync.ParseOptions(projectSource, todosync.ToolResult{Content: test.body})
			if test.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), test.wantErr) || options != nil {
					t.Fatalf("options %v, err %v", options, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if test.name == "200 items" {
				if len(options) != 200 {
					t.Fatalf("%d options", len(options))
				}
				return
			}
			if len(options) != len(test.want) {
				t.Fatalf("options %+v", options)
			}
			for index := range options {
				if options[index] != test.want[index] {
					t.Fatalf("options %+v", options)
				}
			}
		})
	}
}

// Feature: 抓選項錯誤指出清單在哪裡
//
//	Scenario: 清單路徑錯時，錯誤列出回傳裡實際有清單的路徑，不含任何值（todo-connector-params: Error names the real list）
//	  Given list_path 為 projects，但工具回 {"data":{"items":[{"id":"1"}]}}
//	  When 解析選項
//	  Then 錯誤是「選項來源的回傳在 projects 找不到清單；回傳裡的清單在：data.items」，不含「1」之外的任何值
//
// spectra-scenario: todo-connector-params / Error names the real list
func Test_ParseOptions_ErrorNamesTheRealList(t *testing.T) {
	_, err := todosync.ParseOptions(projectSource, todosync.ToolResult{Structured: decode(t, `{"data":{"items":[{"id":"secret-value-1"}]}}`)})

	want := "選項來源的回傳在 projects 找不到清單；回傳裡的清單在：data.items"
	if err == nil || err.Error() != want || strings.Contains(err.Error(), "secret-value-1") {
		t.Fatalf("err %v", err)
	}
}

// Feature: 抓選項錯誤指出清單在哪裡
//
//	Scenario: 結構化內容裡沒有清單時改讀文字 JSON（todo-connector-params: Text JSON is read when structured content lacks the list）
//	  Given 結構化內容是 {"ok":true}，文字是 {"projects":[{"id":"1","name":"A"}]}
//	  When 以 list_path projects 解析
//	  Then 得到一個選項 1 顯示 A；結構化內容有清單時以結構化為準
//
// spectra-scenario: todo-connector-params / Text JSON is read when structured content lacks the list
func Test_ParseOptions_ReadsTheTextWhenStructuredContentLacksTheList(t *testing.T) {
	structuredOnly := todosync.ToolResult{Structured: decode(t, `{"ok":true}`), Content: `{"projects":[{"id":"1","name":"A"}]}`}
	both := todosync.ToolResult{Structured: decode(t, `{"projects":[{"id":"s","name":"S"}]}`), Content: `{"projects":[{"id":"t","name":"T"}]}`}

	fromText, textErr := todosync.ParseOptions(projectSource, structuredOnly)
	fromStructured, structuredErr := todosync.ParseOptions(projectSource, both)

	if textErr != nil || len(fromText) != 1 || fromText[0] != (todosync.Option{Value: "1", Label: "A"}) {
		t.Fatalf("text %+v (%v)", fromText, textErr)
	}
	if structuredErr != nil || len(fromStructured) != 1 || fromStructured[0].Value != "s" {
		t.Fatalf("structured %+v (%v)", fromStructured, structuredErr)
	}
}

// Feature: 抓選項錯誤指出清單在哪裡
//
//	Scenario: 沒有清單就說沒有；最多列 5 個、最深 3 層、淺的先列；陣列根與含點的鍵不列（todo-connector-params: Options fetch errors show where lists are）
//	  Given 回傳 {"a":1}、七個頂層清單、清單在四層深的位置、陣列根
//	  When 解析選項
//	  Then 依序得到「回傳裡沒有清單」、前五個依鍵排序的路徑、不列四層深的路徑、陣列根與含點的鍵都沒有清單
func Test_ParseOptions_ListPathsInTheError(t *testing.T) {
	tests := []struct {
		name string
		body string
		want string
	}{
		{"no list", `{"a":1}`, "；回傳裡沒有清單"},
		{"at most five, by key", `{"g":[],"f":[],"e":[],"d":[],"c":[],"b":[],"a":[]}`, "；回傳裡的清單在：a、b、c、d、e"},
		{"shallow first", `{"x":{"deep":[]},"z":[]}`, "；回傳裡的清單在：z、x.deep"},
		{"three levels", `{"a":{"b":{"c":[]}}}`, "；回傳裡的清單在：a.b.c"},
		{"four levels are not listed", `{"a":{"b":{"c":{"d":[]}}}}`, "；回傳裡沒有清單"},
		{"array root", `[{"items":[]}]`, "；回傳裡沒有清單"},
		{"key with a dot", `{"a.b":[]}`, "；回傳裡沒有清單"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := todosync.ParseOptions(projectSource, todosync.ToolResult{Content: test.body})

			want := "選項來源的回傳在 projects 找不到清單" + test.want
			if err == nil || err.Error() != want {
				t.Fatalf("err %v, want %s", err, want)
			}
		})
	}
}

// Feature: 抓選項失敗的日誌
//
//	Scenario: 工具回報錯誤與一般錯誤的日誌文字：前者不帶外部回的文字，後者遮蔽 token（todo-connector-params: Options fetch errors show where lists are）
//	  Given 一個 ToolError（文字含 token 與內容）與一個含 token 的一般錯誤
//	  When 取日誌文字
//	  Then 前者只有「外部工具回傳錯誤」；後者不含 token
func Test_OptionsLogText(t *testing.T) {
	reported := &todosync.ToolError{Text: "denied secret-abcd, rows: 張三"}
	plain := errors.New("401 for secret-abcd")

	if got := todosync.OptionsLogText(reported, "secret-abcd"); got != "外部工具回傳錯誤" {
		t.Fatalf("reported %q", got)
	}
	if got := todosync.OptionsLogText(plain, "secret-abcd"); strings.Contains(got, "secret-abcd") || !strings.Contains(got, "401") {
		t.Fatalf("plain %q", got)
	}
}
