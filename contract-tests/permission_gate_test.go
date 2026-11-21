package contracttests

import (
	"testing"

	"telebrain/contract-tests/harness"
)

// Feature: 專案權限閘門
//
//	Scenario: 唯讀專案拒絕 write（edit）、允許 read／execute；可寫專案放行 write；
//	MCP 白名單 title 略過閘門；無專案 session 的非 other kind 不受專案閘門影響。
//
//	對應 openspec task-project-routing: Non-whitelisted actions…gated by writable flag
func Test_Permission_ProjectWritableGate(t *testing.T) {
	verifies(t, "task-project-routing", "Non-whitelisted actions on a project-scoped thread are gated by the project's writable flag")
	ctx, inst := startWith(t, harness.Options{Projects: []harness.ProjectSpec{
		{Name: projectReadonly, Writable: false},
		{Name: projectWritable, Writable: true},
	}})
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{pingRule()}})
	converse(t, inst, 0, "ping")

	// Read-only: read allowed, edit denied + audit, execute allowed.
	bindProject(t, inst, projectReadonly)
	readResult := askPermissionOnPrompt(t, inst, "please-read", "read", "Read notes.md")
	if !readResult.Allowed {
		t.Fatalf("read on readonly: %+v", readResult)
	}
	editResult := askPermissionOnPrompt(t, inst, "please-edit", "edit", "Edit notes.md")
	if editResult.Allowed {
		t.Fatalf("edit on readonly must deny: %+v", editResult)
	}
	inst.WaitAuditLog(t, harness.AuditDeniedMarker, eventTimeout)
	if !inst.AuditDeniedFor("edit", "Edit notes.md") {
		t.Fatalf("missing audit for edit deny; output tail:\n%s", inst.ReadOutput())
	}
	execResult := askPermissionOnPrompt(t, inst, "please-exec", "execute", "Run make test")
	if !execResult.Allowed {
		t.Fatalf("execute on readonly must allow (Rust rule): %+v", execResult)
	}

	// Writable project allows edit.
	bindProject(t, inst, projectWritable)
	writeOK := askPermissionOnPrompt(t, inst, "write-ok", "edit", "Edit main.go")
	if !writeOK.Allowed {
		t.Fatalf("edit on writable: %+v", writeOK)
	}

	// MCP whitelist title bypasses gating on a read-only project.
	bindProject(t, inst, projectReadonly)
	whitelisted := askPermissionOnPrompt(t, inst, "mcp-ok", "edit", mcpAllowTitle)
	if !whitelisted.Allowed {
		t.Fatalf("MCP whitelist title must allow: %+v", whitelisted)
	}

	// No project: non-other kinds are allowed by GlobalGate (unchanged).
	commandReply(t, inst, 0, "/project switch none")
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{pingRule()}})
	converse(t, inst, 0, "ping after none")
	noProject := askPermissionOnPrompt(t, inst, "free-edit", "edit", "Edit anywhere.go")
	if !noProject.Allowed {
		t.Fatalf("no-project edit must allow: %+v", noProject)
	}
	_ = ctx
}
