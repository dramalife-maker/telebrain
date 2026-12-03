package query_test

import (
	"testing"

	"telebrain/application/brain/query"
	userclientfake "telebrain/application/userclient/unit_test/fake"
	"telebrain/domain/session"
	settingsdomain "telebrain/domain/settings"
)

func helloConfig(salutation *string) settingsdomain.Config {
	config := settingsdomain.NewFirstRunConfig()
	config.Chat.GroupID = -1001
	config.Brain.Agent = "cursor"
	config.Brain.Model = text("cursor-model")
	config.Brain.OperatorSalutation = salutation
	config.Providers = []settingsdomain.ProviderConfig{{ID: 1, Name: "Claude Code"}, {ID: 2, Name: "Codex"}}
	config.Agents = map[string]settingsdomain.AgentConfig{
		"cursor":      {ProviderID: 1, Enabled: true},
		"claude-code": {ProviderID: 2, Enabled: true, Model: text("gpt-5")},
		"orphan":      {ProviderID: 9, Enabled: true, Model: text("m")},
	}
	return config
}

// Feature: 稱呼操作者
//
//	Scenario: Hello without salutation
//	Scenario: Hello with salutation
//	Scenario: Hello without model
//	  Given 各種稱呼、agent、模型、Provider 的組合
//	  When 組啟動問候
//	  Then 依規格格式；沒有稱呼省略開頭稱呼、沒有模型省略模型、找不到 Provider 或 agent 不在設定只寫 agent
//
// spectra-scenario: operator-salutation / Hello without salutation
// spectra-scenario: operator-salutation / Hello with salutation
// spectra-scenario: operator-salutation / Hello without model
func Test_HelloText_Table(t *testing.T) {
	cases := []struct {
		name       string
		salutation *string
		info       query.Info
		want       string
	}{
		{"salutation, provider and model", text("Power"), query.Info{Agent: "claude-code", Model: text("gpt-5")}, "👋 Power，我回來了。助理：Codex（agent：claude-code，模型：gpt-5）"},
		{"no salutation, no model", nil, query.Info{Agent: "cursor"}, "👋 我回來了。助理：Claude Code（agent：cursor）"},
		{"blank salutation", text("  \t"), query.Info{Agent: "cursor"}, "👋 我回來了。助理：Claude Code（agent：cursor）"},
		{"salutation is trimmed", text(" 阿明 "), query.Info{Agent: "cursor"}, "👋 阿明，我回來了。助理：Claude Code（agent：cursor）"},
		{"blank model", nil, query.Info{Agent: "cursor", Model: text(" ")}, "👋 我回來了。助理：Claude Code（agent：cursor）"},
		{"provider not found", text("Power"), query.Info{Agent: "orphan", Model: text("m")}, "👋 Power，我回來了。助理：orphan（模型：m）"},
		{"provider not found, no model", nil, query.Info{Agent: "orphan"}, "👋 我回來了。助理：orphan"},
		{"agent not in the settings", text("Power"), query.Info{Agent: "gone", Model: text("m")}, "👋 Power，我回來了。助理：gone（模型：m）"},
		{"agent not in the settings, no model", nil, query.Info{Agent: "gone"}, "👋 我回來了。助理：gone"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			if got := query.HelloText(helloConfig(testCase.salutation), testCase.info); got != testCase.want {
				t.Fatalf("got %q, want %q", got, testCase.want)
			}
		})
	}
}

// Feature: 稱呼操作者
//
//	Scenario: session 釘住的 agent 與設定不同時，問候寫 session 的 agent、它的 Provider 與模型
//	  Given brain.agent cursor、稱呼 Power，主對話 session 釘住 claude-code（Provider Codex、模型 gpt-5）
//	  When 用 GetBrainInfo 的結果組問候
//	  Then 👋 Power，我回來了。助理：Codex（agent：claude-code，模型：gpt-5）；沒有 session 時寫設定的 cursor（它啟用且沒有自己的模型，所以沒有模型）
//
// spectra-scenario: operator-salutation / Hello names the provider of the session agent
func Test_HelloText_NamesTheAgentTheHomeSessionRunsWith(t *testing.T) {
	config := helloConfig(text("Power"))
	store := &userclientfake.Settings{Result: settingsdomain.LoadResult{State: settingsdomain.LoadStateLoaded, Config: config}}
	cases := []struct {
		name   string
		record *session.Record
		want   string
	}{
		{"pinned session", &session.Record{Agent: text("claude-code")}, "👋 Power，我回來了。助理：Codex（agent：claude-code，模型：gpt-5）"},
		{"no session", nil, "👋 Power，我回來了。助理：Claude Code（agent：cursor）"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			info, err := query.NewGetBrainInfo(store, &sessions{record: testCase.record}).Handle(t.Context())
			if err != nil {
				t.Fatal(err)
			}

			if got := query.HelloText(config, info); got != testCase.want {
				t.Fatalf("got %q, want %q", got, testCase.want)
			}
		})
	}
}

// Feature: 稱呼操作者
//
//	Scenario: 讀不到 session 時用設定的 agent 與模型
//	  Given brain.agent cursor、大腦模型 cursor-model，cursor 在設定裡已停用
//	  When 取 ConfigInfo
//	  Then agent cursor、來源 config、模型 cursor-model
func Test_ConfigInfo(t *testing.T) {
	config := helloConfig(nil)
	config.Agents["cursor"] = settingsdomain.AgentConfig{ProviderID: 1, Enabled: false}

	info := query.ConfigInfo(config)

	if info.Agent != "cursor" || info.Source != query.SourceConfig || info.Model == nil || *info.Model != "cursor-model" {
		t.Fatalf("info = %+v", info)
	}
}

// Feature: 助理顯示名稱
//
//	Scenario: 啟動問候用顯示名稱（assistant-display-name: Operator-facing text uses the display name）
//	  Given 顯示名稱「小美」
//	  When 組啟動問候
//	  Then 原本寫「助理」的地方寫「小美」，有沒有 Provider 都一樣
//
// spectra-scenario: assistant-display-name / Startup greeting
func Test_HelloText_UsesTheDisplayName(t *testing.T) {
	config := helloConfig(nil)
	config.Brain.DisplayName = "小美"

	known := query.HelloText(config, query.Info{Agent: "cursor"})
	orphan := query.HelloText(config, query.Info{Agent: "orphan"})

	if known != "👋 我回來了。小美：Claude Code（agent：cursor）" || orphan != "👋 我回來了。小美：orphan" {
		t.Fatalf("known %q, orphan %q", known, orphan)
	}
}
