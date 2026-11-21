package agent_test

import (
	"context"
	"errors"
	"testing"

	settingsdomain "telebrain/domain/settings"
	"telebrain/services/agent"
)

type storedSettings struct {
	result settingsdomain.LoadResult
	err    error
}

func (stored storedSettings) Load(context.Context) (settingsdomain.LoadResult, error) {
	return stored.result, stored.err
}

func (storedSettings) Save(context.Context, settingsdomain.Config) error { return nil }

func loaded(agents map[string]settingsdomain.AgentConfig) storedSettings {
	return storedSettings{result: settingsdomain.LoadResult{State: settingsdomain.LoadStateLoaded, Config: settingsdomain.Config{Agents: agents}}}
}

// Feature: agent 解析
//
//	Scenario: 依設定的 agent 列建立 backend（go-telegram-brain: Agent session and brain round trip parity）
//	  Given 啟用的 claude-code agent（帶 model 與 effort）、停用的 agent、未支援 profile 的 agent
//	  When 依名稱解析啟用的、停用的、不存在的、未支援的、設定載入失敗與尚未設定
//	  Then 啟用的取得 backend 與 model、effort；其餘回對應錯誤文字
func Test_Resolver_Resolve_Table(t *testing.T) {
	model, effort := "opus", "high"
	agents := map[string]settingsdomain.AgentConfig{
		"on":        {Enabled: true, Profile: settingsdomain.ProfileClaudeCode, Command: "fake-agent", Model: &model, Effort: &effort},
		"off":       {Enabled: false, Profile: settingsdomain.ProfileClaudeCode},
		"unsupport": {Enabled: true, Profile: settingsdomain.ProfileCodex},
	}
	tests := []struct {
		name      string
		settings  storedSettings
		agentName string
		wantError string
	}{
		{name: "enabled", settings: loaded(agents), agentName: "on"},
		{name: "disabled", settings: loaded(agents), agentName: "off", wantError: `agent "off" 已停用`},
		{name: "missing", settings: loaded(agents), agentName: "nope", wantError: `找不到 agent "nope"`},
		{name: "unsupported profile", settings: loaded(agents), agentName: "unsupport", wantError: `agent profile "codex" 尚未支援`},
		{name: "settings unreadable", settings: storedSettings{err: errors.New("disk")}, agentName: "on", wantError: "load settings: disk"},
		{name: "not configured yet", settings: storedSettings{result: settingsdomain.LoadResult{State: settingsdomain.LoadStateEmpty}}, agentName: "on", wantError: `找不到 agent "on"`},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			resolved, err := agent.NewResolver(testCase.settings).Resolve(t.Context(), testCase.agentName)

			if testCase.wantError != "" {
				if err == nil || err.Error() != testCase.wantError {
					t.Fatalf("err = %v, want %q", err, testCase.wantError)
				}
				return
			}
			if err != nil || resolved.Backend == nil || resolved.Model == nil || *resolved.Model != "opus" || resolved.Effort == nil || *resolved.Effort != "high" {
				t.Fatalf("resolved = %+v err = %v", resolved, err)
			}
		})
	}
}
