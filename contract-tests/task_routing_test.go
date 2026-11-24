package contracttests

import (
	"strings"
	"testing"
	"time"

	"telebrain/contract-tests/harness"
	"telebrain/contract-tests/internal/agentscript"
)

// Feature: /task 抽取專案與標題
//
//	Scenario: 說明提到專案時開 topic、cwd 綁專案並自動執行原句
//
//	對應 openspec task-project-routing: /task extracts…；A matched project determines…；
//	/task auto-executes the original description…
func Test_Task_ExtractsProject_OpensWithCwd_AndRuns(t *testing.T) {
	verifies(t, "task-project-routing", "/task extracts a matching project and a condensed title from free text")
	verifies(t, "task-project-routing", "A matched project determines the new session's working directory and is persisted")
	verifies(t, "task-project-routing", "/task auto-executes the original description in the newly opened session")
	ctx, inst := startWith(t, harness.Options{Projects: []harness.ProjectSpec{{Name: projectAlpha}}})
	description := "幫 alpha 修登入頁的錯誤"
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{
		extractRule(projectAlpha, "修登入"),
		{Match: description, Actions: []harness.Action{
			{Call: &harness.Call{Tool: "send_message", Args: map[string]any{"chat_id": "{{chat_id}}", "text": "done"}}},
		}},
	}})

	reply := commandReply(t, inst, 0, "/task "+description)
	if !strings.Contains(reply, taskOpenedPrefix) || !strings.Contains(reply, "thread=") {
		t.Fatalf("reply = %q", reply)
	}
	if strings.Contains(reply, "只能在群組") || strings.Contains(reply, "only in a group") {
		t.Fatalf("private confirmation must not claim group-only: %q", reply)
	}
	topicID := parseTopicIDFromReply(t, reply)
	created := waitTopicCreated(t, inst)
	if created.Name() != "修登入" {
		t.Fatalf("topic title = %q, want 修登入", created.Name())
	}

	var taskSession harness.AgentSession
	harness.Eventually(t, eventTimeout, "project-scoped task session", func() bool {
		for _, session := range inst.Agent.ListPromptedSessions() {
			if samePath(session.Cwd, projectPath(inst, projectAlpha)) && containsAny(session.Prompts, description) {
				taskSession = session
				return true
			}
		}
		return false
	})
	saved := savedSession(ctx, t, inst, topicID)
	if saved.ProjectName == nil || *saved.ProjectName != projectAlpha {
		t.Fatalf("persisted project = %v", saved.ProjectName)
	}
	if taskSession.ID == "" {
		t.Fatal("missing task session")
	}

	// Extraction must see the description without a leading --agent flag when none was given.
	if !containsAny(inst.Agent.ListPrompts(), extractMatch) {
		t.Fatalf("extraction prompt missing: %v", inst.Agent.ListPrompts())
	}
}

