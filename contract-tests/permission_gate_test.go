package contracttests

import (
	"net/http"
	"path/filepath"
	"testing"

	"telebrain/contract-tests/harness"
)

// Feature: 對話 session 的權限閘門
//
//	Scenario: 改檔只在家與可寫的可存取專案裡放行，唯讀專案與其他位置拒絕並記稽核；讀取、指令與 MCP 一律放行
//	  Given 唯讀與可寫兩個專案都在 agent 的可存取清單
//	  When agent 對各位置徵詢改檔、讀取、執行指令與 MCP
//	  Then 家與可寫專案的改檔放行；唯讀專案與其他位置的改檔拒絕並寫稽核；其餘放行
//
//	對應 openspec agent-session-home: Permissions follow the home and the accessible projects
func Test_Permission_ProjectWritableGate(t *testing.T) {
	verifies(t, "agent-session-home", "Permissions follow the home and the accessible projects")
	ctx, inst := startWith(t, harness.Options{AgentNames: []string{"claude-code"}, Projects: []harness.ProjectSpec{
		{Name: projectReadonly, Writable: false},
		{Name: projectWritable, Writable: true},
	}})
	config := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodGet, "/settings/api/config", nil).DecodeObject(t)
	cfg := readObject(t, config, "config")
	readObject(t, readObject(t, cfg, "agents"), "claude-code")["projects"] = []int64{
		inst.FindProject(ctx, t, projectReadonly).ID, inst.FindProject(ctx, t, projectWritable).ID,
	}
	if saved := inst.Console.Call(ctx, t, http.MethodPut, "/settings/api/config", cfg); saved.Status != http.StatusOK {
		t.Fatalf("PUT config: HTTP %d %s", saved.Status, saved.Body)
	}
	inst.Restart(ctx, t)

	allowed := map[string]struct{ kind, path string }{
		"edit-memory":   {"edit", filepath.Join(agentHome(inst, 1), ".brain", "MEMORY.md")},
		"edit-writable": {"edit", filepath.Join(projectPath(inst, projectWritable), "main.go")},
		"read-readonly": {"read", filepath.Join(projectPath(inst, projectReadonly), "notes.md")},
		"exec":          {"execute", "make test"},
		"mcp":           {"other", mcpAllowTitle},
	}
	for prompt, ask := range allowed {
		if result := askPathPermission(t, inst, prompt, ask.kind, ask.path); !result.Allowed {
			t.Errorf("%s must be allowed: %+v", prompt, result)
		}
	}
	for prompt, path := range map[string]string{
		"edit-readonly": filepath.Join(projectPath(inst, projectReadonly), "notes.md"),
		"edit-outside":  filepath.Join(inst.Dir, "elsewhere.md"),
	} {
		if result := askPathPermission(t, inst, prompt, "edit", path); result.Allowed {
			t.Errorf("%s must be refused: %+v", prompt, result)
		}
		inst.WaitAuditLog(t, harness.AuditDeniedMarker, eventTimeout)
		if !inst.AuditDeniedFor("edit", path) {
			t.Fatalf("missing audit for %s; output tail:\n%s", prompt, inst.ReadOutput())
		}
	}
}
