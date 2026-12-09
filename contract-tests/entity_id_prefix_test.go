package contracttests

import (
	"strings"
	"testing"
)

// Feature: entity-id-prefix — ids are shown with a letter and read back in every form
func Test_EntityIDPrefix_MCPShowsAndAcceptsPrefixedIDs(t *testing.T) {
	verifies(t, "entity-id-prefix", "Entity ids are shown with a one-letter prefix")
	verifies(t, "entity-id-prefix", "Id inputs accept prefixed and bare forms")
	ctx, inst := startInstance(t)
	client := inst.NewMCPClient(ctx, t)
	for _, title := range []string{"買菜", "寄信", "訂位", "報帳"} {
		added := inst.CallTool(ctx, t, client, "mytodo_add", map[string]any{"title": title})
		if !strings.HasPrefix(added, "✅ 已新增待辦 T-") {
			t.Fatalf("mytodo_add = %q", added)
		}
	}

	listed := inst.CallTool(ctx, t, client, "mytodo_list", nil)
	if !strings.Contains(listed, "T-1 [open] 買菜") || strings.Contains(listed, "#1") {
		t.Fatalf("mytodo_list = %q", listed)
	}
	wrongPrefix := inst.CallTool(ctx, t, client, "mytodo_complete", map[string]any{"todo_id": "S-1"})
	if !strings.HasPrefix(wrongPrefix, "錯誤：S-1 是排程編號，這裡要待辦編號（T-…）") {
		t.Fatalf("mytodo_complete with S-1 = %q", wrongPrefix)
	}
	if still := inst.CallTool(ctx, t, client, "mytodo_list", nil); !strings.Contains(still, "T-1 [open] 買菜") {
		t.Fatalf("a wrong prefix changed todo 1: %q", still)
	}
	for _, form := range []any{"T-1", "t-2", 3, "4"} {
		done := inst.CallTool(ctx, t, client, "mytodo_complete", map[string]any{"todo_id": form})
		if !strings.HasPrefix(done, "✔️ 已完成待辦 T-") {
			t.Fatalf("mytodo_complete with %v = %q", form, done)
		}
	}
	finished := inst.CallTool(ctx, t, client, "mytodo_list", map[string]any{"status": "done"})
	for _, want := range []string{"T-1 [done]", "T-2 [done]", "T-3 [done]", "T-4 [done]"} {
		if !strings.Contains(finished, want) {
			t.Fatalf("mytodo_list done lacks %q: %q", want, finished)
		}
	}
}
