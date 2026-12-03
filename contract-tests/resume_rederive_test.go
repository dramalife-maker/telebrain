package contracttests

import (
	"path/filepath"
	"strings"
	"testing"

	"telebrain/contract-tests/harness"
)

// Feature: 對話 session 在 agent 的家
//
//	Scenario: 新 session 開在 agent 的家並收到可存取專案與記憶檔；重啟後在同一個家接續，不再送
//
//	對應 openspec agent-session-home: Conversation sessions run in the agent home；
//	New sessions are told their projects and memory file
func Test_Session_RunsInTheAgentHome(t *testing.T) {
	verifies(t, "agent-session-home", "Conversation sessions run in the agent home")
	verifies(t, "agent-session-home", "New sessions are told their projects and memory file")
	ctx, inst := startWith(t, harness.Options{Projects: []harness.ProjectSpec{{Name: projectAlpha}}})
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{pingRule()}})

	converse(t, inst, firstTopic, "ping")

	sessions := inst.Agent.ListPromptedSessions()
	if len(sessions) != 1 || !samePath(sessions[0].Cwd, agentHome(inst, 1)) {
		t.Fatalf("sessions %+v, want the home %s", sessions, agentHome(inst, 1))
	}
	note := sessions[0].Prompts[0]
	if len(withoutAccessNote(t, sessions[0].Prompts)) != 1 || !strings.Contains(note, "沒有可存取的專案") ||
		!strings.Contains(note, filepath.Join(agentHome(inst, 1), ".brain", "MEMORY.md")) {
		t.Fatalf("prompts %q", sessions[0].Prompts)
	}

	inst.Agent.ClearLog(t)
	inst.Restart(ctx, t)
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{pingRule()}})
	converse(t, inst, firstTopic, "ping after restart")
	if len(inst.Agent.ListResumes()) == 0 || containsAny(inst.Agent.ListPrompts(), accessNoteMarker) {
		t.Fatalf("resumes %v, prompts %q", inst.Agent.ListResumes(), inst.Agent.ListPrompts())
	}
}

// Feature: resume 重新推導 agent／model
//
//	Scenario: persisted agent 的 model 在 resume 時套用；停用後改走預設 agent
func Test_Resume_RederivesAgentAndFallback(t *testing.T) {
	verifies(t, "task-project-routing", "Resuming an agent-scoped thread session re-derives backend and model/effort from the persisted agent")
	verifies(t, "task-project-routing", "An agent removed or disabled before resume falls back to the brain's default agent")

	secondary := harness.NewFakeAgent(t, t.TempDir())
	ctx, inst := startWith(t, harness.Options{
		AgentNames: []string{"a1", "a2"},
		MutateConfig: func(config map[string]any) {
			agents, _ := config["agents"].(map[string]any)
			a2, _ := agents["a2"].(map[string]any)
			a2["provider_id"] = harness.AddProvider(config, "claude-code", "Claude Code (2)", secondary)
			a2["model"] = "model-a2"
			a2["effort"] = "high"
		},
	})
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{
		{Match: summaryMarker, Actions: []harness.Action{{Reply: "摘要"}}},
		pingRule(),
	}})
	secondary.SetScript(t, harness.Script{Rules: []harness.Rule{
		{Match: summaryMarker, Actions: []harness.Action{{Reply: "摘要"}}},
		pingRule(),
	}})

	converse(t, inst, firstTopic, "ping")
	commandReply(t, inst, firstTopic, "/agent a2")
	if savedSession(ctx, t, inst, firstTopic).Agent != "a2" {
		t.Fatalf("agent = %q", savedSession(ctx, t, inst, firstTopic).Agent)
	}

	inst.Agent.ClearLog(t)
	secondary.ClearLog(t)
	inst.Restart(ctx, t)
	secondary.SetScript(t, harness.Script{Rules: []harness.Rule{pingRule()}})
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{pingRule()}})

	beforePong := countDelivered(inst, "pong")
	say(inst, inst.UserID, firstTopic, "ping via a2")
	harness.Eventually(t, eventTimeout, "a2 pong", func() bool {
		return countDelivered(inst, "pong") > beforePong
	})
	if len(secondary.ListResumes()) == 0 && len(secondary.ListPromptedSessions()) == 0 {
		t.Fatalf("a2 did not handle resume; a1 sessions=%+v", inst.Agent.ListPromptedSessions())
	}
	foundModel := false
	for _, entry := range secondary.ListConfigs("model") {
		if entry.Text == "model-a2" {
			foundModel = true
			break
		}
	}
	if !foundModel {
		t.Fatalf("expected model-a2 config on a2: %+v", secondary.ListConfigs(""))
	}

	// Persisted agent disabled: Rust surfaces `agent "…" 已停用` to the chat.
	secondary.ClearLog(t)
	inst.Agent.ClearLog(t)
	disableAgentViaConfig(ctx, t, inst, "a2")
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{pingRule()}})
	beforeDelivered := len(inst.Bot.ListDelivered(inst.ChatID))
	say(inst, inst.UserID, firstTopic, "ping after a2 disabled")
	const disabledMarker = `agent "a2" 已停用`
	harness.Eventually(t, eventTimeout, "disabled-agent error reply", func() bool {
		for _, request := range inst.Bot.ListDelivered(inst.ChatID)[beforeDelivered:] {
			if strings.Contains(request.Text(), disabledMarker) {
				return true
			}
		}
		return false
	})
	if len(secondary.ListPromptedSessions()) != 0 {
		t.Fatalf("disabled a2 must not receive prompts: %+v", secondary.ListPromptedSessions())
	}
}
