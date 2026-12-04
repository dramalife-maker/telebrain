package acp

import (
	"encoding/json"
	"reflect"
	"testing"
)

// Feature: 權限詢問帶的路徑
//
//	Scenario: 從 locations 與 rawInput 取出路徑與指令，格式不對或 glob 能跳出路徑時標為不安全（go-inbox-advice-thread: Advice discussion parity）
//	  Given 各種 tool call 的 locations 與 rawInput
//	  When 讀取存取範圍
//	  Then 路徑為 locations 與 file_path／path／Path／notebook_path 的聯集且不重複；其他欄位（含巢狀）的值像路徑（含分隔符、~、..、磁碟代號）就不安全，不像路徑的欄位不影響；指令取 command 或 CommandLine；notebook_path 也是路徑；locations、rawInput 或路徑欄位讀不了時標為目標壞掉，其他不安全原因不算；非字串路徑、非陣列的 locations、含 .. 大括號 絕對路徑 磁碟代號的 glob 或檔名樣式不安全；Grep 有 output_mode 時 pattern 是 regex 不檢查；questions 是帶 question 與 options 的清單時標為向使用者提問
func Test_AccessOf(t *testing.T) {
	cases := []struct {
		name      string
		locations string
		rawInput  string
		paths     []string
		unsafe    bool
		command   string
		glob      string
		malformed bool
		asksUser  bool
	}{
		{name: "read", locations: `[{"path":"/p/a.ts","line":3}]`, rawInput: `{"file_path":"/p/a.ts"}`, paths: []string{"/p/a.ts"}},
		{name: "union", locations: `[{"path":"/p/a.ts"}]`, rawInput: `{"path":"/p/b","Path":"/p/c"}`, paths: []string{"/p/a.ts", "/p/b", "/p/c"}},
		{name: "none"},
		{name: "shell", rawInput: `{"command":"ls -la"}`, command: "ls -la"},
		{name: "agy command", rawInput: `{"CommandLine":"dir"}`, command: "dir"},
		{name: "path is not text", rawInput: `{"file_path":7}`, unsafe: true, malformed: true},
		{name: "raw input is not an object", rawInput: `[1]`, unsafe: true, malformed: true},
		{name: "notebook", rawInput: `{"notebook_path":"/p/a.ipynb"}`, paths: []string{"/p/a.ipynb"}},
		{name: "content that looks like a path", rawInput: `{"file_path":"/p/a.go","content":"see ../x"}`, paths: []string{"/p/a.go"}, unsafe: true},
		{name: "locations is not a list", locations: `{"path":"/p"}`, unsafe: true, malformed: true},
		{name: "location without path", locations: `[{"line":3}]`, unsafe: true, malformed: true},
		{name: "glob climbs", rawInput: `{"path":"/p","glob":"../x/*"}`, paths: []string{"/p"}, unsafe: true, glob: "../x/*"},
		{name: "pattern is a root", rawInput: `{"path":"/p","pattern":"/etc/*"}`, paths: []string{"/p"}, unsafe: true},
		{name: "pattern with braces", rawInput: `{"path":"/p","pattern":"*.{ts,go}"}`, paths: []string{"/p"}, unsafe: true},
		{name: "pattern with a drive", rawInput: `{"path":"C:\\p","pattern":"D:\\x"}`, paths: []string{`C:\p`}, unsafe: true},
		{name: "path in an unknown field", rawInput: `{"file_path":"/p/a.ts","target":"/etc/passwd"}`, paths: []string{"/p/a.ts"}, unsafe: true},
		{name: "climbing in an unknown field", rawInput: `{"file_path":"/p/a.ts","base":".."}`, paths: []string{"/p/a.ts"}, unsafe: true},
		{name: "drive in an unknown field", rawInput: `{"path":"/p","from":"C:"}`, paths: []string{"/p"}, unsafe: true},
		{name: "path in a nested field", rawInput: `{"file_path":"/p/a.ts","options":{"dirs":["src","../x"]}}`, paths: []string{"/p/a.ts"}, unsafe: true},
		{name: "home in an unknown field", rawInput: `{"path":"/p","where":"~/secrets"}`, paths: []string{"/p"}, unsafe: true},
		{name: "other fields that name no place", rawInput: `{"file_path":"/p/a.ts","offset":3,"limit":10,"type":"js","-i":true,"note":"hello"}`, paths: []string{"/p/a.ts"}},
		{name: "search with a file filter", rawInput: `{"path":"/p","glob":"*.go","pattern":"x","output_mode":"content"}`, paths: []string{"/p"}, glob: "*.go"},
		{name: "a file name pattern is not a filter", rawInput: `{"path":"/p","pattern":"*.go"}`, paths: []string{"/p"}},
		{name: "regex with output mode", rawInput: `{"path":"/p","pattern":"../x|{a}","output_mode":"content"}`, paths: []string{"/p"}},
		{name: "questions for the user", rawInput: `{"questions":[{"question":"A or B?","header":"h","options":[{"label":"A"}]}]}`, asksUser: true},
		{name: "questions of another shape", rawInput: `{"questions":["a"]}`},
		{name: "no question at all", rawInput: `{"questions":[]}`},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			access := accessOf(json.RawMessage(testCase.locations), json.RawMessage(testCase.rawInput))

			if !reflect.DeepEqual(access.paths, testCase.paths) || access.unsafe != testCase.unsafe || access.command != testCase.command || access.glob != testCase.glob || access.malformed != testCase.malformed || access.asksUser != testCase.asksUser {
				t.Fatalf("access = %+v", access)
			}
		})
	}
}

// Feature: 權限詢問帶的 MCP 伺服器
//
//	Scenario: claude-agent-acp 在 _meta 指名 MCP 伺服器時取出名稱，其他情況是空字串（schedule-management: Agent schedule triggers execute via the catalog agent）
//	  Given 帶伺服器、只帶工具名、沒有 _meta、形狀不符的 _meta
//	  When 讀取伺服器名稱
//	  Then 只有帶伺服器的得到名稱
func Test_MCPServerOf(t *testing.T) {
	for meta, want := range map[string]string{
		`{"claudeCode":{"toolName":"mcp__notion__search","mcpServer":{"name":"notion","source":"user"}}}`: "notion",
		`{"claudeCode":{"toolName":"ToolSearch"}}`:                                                        "",
		``:                         "",
		`{"claudeCode":"unknown"}`: "",
	} {
		if got := mcpServerOf(json.RawMessage(meta)); got != want {
			t.Errorf("mcpServerOf(%s) = %q, want %q", meta, got, want)
		}
	}
}
