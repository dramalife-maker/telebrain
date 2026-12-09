package contracttests

import (
	"regexp"
	"slices"
	"strings"
	"testing"
)

// Feature: go-todos-mcp-events — Todo tools expose completion time
func Test_Mytodo_Completed_ShowsAndQueriesTheCompletionTime(t *testing.T) {
	verifies(t, "go-todos-mcp-events", "Todo tools expose completion time")
	ctx, inst := startInstance(t)
	client := inst.NewMCPClient(ctx, t)

	tools, err := client.ListTools(ctx)
	if err != nil || !slices.Contains(tools, "mytodo_completed") {
		t.Fatalf("tools = %v (%v)", tools, err)
	}
	if added := inst.CallTool(ctx, t, client, "mytodo_add", map[string]any{"title": "完成時間待辦"}); !strings.Contains(added, "已新增") {
		t.Fatalf("mytodo_add = %q", added)
	}
	if completed := inst.CallTool(ctx, t, client, "mytodo_complete", map[string]any{"todo_id": 1}); strings.HasPrefix(completed, "錯誤：") {
		t.Fatalf("mytodo_complete = %q", completed)
	}

	listed := inst.CallTool(ctx, t, client, "mytodo_list", map[string]any{"status": "done"})
	stamp := regexp.MustCompile(`（完成 (\d{4}-\d{2}-\d{2}) \d{2}:\d{2}）`).FindStringSubmatch(listed)
	if !strings.Contains(listed, "完成時間待辦") || stamp == nil {
		t.Fatalf("mytodo_list done = %q", listed)
	}
	day := stamp[1]
	if found := inst.CallTool(ctx, t, client, "mytodo_completed", map[string]any{"from": day}); !strings.Contains(found, "完成時間待辦") || !strings.Contains(found, "（完成 "+day) {
		t.Fatalf("mytodo_completed %s = %q", day, found)
	}
	if empty := inst.CallTool(ctx, t, client, "mytodo_completed", map[string]any{"from": "2020-01-01"}); empty != "這段期間沒有完成的待辦。" {
		t.Fatalf("mytodo_completed on an empty day = %q", empty)
	}
	if tooLong := inst.CallTool(ctx, t, client, "mytodo_completed", map[string]any{"from": "2026-10-01", "to": "2026-12-09"}); !strings.HasPrefix(tooLong, "錯誤：") || !strings.Contains(tooLong, "42") {
		t.Fatalf("mytodo_completed over 42 days = %q", tooLong)
	}
}
