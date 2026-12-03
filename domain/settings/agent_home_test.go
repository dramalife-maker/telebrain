package settings

import (
	"maps"
	"os"
	"path/filepath"
	"testing"
)

func int64Pointer(value int64) *int64 { return &value }

func textPointer(value string) *string { return &value }

// Feature: agent 的家
//
//	Scenario: 自訂家去頭尾空白後須是已存在的絕對路徑資料夾（agent-home: Agents have a stable id and a home）
//	  Given 一個 agent 的各種 home_dir 與它原本儲存的家
//	  When 檢查要儲存的設定
//	  Then 不存在、相對、是檔案、網路路徑回欄位 agents.crm.home_dir；存在的資料夾、空白、沒帶、與原本相同的值通過
//
// spectra-scenario: agent-home / Missing folder refused
func Test_Config_ValidateForSave_AgentHome(t *testing.T) {
	folder := t.TempDir()
	file := filepath.Join(folder, "note.txt")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	gone := filepath.Join(folder, "gone")
	cases := map[string]struct {
		home      *string
		stored    string
		isRefused bool
	}{
		"not carried":          {home: nil},
		"default":              {home: textPointer("  ")},
		"existing folder":      {home: textPointer("  " + folder + "  ")},
		"missing folder":       {home: textPointer(gone), isRefused: true},
		"relative":             {home: textPointer(`work\crm`), isRefused: true},
		"a file":               {home: textPointer(file), isRefused: true},
		"network path":         {home: textPointer(`\\server\share`), isRefused: true},
		"unchanged and gone":   {home: textPointer(gone), stored: gone},
		"changed to a missing": {home: textPointer(gone), stored: folder, isRefused: true},
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			config := NewFirstRunConfig()
			config.Agents = map[string]AgentConfig{"crm": {ID: int64Pointer(3), ProviderID: 1, Enabled: true, HomeDir: test.home}}
			stored := map[string]AgentConfig{"crm": {ID: int64Pointer(3), HomeDir: &test.stored}}

			errors := config.ValidateForSave(SaveOptions{StoredAgents: stored})

			isRefused := false
			for _, failure := range errors {
				isRefused = isRefused || failure.Field == "agents.crm.home_dir"
			}
			if isRefused != test.isRefused {
				t.Fatalf("refused %v, errors %+v", isRefused, errors)
			}
		})
	}
}

// Feature: agent 的身分
//
//	Scenario: 以編號比對，沒帶編號的以名稱比對，編號 0 是新 agent（go-session-storage: Saving settings preserves unchanged agents）
//	  Given 已儲存編號 1 的 a、2 的 b、3 的 c
//	  When 比對：改名的 1、沒帶編號的 b、編號 0 的 c、查無編號 9 的 d
//	  Then 只有改名的對到 a、b 對到 b；c 與 d 是新的
func Test_MatchAgents(t *testing.T) {
	stored := map[string]AgentConfig{"a": {ID: int64Pointer(1)}, "b": {ID: int64Pointer(2)}, "c": {ID: int64Pointer(3)}}
	next := map[string]AgentConfig{"renamed": {ID: int64Pointer(1)}, "b": {}, "c": {ID: int64Pointer(0)}, "d": {ID: int64Pointer(9)}}

	matched := MatchAgents(stored, next)

	if !maps.Equal(matched, map[string]string{"renamed": "a", "b": "b"}) {
		t.Fatalf("matched %v", matched)
	}
}

// Feature: agent 的身分
//
//	Scenario: 大腦 agent 仍寫舊名稱時跟著改名；指向現存名稱時不動（go-session-storage: Saving settings preserves unchanged agents）
//	  Given 已儲存編號 7 的 test，大腦 agent 是 test
//	  When 要儲存的設定把 7 改名為 測試助手；另一例同時新增一個叫 test 的 agent
//	  Then 前者大腦 agent 變 測試助手；後者仍是 test
func Test_Config_FollowRenamedBrain(t *testing.T) {
	stored := map[string]AgentConfig{"test": {ID: int64Pointer(7)}}
	renamed := Config{Brain: BrainConfig{Agent: "test"}, Agents: map[string]AgentConfig{"測試助手": {ID: int64Pointer(7)}}}
	replaced := Config{Brain: BrainConfig{Agent: "test"}, Agents: map[string]AgentConfig{"測試助手": {ID: int64Pointer(7)}, "test": {ID: int64Pointer(0)}}}

	renamed.FollowRenamedBrain(stored)
	replaced.FollowRenamedBrain(stored)

	if renamed.Brain.Agent != "測試助手" || replaced.Brain.Agent != "test" {
		t.Fatalf("renamed %q, replaced %q", renamed.Brain.Agent, replaced.Brain.Agent)
	}
}
