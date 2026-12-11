package conversation

import (
	"context"
	"testing"

	domain "telebrain/domain/agent"
	"telebrain/services/mcp"
)

// beatRuns issues the token of the heartbeat runs of the test.
type beatRuns struct{ ended int }

func (runs *beatRuns) BeginScheduled() (string, func()) {
	return "beat-token", func() { runs.ended++ }
}

// Feature: 心跳回合
//
//	Scenario: 心跳 session 用排程那種短命憑證與閘門（heartbeat: Heartbeat runs in its own short-lived session）
//	  Given 服務有發放短命憑證的 registry
//	  When 取一次心跳的存取、問閘門、結束
//	  Then MCP 伺服器帶該次的 token；讀待辦的工具放行、只給 followup 的 followup_complete 拒絕；憑證被撤銷；沒有 registry 就不特別設定
//
// spectra-scenario: heartbeat / Main session is untouched
func Test_HeartbeatAccess_IsThatOfABackgroundRun(t *testing.T) {
	runs := &beatRuns{}
	service := &Service{heartbeat: HeartbeatSetup{Runs: runs}}
	server := domain.MCPServer{Name: mcp.ServerName, Token: "resident"}

	access := service.heartbeatAccess(server, service.homeRules(nil), nil)
	servers, gate, note, end := access(context.Background(), "claude-main", t.TempDir())
	read := gate.Allow(context.Background(), domain.PermissionAsk{Title: "mcp__telebrain__mytodo_list"})
	complete := gate.Allow(context.Background(), domain.PermissionAsk{Title: "mcp__telebrain__followup_complete"})
	end()

	if len(servers) != 1 || servers[0].Token != "beat-token" || note != "" || !read || complete || runs.ended != 1 {
		t.Fatalf("servers %+v, note %q, read %v, complete %v, ended %d", servers, note, read, complete, runs.ended)
	}
	if (&Service{}).heartbeatAccess(server, service.homeRules(nil), nil) != nil {
		t.Fatal("a service without a run registry gave a heartbeat access")
	}
}
