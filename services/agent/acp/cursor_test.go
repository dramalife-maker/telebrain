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
//	Scenario: cursor 在 bypass 時把 --force 放在最前面且不重複（go-agent-registry: ACP profiles supply the agent specific session behavior）
//	  Given 基底參數 ["acp"]、已含 --force 的基底參數
//	  When 以 bypass 與 auto 呼叫 SpawnArgs
//	  Then bypass 得到 --force 加基底；auto 原樣；基底已含 --force 時不會出現第二個
func Test_CursorProfile_SpawnArgs_Table(t *testing.T) {
	tests := []struct {
		name string
		base []string
		mode domain.Mode
		want string
	}{
		{name: "bypass", base: []string{"acp"}, mode: domain.ModeBypass, want: "--force acp"},
		{name: "auto", base: []string{"acp"}, mode: domain.ModeAuto, want: "acp"},
		{name: "force already in base", base: []string{"--force", "acp"}, mode: domain.ModeBypass, want: "--force acp"},
		{name: "force in base under auto", base: []string{"--force", "acp"}, mode: domain.ModeAuto, want: "--force acp"},
		{name: "no base", base: nil, mode: domain.ModeBypass, want: "--force"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			got := strings.Join(acp.CursorProfile{}.SpawnArgs(testCase.base, testCase.mode), " ")

			if got != testCase.want {
				t.Fatalf("SpawnArgs = %q, want %q", got, testCase.want)
			}
		})
	}
}

// Feature: ACP profile 的 session 行為
//
//	Scenario: cursor 連線後 authenticate、mode 為 agent、resume 用 session/load（go-agent-registry: ACP profiles supply the agent specific session behavior）
//	  Given 假的 RPC 與 cursor profile
//	  When 呼叫 Authenticate、ApplyMode（auto 與 bypass）、Resume、ApplyModelEffort
//	  Then authenticate 的 methodId 是 cursor_login；兩種 mode 都送 agent；resume 送 session/load；model 與 effort 以 config option 送出
func Test_CursorProfile_SessionBehavior_FakeRPC(t *testing.T) {
	model := "auto"
	tests := []struct {
		name string
		run  func(profile acp.CursorProfile, rpc *fakeRPC) error
		want []rpcCall
	}{
		{name: "authenticate", run: func(profile acp.CursorProfile, rpc *fakeRPC) error {
			return profile.Authenticate(t.Context(), rpc)
		}, want: []rpcCall{{"authenticate", `{"methodId":"cursor_login"}`}}},
		{name: "auto mode", run: func(profile acp.CursorProfile, rpc *fakeRPC) error {
			return profile.ApplyMode(t.Context(), rpc, "s1", domain.ModeAuto)
		}, want: []rpcCall{{"session/set_mode", `{"sessionId":"s1","modeId":"agent"}`}}},
		{name: "bypass mode", run: func(profile acp.CursorProfile, rpc *fakeRPC) error {
			return profile.ApplyMode(t.Context(), rpc, "s1", domain.ModeBypass)
		}, want: []rpcCall{{"session/set_mode", `{"sessionId":"s1","modeId":"agent"}`}}},
		{name: "resume", run: func(profile acp.CursorProfile, rpc *fakeRPC) error {
			return profile.Resume(t.Context(), rpc, "s9", acp.SessionParams{Cwd: "D:/work"})
		}, want: []rpcCall{{"session/load", `{"sessionId":"s9","cwd":"D:/work","mcpServers":null}`}}},
		{name: "model", run: func(profile acp.CursorProfile, rpc *fakeRPC) error {
			return profile.ApplyModelEffort(t.Context(), rpc, "s1", &model, nil)
		}, want: []rpcCall{{"session/set_config_option", `{"sessionId":"s1","configId":"model","value":"auto"}`}}},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			rpc := &fakeRPC{}

			err := testCase.run(acp.CursorProfile{}, rpc)

			if err != nil || !slices.Equal(rpc.calls, testCase.want) {
				t.Fatalf("calls = %+v err = %v, want %+v", rpc.calls, err, testCase.want)
			}
		})
	}
}
