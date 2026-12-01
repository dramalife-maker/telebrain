package acp_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	domain "telebrain/domain/agent"
	"telebrain/services/agent/acp"
)

// askEveryToolMeta is what claude-agent-acp is told so that its CLI asks before every tool call.
const askEveryToolMeta = `"_meta":{"claudeCode":{"options":{"settings":{"permissions":{"ask":["*"]}}}}}`

// Feature: 每個工具都徵詢的 session
//
//	Scenario: claude-code 開新與恢復 session 時，要求每個工具都徵詢才帶設定，一般 session 不帶（go-inbox-advice: Discussion turns use the read-only gate in every session）
//	  Given 假 ACP agent
//	  When 以 claude-code 開新與恢復，帶與不帶「每個工具都徵詢」
//	  Then 只有帶旗標的 session/new 與 session/resume 含 permissions.ask ["*"]
//
// spectra-scenario: go-inbox-advice / Unasked read is not possible
func Test_Backend_AskBeforeEveryTool(t *testing.T) {
	tests := []struct {
		name    string
		profile acp.Profile
		ask     bool
		resume  string
		method  string
		want    bool
	}{
		{name: "claude opens asking", profile: acp.ClaudeCodeProfile{}, ask: true, method: "session/new", want: true},
		{name: "claude resumes asking", profile: acp.ClaudeCodeProfile{}, ask: true, resume: "acp-old", method: "session/resume", want: true},
		{name: "claude opens as usual", profile: acp.ClaudeCodeProfile{}, method: "session/new"},
		{name: "claude resumes as usual", profile: acp.ClaudeCodeProfile{}, resume: "acp-old", method: "session/resume"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			_, capturePath := newBackend(t, modeNormal)
			backend := acp.NewBackend(os.Args[0], nil, testCase.profile)
			options := domain.OpenOptions{Cwd: t.TempDir(), Gate: &fixedGate{}, AskBeforeEveryTool: testCase.ask}

			var session domain.Session
			var err error
			if testCase.resume == "" {
				session, err = backend.Open(t.Context(), options)
			} else {
				session, err = backend.Resume(t.Context(), testCase.resume, options)
			}
			if session != nil {
				_ = session.Close(t.Context())
			}

			captured, readErr := os.ReadFile(capturePath)
			if readErr != nil {
				t.Fatal(readErr)
			}
			var request string
			for _, line := range strings.Split(string(captured), "\n") {
				if strings.HasPrefix(line, testCase.method+" ") {
					request = line
				}
			}
			if request == "" || strings.Contains(request, askEveryToolMeta) != testCase.want || strings.Contains(request, `"_meta"`) != testCase.want {
				t.Fatalf("err %v, %s request %q, want the setting %v", err, testCase.method, request, testCase.want)
			}
		})
	}
}

// Feature: 每個工具都徵詢的 session
//
//	Scenario: 做不到每個工具都徵詢的 profile 被要求時，開新與恢復都在啟動行程前拒絕（go-inbox-advice: Untrusted turns need a backend that asks before every tool）
//	  Given cursor、agy、kiro 與沒有 profile 的後端，指令指向不存在的檔案
//	  When 要求每個工具都徵詢地開新與恢復
//	  Then 都回 ErrUngatedAgent，而不是指令啟動失敗
//
// spectra-scenario: go-inbox-advice / Cursor brain with advice analysis
func Test_Backend_AskBeforeEveryTool_RefusedBeforeAProcessStarts(t *testing.T) {
	profiles := map[string]acp.Profile{"cursor": acp.CursorProfile{}, "agy": acp.AgyProfile{}, "kiro": acp.KiroProfile{}, "none": nil}
	for name, profile := range profiles {
		t.Run(name, func(t *testing.T) {
			backend := acp.NewBackend(filepath.Join(t.TempDir(), "missing-agent"), nil, profile)
			options := domain.OpenOptions{Cwd: t.TempDir(), Gate: &fixedGate{}, AskBeforeEveryTool: true}

			_, openErr := backend.Open(t.Context(), options)
			_, resumeErr := backend.Resume(t.Context(), "acp-old", options)

			if !errors.Is(openErr, domain.ErrUngatedAgent) || !errors.Is(resumeErr, domain.ErrUngatedAgent) {
				t.Fatalf("open %v, resume %v", openErr, resumeErr)
			}
		})
	}
}
