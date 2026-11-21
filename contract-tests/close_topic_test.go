package contracttests

import (
	"strings"
	"testing"

	"telebrain/contract-tests/harness"
)

// Feature: /close 關閉 topic
//
//	Scenario: 私聊 /close 呼叫 deleteForumTopic 並刪 session 列
//	  Given 管理員在私聊 topic 42 有 session
//	  When 送 /close
//	  Then FakeBot 收到 deleteForumTopic；sessions 列消失；確認回覆含已關閉
//
//	對應 openspec close-topic-command: Admin can close the current topic with /close
func Test_Close_PrivateChat_DeletesForumTopic(t *testing.T) {
	verifies(t, "close-topic-command", "Admin can close the current topic with /close")
	ctx, inst := startInstance(t)
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{pingRule()}})
	converse(t, inst, closeTopicID, "ping")
	if len(inst.ListSavedSessions(ctx, t)) == 0 {
		t.Fatal("precondition: want a sessions row")
	}

	reply := commandReply(t, inst, closeTopicID, "/close")
	if !strings.Contains(reply, closedPrefix) {
		t.Fatalf("reply = %q", reply)
	}
	deletes := inst.Bot.ListRequestsNamed("deleteForumTopic")
	if len(deletes) != 1 || deletes[0].MessageThreadID() != harness.ThreadText(closeTopicID) {
		t.Fatalf("deleteForumTopic = %+v", deletes)
	}
	if closes := inst.Bot.ListRequestsNamed("closeForumTopic"); len(closes) != 0 {
		t.Fatalf("unexpected closeForumTopic: %+v", closes)
	}
	for _, saved := range inst.ListSavedSessions(ctx, t) {
		if saved.ThreadID != nil && *saved.ThreadID == harness.ThreadText(closeTopicID) {
			t.Fatalf("session row still present: %+v", saved)
		}
	}
}

// Feature: /close 關閉 forum topic
//
//	Scenario: 超群 /close 呼叫 closeForumTopic
//	  Given forum 聊天（負數 chat_id）內的 topic
//	  When 送 /close
//	  Then FakeBot 收到 closeForumTopic
//
//	對應 openspec close-topic-command: Admin can close the current topic with /close
func Test_Close_ForumChat_ClosesForumTopic(t *testing.T) {
	verifies(t, "close-topic-command", "Admin can close the current topic with /close")
	ctx, inst := startWith(t, harness.Options{ChatID: forumChatID, UserID: harness.DefaultUserID})
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{pingRule()}})
	converse(t, inst, closeTopicID, "ping")

	reply := commandReply(t, inst, closeTopicID, "/close")
	if !strings.Contains(reply, closedPrefix) {
		t.Fatalf("reply = %q", reply)
	}
	closes := inst.Bot.ListRequestsNamed("closeForumTopic")
	if len(closes) != 1 || closes[0].ChatID() != itoa(forumChatID) || closes[0].MessageThreadID() != harness.ThreadText(closeTopicID) {
		t.Fatalf("closeForumTopic = %+v", closes)
	}
	if deletes := inst.Bot.ListRequestsNamed("deleteForumTopic"); len(deletes) != 0 {
		t.Fatalf("unexpected deleteForumTopic: %+v", deletes)
	}
	for _, saved := range inst.ListSavedSessions(ctx, t) {
		if saved.ThreadID != nil && *saved.ThreadID == harness.ThreadText(closeTopicID) {
			t.Fatalf("session row still present: %+v", saved)
		}
	}
}

