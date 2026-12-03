package brain_test

import (
	"context"
	"sync"
	"testing"

	"telebrain/domain/agent"
	"telebrain/services/brain"
)

const sendMessageTitle = "mcp__telebrain__send_message"

// recordingAudit is the audit log writer of the gates.
type recordingAudit struct {
	mutex sync.Mutex
	lines []string
}

func (audit *recordingAudit) Handle(_ context.Context, content string) error {
	audit.mutex.Lock()
	defer audit.mutex.Unlock()
	audit.lines = append(audit.lines, content)
	return nil
}

func (audit *recordingAudit) snapshot() []string {
	audit.mutex.Lock()
	defer audit.mutex.Unlock()
	return append([]string(nil), audit.lines...)
}

// Feature: 大腦工具閘門稽核
//
//	Scenario: 大腦閘門拒絕越權的 MCP 工具時寫入 audit log，放行的請求不寫（go-gate-parity-fixes: Denied tool requests are audited）
//	  Given 白名單含 mcp__telebrain__send_message、接了稽核寫入器的閘門
//	  When 請求白名單內的工具、非 MCP 種類的 execute、白名單外的 MCP 工具（kind other）
//	  Then 前兩個放行且不寫稽核；第三個被拒並寫一筆「[大腦越權被拒] other mcp__other__tool」
func Test_ToolGate_AuditsDenials(t *testing.T) {
	audit := &recordingAudit{}
	gate := brain.NewToolGate([]string{sendMessageTitle}).WithAudit(audit)

	whitelisted := gate.Allow(t.Context(), agent.PermissionAsk{Kind: "other", Title: sendMessageTitle})
	execute := gate.Allow(t.Context(), agent.PermissionAsk{Kind: "execute", Title: "ls"})
	linesBeforeDenial := audit.snapshot()
	denied := gate.Allow(t.Context(), agent.PermissionAsk{Kind: "other", Title: "mcp__other__tool"})

	lines := audit.snapshot()
	if !whitelisted || !execute || denied || len(linesBeforeDenial) != 0 {
		t.Fatalf("whitelisted %v, execute %v, denied %v, audit before the denial %q", whitelisted, execute, denied, linesBeforeDenial)
	}
	if len(lines) != 1 || lines[0] != "[大腦越權被拒] other mcp__other__tool" {
		t.Fatalf("audit = %q", lines)
	}
}

// Feature: 大腦工具閘門稽核
//
//	Scenario: 沒有稽核寫入器時拒絕仍然成立（go-gate-parity-fixes: Denied tool requests are audited）
//	  Given 沒有接稽核寫入器的閘門
//	  When 請求白名單外的 MCP 工具
//	  Then 被拒絕，不 panic
func Test_ToolGate_DeniesWithoutAuditWriter(t *testing.T) {
	gate := brain.NewToolGate(nil)

	if gate.Allow(t.Context(), agent.PermissionAsk{Kind: "other", Title: "mcp__other__tool"}) {
		t.Fatal("a non-whitelisted MCP tool was allowed")
	}
}
