package contracttests

import (
	"net/http"
	"strings"
	"testing"

	"telebrain/contract-tests/harness"
)

// Feature: resume 重新推導專案 cwd
//
//	Scenario: 重啟後跟進訊息以 project path 為 cwd；專案刪除後退回 brain workdir
func Test_Resume_RederivesProjectCwd(t *testing.T) {
	verifies(t, "task-project-routing", "Resuming a project-scoped thread session re-derives cwd from the persisted project_id")
	ctx, inst := startWith(t, harness.Options{
		Projects: []harness.ProjectSpec{{Name: projectAlpha}},
	})
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{pingRule()}})
	converse(t, inst, firstTopic, "ping")
	commandReply(t, inst, firstTopic, "/project switch "+projectAlpha)
	saved := savedSession(ctx, t, inst, firstTopic)
	if saved.ProjectName == nil || *saved.ProjectName != projectAlpha {
		t.Fatalf("project = %v", saved.ProjectName)
	}

	inst.Agent.ClearLog(t)
	inst.Restart(ctx, t)
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{pingRule()}})
	converse(t, inst, firstTopic, "ping after restart")
	resumes := inst.Agent.ListResumes()
	if len(resumes) == 0 {
		t.Fatal("expected session/resume after restart")
	}
	var found bool
	for _, session := range inst.Agent.ListPromptedSessions() {
		if samePath(session.Cwd, projectPath(inst, projectAlpha)) && containsAny(session.Prompts, "ping after restart") {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("resume cwd missing alpha: sessions=%+v resumes=%v", inst.Agent.ListPromptedSessions(), resumes)
	}

	project := inst.FindProject(ctx, t, projectAlpha)
	inst.DeleteProjectAPI(ctx, t, project.ID, http.StatusOK)
	inst.Agent.ClearLog(t)
	inst.Restart(ctx, t)
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{pingRule()}})
	converse(t, inst, firstTopic, "ping after project removed")
	found = false
	for _, session := range inst.Agent.ListPromptedSessions() {
		if samePath(session.Cwd, brainWorkdir(inst)) && containsAny(session.Prompts, "ping after project removed") {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected brain workdir after project removed: %+v", inst.Agent.ListPromptedSessions())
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
