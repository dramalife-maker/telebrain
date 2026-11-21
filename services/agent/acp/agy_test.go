package acp_test

import (
	"slices"
	"strings"
	"testing"

	domain "telebrain/domain/agent"
	"telebrain/services/agent/acp"
)

// Feature: ACP profile 的 session 行為
//
//	Scenario: agy 在 bypass 時附加 --dangerously-skip-permissions 且不重複（go-agent-registry: ACP profiles supply the agent specific session behavior）
//	  Given 基底參數 ["acp"]、已含該旗標的基底參數
//	  When 以 bypass 與 auto 呼叫 SpawnArgs
//	  Then bypass 在基底後附加旗標；auto 原樣；基底已含旗標時不重複
func Test_AgyProfile_SpawnArgs_Table(t *testing.T) {
	tests := []struct {
		name string
		base []string
		mode domain.Mode
		want string
	}{
		{name: "bypass", base: []string{"acp"}, mode: domain.ModeBypass, want: "acp --dangerously-skip-permissions"},
		{name: "auto", base: []string{"acp"}, mode: domain.ModeAuto, want: "acp"},
		{name: "flag already in base", base: []string{"acp", "--dangerously-skip-permissions"}, mode: domain.ModeBypass, want: "acp --dangerously-skip-permissions"},
		{name: "no base", base: nil, mode: domain.ModeBypass, want: "--dangerously-skip-permissions"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			got := strings.Join(acp.AgyProfile{}.SpawnArgs(testCase.base, testCase.mode), " ")

			if got != testCase.want {
				t.Fatalf("SpawnArgs = %q, want %q", got, testCase.want)
			}
		})
	}
}

// Feature: ACP profile 的 session 行為
//
//	Scenario: agy 沒有 authenticate、mode 為 agent、resume 用 session/load、model 與 effort 用 config option（go-agent-registry: ACP profiles supply the agent specific session behavior）
//	  Given 假的 RPC 與 agy profile
//	  When 呼叫 Authenticate、ApplyMode（auto 與 bypass）、Resume、ApplyModelEffort
//	  Then 沒有 authenticate 請求；兩種 mode 都送 agent；resume 送 session/load；model 與 effort 依序以 config option 送出
func Test_AgyProfile_SessionBehavior_FakeRPC(t *testing.T) {
	model, effort := "gemini", "high"
	tests := []struct {
		name string
		run  func(profile acp.AgyProfile, rpc *fakeRPC) error
		want []rpcCall
	}{
		{name: "authenticate is a no-op", run: func(profile acp.AgyProfile, rpc *fakeRPC) error {
			return profile.Authenticate(t.Context(), rpc)
		}},
		{name: "auto mode", run: func(profile acp.AgyProfile, rpc *fakeRPC) error {
			return profile.ApplyMode(t.Context(), rpc, "s1", domain.ModeAuto)
		}, want: []rpcCall{{"session/set_mode", `{"sessionId":"s1","modeId":"agent"}`}}},
		{name: "bypass mode", run: func(profile acp.AgyProfile, rpc *fakeRPC) error {
			return profile.ApplyMode(t.Context(), rpc, "s1", domain.ModeBypass)
		}, want: []rpcCall{{"session/set_mode", `{"sessionId":"s1","modeId":"agent"}`}}},
		{name: "resume", run: func(profile acp.AgyProfile, rpc *fakeRPC) error {
			return profile.Resume(t.Context(), rpc, "s9", acp.SessionParams{Cwd: "D:/work"})
		}, want: []rpcCall{{"session/load", `{"sessionId":"s9","cwd":"D:/work","mcpServers":null}`}}},
		{name: "model and effort", run: func(profile acp.AgyProfile, rpc *fakeRPC) error {
			return profile.ApplyModelEffort(t.Context(), rpc, "s1", &model, &effort)
		}, want: []rpcCall{
			{"session/set_config_option", `{"sessionId":"s1","configId":"model","value":"gemini"}`},
			{"session/set_config_option", `{"sessionId":"s1","configId":"effort","value":"high"}`},
		}},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			rpc := &fakeRPC{}

			err := testCase.run(acp.AgyProfile{}, rpc)

			if err != nil || !slices.Equal(rpc.calls, testCase.want) {
				t.Fatalf("calls = %+v err = %v, want %+v", rpc.calls, err, testCase.want)
			}
		})
	}
}
