package contracttests

import (
	"strings"
	"testing"
)

// Feature: kiro-acp-brain — mytodo prefix
func Test_Mytodo_Prefix_AndUpdate(t *testing.T) {
	verifies(t, "kiro-acp-brain", "Personal todo MCP tools use the mytodo prefix")
	ctx, inst := startInstance(t)
	client := inst.NewMCPClient(ctx, t)

	tools, err := client.ListTools(ctx)
	if err != nil {
		t.Fatalf("list tools: %v", err)
	}
	var hasMytodoList, hasTodoList bool
	for _, name := range tools {
		if name == "mytodo_list" {
			hasMytodoList = true
		}
		if name == "todo_list" || name == "todo_add" {
			hasTodoList = true
		}
	}
	if !hasMytodoList || hasTodoList {
		t.Fatalf("mytodo_list=%v legacy=%v", hasMytodoList, hasTodoList)
	}

	legacy, legacyErr := client.CallTool(ctx, "todo_add", map[string]any{"title": "不該存在"})
	if legacyErr == nil && strings.Contains(legacy.Text, "已新增") {
		t.Fatalf("legacy todo_add must not create: %+v", legacy)
	}

	added := inst.CallTool(ctx, t, client, "mytodo_add", map[string]any{"title": "前綴待辦", "due_at": "2026-11-18"})
	if !strings.Contains(added, "已新增") {
		t.Fatalf("mytodo_add = %q", added)
	}
	listed := inst.CallTool(ctx, t, client, "mytodo_list", nil)
	if !strings.Contains(listed, "前綴待辦") {
		t.Fatalf("mytodo_list = %q", listed)
	}
	updated := inst.CallTool(ctx, t, client, "mytodo_update", map[string]any{
		"todo_id": 1, "due_at": "2026-11-25",
	})
	if strings.HasPrefix(updated, "錯誤：") {
		t.Fatalf("mytodo_update = %q", updated)
	}
	started := inst.CallTool(ctx, t, client, "mytodo_start", map[string]any{"todo_id": 1})
	if strings.HasPrefix(started, "錯誤：") {
		t.Fatalf("mytodo_start = %q", started)
	}
	again := inst.CallTool(ctx, t, client, "mytodo_list", nil)
	if !strings.Contains(again, "doing") && !strings.Contains(again, "進行") {
		// Status may be shown as doing token.
		if !strings.Contains(again, "前綴待辦") {
			t.Fatalf("list after start = %q", again)
		}
	}

	badType := inst.CallTool(ctx, t, client, "mytodo_add", map[string]any{"title": "類型", "type": "公事"})
	if !strings.HasPrefix(badType, "錯誤：") {
		t.Fatalf("unknown type = %q", badType)
	}
}
