package contracttests

import (
	"context"
	"strings"
	"testing"

	"telebrain/contract-tests/harness"
)

// savedSummary returns the stored continuation summary of the default chat's session without a topic,
// or topic threadID when it is not zero; ok is false when the row has no summary.
func savedSummary(ctx context.Context, t *testing.T, inst *harness.Instance, threadID int64) (summary string, ok bool) {
	t.Helper()
	for _, saved := range inst.ListSavedSessions(ctx, t) {
		isWanted := saved.ThreadID == nil && threadID == 0 ||
			saved.ThreadID != nil && threadID != 0 && *saved.ThreadID == harness.ThreadText(threadID)
		if isWanted && saved.ChatID == itoa(inst.ChatID) {
			if saved.Summary == nil {
				return "", false
			}
			return *saved.Summary, true
		}
	}
	t.Fatalf("no saved session for chat %d topic %d: %+v", inst.ChatID, threadID, inst.ListSavedSessions(ctx, t))
	return "", false
}

func itoa(value int64) string { return harness.ThreadText(value) }

// Feature: 重置前的對話摘要
//
//	Scenario: /reset 前向主聊天 session 要摘要，新 session 在開場說明與記憶後收到摘要
//	  Given 主聊天 session 聊過 ping、有一筆全域記憶，假 agent 以「上次在談報價」回應摘要請求
//	  When 管理員送出 /reset，再送一則 ping
//	  Then 舊 session 最後收到摘要請求、摘要存入 session 紀錄；使用者沒有收到摘要或進度訊息；新 session 依序收到開場說明、記憶清單、延續摘要、使用者訊息；一共只有兩個 session
//
//	對應 openspec session-reset-summary: Main-chat session is summarized before TTL or reset close、
//	Fresh main-chat sessions receive the stored summary after briefing；
//	brain-session-reload: User can force-reload the brain session via slash command
func Test_Reset_SummarizesMainChat_AndInjectsIntoNewSession(t *testing.T) {
	verifies(t, "session-reset-summary", "Main-chat session is summarized before TTL or reset close")
	verifies(t, "session-reset-summary", "Fresh main-chat sessions receive the stored summary after briefing")
	verifies(t, "brain-session-reload", "User can force-reload the brain session via slash command")
	ctx, inst := startInstance(t)
	inst.Agent.SetScript(t, summaryScript("上次在談報價"))
	inst.AddMemory(ctx, t, "全域規則", "", "")
	converse(t, inst, 0, "ping")

	reply := commandReply(t, inst, 0, "/reset")
	converse(t, inst, 0, "ping again")

	if reply != reloadedReply {
		t.Fatalf("reply = %q", reply)
	}
	sessions := inst.Agent.ListPromptedSessions()
	if len(sessions) != 2 {
		t.Fatalf("agent sessions = %d, want 2", len(sessions))
	}
	old := withoutAccessNote(t, sessions[0].Prompts)
	if len(old) != 4 || !strings.HasPrefix(old[len(old)-1], summaryMarker) {
		t.Fatalf("old session prompts = %q, want the summary request last", old)
	}
	if summary, ok := savedSummary(ctx, t, inst, 0); !ok || summary != "上次在談報價" {
		t.Fatalf("saved summary = %q (%v)", summary, ok)
	}
	fresh := withoutAccessNote(t, waitSessionPrompts(t, inst, 1, 5))
	if len(fresh) != 4 || !strings.Contains(fresh[0], briefingMarker) || !strings.HasPrefix(fresh[1], memoryInjectPrefix) ||
		fresh[2] != summaryInjectPrefix+"上次在談報價" || !strings.HasSuffix(fresh[3], "ping again") {
		t.Fatalf("new session prompts = %q", fresh)
	}
	for _, request := range inst.Bot.ListDelivered(inst.ChatID) {
		if strings.Contains(request.Text(), "上次在談報價") || strings.Contains(request.Text(), "摘要") {
			t.Fatalf("the summary turn was shown to the user: %q", request.Text())
		}
	}
}

// Feature: 重置前的對話摘要
//
//	Scenario: 摘要失敗或只有空白時保留舊摘要，重置照常完成
//	  Given 已存有「舊摘要」的主聊天；接著假 agent 對摘要請求回錯誤，或不回任何文字
//	  When 管理員再送 /reset
//	  Then 使用者仍收到「助理 session 已重載。」、舊 session 已被取代、儲存的摘要仍是「舊摘要」，新 session 收到的延續摘要仍是「舊摘要」
//
//	對應 openspec session-reset-summary: Summary failures do not block close or clear prior summary
func Test_Reset_SummaryFailure_KeepsPreviousSummary_Table(t *testing.T) {
	verifies(t, "session-reset-summary", "Summary failures do not block close or clear prior summary")
	tests := []struct {
		name          string
		summaryAction []harness.Action
	}{
		{name: "summary turn errors", summaryAction: []harness.Action{{Fail: "summary failed"}}},
		{name: "summary is blank", summaryAction: nil},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			ctx, inst := startInstance(t)
			inst.Agent.SetScript(t, summaryScript("舊摘要"))
			converse(t, inst, 0, "ping")
			if reply := commandReply(t, inst, 0, "/reset"); reply != reloadedReply {
				t.Fatalf("first reset reply = %q", reply)
			}
			converse(t, inst, 0, "ping again")
			inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{
				{Match: summaryMarker, Actions: testCase.summaryAction},
				pingRule(),
			}})

			reply := commandReply(t, inst, 0, "/reset")

			if reply != reloadedReply {
				t.Fatalf("reset reply = %q, want the reload confirmation", reply)
			}
			if summary, ok := savedSummary(ctx, t, inst, 0); !ok || summary != "舊摘要" {
				t.Fatalf("saved summary = %q (%v), want it kept", summary, ok)
			}
			third := withoutAccessNote(t, waitSessionPrompts(t, inst, 2, 3))
			if !strings.Contains(third[0], briefingMarker) || !containsAny(third, summaryInjectPrefix+"舊摘要") {
				t.Fatalf("third session prompts = %q", third)
			}
			if countDelivered(inst, "失敗") != 0 || countDelivered(inst, "summary") != 0 {
				t.Fatal("the user was told about the summary failure")
			}
		})
	}
}