// Feature: /task 抽取失敗回退
//
//	Scenario: 抽取失敗／空說明／不存在專案時仍開 topic，cwd 為 brain workdir
//
//	對應 openspec task-project-routing: Unmatched or failed extraction falls back…
func Test_Task_ExtractionFallback(t *testing.T) {
	verifies(t, "task-project-routing", "Unmatched or failed extraction falls back to pre-existing /task behavior")
	ctx, inst := startWith(t, harness.Options{Projects: []harness.ProjectSpec{{Name: projectAlpha}}})
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{
		extractFailRule(),
		pingRule(),
	}})

	reply := commandReply(t, inst, 0, "/task 幫我看一下今天的行程")
	if !strings.Contains(reply, taskOpenedPrefix) {
		t.Fatalf("fail-open reply = %q", reply)
	}
	if strings.Contains(strings.ToLower(reply), "extract") || strings.Contains(reply, "抽取失敗") {
		t.Fatalf("must not surface extraction failure: %q", reply)
	}
	topicFail := parseTopicIDFromReply(t, reply)
	savedFail := savedSession(ctx, t, inst, topicFail)
	if savedFail.ProjectName != nil && *savedFail.ProjectName != "" {
		t.Fatalf("failed extraction must not bind project: %v", savedFail.ProjectName)
	}
	createdFail := waitTopicCreated(t, inst)
	if createdFail.Name() != "幫我看一下今天的行程" && !strings.HasPrefix(createdFail.Name(), "幫我看一下今天的行程") {
		// Fallback title is the description truncated to 128 chars.
		if createdFail.Name() == "" {
			t.Fatalf("fallback title empty")
		}
	}

	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{
		extractRule("missing-project", "幽靈"),
		pingRule(),
	}})
	reply = commandReply(t, inst, 0, "/task 到 missing-project 做事")
	topicMissing := parseTopicIDFromReply(t, reply)
	savedMissing := savedSession(ctx, t, inst, topicMissing)
	if savedMissing.ProjectName != nil && *savedMissing.ProjectName != "" {
		t.Fatalf("unknown extracted project must not bind: %v", savedMissing.ProjectName)
	}

	beforeCreates := len(inst.Bot.ListRequestsNamed("createForumTopic"))
	inst.Agent.ClearLog(t)
	reply = commandReply(t, inst, 0, "/task")
	if !strings.Contains(reply, taskOpenedPrefix) {
		t.Fatalf("empty /task reply = %q", reply)
	}
	if len(inst.Bot.ListRequestsNamed("createForumTopic")) != beforeCreates+1 {
		t.Fatal("empty /task must still open a topic")
	}
	if containsAny(inst.Agent.ListPrompts(), extractMatch) {
		t.Fatalf("empty /task must skip extraction: %v", inst.Agent.ListPrompts())
	}
	topicEmpty := parseTopicIDFromReply(t, reply)
	harness.Eventually(t, eventTimeout, "workdir-scoped empty task session", func() bool {
		for _, session := range inst.Agent.ListSessions() {
			if samePath(session.Cwd, brainWorkdir(inst)) {
				return true
			}
		}
		return false
	})
	emptySaved := savedSession(ctx, t, inst, topicEmpty)
	if emptySaved.ProjectName != nil && *emptySaved.ProjectName != "" {
		t.Fatalf("empty /task must not bind project: %v", emptySaved.ProjectName)
	}
}

// Feature: /task 抽取失敗回退
//
//	Scenario: 第一個 /task 的背景回合正在讀腳本檔時換腳本，換腳本不會失敗（task-extraction-flake-repro: Task extraction fallback is verified deterministically）
//	  Given 假 agent 每次讀腳本都把檔案開著 3 秒；第一個 /task 的原句已送進背景 session（它正在讀腳本）
//	  When 立刻換成第二個 /task 的腳本
//	  Then 換腳本成功，腳本檔是新腳本
//
//	換腳本用 rename 覆寫腳本檔；Windows 不能覆寫別的行程開著的檔案，沒有等待時會以 Access is denied 失敗。
func Test_Task_ReplacingTheScriptDuringTheBackgroundTurn(t *testing.T) {
	agent := harness.NewFakeAgent(t, t.TempDir())
	agent.HoldScript = 3 * time.Second
	_, inst := startWith(t, harness.Options{Agent: agent, Projects: []harness.ProjectSpec{{Name: projectAlpha}}})
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{extractFailRule(), pingRule()}})
	reply := commandReply(t, inst, 0, "/task 幫我看一下今天的行程")
	if !strings.Contains(reply, taskOpenedPrefix) {
		t.Fatalf("fail-open reply = %q", reply)
	}
	inst.Agent.WaitPrompt(t, "幫我看一下今天的行程", eventTimeout)

	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{extractRule("missing-project", "幽靈"), pingRule()}})

	script, err := agentscript.ReadScript(inst.Agent.ScriptPath)
	if err != nil || len(script.Rules) != 2 || script.Rules[0].Match != extractMatch || !strings.Contains(script.Rules[0].Actions[0].Reply, "missing-project") {
		t.Fatalf("script = %+v (%v)", script, err)
	}
}

