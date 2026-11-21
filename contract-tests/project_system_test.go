package contracttests

import (
	"strings"
	"testing"

	"telebrain/contract-tests/harness"
)

const (
	projectAlpha = "alpha"
	projectBeta  = "beta"
	alphaPrompt  = "這個專案是 alpha 工具"
	threadPrompt = "這次先不要動 migration"
)

// Feature: /project switch 綁定專案
//
//	Scenario: 一般對話與既有 topic 切換專案並寫入 project_id；cwd 換成專案路徑
//
//	對應 openspec switch-project: /project switch rebinds…、/project switch none clears…
func Test_ProjectSwitch_RebindsAndClears(t *testing.T) {
	verifies(t, "switch-project", "/project switch rebinds the current chat or topic session to a named enabled project")
	verifies(t, "switch-project", "/project switch none clears the project binding")
	ctx, inst := startWith(t, harness.Options{Projects: []harness.ProjectSpec{
		{Name: projectAlpha, SystemPrompt: alphaPrompt},
		{Name: projectBeta},
	}})
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{pingRule()}})
	converse(t, inst, 0, "ping")
	inst.Agent.ClearLog(t)

	reply := commandReply(t, inst, 0, "/project switch "+projectAlpha)
	if !strings.Contains(reply, projectSwitched) || !strings.Contains(reply, projectAlpha) {
		t.Fatalf("switch reply = %q", reply)
	}
	saved := savedSession(ctx, t, inst, 0)
	if saved.ProjectName == nil || *saved.ProjectName != projectAlpha {
		t.Fatalf("project_name = %v", saved.ProjectName)
	}
	sessions := inst.Agent.ListPromptedSessions()
	if len(sessions) == 0 || !samePath(sessions[len(sessions)-1].Cwd, projectPath(inst, projectAlpha)) {
		t.Fatalf("cwd after switch = %+v, want %s", sessions, projectPath(inst, projectAlpha))
	}
	if !containsAny(sessions[len(sessions)-1].Prompts, alphaPrompt) {
		t.Fatalf("missing project system prompt: %q", sessions[len(sessions)-1].Prompts)
	}

	inst.Agent.ClearLog(t)
	reply = commandReply(t, inst, firstTopic, "/project switch "+projectBeta)
	if !strings.Contains(reply, projectBeta) {
		t.Fatalf("topic switch reply = %q", reply)
	}
	topicSaved := savedSession(ctx, t, inst, firstTopic)
	if topicSaved.ProjectName == nil || *topicSaved.ProjectName != projectBeta {
		t.Fatalf("topic project = %v", topicSaved.ProjectName)
	}
	if creates := inst.Bot.ListRequestsNamed("createForumTopic"); len(creates) != 0 {
		t.Fatalf("switch must not create a topic: %+v", creates)
	}

	inst.Agent.ClearLog(t)
	reply = commandReply(t, inst, 0, "/project switch none")
	if !strings.Contains(reply, "none") {
		t.Fatalf("clear reply = %q", reply)
	}
	cleared := savedSession(ctx, t, inst, 0)
	if cleared.ProjectName != nil && *cleared.ProjectName != "" {
		t.Fatalf("project_name after none = %v", cleared.ProjectName)
	}
	clearedSessions := inst.Agent.ListPromptedSessions()
	if len(clearedSessions) == 0 || !samePath(clearedSessions[len(clearedSessions)-1].Cwd, brainWorkdir(inst)) {
		t.Fatalf("cwd after none = %+v, want %s", clearedSessions, brainWorkdir(inst))
	}
}

// Feature: /project switch 保留 agent
//
//	Scenario: topic 綁定非預設 agent 後切專案，agent 欄位不變
//
//	對應 openspec switch-project: Switching project preserves the agent binding
func Test_ProjectSwitch_PreservesAgent(t *testing.T) {
	verifies(t, "switch-project", "Switching project preserves the agent binding")
	ctx, inst := startWith(t, harness.Options{
		AgentNames: []string{"a1", "a2"},
		Projects:   []harness.ProjectSpec{{Name: projectAlpha}, {Name: projectBeta}},
	})
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{
		{Match: summaryMarker, Actions: []harness.Action{{Reply: "摘要"}}},
		pingRule(),
	}})
	converse(t, inst, firstTopic, "ping")
	commandReply(t, inst, firstTopic, "/agent a2")
	before := savedSession(ctx, t, inst, firstTopic)
	if before.Agent != "a2" {
		t.Fatalf("precondition agent = %q", before.Agent)
	}

	reply := commandReply(t, inst, firstTopic, "/project switch "+projectBeta)
	if !strings.Contains(reply, projectBeta) {
		t.Fatalf("reply = %q", reply)
	}
	after := savedSession(ctx, t, inst, firstTopic)
	if after.Agent != "a2" {
		t.Fatalf("agent after switch = %q", after.Agent)
	}
	if after.ProjectName == nil || *after.ProjectName != projectBeta {
		t.Fatalf("project after switch = %v", after.ProjectName)
	}
}

