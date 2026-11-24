package agent_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	domain "telebrain/domain/agent"
	settingsdomain "telebrain/domain/settings"
	"telebrain/services/agent"
	"telebrain/services/agent/acp"
	"telebrain/services/agent/codex"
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
		"on":    {Enabled: true, Profile: settingsdomain.ProfileClaudeCode, Command: "fake-agent", Model: &model, Effort: &effort},
		"off":   {Enabled: false, Profile: settingsdomain.ProfileClaudeCode},
		"later": {Enabled: true, Profile: settingsdomain.ProfileName("later")},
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
		{name: "profile that is not registered", settings: loaded(agents), agentName: "later", wantError: `agent profile "later" 尚未支援`},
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

// Feature: agent 解析
//
//	Scenario: claude-code、cursor、agy、kiro 都解析成 backend 並帶 model 與 effort（go-agent-registry: Agent backends are resolved through a registry）
//	  Given 啟用的 claude-code、cursor、agy、kiro agent，各帶 model 與 effort
//	  When 依名稱解析
//	  Then 每個都得到 backend 與該 agent 的 model、effort
func Test_Resolver_Resolve_RegisteredProfiles_Table(t *testing.T) {
	model, effort := "m1", "high"
	for _, profile := range []settingsdomain.ProfileName{settingsdomain.ProfileClaudeCode, settingsdomain.ProfileCursor, settingsdomain.ProfileAgy, settingsdomain.ProfileKiro} {
		t.Run(string(profile), func(t *testing.T) {
			settings := loaded(map[string]settingsdomain.AgentConfig{
				"worker": {Enabled: true, Profile: profile, Model: &model, Effort: &effort},
			})

			resolved, err := agent.NewResolver(settings).Resolve(t.Context(), "worker")

			if err != nil || resolved.Backend == nil || resolved.Model == nil || *resolved.Model != "m1" || resolved.Effort == nil || *resolved.Effort != "high" {
				t.Fatalf("resolved = %+v err = %v", resolved, err)
			}
		})
	}
}

// Feature: agent 解析
//
//	Scenario: 空的指令與參數使用 profile 預設（go-agent-registry: Agent backends are resolved through a registry、Profile defaults have a single source）
//	  Given 指令與參數都沒填的 cursor、agy、kiro、claude-code agent，與指令與參數都有填的 cursor agent
//	  When 解析並讀 backend 的指令列
//	  Then 沒填的使用預設（agent acp、agy acp、kiro-cli acp、claude-agent-acp --allowedTools mcp__*），有填的使用填寫的值
func Test_Resolver_Resolve_UsesProfileDefaults_Table(t *testing.T) {
	custom := []string{"--custom"}
	tests := []struct {
		name   string
		config settingsdomain.AgentConfig
		want   string
	}{
		{name: "cursor default", config: settingsdomain.AgentConfig{Enabled: true, Profile: settingsdomain.ProfileCursor}, want: "agent acp"},
		{name: "agy default", config: settingsdomain.AgentConfig{Enabled: true, Profile: settingsdomain.ProfileAgy}, want: "agy acp"},
		{name: "kiro default", config: settingsdomain.AgentConfig{Enabled: true, Profile: settingsdomain.ProfileKiro}, want: "kiro-cli acp"},
		{name: "claude default", config: settingsdomain.AgentConfig{Enabled: true, Profile: settingsdomain.ProfileClaudeCode}, want: "claude-agent-acp --allowedTools mcp__*"},
		{name: "explicit", config: settingsdomain.AgentConfig{Enabled: true, Profile: settingsdomain.ProfileCursor, Command: "my-agent", Args: custom}, want: "my-agent --custom"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			resolved, err := agent.NewResolver(loaded(map[string]settingsdomain.AgentConfig{"worker": testCase.config})).Resolve(t.Context(), "worker")

			backend, isACP := resolved.Backend.(*acp.Backend)
			if err != nil || !isACP || strings.Join(backend.CommandLine(), " ") != testCase.want {
				t.Fatalf("backend = %+v err = %v, want %q", resolved.Backend, err, testCase.want)
			}
		})
	}
}

// Feature: agent 解析
//
//	Scenario: codex agent 解析成 codex 後端，指令預設為 codex（go-codex-headless: Codex is a registered agent profile）
//	  Given 啟用的 codex agent，沒填指令，model 是 gpt-5
//	  When 依名稱解析
//	  Then 得到 codex 後端與 model gpt-5，指令列是 codex 且沒有額外參數
func Test_Resolver_Resolve_CodexProfile(t *testing.T) {
	model := "gpt-5"
	settings := loaded(map[string]settingsdomain.AgentConfig{"reviewer": {Enabled: true, Profile: settingsdomain.ProfileCodex, Model: &model}})

	resolved, err := agent.NewResolver(settings).Resolve(t.Context(), "reviewer")

	backend, isCodex := resolved.Backend.(*codex.Backend)
	if err != nil || !isCodex || strings.Join(backend.CommandLine(), " ") != "codex" || resolved.Model == nil || *resolved.Model != "gpt-5" {
		t.Fatalf("resolved = %+v err = %v", resolved, err)
	}
}

// Feature: agent 解析
//
//	Scenario: codex 後端一律 bypass 權限，被標為不尊重閘門；ACP 後端放行（go-inbox-advice: Untrusted inbox content never reaches an ungated agent）
//	  Given 啟用的 codex agent 與 claude-code agent
//	  When 解析後檢查能否處理不可信內容
//	  Then codex 回 ErrUngatedAgent 且錯誤點名該 agent；claude-code 沒有錯誤
func Test_Resolver_CodexIsNotGated(t *testing.T) {
	agents := map[string]settingsdomain.AgentConfig{
		"codex-main": {Enabled: true, Profile: settingsdomain.ProfileCodex, Command: "codex"},
		"claude":     {Enabled: true, Profile: settingsdomain.ProfileClaudeCode, Command: "fake-agent"},
	}
	resolver := agent.NewResolver(loaded(agents))

	codexResolved, codexErr := resolver.Resolve(t.Context(), "codex-main")
	claudeResolved, claudeErr := resolver.Resolve(t.Context(), "claude")

	ungated := domain.RequireGated("codex-main", codexResolved)
	if codexErr != nil || claudeErr != nil || !errors.Is(ungated, domain.ErrUngatedAgent) || !strings.Contains(ungated.Error(), `"codex-main"`) || domain.RequireGated("claude", claudeResolved) != nil {
		t.Fatalf("codex %v / claude %v, ungated %v", codexErr, claudeErr, ungated)
	}
}
