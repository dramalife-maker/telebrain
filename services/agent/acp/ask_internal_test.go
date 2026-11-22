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
//	  Then 路徑為 locations 與 file_path／path／Path 的聯集且不重複；指令取 command 或 CommandLine；非字串路徑、非陣列的 locations、含 .. 大括號 絕對路徑 磁碟代號的 glob 或檔名樣式不安全；Grep 有 output_mode 時 pattern 是 regex 不檢查
func Test_AccessOf(t *testing.T) {
	cases := []struct {
		name      string
		locations string
		rawInput  string
		paths     []string
		unsafe    bool
		command   string
	}{
		{name: "read", locations: `[{"path":"/p/a.ts","line":3}]`, rawInput: `{"file_path":"/p/a.ts"}`, paths: []string{"/p/a.ts"}},
		{name: "union", locations: `[{"path":"/p/a.ts"}]`, rawInput: `{"path":"/p/b","Path":"/p/c"}`, paths: []string{"/p/a.ts", "/p/b", "/p/c"}},
		{name: "none"},
		{name: "shell", rawInput: `{"command":"ls -la"}`, command: "ls -la"},
		{name: "agy command", rawInput: `{"CommandLine":"dir"}`, command: "dir"},
		{name: "path is not text", rawInput: `{"file_path":7}`, unsafe: true},
		{name: "locations is not a list", locations: `{"path":"/p"}`, unsafe: true},
		{name: "location without path", locations: `[{"line":3}]`, unsafe: true},
		{name: "glob climbs", rawInput: `{"path":"/p","glob":"../x/*"}`, paths: []string{"/p"}, unsafe: true},
		{name: "pattern is a root", rawInput: `{"path":"/p","pattern":"/etc/*"}`, paths: []string{"/p"}, unsafe: true},
		{name: "pattern with braces", rawInput: `{"path":"/p","pattern":"*.{ts,go}"}`, paths: []string{"/p"}, unsafe: true},
		{name: "pattern with a drive", rawInput: `{"path":"C:\\p","pattern":"D:\\x"}`, paths: []string{`C:\p`}, unsafe: true},
		{name: "regex with output mode", rawInput: `{"path":"/p","pattern":"../x|{a}","output_mode":"content"}`, paths: []string{"/p"}},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			access := accessOf(json.RawMessage(testCase.locations), json.RawMessage(testCase.rawInput))

			if !reflect.DeepEqual(access.paths, testCase.paths) || access.unsafe != testCase.unsafe || access.command != testCase.command {
				t.Fatalf("access = %+v", access)
			}
		})
	}
}