// Feature: /project switch 無效名稱
//
//	Scenario: 未知或缺少名稱回用法、不改 session
//
//	對應 openspec switch-project: Invalid or missing /project switch name is rejected…
func Test_ProjectSwitch_InvalidName_DoesNotMutate(t *testing.T) {
	verifies(t, "switch-project", "Invalid or missing /project switch name is rejected without mutating the session")
	ctx, inst := startWith(t, harness.Options{Projects: []harness.ProjectSpec{{Name: projectAlpha}}})
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{pingRule()}})
	converse(t, inst, 0, "ping")
	commandReply(t, inst, 0, "/project switch "+projectAlpha)
	beforeSessions := len(inst.Agent.ListPromptedSessions())
	before := savedSession(ctx, t, inst, 0)

	for _, command := range []string{"/project switch nope", "/project switch"} {
		reply := commandReply(t, inst, 0, command)
		if !strings.Contains(reply, "用法：/project switch") || !strings.Contains(reply, projectAlpha) {
			t.Fatalf("%s reply = %q", command, reply)
		}
	}
	if len(inst.Agent.ListPromptedSessions()) != beforeSessions {
		t.Fatal("invalid switch must not rebuild session")
	}
	after := savedSession(ctx, t, inst, 0)
	if after.ACPSessionID != before.ACPSessionID {
		t.Fatalf("acp session changed: %q → %q", before.ACPSessionID, after.ACPSessionID)
	}
	if after.ProjectName == nil || *after.ProjectName != projectAlpha {
		t.Fatalf("project mutated: %v", after.ProjectName)
	}
}

// Feature: /project switch 重建後兩層 system prompt
//
//	Scenario: 切換後依序送出專案預設與 thread system prompt
//
//	對應 openspec switch-project: A rebuilt session receives both system prompt layers
func Test_ProjectSwitch_SendsBothSystemPromptLayers(t *testing.T) {
	verifies(t, "switch-project", "A rebuilt session receives both system prompt layers")
	ctx, inst := startWith(t, harness.Options{Projects: []harness.ProjectSpec{
		{Name: projectAlpha, SystemPrompt: alphaPrompt},
		{Name: projectBeta, SystemPrompt: "beta 專案提示"},
	}})
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{pingRule()}})
	converse(t, inst, firstTopic, "ping")
	commandReply(t, inst, firstTopic, "/system "+threadPrompt)
	_ = ctx
	inst.Agent.ClearLog(t)

	commandReply(t, inst, firstTopic, "/project switch "+projectBeta)
	sessions := inst.Agent.ListPromptedSessions()
	if len(sessions) == 0 {
		t.Fatal("expected rebuilt session")
	}
	prompts := sessions[len(sessions)-1].Prompts
	alphaAt, betaAt, threadAt := -1, -1, -1
	for index, prompt := range prompts {
		switch {
		case strings.Contains(prompt, alphaPrompt):
			alphaAt = index
		case strings.Contains(prompt, "beta 專案提示"):
			betaAt = index
		case strings.Contains(prompt, threadPrompt):
			threadAt = index
		}
	}
	if betaAt < 0 || threadAt < 0 || betaAt >= threadAt {
		t.Fatalf("prompt order = %q (beta=%d thread=%d alpha=%d)", prompts, betaAt, threadAt, alphaAt)
	}
	if alphaAt >= 0 {
		t.Fatalf("old project prompt must not be resent: %q", prompts)
	}
}

// Feature: /project system 專案預設提示詞
//
//	Scenario: 設定／清除專案 system prompt；未知名稱拒絕
//
//	對應 openspec session-system-prompt: A project can have a default system prompt
func Test_ProjectSystem_SetClearAndReject(t *testing.T) {
	verifies(t, "session-system-prompt", "A project can have a default system prompt")
	ctx, inst := startWith(t, harness.Options{Projects: []harness.ProjectSpec{{Name: projectAlpha}}})

	reply := commandReply(t, inst, 0, "/project system "+projectAlpha+" "+alphaPrompt)
	if !strings.Contains(reply, "已設定") {
		t.Fatalf("set reply = %q", reply)
	}
	projects := inst.ListProjects(ctx, t)
	found := false
	for _, project := range projects {
		if project.Name == projectAlpha {
			found = true
			if project.SystemPrompt == nil || *project.SystemPrompt != alphaPrompt {
				t.Fatalf("system_prompt = %v", project.SystemPrompt)
			}
		}
	}
	if !found {
		t.Fatalf("projects = %+v", projects)
	}

	reply = commandReply(t, inst, 0, `/project system `+projectAlpha+` ""`)
	if !strings.Contains(reply, "已清除") {
		t.Fatalf("clear reply = %q", reply)
	}
	for _, project := range inst.ListProjects(ctx, t) {
		if project.Name == projectAlpha && project.SystemPrompt != nil {
			t.Fatalf("system_prompt after clear = %v", project.SystemPrompt)
		}
	}
	reply = commandReply(t, inst, 0, "/project system missing-project hello")
	if !strings.Contains(reply, "找不到專案") {
		t.Fatalf("unknown reply = %q", reply)
	}
}

