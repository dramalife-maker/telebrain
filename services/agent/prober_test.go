package agent_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	settingsdomain "telebrain/domain/settings"
	"telebrain/services/agent"
)

// onPath is a lookPath that finds exactly the named commands.
func onPath(commands ...string) func(string) (string, error) {
	found := map[string]bool{}
	for _, command := range commands {
		found[command] = true
	}
	return func(command string) (string, error) {
		if found[command] {
			return "/fake/" + command, nil
		}
		return "", errors.New("not found")
	}
}

// Feature: 大腦偵測
//
//	Scenario: 列出五種 profile、各自的預設指令、是否裝在 PATH 上、收件匣支援與否（setup-wizard-brain-step: Brain profile detection API）
//	  Given PATH 上只有 claude-agent-acp 與 codex
//	  When 偵測
//	  Then 依序回 claude-code、cursor、agy、kiro、codex；claude-code 與 codex 已安裝、其餘未安裝；claude-code 與 codex 支援收件匣（go-inbox-advice: Untrusted turns need a backend that asks before every tool；Codex runs isolated inbox analysis turns without shell or write access）
//
// spectra-scenario: go-inbox-advice / Setup reports limited inbox support
func Test_Prober_Detect_ListsEveryProfile(t *testing.T) {
	prober := agent.NewProber(agent.ProberOptions{LookPath: onPath("claude-agent-acp", "codex")})

	got := prober.Detect(t.Context())

	want := []settingsdomain.BrainProfile{
		{Profile: settingsdomain.ProfileClaudeCode, Command: "claude-agent-acp", Installed: true, SupportsInbox: true},
		{Profile: settingsdomain.ProfileCursor, Command: "agent", Installed: false, SupportsInbox: false},
		{Profile: settingsdomain.ProfileAgy, Command: "agy", Installed: false, SupportsInbox: false},
		{Profile: settingsdomain.ProfileKiro, Command: "kiro-cli", Installed: false, SupportsInbox: false},
		{Profile: settingsdomain.ProfileCodex, Command: "codex", Installed: true, SupportsInbox: true},
	}
	if len(got) != len(want) {
		t.Fatalf("profiles = %+v", got)
	}
	for index := range want {
		if got[index] != want[index] {
			t.Errorf("profile %d = %+v, want %+v", index, got[index], want[index])
		}
	}
}

// Feature: 大腦偵測
//
//	Scenario: 指令不在 PATH 上時握手回報點名該指令的原因，未知的 profile 回 ErrUnknownBrainProfile（setup-wizard-brain-step: Brain handshake API）
//	  Given PATH 上什麼都沒有
//	  When 對 cursor 握手、對不存在的 profile 握手
//	  Then 前者錯誤訊息含指令名 agent；後者是 ErrUnknownBrainProfile
func Test_Prober_Handshake_MissingCommandAndUnknownProfile(t *testing.T) {
	prober := agent.NewProber(agent.ProberOptions{LookPath: onPath()})

	missing := prober.Handshake(context.Background(), settingsdomain.ProfileCursor)
	unknown := prober.Handshake(context.Background(), settingsdomain.ProfileName("gemini"))

	if missing == nil || !strings.Contains(missing.Error(), "agent") || !strings.Contains(missing.Error(), "找不到指令") {
		t.Fatalf("missing command error = %v", missing)
	}
	if !errors.Is(unknown, settingsdomain.ErrUnknownBrainProfile) {
		t.Fatalf("unknown profile error = %v", unknown)
	}
}
