package settings

import "testing"

// Feature: 分析用的 agent 設定
//
//	Scenario: 空白時跟助理相同；有值時用它（去頭尾空白）
//	  Given 大腦 agent 是 claude-code
//	  When 分析用的 agent 是空白、只有空白、cheap
//	  Then AnalysisAgentName 依序為 claude-code、claude-code、cheap
//
// spectra-scenario: inbox-analysis-agent / Blank follows the brain agent
func Test_Config_AnalysisAgentName_Table(t *testing.T) {
	for setting, want := range map[string]string{"": "claude-code", "  ": "claude-code", " cheap ": "cheap"} {
		config := buildValidConfig()
		config.Brain.Agent = "claude-code"
		config.Inbox.AnalysisAgent = setting

		if got := config.AnalysisAgentName(); got != want {
			t.Errorf("analysis agent %q gives %q, want %q", setting, got, want)
		}
	}
}

// Feature: 分析用的 agent 設定
//
//	Scenario: 指向不存在或已停用的 agent 時拒存並指出欄位；空白或指向啟用中的 agent 時可存
//	  Given 有啟用的 claude-code 和停用的 off
//	  When 分析用的 agent 是空白、claude-code、missing、off
//	  Then 前兩者沒有錯誤；後兩者回 inbox.analysis_agent 欄位錯誤
//
// spectra-scenario: inbox-analysis-agent / A missing or disabled agent is refused
func Test_ValidateForSave_AnalysisAgent_Table(t *testing.T) {
	for setting, wantError := range map[string]bool{"": false, "claude-code": false, "missing": true, "off": true} {
		t.Run(setting, func(t *testing.T) {
			config := buildValidConfig()
			config.Agents["off"] = AgentConfig{ProviderID: 1, Enabled: false}
			config.Inbox.AnalysisAgent = setting

			errors := config.ValidateForSave(SaveOptions{IsPortAvailable: func(uint16) bool { return true }})

			if !wantError {
				if len(errors) != 0 {
					t.Fatalf("errors = %v", errors)
				}
				return
			}
			if len(errors) != 1 || errors[0].Field != AnalysisAgentKey {
				t.Fatalf("errors = %v, want field %s", errors, AnalysisAgentKey)
			}
		})
	}
}

// Feature: agent 的身分
//
//	Scenario: 分析用的 agent 仍寫舊名稱時跟著改名；空白時維持空白
//	  Given 已儲存編號 7 的 test，分析用的 agent 是 test
//	  When 要儲存的設定把 7 改名為 測試助手；另一例分析用的 agent 是空白
//	  Then 前者分析用的 agent 變 測試助手；後者仍是空白
//
// spectra-scenario: inbox-analysis-agent / A renamed agent is followed
func Test_Config_FollowRenamedBrain_FollowsTheAnalysisAgent(t *testing.T) {
	stored := map[string]AgentConfig{"test": {ID: int64Pointer(7)}}
	renamed := Config{Brain: BrainConfig{Agent: "測試助手"}, Inbox: InboxConfig{AnalysisAgent: "test"}, Agents: map[string]AgentConfig{"測試助手": {ID: int64Pointer(7)}}}
	blank := Config{Brain: BrainConfig{Agent: "測試助手"}, Agents: map[string]AgentConfig{"測試助手": {ID: int64Pointer(7)}}}

	renamed.FollowRenamedBrain(stored)
	blank.FollowRenamedBrain(stored)

	if renamed.Inbox.AnalysisAgent != "測試助手" || blank.Inbox.AnalysisAgent != "" {
		t.Fatalf("renamed %q, blank %q", renamed.Inbox.AnalysisAgent, blank.Inbox.AnalysisAgent)
	}
}
