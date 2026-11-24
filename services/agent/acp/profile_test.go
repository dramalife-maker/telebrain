package acp_test

import (
	"context"
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	domain "telebrain/domain/agent"
	"telebrain/services/agent/acp"
)

// rpcCall is one request a profile sent through the fake RPC.
type rpcCall struct {
	Method string
	Params string
}

type fakeRPC struct {
	calls []rpcCall
}

func (fake *fakeRPC) Call(_ context.Context, method string, params, _ any) error {
	encoded, _ := json.Marshal(params)
	fake.calls = append(fake.calls, rpcCall{Method: method, Params: string(encoded)})
	return nil
}

// Feature: ACP profile 的 session 行為
//
//	Scenario: claude-code 的 mode、resume 與 model／effort（go-agent-registry: ACP profiles supply the agent specific session behavior）
//	  Given 假的 RPC 與 claude-code profile
//	  When 呼叫 Authenticate、ApplyMode（auto 與 bypass）、Resume、ApplyModelEffort
//	  Then 沒有 authenticate 請求；mode 以 session/set_mode 送 acceptEdits 或 bypassPermissions；resume 用 session/resume；model 與 effort 依序以 config option 送出，沒給的不送
func Test_ClaudeCodeProfile_SessionBehavior_FakeRPC(t *testing.T) {
	haiku, high := "haiku", "high"
	tests := []struct {
		name string
		run  func(profile acp.ClaudeCodeProfile, rpc *fakeRPC) error
		want []rpcCall
	}{
		{name: "authenticate is a no-op", run: func(profile acp.ClaudeCodeProfile, rpc *fakeRPC) error {
			return profile.Authenticate(t.Context(), rpc)
		}},
		{name: "auto mode", run: func(profile acp.ClaudeCodeProfile, rpc *fakeRPC) error {
			return profile.ApplyMode(t.Context(), rpc, "s1", domain.ModeAuto)
		}, want: []rpcCall{{"session/set_mode", `{"sessionId":"s1","modeId":"acceptEdits"}`}}},
		{name: "bypass mode", run: func(profile acp.ClaudeCodeProfile, rpc *fakeRPC) error {
			return profile.ApplyMode(t.Context(), rpc, "s1", domain.ModeBypass)
		}, want: []rpcCall{{"session/set_mode", `{"sessionId":"s1","modeId":"bypassPermissions"}`}}},
		{name: "resume", run: func(profile acp.ClaudeCodeProfile, rpc *fakeRPC) error {
			return profile.Resume(t.Context(), rpc, "s9", acp.SessionParams{Cwd: "D:/work"})
		}, want: []rpcCall{{"session/resume", `{"sessionId":"s9","cwd":"D:/work","mcpServers":null}`}}},
		{name: "model and effort", run: func(profile acp.ClaudeCodeProfile, rpc *fakeRPC) error {
			return profile.ApplyModelEffort(t.Context(), rpc, "s1", &haiku, &high)
		}, want: []rpcCall{
			{"session/set_config_option", `{"sessionId":"s1","configId":"model","value":"haiku"}`},
			{"session/set_config_option", `{"sessionId":"s1","configId":"effort","value":"high"}`},
		}},
		{name: "only model", run: func(profile acp.ClaudeCodeProfile, rpc *fakeRPC) error {
			return profile.ApplyModelEffort(t.Context(), rpc, "s1", &haiku, nil)
		}, want: []rpcCall{{"session/set_config_option", `{"sessionId":"s1","configId":"model","value":"haiku"}`}}},
		{name: "neither", run: func(profile acp.ClaudeCodeProfile, rpc *fakeRPC) error {
			return profile.ApplyModelEffort(t.Context(), rpc, "s1", nil, nil)
		}},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			rpc := &fakeRPC{}

			err := testCase.run(acp.ClaudeCodeProfile{}, rpc)

			if err != nil || !slices.Equal(rpc.calls, testCase.want) {
				t.Fatalf("calls = %+v err = %v, want %+v", rpc.calls, err, testCase.want)
			}
		})
	}
}

// recordingProfile is the claude-code profile that notes which steps the handshake runs, in order.
type recordingProfile struct {
	acp.ClaudeCodeProfile
	steps *[]string
}

func (profile recordingProfile) Authenticate(ctx context.Context, rpc acp.RPC) error {
	*profile.steps = append(*profile.steps, "authenticate")
	return profile.ClaudeCodeProfile.Authenticate(ctx, rpc)
}

func (profile recordingProfile) Resume(ctx context.Context, rpc acp.RPC, sessionID string, params acp.SessionParams) error {
	*profile.steps = append(*profile.steps, "resume")
	return profile.ClaudeCodeProfile.Resume(ctx, rpc, sessionID, params)
}

func (profile recordingProfile) ApplyMode(ctx context.Context, rpc acp.RPC, sessionID string, mode domain.Mode) error {
	*profile.steps = append(*profile.steps, "apply_mode")
	return profile.ClaudeCodeProfile.ApplyMode(ctx, rpc, sessionID, mode)
}

func (profile recordingProfile) ApplyModelEffort(ctx context.Context, rpc acp.RPC, sessionID string, model, effort *string) error {
	*profile.steps = append(*profile.steps, "apply_model_effort")
	return profile.ClaudeCodeProfile.ApplyModelEffort(ctx, rpc, sessionID, model, effort)
}

// Feature: ACP 握手
//
//	Scenario: 握手只呼叫 profile 的步驟、順序固定（go-agent-registry: ACP profiles supply the agent specific session behavior）
//	  Given 會記錄被呼叫步驟的 profile 與假 ACP agent
//	  When 開新 session，再以記錄的 id 恢復
//	  Then 開新依序為 authenticate、apply_mode、apply_model_effort；恢復依序為 authenticate、resume、apply_mode、apply_model_effort
func Test_Backend_Handshake_CallsProfileStepsInOrder(t *testing.T) {
	t.Setenv(fakeAgentEnv, modeNormal)
	model := "haiku"
	tests := []struct {
		name   string
		resume bool
		want   []string
	}{
		{name: "open", want: []string{"authenticate", "apply_mode", "apply_model_effort"}},
		{name: "resume", resume: true, want: []string{"authenticate", "resume", "apply_mode", "apply_model_effort"}},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			var steps []string
			backend := acp.NewBackend(os.Args[0], nil, recordingProfile{steps: &steps})
			options := domain.OpenOptions{Cwd: t.TempDir(), Model: &model}

			var err error
			var session domain.Session
			if testCase.resume {
				session, err = backend.Resume(t.Context(), "acp-old", options)
			} else {
				session, err = backend.Open(t.Context(), options)
			}
			if err == nil {
				defer func() { _ = session.Close(t.Context()) }()
			}

			if err != nil || strings.Join(steps, ",") != strings.Join(testCase.want, ",") {
				t.Fatalf("steps = %v err = %v, want %v", steps, err, testCase.want)
			}
		})
	}
}
