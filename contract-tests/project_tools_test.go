package contracttests

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"telebrain/contract-tests/harness"
)

// Feature: project_list / project_propose (Rust src/mcp/tools.rs)
func Test_ProjectTools_ListAndPropose(t *testing.T) {
	ctx, inst := startWith(t, harness.Options{})
	client := inst.NewMCPClient(ctx, t)

	empty := inst.CallTool(ctx, t, client, "project_list", nil)
	if empty != `{"projects":[],"hint":"還沒有註冊任何專案。可以用 project_propose 提議一個。"}` {
		t.Fatalf("empty project_list = %q", empty)
	}

	path := filepath.Join(inst.Dir, "propose-target")
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
	ok := inst.CallTool(ctx, t, client, "project_propose", map[string]any{
		"name": "demo", "path": path, "reason": "要放報告檔", "description": "示範",
	})
	if !strings.Contains(ok, "已送出提議 P-") || !strings.Contains(ok, "demo") {
		t.Fatalf("propose = %q", ok)
	}
	pending := inst.CallTool(ctx, t, client, "project_propose", map[string]any{
		"name": "demo", "path": path, "reason": "再提一次",
	})
	if !strings.Contains(pending, "待確認") {
		t.Fatalf("pending propose = %q", pending)
	}
	noName := inst.CallTool(ctx, t, client, "project_propose", map[string]any{
		"name": "  ", "path": path, "reason": "x",
	})
	if !strings.Contains(noName, "name 不能是空的") {
		t.Fatalf("empty name = %q", noName)
	}
	noReason := inst.CallTool(ctx, t, client, "project_propose", map[string]any{
		"name": "other", "path": path, "reason": "  ",
	})
	if !strings.Contains(noReason, "為什麼要加這個專案") {
		t.Fatalf("empty reason = %q", noReason)
	}

	// Seed an enabled project and list it.
	ctx2, inst2 := startWith(t, harness.Options{
		Projects: []harness.ProjectSpec{{Name: "alpha", Description: "第一個", Writable: true}},
	})
	client2 := inst2.NewMCPClient(ctx2, t)
	listed := inst2.CallTool(ctx2, t, client2, "project_list", nil)
	var answer struct {
		Projects []map[string]any `json:"projects"`
	}
	if err := json.Unmarshal([]byte(listed), &answer); err != nil || len(answer.Projects) != 1 || !maps.Equal(answer.Projects[0],
		map[string]any{"name": "alpha", "path": projectPath(inst2, "alpha"), "writable": true, "description": "第一個"}) {
		t.Fatalf("project_list = %q", listed)
	}
	exists := inst2.CallTool(ctx2, t, client2, "project_propose", map[string]any{
		"name": "alpha", "path": projectPath(inst2, "alpha"), "reason": "重複",
	})
	if !strings.Contains(exists, "已經有一個註冊過的專案") {
		t.Fatalf("existing name = %q", exists)
	}
}
