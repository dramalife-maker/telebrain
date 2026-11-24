package agentscript

import (
	"path/filepath"
	"reflect"
	"testing"
)

// Feature: 假 agent 腳本
//
//	Scenario: 依 prompt 選規則
//	  Given 依序排列的規則，空 Match 代表全部
//	  When 呼叫 SelectRule
//	  Then 回傳第一條 Match 為 prompt 子字串的規則，無則 nil
func Test_SelectRule_PicksFirstMatch_Table(t *testing.T) {
	script := Script{Rules: []Rule{
		{Match: "ping", Actions: []Action{{Reply: "first"}}},
		{Match: "pi", Actions: []Action{{Reply: "second"}}},
		{Match: "", Actions: []Action{{Reply: "fallback"}}},
	}}
	tests := []struct {
		name      string
		prompt    string
		wantReply string
	}{
		{name: "first rule wins over later matches", prompt: "ping", wantReply: "first"},
		{name: "later rule matches when earlier does not", prompt: "pick", wantReply: "second"},
		{name: "empty match is the fallback", prompt: "other", wantReply: "fallback"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			rule := script.SelectRule(testCase.prompt)
			if rule == nil || rule.Actions[0].Reply != testCase.wantReply {
				t.Fatalf("SelectRule(%q) = %+v, want reply %q", testCase.prompt, rule, testCase.wantReply)
			}
		})
	}
	if rule := (Script{Rules: []Rule{{Match: "x"}}}).SelectRule("y"); rule != nil {
		t.Fatalf("SelectRule without a match = %+v, want nil", rule)
	}
}

// Feature: 假 agent 紀錄
//
//	Scenario: 寫入後讀回
//	  Given 空的紀錄路徑
//	  When 依序 AppendLog 兩筆
//	  Then ReadLog 依序回傳；檔案不存在時回傳空
func Test_ReadLog_ReturnsAppendedEntries_InOrder(t *testing.T) {
	path := filepath.Join(t.TempDir(), "log.jsonl")
	if entries, err := ReadLog(path); err != nil || len(entries) != 0 {
		t.Fatalf("ReadLog on a missing file = %v, %v", entries, err)
	}
	want := []LogEntry{
		{Kind: KindPrompt, Session: "s1", Text: "ping"},
		{Kind: KindToolResult, Session: "s1", Tool: "send_message", Text: "ok", IsError: true},
	}
	for _, entry := range want {
		if err := AppendLog(path, entry); err != nil {
			t.Fatalf("AppendLog: %v", err)
		}
	}

	got, err := ReadLog(path)
	if err != nil {
		t.Fatalf("ReadLog: %v", err)
	}
	for index := range got {
		if got[index].AtNanos == 0 {
			t.Fatalf("entry %d has no time", index)
		}
		got[index].AtNanos = 0
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("entries = %+v, want %+v", got, want)
	}
}

// Feature: 假 agent 腳本
//
//	Scenario: 腳本檔不存在
//	  Given 不存在的路徑
//	  When 呼叫 ReadScript
//	  Then 回傳空腳本且無錯誤
func Test_ReadScript_ReturnsEmptyScript_MissingFile(t *testing.T) {
	script, err := ReadScript(filepath.Join(t.TempDir(), "missing.json"))
	if err != nil || len(script.Rules) != 0 {
		t.Fatalf("ReadScript = %+v, %v", script, err)
	}
}
