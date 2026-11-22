package contracttests

import (
	"net/http"
	"strings"
	"testing"

	"telebrain/contract-tests/harness"
)

// Feature: heartbeat-checklist-tools
func Test_HeartbeatTools_ListAddRemove(t *testing.T) {
	verifies(t, "heartbeat-checklist-tools", "heartbeat_list returns numbered checklist items")
	verifies(t, "heartbeat-checklist-tools", "heartbeat_add appends one checklist item")
	verifies(t, "heartbeat-checklist-tools", "heartbeat_remove deletes one checklist item")
	verifies(t, "heartbeat-checklist-tools", "Heartbeat tools are registered and permitted")

	ctx, inst := startWith(t, harness.Options{})
	client := inst.NewMCPClient(ctx, t)

	empty := inst.CallTool(ctx, t, client, "heartbeat_list", nil)
	if !strings.Contains(empty, "空") {
		t.Fatalf("missing file list = %q", empty)
	}

	created := inst.CallTool(ctx, t, client, "heartbeat_add", map[string]any{"text": checklistItemWatch})
	if !strings.Contains(created, checklistItemWatch) {
		t.Fatalf("add create = %q", created)
	}
	content := harness.ReadHeartbeatMD(t, inst.Dir)
	if !strings.Contains(content, "# Heartbeat") || !strings.Contains(content, "- "+checklistItemWatch) {
		t.Fatalf("file after create = %q", content)
	}

	added := inst.CallTool(ctx, t, client, "heartbeat_add", map[string]any{"text": "  " + checklistItemPRs + "  "})
	if !strings.Contains(added, checklistItemPRs) {
		t.Fatalf("add second = %q", added)
	}
	dup := inst.CallTool(ctx, t, client, "heartbeat_add", map[string]any{"text": checklistItemWatch})
	if !strings.Contains(dup, "已有") {
		t.Fatalf("duplicate = %q", dup)
	}
	blank := inst.CallTool(ctx, t, client, "heartbeat_add", map[string]any{"text": "   "})
	if !strings.Contains(blank, "錯誤") {
		t.Fatalf("blank add = %q", blank)
	}

	listed := inst.CallTool(ctx, t, client, "heartbeat_list", nil)
	if !strings.Contains(listed, "1. "+checklistItemWatch) || !strings.Contains(listed, "2. "+checklistItemPRs) {
		t.Fatalf("list = %q", listed)
	}

	removed := inst.CallTool(ctx, t, client, "heartbeat_remove", map[string]any{"item": "1"})
	if !strings.Contains(removed, checklistItemWatch) {
		t.Fatalf("remove by number = %q", removed)
	}
	byText := inst.CallTool(ctx, t, client, "heartbeat_remove", map[string]any{"item": checklistItemPRs})
	if !strings.Contains(byText, checklistItemPRs) {
		t.Fatalf("remove by text = %q", byText)
	}
	// Re-add two items then remove unknown.
	_ = inst.CallTool(ctx, t, client, "heartbeat_add", map[string]any{"text": checklistItemWatch})
	_ = inst.CallTool(ctx, t, client, "heartbeat_add", map[string]any{"text": checklistItemPRs})
	unknown := inst.CallTool(ctx, t, client, "heartbeat_remove", map[string]any{"item": "5"})
	if !strings.Contains(unknown, "錯誤") && !strings.Contains(unknown, "找不到") {
		t.Fatalf("unknown remove = %q", unknown)
	}
	after := harness.ReadHeartbeatMD(t, inst.Dir)
	if !strings.Contains(after, checklistItemWatch) || !strings.Contains(after, checklistItemPRs) {
		t.Fatalf("file unchanged after unknown remove = %q", after)
	}
}

func Test_HeartbeatTools_DefaultBriefing_MentionsTools(t *testing.T) {
	verifies(t, "heartbeat-checklist-tools", "Default briefing explains when to use heartbeat tools")

	ctx, inst := startWith(t, harness.Options{})
	raw := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodGet, "/settings/api/config", nil).DecodeObject(t)
	defaults, _ := raw["defaults"].(map[string]any)
	briefing, _ := defaults["brain_briefing"].(string)
	for _, needle := range []string{"heartbeat_add", "heartbeat_remove", "schedule_add"} {
		if !strings.Contains(briefing, needle) {
			t.Fatalf("default briefing missing %s: %q", needle, briefing)
		}
	}
	if !strings.Contains(briefing, "固定時間") && !strings.Contains(briefing, "持續留意") {
		t.Fatalf("default briefing missing fixed-vs-ongoing guidance: %q", briefing)
	}

	cfg := readObject(t, raw, "config")
	brain := readObject(t, cfg, "brain")
	brain["briefing"] = "custom-only-briefing {{agents}}"
	saved := inst.Console.Call(ctx, t, http.MethodPut, "/settings/api/config", cfg)
	if saved.Status != http.StatusOK {
		t.Fatalf("PUT custom briefing: %s", saved.Body)
	}
	again := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodGet, "/settings/api/config", nil).DecodeObject(t)
	storedBrain := readObject(t, readObject(t, again, "config"), "brain")
	if storedBrain["briefing"] != "custom-only-briefing {{agents}}" {
		t.Fatalf("stored briefing = %v", storedBrain["briefing"])
	}
}
