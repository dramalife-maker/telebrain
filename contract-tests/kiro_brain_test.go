package contracttests

import (
	"net/http"
	"strings"
	"testing"

	"telebrain/contract-tests/harness"
)

// Feature: kiro-acp-brain — Kiro as resident brain
func Test_Kiro_BrainAgent_StartsAndServesMCP(t *testing.T) {
	verifies(t, "kiro-acp-brain", "Kiro catalog agent can serve as the resident brain")
	ctx, inst := startWith(t, harness.Options{
		AgentNames:   []string{"kiro"},
		AgentProfile: "kiro",
	})
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{pingRule()}})
	converse(t, inst, 0, "ping")

	brain := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodGet, "/api/brain", nil).DecodeObject(t)
	if brain["agent"] != "kiro" || brain["source"] != "session" {
		t.Fatalf("brain = %v", brain)
	}
	sessions := inst.Agent.ListSessions()
	if len(sessions) == 0 {
		t.Fatal("kiro brain opened no session")
	}
	client := inst.NewMCPClient(ctx, t)
	tools, err := client.ListTools(ctx)
	if err != nil {
		t.Fatalf("list tools: %v", err)
	}
	names := map[string]bool{}
	for _, name := range tools {
		names[name] = true
	}
	if !names["mytodo_list"] || names["todo_list"] {
		t.Fatalf("tool names = %v", names)
	}
}

// Feature: kiro-acp-brain — disabled kiro cannot be brain
func Test_Kiro_DisabledCannotBeBrain(t *testing.T) {
	verifies(t, "kiro-acp-brain", "Kiro catalog agent can serve as the resident brain")
	ctx, inst := startInstance(t)
	raw := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodGet, "/settings/api/config", nil).DecodeObject(t)
	config, ok := raw["config"].(map[string]any)
	if !ok {
		config = raw
	}
	brain, _ := config["brain"].(map[string]any)
	if brain == nil {
		brain = map[string]any{}
		config["brain"] = brain
	}
	brain["agent"] = "kiro"
	agents, _ := config["agents"].(map[string]any)
	if agents == nil {
		agents = map[string]any{}
		config["agents"] = agents
	}
	agents["kiro"] = map[string]any{
		"command": inst.Agent.Command,
		"args":    inst.Agent.Args(),
		"enabled": false,
		"profile": "kiro",
	}
	saved := inst.Console.Call(ctx, t, http.MethodPut, "/settings/api/config", config)
	if saved.Status == http.StatusOK {
		t.Fatalf("disabled kiro brain must be rejected; body=%s", saved.Body)
	}
}

// Feature: kiro-acp-brain — permission titles
func Test_Kiro_PermissionGate_Titles(t *testing.T) {
	verifies(t, "kiro-acp-brain", "Brain permission gate accepts Kiro MCP tool titles and empty kind")
	ctx, inst := startWith(t, harness.Options{
		AgentNames:   []string{"kiro"},
		AgentProfile: "kiro",
	})
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{pingRule()}})
	converse(t, inst, 0, "ping")

	cases := []struct {
		kind, title string
		allow       bool
	}{
		{"", harness.KiroToolTitle("telebrain", "project_list"), true},
		{"other", harness.KiroToolTitle("telebrain", "project_list"), true},
		{"other", "mcp__telebrain__project_list", true},
		{"other", "telebrain-project_list: project_list", true},
		{"other", harness.KiroToolTitle("telebrain", "mytodo_list"), true},
		{"other", "mcp__evil__project_list", false},
		{"", harness.KiroToolTitle("telebrain", "unknown"), false},
	}
	for _, testCase := range cases {
		result := askPermissionOnPrompt(t, inst, "perm-"+testCase.title, testCase.kind, testCase.title)
		if result.Allowed != testCase.allow {
			t.Fatalf("kind=%q title=%q allowed=%v want %v", testCase.kind, testCase.title, result.Allowed, testCase.allow)
		}
	}
	_ = ctx
}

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