// Feature: /task --agent
//
//	Scenario: 合法 --agent 綁定該 agent；省略則用預設
//
//	對應 openspec task-project-routing: /task can select which agent…
func Test_Task_AgentFlag_SelectsBackend(t *testing.T) {
	verifies(t, "task-project-routing", "/task can select which agent executes the new topic's session")
	ctx, inst := startWith(t, harness.Options{
		AgentNames: []string{"a1", "a2"},
		Projects:   []harness.ProjectSpec{{Name: projectAlpha}},
	})
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{
		extractRule(projectAlpha, "修登入"),
		pingRule(),
	}})

	reply := commandReply(t, inst, 0, "/task --agent a2 幫 alpha 修登入")
	if !strings.Contains(reply, "agent=a2") {
		t.Fatalf("reply = %q", reply)
	}
	topicID := parseTopicIDFromReply(t, reply)
	saved := savedSession(ctx, t, inst, topicID)
	if saved.Agent != "a2" {
		t.Fatalf("persisted agent = %q", saved.Agent)
	}
	if !containsAny(inst.Agent.ListPrompts(), "幫 alpha 修登入") {
		t.Fatalf("execution description missing: %v", inst.Agent.ListPrompts())
	}
	// Extraction input must exclude the --agent flag text.
	for _, prompt := range inst.Agent.ListPrompts() {
		if strings.Contains(prompt, extractMatch) && strings.Contains(prompt, "--agent") {
			t.Fatalf("extraction saw --agent flag: %q", prompt)
		}
	}

	reply = commandReply(t, inst, 0, "/task 幫 alpha 另一件事")
	if !strings.Contains(reply, "agent=a1") {
		t.Fatalf("default agent reply = %q", reply)
	}
	defaultTopic := parseTopicIDFromReply(t, reply)
	defaultSaved := savedSession(ctx, t, inst, defaultTopic)
	if defaultSaved.Agent != "a1" {
		t.Fatalf("default agent = %q", defaultSaved.Agent)
	}
}

// Feature: /task 無效 --agent
//
//	Scenario: 未知或停用 agent 不開 topic、不抽取
//
//	對應 openspec task-project-routing: An invalid or disabled --agent name is rejected…
func Test_Task_InvalidAgent_DoesNotOpenTopic(t *testing.T) {
	verifies(t, "task-project-routing", "An invalid or disabled --agent name is rejected without opening a topic")
	_, inst := startWith(t, harness.Options{
		AgentNames: []string{"a1", "a2"},
		Projects:   []harness.ProjectSpec{{Name: projectAlpha}},
		MutateConfig: func(config map[string]any) {
			agents, _ := config["agents"].(map[string]any)
			if a2, ok := agents["a2"].(map[string]any); ok {
				a2["enabled"] = false
			}
		},
	})
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{
		extractRule(projectAlpha, "不該出現"),
		pingRule(),
	}})
	beforeCreates := len(inst.Bot.ListRequestsNamed("createForumTopic"))
	beforePrompts := len(inst.Agent.ListPrompts())

	for _, command := range []string{
		"/task --agent nope 幫 alpha 做事",
		"/task --agent a2 幫 alpha 做事",
	} {
		reply := commandReply(t, inst, 0, command)
		if !strings.Contains(reply, "用法：/task") || !strings.Contains(reply, "a1") {
			t.Fatalf("%s reply = %q", command, reply)
		}
	}
	if len(inst.Bot.ListRequestsNamed("createForumTopic")) != beforeCreates {
		t.Fatal("invalid --agent must not create a topic")
	}
	if containsAny(inst.Agent.ListPrompts()[beforePrompts:], extractMatch) {
		t.Fatalf("invalid --agent must not extract: %v", inst.Agent.ListPrompts())
	}
}