// Feature: /close 後再開新 session
//
//	Scenario: 關閉後同一 topic 的後續訊息開新 session、不 resume
//
//	對應 openspec close-topic-command: Admin can close the current topic with /close
func Test_Close_LaterMessage_OpensFreshSession(t *testing.T) {
	verifies(t, "close-topic-command", "Admin can close the current topic with /close")
	_, inst := startInstance(t)
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{pingRule()}})
	converse(t, inst, closeTopicID, "ping")
	before := inst.Agent.ListPromptedSessions()
	if len(before) != 1 {
		t.Fatalf("sessions before close = %d", len(before))
	}
	oldID := before[0].ID

	commandReply(t, inst, closeTopicID, "/close")
	inst.Agent.ClearLog(t)
	converse(t, inst, closeTopicID, "ping after close")

	if resumes := inst.Agent.ListResumes(); len(resumes) != 0 {
		t.Fatalf("must not resume closed session: %v", resumes)
	}
	sessions := inst.Agent.ListPromptedSessions()
	if len(sessions) != 1 || sessions[0].ID == oldID {
		t.Fatalf("sessions after reopen = %+v, old=%s", sessions, oldID)
	}
}

// Feature: /close 拒絕 General 與 home
//
//	Scenario: 無 thread 的 /close 被拒；home thread 被拒且不關 Telegram topic
//
//	對應 openspec close-topic-command: /close refuses General and home threads
func Test_Close_RefusesGeneralAndHome(t *testing.T) {
	verifies(t, "close-topic-command", "/close refuses General and home threads")
	_, inst := startWith(t, harness.Options{MutateConfig: setHomeThread})
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{pingRule()}})
	converse(t, inst, homeTopic, "ping")

	general := commandReply(t, inst, 0, "/close")
	if !strings.Contains(general, closeUsage) {
		t.Fatalf("general reply = %q", general)
	}
	home := commandReply(t, inst, homeTopic, "/close")
	if !strings.Contains(home, closeHomeRejected) {
		t.Fatalf("home reply = %q", home)
	}
	if closes := inst.Bot.ListRequestsNamed("closeForumTopic"); len(closes) != 0 {
		t.Fatalf("unexpected closeForumTopic: %+v", closes)
	}
	if deletes := inst.Bot.ListRequestsNamed("deleteForumTopic"); len(deletes) != 0 {
		t.Fatalf("unexpected deleteForumTopic: %+v", deletes)
	}
}

// Feature: /close 忙碌時先取消
//
//	Scenario: 進行中的 prompt 仍可關閉 topic，假 agent 收到 cancel
//
//	對應 openspec close-topic-command: /close cancels a busy turn before closing
func Test_Close_BusyTopic_CancelsThenCloses(t *testing.T) {
	verifies(t, "close-topic-command", "/close cancels a busy turn before closing")
	ctx, inst := startInstance(t)
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{
		{Match: "slow", Actions: []harness.Action{
			{DelayMs: 8000},
			{Call: &harness.Call{Tool: "send_message", Args: map[string]any{"chat_id": "{{chat_id}}", "text": "late"}}},
		}},
		pingRule(),
	}})
	converse(t, inst, closeTopicID, "ping")
	sessions := inst.Agent.ListPromptedSessions()
	if len(sessions) != 1 {
		t.Fatalf("sessions = %d", len(sessions))
	}
	busyID := sessions[0].ID

	say(inst, inst.UserID, closeTopicID, "slow work")
	harness.Eventually(t, eventTimeout, "slow prompt in flight", func() bool {
		for _, session := range inst.Agent.ListPromptedSessions() {
			if session.ID == busyID && containsAny(session.Prompts, "slow work") {
				return true
			}
		}
		return false
	})

	say(inst, inst.UserID, closeTopicID, "/close")
	inst.Bot.WaitDelivered(t, inst.ChatID, closedPrefix, eventTimeout)
	harness.Eventually(t, eventTimeout, "session/cancel", func() bool {
		return len(inst.Agent.ListCancels()) > 0
	})
	if deletes := inst.Bot.ListRequestsNamed("deleteForumTopic"); len(deletes) == 0 {
		t.Fatal("expected deleteForumTopic after busy close")
	}
	for _, saved := range inst.ListSavedSessions(ctx, t) {
		if saved.ThreadID != nil && *saved.ThreadID == harness.ThreadText(closeTopicID) {
			t.Fatalf("session row still present: %+v", saved)
		}
	}
}