// Feature: /system thread 提示詞
//
//	Scenario: 設定、覆寫、清除；立刻送到 live session
//
//	對應 openspec session-system-prompt: A thread can have its own system prompt…；
//	Setting a thread's system prompt immediately sends it to the live session
func Test_System_SetOverwriteClearAndSend(t *testing.T) {
	verifies(t, "session-system-prompt", "A thread can have its own system prompt, settable at any time")
	verifies(t, "session-system-prompt", "Setting a thread's system prompt immediately sends it to the live session")
	_, inst := startInstance(t)
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{pingRule()}})

	reply := commandReply(t, inst, 0, "/system "+threadPrompt)
	if !strings.Contains(reply, systemUpdated) {
		t.Fatalf("set reply = %q", reply)
	}
	if !containsAny(inst.Agent.ListPrompts(), threadPrompt) {
		t.Fatalf("live session did not receive system prompt: %v", inst.Agent.ListPrompts())
	}
	// Agent reply to the system prompt must not be relayed as user-visible chat text beyond the confirmation.
	for _, delivered := range inst.Bot.ListDelivered(inst.ChatID) {
		if delivered.Text() == threadPrompt {
			t.Fatalf("system prompt text leaked to chat: %q", delivered.Text())
		}
	}

	reply = commandReply(t, inst, 0, "/system second value")
	if !strings.Contains(reply, systemUpdated) {
		t.Fatalf("overwrite reply = %q", reply)
	}
	if !containsAny(inst.Agent.ListPrompts(), "second value") {
		t.Fatalf("overwrite not sent: %v", inst.Agent.ListPrompts())
	}

	beforePrompts := len(inst.Agent.ListPrompts())
	reply = commandReply(t, inst, 0, "/system")
	if !strings.Contains(reply, systemCleared) {
		t.Fatalf("clear reply = %q", reply)
	}
	if len(inst.Agent.ListPrompts()) != beforePrompts {
		t.Fatal("clear must not send a prompt")
	}
}

// Feature: 新 session 收到兩層 system prompt
//
//	Scenario: /task 綁專案先送專案層；/agent 重建也送兩層；成功 resume 不重送
//
//	對應 openspec session-system-prompt: A freshly created underlying session receives both system prompt layers
func Test_SystemPrompt_FreshSessionReceivesLayers(t *testing.T) {
	verifies(t, "session-system-prompt", "A freshly created underlying session receives both system prompt layers")
	ctx, inst := startWith(t, harness.Options{
		AgentNames: []string{"a1", "a2"},
		Projects:   []harness.ProjectSpec{{Name: projectAlpha, SystemPrompt: alphaPrompt}},
	})
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{
		extractRule(projectAlpha, "修登入"),
		{Match: summaryMarker, Actions: []harness.Action{{Reply: "摘要"}}},
		pingRule(),
	}})

	reply := commandReply(t, inst, 0, "/task 幫 alpha 修登入頁")
	if !strings.Contains(reply, taskOpenedPrefix) {
		t.Fatalf("task reply = %q", reply)
	}
	topicID := parseTopicIDFromReply(t, reply)
	created := waitTopicCreated(t, inst)
	if created.Name() != "修登入" {
		t.Fatalf("topic title = %q", created.Name())
	}
	harness.Eventually(t, eventTimeout, "task session prompts", func() bool {
		return len(inst.Agent.ListPromptedSessions()) >= 1
	})
	var taskSession harness.AgentSession
	for _, session := range inst.Agent.ListPromptedSessions() {
		if samePath(session.Cwd, projectPath(inst, projectAlpha)) {
			taskSession = session
			break
		}
	}
	if taskSession.ID == "" {
		t.Fatalf("no project-scoped session: %+v", inst.Agent.ListPromptedSessions())
	}
	if !containsAny(taskSession.Prompts, alphaPrompt) {
		t.Fatalf("task session missing project prompt: %q", taskSession.Prompts)
	}

	commandReply(t, inst, topicID, "/system "+threadPrompt)
	inst.Agent.ClearLog(t)
	commandReply(t, inst, topicID, "/agent a2")
	sessions := inst.Agent.ListPromptedSessions()
	if len(sessions) == 0 {
		t.Fatal("expected rebuilt session after /agent")
	}
	prompts := sessions[len(sessions)-1].Prompts
	projectAt, threadAt := -1, -1
	for index, prompt := range prompts {
		if strings.Contains(prompt, alphaPrompt) {
			projectAt = index
		}
		if strings.Contains(prompt, threadPrompt) {
			threadAt = index
		}
	}
	if projectAt < 0 || threadAt < 0 || projectAt >= threadAt {
		t.Fatalf("/agent rebuild prompts = %q", prompts)
	}

	inst.Agent.ClearLog(t)
	inst.Restart(ctx, t)
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{pingRule()}})
	converse(t, inst, topicID, "ping after resume")
	for _, session := range inst.Agent.ListPromptedSessions() {
		if containsAny(session.Prompts, alphaPrompt) || containsAny(session.Prompts, threadPrompt) {
			if len(inst.Agent.ListResumes()) > 0 {
				t.Fatalf("successful resume resent system prompts: %q", session.Prompts)
			}
		}
	}
}
