package agent

import (
	"slices"
	"testing"

	domain "telebrain/domain/modelcatalog"
)

func model(id, label string) domain.CLIModel { return domain.CLIModel{ID: id, Label: label} }

// Feature: CLI 模型清單解析
//
//	Scenario: codex debug models 的 JSON 取 slug 與 display_name，略過 visibility 為 hide、沒有 slug 與重複的模型
//	  Given 含 list 與 hide 模型、缺 display_name、缺 slug、重複 slug 的輸出，以及不是 JSON、沒有 models 的輸出
//	  When 解析
//	  Then 只留可見且不重複的模型，缺的 label 取 slug；後兩者回錯誤
func Test_ParseCodexModels(t *testing.T) {
	output := `{"models":[
		{"slug":"gpt-hidden","display_name":"Hidden","visibility":"hide"},
		{"slug":"gpt-a","display_name":"GPT A","visibility":"list"},
		{"slug":"gpt-b","visibility":"list"},
		{"display_name":"no slug","visibility":"list"},
		{"slug":"gpt-a","display_name":"again","visibility":"list"},
		{"slug":"gpt-c","display_name":"GPT C"}]}`

	got, err := parseCodexModels(output)
	_, notJSON := parseCodexModels("Fetching models...")
	_, noList := parseCodexModels(`{"data":[]}`)
	empty, emptyErr := parseCodexModels(`{"models":[]}`)

	want := []domain.CLIModel{model("gpt-a", "GPT A"), model("gpt-b", "gpt-b"), model("gpt-c", "GPT C")}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("got %+v, err %v", got, err)
	}
	if notJSON == nil || noList == nil || emptyErr != nil || len(empty) != 0 {
		t.Fatalf("not json %v, no list %v, empty %v %v", notJSON, noList, empty, emptyErr)
	}
}

// Feature: CLI 模型清單解析
//
//	Scenario: agent --list-models 每行「id - label」，標頭、尾端提示與其他行被略過，目前模型的 (current, default) 標記不進 label，接受 CRLF
//	  Given 有標頭、空行、含標記的第一行、label 含「 - 」、無法切出 id 的行與尾端 Tip 的輸出
//	  When 解析
//	  Then 只有「id - label」的行成為模型；label 不含標記；label 內的「 - 」保留；空輸出沒有模型
func Test_ParseCursorModels(t *testing.T) {
	output := "Available models\r\n\r\nauto - Auto (current, default)\r\ngpt-5.2 - GPT-5.2\r\nclaude-x - Claude - Fast (default)\r\nnot a model line\r\nbare-id\r\n\r\nTip: use --model <id> (or /model <id>) to switch.\r\n"

	got, err := parseCursorModels(output)
	empty, emptyErr := parseCursorModels("")

	want := []domain.CLIModel{model("auto", "Auto"), model("gpt-5.2", "GPT-5.2"), model("claude-x", "Claude - Fast")}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("got %+v, err %v", got, err)
	}
	if emptyErr != nil || len(empty) != 0 {
		t.Fatalf("empty = %v %v", empty, emptyErr)
	}
}

// Feature: CLI 模型清單解析
//
//	Scenario: agy models 每行「id<TAB>label」，沒有 tab 的行（Fetching…）略過；有 tab 但 id 空或含空白時整批無法解讀
//	  Given 有 Fetching 行與四個模型的輸出、id 為空的行、id 含空白的行
//	  When 解析
//	  Then 四個模型依序；label 前後空白去掉、空 label 取 id；後兩者回錯誤
func Test_ParseAgyModels(t *testing.T) {
	output := "Fetching available models...\ngemini-high\tGemini (High)\r\ngemini-low\tGemini (Low)\ngemini-spaced\t  Spaced label  \ngemini-bare\t\n"

	got, err := parseAgyModels(output)
	_, emptyID := parseAgyModels("\tOnly label\n")
	_, spacedID := parseAgyModels("two words\tLabel\n")

	want := []domain.CLIModel{model("gemini-high", "Gemini (High)"), model("gemini-low", "Gemini (Low)"), model("gemini-spaced", "Spaced label"), model("gemini-bare", "gemini-bare")}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("got %+v, err %v", got, err)
	}
	if emptyID == nil || spacedID == nil {
		t.Fatalf("empty id %v, spaced id %v", emptyID, spacedID)
	}
}
