package conversation

import (
	"context"
	"testing"

	domain "telebrain/domain/agent"
	"telebrain/services/mcp"
)

// beatRuns issues the token of the heartbeat runs of the test.
type beatRuns struct{ ended int }

func (runs *beatRuns) BeginHeartbeat() (string, func()) {
	return "beat-token", func() { runs.ended++ }
}

func (runs *beatRuns) BeginBriefing() (string, func()) {
	return "briefing-token", func() { runs.ended++ }
}

// Feature: 心跳回合
//
//	Scenario: 心跳 session 用自己的短命憑證，閘門是背景執行那種（heartbeat: Heartbeat runs in its own short-lived session）
//	  Given 服務有發放短命憑證的 registry
//	  When 取一次心跳的存取、問閘門、結束
//	  Then MCP 伺服器帶該次的 token；讀待辦與移除清單項放行、只給 followup 的 followup_complete 拒絕；憑證被撤銷；沒有 registry 就不特別設定
//
// spectra-scenario: heartbeat / Main session is untouched
func Test_HeartbeatAccess_IsThatOfABackgroundRun(t *testing.T) {
	runs := &beatRuns{}
	service := &Service{heartbeat: HeartbeatSetup{Runs: runs}}
	server := domain.MCPServer{Name: mcp.ServerName, Token: "resident"}

	access := service.heartbeatAccess(server, service.homeRules(nil), nil)
	servers, gate, note, end := access(context.Background(), "claude-main", t.TempDir(), false)
	read := gate.Allow(context.Background(), domain.PermissionAsk{Title: "mcp__telebrain__mytodo_list"})
	complete := gate.Allow(context.Background(), domain.PermissionAsk{Title: "mcp__telebrain__followup_complete"})
	// 只回報工具名的 agent：心跳清單工具靠名字放行
	checklist := gate.Allow(context.Background(), domain.PermissionAsk{Title: "telebrain-heartbeat_remove: heartbeat_remove", Kind: "edit"})
	end()

	if len(servers) != 1 || servers[0].Token != "beat-token" || note != "" || !read || complete || !checklist || runs.ended != 1 {
		t.Fatalf("servers %+v, note %q, read %v, complete %v, checklist %v, ended %d", servers, note, read, complete, checklist, runs.ended)
	}
	if (&Service{}).heartbeatAccess(server, service.homeRules(nil), nil) != nil {
		t.Fatal("a service without a run registry gave a heartbeat access")
	}
}

// Feature: 心跳每日簡報
//
//	Scenario: 簡報的心跳 run 用簡報憑證，閘門拒絕寫清單，讀清單與讀待辦放行
//	  Given 服務有發放短命憑證的 registry
//	  When 以簡報取一次心跳的存取、問閘門、結束
//	  Then MCP 伺服器帶簡報 token；heartbeat_add、heartbeat_remove、followup_complete 拒絕；heartbeat_list、mytodo_list 放行；憑證被撤銷
//
// spectra-scenario: heartbeat / Briefing run cannot write the checklist
func Test_HeartbeatAccess_BriefingCannotWriteTheChecklist(t *testing.T) {
	runs := &beatRuns{}
	service := &Service{heartbeat: HeartbeatSetup{Runs: runs}}
	server := domain.MCPServer{Name: mcp.ServerName, Token: "resident"}

	servers, gate, _, end := service.heartbeatAccess(server, service.homeRules(nil), nil)(context.Background(), "claude-main", t.TempDir(), true)
	allow := func(tool string) bool {
		return gate.Allow(context.Background(), domain.PermissionAsk{Title: "mcp__telebrain__" + tool})
	}
	refused := []bool{allow("heartbeat_add"), allow("heartbeat_remove"), allow("followup_complete")}
	allowed := []bool{allow("heartbeat_list"), allow("mytodo_list")}
	end()

	if len(servers) != 1 || servers[0].Token != "briefing-token" || runs.ended != 1 {
		t.Fatalf("servers %+v, ended %d", servers, runs.ended)
	}
	if refused[0] || refused[1] || refused[2] || !allowed[0] || !allowed[1] {
		t.Fatalf("add/remove/complete allowed %v, list/todo allowed %v", refused, allowed)
	}
}
