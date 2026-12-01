package acp_test

import (
	"os"
	"path/filepath"
	"testing"

	domain "telebrain/domain/agent"
	"telebrain/services/agent/acp"
)

// npmShim writes name.cmd in a new directory; it passes its arguments on to the fake agent the way an npm launcher does.
func npmShim(t *testing.T, name string) string {
	t.Helper()
	shim := filepath.Join(t.TempDir(), name+".cmd")
	content := "@ECHO off\r\nSETLOCAL\r\nSET \"_prog=" + os.Args[0] + "\"\r\nendLocal & goto #_undefined_# 2>NUL || title %COMSPEC% & \"%_prog%\"  %*\r\n"
	if err := os.WriteFile(shim, []byte(content), 0o700); err != nil {
		t.Fatal(err)
	}
	return shim
}

// Feature: 經 cmd.exe 啟動的 ACP agent
//
//	Scenario: claude-code 固定帶的參數（含 mcp__*）在 claude-agent-acp.cmd 下放行（go-agent-backends: Batch launchers refuse unsafe arguments）
//	  Given 經 .cmd 啟動的假 ACP agent
//	  When claude-code、cursor、agy 開 session 並握手
//	  Then 都成功
//
// spectra-scenario: go-agent-backends / Ordinary arguments still launch
func Test_Backend_BatchCommand_ProfileArgumentsLaunch(t *testing.T) {
	for name, profile := range map[string]acp.Profile{"claude-agent-acp": acp.ClaudeCodeProfile{}, "agent": acp.CursorProfile{}, "agy": acp.AgyProfile{}} {
		t.Run(name, func(t *testing.T) {
			_, _ = newBackend(t, modeNormal)
			backend := acp.NewBackend(npmShim(t, name), []string{"acp"}, profile)

			handshakeErr := backend.Handshake(t.Context(), t.TempDir())
			var openErr error
			if name == "claude-agent-acp" {
				var session domain.Session
				if session, openErr = backend.Open(t.Context(), openOptions(&eventRecorder{}, &fixedGate{})); openErr == nil {
					_ = session.Close(t.Context())
				}
			}

			if handshakeErr != nil || openErr != nil {
				t.Fatalf("handshake %v, open %v", handshakeErr, openErr)
			}
		})
	}
}