// Feature: 重置前的對話摘要
//
//	Scenario: 摘要回合期間誤呼叫 send_message 的回覆被丟棄
//	  Given 假 agent 在摘要回合除了摘要本文，還呼叫 send_message 送出「洩漏的摘要」
//	  When 管理員 /reset 後再送一則只會串流回覆的訊息
//	  Then 使用者收到的是該訊息自己的回覆，沒有任何訊息含「洩漏的摘要」
//
//	對應 openspec session-reset-summary: Summary failures do not block close or clear prior summary
func Test_Reset_DropsSendMessageFromSummaryTurn(t *testing.T) {
	verifies(t, "session-reset-summary", "Summary failures do not block close or clear prior summary")
	_, inst := startInstance(t)
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{
		{Match: summaryMarker, Actions: []harness.Action{
			{Reply: "摘要本文"},
			{Call: &harness.Call{Tool: "send_message", Args: map[string]any{"chat_id": itoa(inst.ChatID), "text": "洩漏的摘要"}}},
		}},
		{Match: "next", Actions: []harness.Action{{Reply: "串流回覆"}}},
		pingRule(),
	}})
	converse(t, inst, 0, "ping")

	commandReply(t, inst, 0, "/reset")
	if results := inst.Agent.ListToolResults("send_message"); len(results) != 2 || results[1].IsError {
		t.Fatalf("the summary turn did not queue its leaked reply: %+v", results)
	}
	say(inst, inst.UserID, 0, "next")
	inst.Bot.WaitDelivered(t, inst.ChatID, "串流回覆", eventTimeout)

	if got := countDelivered(inst, "洩漏的摘要"); got != 0 {
		t.Fatalf("the summary turn's send_message reached the user (%d messages)", got)
	}
}

// Feature: 重置前的對話摘要
//
//	Scenario: 非主聊天的話題不做摘要
//	  Given 話題 11 的 session（非主聊天）
//	  When 管理員在話題 11 送出 /reset
//	  Then 重置照常完成，該 session 沒有收到摘要請求，session 紀錄沒有摘要
//
//	對應 openspec session-reset-summary: Main-chat session is summarized before TTL or reset close
func Test_Reset_NonMainChatKey_SkipsSummary(t *testing.T) {
	verifies(t, "session-reset-summary", "Main-chat session is summarized before TTL or reset close")
	ctx, inst := startInstance(t)
	inst.Agent.SetScript(t, summaryScript("不該出現的摘要"))
	converse(t, inst, firstTopic, "ping")

	reply := commandReply(t, inst, firstTopic, "/reset")

	if reply != reloadedReply {
		t.Fatalf("reply = %q", reply)
	}
	if containsAny(inst.Agent.ListPrompts(), summaryMarker) {
		t.Fatalf("a topic session was asked for a summary: %v", inst.Agent.ListPrompts())
	}
	if _, ok := savedSummary(ctx, t, inst, firstTopic); ok {
		t.Fatal("a topic session has a stored summary")
	}
}

// Feature: 重置前的對話摘要
//
//	Scenario: 設定 home thread 時只有 home 做摘要，group_id 的 General 不做
//	  Given home_thread_id 為 42，話題 42 與 General 各有一個 session
//	  When 管理員在話題 42 與在 General 各送出 /reset
//	  Then 話題 42 的舊 session 收到摘要請求並存下摘要；General 的 session 沒有收到摘要請求、沒有摘要
//
//	對應 openspec session-reset-summary: Main-chat session is summarized before TTL or reset close；
//	brain-session-reload: User can force-reload the brain session via slash command
func Test_Reset_HomeThread_SummarizesOnlyHome(t *testing.T) {
	verifies(t, "session-reset-summary", "Main-chat session is summarized before TTL or reset close")
	verifies(t, "brain-session-reload", "User can force-reload the brain session via slash command")
	ctx, inst := startWith(t, harness.Options{MutateConfig: setHomeThread})
	inst.Agent.SetScript(t, summaryScript("home 的摘要"))
	converse(t, inst, homeTopic, "ping")
	converse(t, inst, 0, "ping")

	homeReply := commandReply(t, inst, homeTopic, "/reset")
	generalReply := commandReply(t, inst, 0, "/reset")

	if homeReply != reloadedReply || generalReply != reloadedReply {
		t.Fatalf("replies = %q, %q", homeReply, generalReply)
	}
	sessions := inst.Agent.ListPromptedSessions()
	if len(sessions) < 2 || !containsAny(sessions[0].Prompts, summaryMarker) || containsAny(sessions[1].Prompts, summaryMarker) {
		t.Fatalf("summary requests: home session %q, General session %q", sessions[0].Prompts, sessions[1].Prompts)
	}
	if summary, ok := savedSummary(ctx, t, inst, homeTopic); !ok || summary != "home 的摘要" {
		t.Fatalf("home summary = %q (%v)", summary, ok)
	}
	if _, ok := savedSummary(ctx, t, inst, 0); ok {
		t.Fatal("General has a stored summary")
	}
}
