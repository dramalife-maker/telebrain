package contracttests

import (
	"strings"
	"testing"

	"telebrain/contract-tests/harness"
)

const (
	projectAlpha = "alpha"
	projectBeta  = "beta"
	threadPrompt = "這次先不要動 migration"
)

// Feature: /system thread 提示詞
//
//	Scenario: 設定、覆寫、清除；立刻送到 live session
//
//	對應 openspec session-system-prompt: A thread can have its own system prompt…；
//	Setting a thread's system prompt immediately sends it to the live session
//
// spectra-scenario: go-project-system-prompt / System prompt contract tests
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

// Feature: 新 session 收到話題的 system prompt
//
//	Scenario: /agent 重建的 session 收到話題提示詞；成功 resume 不重送
//
//	對應 openspec session-system-prompt: A freshly created underlying session receives both system prompt layers
func Test_SystemPrompt_FreshSessionReceivesLayers(t *testing.T) {
	verifies(t, "session-system-prompt", "A freshly created underlying session receives both system prompt layers")
	ctx, inst := startWith(t, harness.Options{AgentNames: []string{"a1", "a2"}})
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{
		{Match: summaryMarker, Actions: []harness.Action{{Reply: "摘要"}}},
		pingRule(),
	}})

	converse(t, inst, firstTopic, "ping")
	commandReply(t, inst, firstTopic, "/system "+threadPrompt)
	inst.Agent.ClearLog(t)
	commandReply(t, inst, firstTopic, "/agent a2")
	sessions := inst.Agent.ListPromptedSessions()
	if len(sessions) == 0 || !containsAny(sessions[len(sessions)-1].Prompts, threadPrompt) {
		t.Fatalf("/agent rebuild sessions = %+v", sessions)
	}

	inst.Agent.ClearLog(t)
	inst.Restart(ctx, t)
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{pingRule()}})
	converse(t, inst, firstTopic, "ping after resume")
	if len(inst.Agent.ListResumes()) == 0 || containsAny(inst.Agent.ListPrompts(), threadPrompt) {
		t.Fatalf("successful resume resent the system prompt: %q", inst.Agent.ListPrompts())
	}
}

// Feature: 移除的專案指令
//
//	Scenario: /project switch 與 /task 回未知指令回覆，不開 session、不開 topic
//
//	對應 openspec go-project-system-prompt: Project switch and system prompt command parity
func Test_RemovedCommands_ReplyUnknown(t *testing.T) {
	verifies(t, "go-project-system-prompt", "Project switch and system prompt command parity")
	_, inst := startWith(t, harness.Options{Projects: []harness.ProjectSpec{{Name: projectAlpha}}})
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{pingRule()}})

	switched := commandReply(t, inst, 0, "/project switch "+projectAlpha)
	task := commandReply(t, inst, 0, "/task 修 bug")

	if !strings.Contains(switched, "不認得的動作") || !strings.Contains(task, "不認得的指令 /task") {
		t.Fatalf("switch %q, task %q", switched, task)
	}
	if len(inst.Agent.ListPromptedSessions()) != 0 || len(inst.Bot.ListRequestsNamed("createForumTopic")) != 0 {
		t.Fatalf("sessions %+v", inst.Agent.ListPromptedSessions())
	}
}
