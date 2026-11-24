package acp_test

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	domain "telebrain/domain/agent"
	"telebrain/services/agent/acp"
)

// Feature: ACP profile 的 session 行為
//
//	Scenario: kiro 在 auto 與 bypass 都附加 --trust-all-tools 且不重複；model 與 effort 在啟動時以 --model、--effort 帶入（go-draft-suggest-kiro: Kiro brain parity）
//	  Given 基底參數 ["acp"]、已含該旗標的基底參數、model 與 effort
//	  When 呼叫 SpawnArgs 與 SpawnModelArgs
//	  Then 兩種模式都在基底後附加旗標；基底已含旗標時不重複；model 與 effort 依序附加，沒有的不附加
func Test_KiroProfile_SpawnArgs_Table(t *testing.T) {
	model, effort := "claude-haiku-4.5", "high"
	tests := []struct {
		name   string
		base   []string
		mode   domain.Mode
		model  *string
		effort *string
		want   string
	}{
		{name: "auto", base: []string{"acp"}, mode: domain.ModeAuto, want: "acp --trust-all-tools"},
		{name: "bypass", base: []string{"acp"}, mode: domain.ModeBypass, want: "acp --trust-all-tools"},
		{name: "flag already in base", base: []string{"acp", "--trust-all-tools"}, mode: domain.ModeBypass, want: "acp --trust-all-tools"},
		{name: "no base", mode: domain.ModeAuto, want: "--trust-all-tools"},
		{name: "model and effort", base: []string{"acp"}, mode: domain.ModeAuto, model: &model, effort: &effort, want: "acp --trust-all-tools --model claude-haiku-4.5 --effort high"},
		{name: "model only", base: []string{"acp"}, mode: domain.ModeAuto, model: &model, want: "acp --trust-all-tools --model claude-haiku-4.5"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			profile := acp.KiroProfile{}

			args := profile.SpawnModelArgs(profile.SpawnArgs(testCase.base, testCase.mode), testCase.model, testCase.effort)

			if got := strings.Join(args, " "); got != testCase.want {
				t.Fatalf("args = %q, want %q", got, testCase.want)
			}
		})
	}
}

// Feature: ACP agent session
//
//	Scenario: 後端啟動 kiro 行程時帶入 trust 旗標、model 與 effort；沒有 ModelSpawner 的 profile 不帶（go-draft-suggest-kiro: Kiro brain parity）
//	  Given 以 kiro profile 與 claude-code profile 各自啟動的假 agent，OpenOptions 帶 model 與 effort
//	  When 開啟 session
//	  Then kiro 行程的參數含 --trust-all-tools --model --effort；claude-code 行程的參數不含 --model 與 --effort
func Test_Backend_Open_SpawnsWithProfileArguments(t *testing.T) {
	model, effort := "claude-haiku-4.5", "high"
	tests := []struct {
		name    string
		profile acp.Profile
		want    string
		reject  string
	}{
		{name: "kiro", profile: acp.KiroProfile{}, want: "argv --trust-all-tools --model claude-haiku-4.5 --effort high"},
		{name: "claude code", profile: acp.ClaudeCodeProfile{}, want: "argv", reject: "--model"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Setenv(fakeAgentEnv, modeNormal)
			capturePath := filepath.Join(t.TempDir(), "capture.log")
			t.Setenv(fakeCaptureEnv, capturePath)
			backend := acp.NewBackend(os.Args[0], nil, testCase.profile)
			options := openOptions(&eventRecorder{}, &fixedGate{})
			options.Model, options.Effort = &model, &effort

			session, err := backend.Open(t.Context(), options)
			if err != nil {
				t.Fatalf("Open: %v", err)
			}
			t.Cleanup(func() { _ = session.Close(context.Background()) })

			capture := readCapture(t, capturePath)
			if !strings.HasPrefix(capture, testCase.want) || (testCase.reject != "" && strings.Contains(capture, testCase.reject)) {
				t.Fatalf("capture does not start with %q or has %q:\n%s", testCase.want, testCase.reject, capture)
			}
		})
	}
}

// Feature: ACP profile 的 session 行為
//
//	Scenario: kiro 沒有 authenticate、兩種 mode 都是 kiro_default、resume 用 session/load、model 與 effort 不走 RPC（啟動時已帶入）（go-draft-suggest-kiro: Kiro brain parity）
//	  Given 假的 RPC 與 kiro profile
//	  When 呼叫 Authenticate、ApplyMode（auto 與 bypass）、Resume、ApplyModelEffort
//	  Then 沒有 authenticate 請求；兩種 mode 都送 kiro_default；resume 送 session/load；ApplyModelEffort 沒有任何請求
func Test_KiroProfile_SessionBehavior_FakeRPC(t *testing.T) {
	model, effort := "auto", "high"
	tests := []struct {
		name string
		run  func(profile acp.KiroProfile, rpc *fakeRPC) error
		want []rpcCall
	}{
		{name: "authenticate is a no-op", run: func(profile acp.KiroProfile, rpc *fakeRPC) error {
			return profile.Authenticate(t.Context(), rpc)
		}},
		{name: "auto mode", run: func(profile acp.KiroProfile, rpc *fakeRPC) error {
			return profile.ApplyMode(t.Context(), rpc, "s1", domain.ModeAuto)
		}, want: []rpcCall{{"session/set_mode", `{"sessionId":"s1","modeId":"kiro_default"}`}}},
		{name: "bypass mode", run: func(profile acp.KiroProfile, rpc *fakeRPC) error {
			return profile.ApplyMode(t.Context(), rpc, "s1", domain.ModeBypass)
		}, want: []rpcCall{{"session/set_mode", `{"sessionId":"s1","modeId":"kiro_default"}`}}},
		{name: "resume", run: func(profile acp.KiroProfile, rpc *fakeRPC) error {
			return profile.Resume(t.Context(), rpc, "s9", acp.SessionParams{Cwd: "D:/work"})
		}, want: []rpcCall{{"session/load", `{"sessionId":"s9","cwd":"D:/work","mcpServers":null}`}}},
		{name: "model and effort are spawn arguments", run: func(profile acp.KiroProfile, rpc *fakeRPC) error {
			return profile.ApplyModelEffort(t.Context(), rpc, "s1", &model, &effort)
		}},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			rpc := &fakeRPC{}

			err := testCase.run(acp.KiroProfile{}, rpc)

			if err != nil || !slices.Equal(rpc.calls, testCase.want) {
				t.Fatalf("calls = %+v err = %v, want %+v", rpc.calls, err, testCase.want)
			}
		})
	}
}
