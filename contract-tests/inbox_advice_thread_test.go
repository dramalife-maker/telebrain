package contracttests

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"telebrain/contract-tests/harness"
)

// Feature: inbox-advice-thread — thread API, propose/adopt, panel message, dismiss
// spectra-scenario: go-inbox-advice-thread / Discussion contract tests
// spectra-scenario: inbox-advice-thread / Update draft request leaves a proposal
func Test_Inbox_Advice_ThreadAndPropose(t *testing.T) {
	verifies(t, "inbox-advice-thread", "Advice thread API")
	verifies(t, "inbox-advice-thread", "Brain proposes drafts and answers")
	verifies(t, "inbox-advice-thread", "Send a discussion message from the panel")
	verifies(t, "inbox-advice-thread", "Advice discussion membership and recording")

	ctx, inst, feed := startInboxAdvice(t, nil, []int64{inboxGroupID})
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{
		harness.AdviceSuggestRule(),
		harness.ClassifierYesRule(),
		{Match: "（控制台）", Actions: []harness.Action{{Reply: "討論回覆"}}},
		{Match: "補一句", Actions: []harness.Action{{Reply: "討論回覆"}}},
		pingRule(),
	}})
	captureThenAdviceTick(ctx, t, inst, feed, inboxGroupID,
		harness.ObservedText(900, inboxGroupID, true, "@alice 請確認交期", true),
	)
	notice := waitAdviceNotice(t, inst)
	advice := listAdvice(ctx, t, inst)
	id := int64(readNumber(t, advice[0], "id"))

	thread := getAdviceThread(ctx, t, inst, id, http.StatusOK)
	messages := readList(t, thread, "messages")
	if len(messages) != 0 {
		t.Fatalf("expected empty discussion before replies, got %v", messages)
	}

	draft := readString(t, thread, "reply_draft")
	client := inst.NewMCPClient(ctx, t)
	propose := inst.CallTool(ctx, t, client, "inbox_advice_propose", map[string]any{
		"advice_id":   id,
		"reply_draft": "B",
	})
	if strings.Contains(propose, "錯誤") {
		t.Fatalf("propose = %q", propose)
	}
	thread = getAdviceThread(ctx, t, inst, id, http.StatusOK)
	proposal, ok := thread["proposal"].(map[string]any)
	if !ok || proposal["reply_draft"] != "B" || draft == "B" || readString(t, thread, "reply_draft") != draft {
		t.Fatalf("expected a pending proposal B beside the draft %q: %v", draft, thread)
	}

	inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPost,
		fmt.Sprintf("/api/inbox/advice/%d/proposal/adopt", id), nil)
	thread = getAdviceThread(ctx, t, inst, id, http.StatusOK)
	if readString(t, thread, "reply_draft") != "B" {
		t.Fatalf("adopted draft = %v", thread["reply_draft"])
	}
	if thread["proposal"] != nil {
		t.Fatalf("proposal still present: %v", thread["proposal"])
	}

	inst.Console.Expect(ctx, t, http.StatusAccepted, http.MethodPost,
		fmt.Sprintf("/api/inbox/advice/%d/messages", id),
		map[string]any{"text": "舊版週五可以先給"},
	)
	inst.Bot.WaitDelivered(t, inst.ChatID, "（控制台）舊版週五可以先給", adviceTimeout)
	harness.Eventually(t, adviceTimeout, "discussion messages recorded", func() bool {
		body := getAdviceThread(ctx, t, inst, id, http.StatusOK)
		return len(readList(t, body, "messages")) >= 1
	})

	inst.Bot.SendTextReply(inst.ChatID, inst.UserID, notice.ResultMessageID, "補一句：用週五版")
	harness.Eventually(t, adviceTimeout, "telegram discussion recorded", func() bool {
		body := getAdviceThread(ctx, t, inst, id, http.StatusOK)
		return len(readList(t, body, "messages")) >= 2
	})
}

// Feature: inbox-advice-thread — 多欄位提議
//
//	Scenario: 提議摘要與事實後採用，清單換成新內容；questions 與 answers 同時帶被拒
//
// spectra-scenario: inbox-advice-thread / Propose then adopt
func Test_Inbox_Advice_ProposeSeveralFields(t *testing.T) {
	verifies(t, "inbox-advice-thread", "Brain proposes drafts and answers")

	ctx, inst, feed := startInboxAdvice(t, nil, []int64{inboxGroupID})
	captureThenAdviceTick(ctx, t, inst, feed, inboxGroupID,
		harness.ObservedText(940, inboxGroupID, true, "@alice 請確認交期", true),
	)
	_ = waitAdviceNotice(t, inst)
	id := int64(readNumber(t, listAdvice(ctx, t, inst)[0], "id"))
	client := inst.NewMCPClient(ctx, t)

	refused := inst.CallTool(ctx, t, client, "inbox_advice_propose", map[string]any{
		"advice_id": id, "questions": []string{"哪一款？"}, "answers": []map[string]any{{"index": 0, "answer": "週五"}},
	})
	if !strings.Contains(refused, "不可同時提供") || getAdviceThread(ctx, t, inst, id, http.StatusOK)["proposal"] != nil {
		t.Fatalf("refused = %q", refused)
	}
	answer := inst.CallTool(ctx, t, client, "inbox_advice_propose", map[string]any{
		"advice_id": id, "summary": "改成三款", "facts": []string{"已確認三款"},
	})
	proposal, ok := getAdviceThread(ctx, t, inst, id, http.StatusOK)["proposal"].(map[string]any)
	if !ok || proposal["summary"] != "改成三款" || proposal["stale"] != false || proposal["based_on"] != nil {
		t.Fatalf("proposal %v, answer %q", proposal, answer)
	}

	inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPost, fmt.Sprintf("/api/inbox/advice/%d/proposal/adopt", id), nil)

	listed := listAdvice(ctx, t, inst)[0]
	if listed["summary"] != "改成三款" || getAdviceThread(ctx, t, inst, id, http.StatusOK)["proposal"] != nil {
		t.Fatalf("listed %v", listed)
	}
}

// Feature: inbox-advice-thread — 重開討論 session
//
//	Scenario: 回答中重設回 409 且下一則仍接續舊 session；閒置時重設回 200，討論串不變，下一則開新 session
//
// spectra-scenario: inbox-advice-thread / Reset while answering
// spectra-scenario: inbox-advice-thread / Reset keeps the thread
// spectra-scenario: inbox-advice-thread / Reset then talk
func Test_Inbox_Advice_SessionReset(t *testing.T) {
	verifies(t, "inbox-advice-thread", "Reset an advice discussion session from the panel")

	ctx, inst, feed := startInboxAdvice(t, nil, []int64{inboxGroupID})
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{
		harness.AdviceSuggestRule(),
		harness.ClassifierYesRule(),
		{Match: "慢一點", Actions: []harness.Action{{DelayMs: 4000}, {Reply: "慢回覆"}}},
		{Match: "第一句", Actions: []harness.Action{{Reply: "討論回覆"}}},
		{Match: "更新摘要", Actions: []harness.Action{{Reply: "討論回覆"}}},
		pingRule(),
	}})
	captureThenAdviceTick(ctx, t, inst, feed, inboxGroupID,
		harness.ObservedText(950, inboxGroupID, true, "@alice 請確認交期", true),
	)
	_ = waitAdviceNotice(t, inst)
	id := int64(readNumber(t, listAdvice(ctx, t, inst)[0], "id"))
	reset := fmt.Sprintf("/api/inbox/advice/%d/session/reset", id)
	send := func(text string) {
		inst.Console.Expect(ctx, t, http.StatusAccepted, http.MethodPost, fmt.Sprintf("/api/inbox/advice/%d/messages", id), map[string]any{"text": text})
	}
	busy := func() bool { return getAdviceThread(ctx, t, inst, id, http.StatusOK)["busy"] == true }
	answered := func(count int) func() bool {
		return func() bool {
			thread := getAdviceThread(ctx, t, inst, id, http.StatusOK)
			return thread["busy"] == false && len(readList(t, thread, "messages")) >= count
		}
	}
	sessionsWith := func(text string) (ids []string) {
		for _, session := range inst.Agent.ListPromptedSessions() {
			if strings.Contains(strings.Join(session.Prompts, "\n"), text) {
				ids = append(ids, session.ID)
			}
		}
		return ids
	}

	inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPost, reset, nil)
	send("第一句")
	harness.Eventually(t, adviceTimeout, "first answer", answered(2))
	inst.CallTool(ctx, t, inst.NewMCPClient(ctx, t), "inbox_advice_propose", map[string]any{"advice_id": id, "next_step": "先回覆日期"})
	send("慢一點")
	harness.Eventually(t, adviceTimeout, "advice busy", busy)
	inst.Console.Expect(ctx, t, http.StatusConflict, http.MethodPost, reset, nil)
	harness.Eventually(t, adviceTimeout, "slow answer", answered(4))
	before := getAdviceThread(ctx, t, inst, id, http.StatusOK)
	first, slow := sessionsWith("第一句"), sessionsWith("慢一點")

	inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPost, reset, nil)

	after := getAdviceThread(ctx, t, inst, id, http.StatusOK)
	if len(readList(t, after, "messages")) != 4 || after["proposal"] == nil || fmt.Sprint(after) != fmt.Sprint(before) {
		t.Fatalf("thread changed by the reset: %v then %v", before, after)
	}
	send("更新摘要")
	harness.Eventually(t, adviceTimeout, "answer after the reset", answered(6))
	updated := sessionsWith("更新摘要")
	if len(first) != 1 || len(slow) != 1 || slow[0] != first[0] || len(updated) != 1 || updated[0] == first[0] {
		t.Fatalf("sessions %v, %v after the refused reset, %v after the reset", first, slow, updated)
	}
	inst.Console.Expect(ctx, t, http.StatusNotFound, http.MethodPost, "/api/inbox/advice/999999/session/reset", nil)
}

// Feature: inbox-advice-thread — brain dismiss
// spectra-scenario: go-inbox-advice-thread / Discussion contract tests
func Test_Inbox_Advice_BrainDismiss(t *testing.T) {
	verifies(t, "inbox-advice-thread", "Brain dismisses advice on request")

	ctx, inst, feed := startInboxAdvice(t, nil, []int64{inboxGroupID})
	captureThenAdviceTick(ctx, t, inst, feed, inboxGroupID,
		harness.ObservedText(910, inboxGroupID, true, "@alice 請略過這件", true),
	)
	_ = waitAdviceNotice(t, inst)
	id := int64(readNumber(t, listAdvice(ctx, t, inst)[0], "id"))

	client := inst.NewMCPClient(ctx, t)
	missing := inst.CallTool(ctx, t, client, "inbox_advice_dismiss", map[string]any{"advice_id": id})
	if !strings.Contains(missing, "請指定 reason") {
		t.Fatalf("dismiss without a reason = %q", missing)
	}
	if !adviceListed(ctx, t, inst, id) {
		t.Fatalf("advice %d left the inbox without a reason", id)
	}

	got := inst.CallTool(ctx, t, client, "inbox_advice_dismiss", map[string]any{"advice_id": id, "reason": "handled"})
	if !strings.Contains(got, "標為已處理") {
		t.Fatalf("dismiss = %q", got)
	}
	inst.WaitAdviceAbsent(t, func() map[string]any { return getInbox(ctx, t, inst) }, id, eventTimeout)

	again := inst.CallTool(ctx, t, client, "inbox_advice_dismiss", map[string]any{"advice_id": id, "reason": "handled"})
	if !strings.Contains(again, "目前無法略過") {
		t.Fatalf("second dismiss = %q", again)
	}

	inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPost,
		fmt.Sprintf("/api/inbox/advice/%d/restore", id), nil)
	if !adviceListed(ctx, t, inst, id) {
		t.Fatalf("restored advice %d missing", id)
	}
}

// Feature: inbox-http-api — advice dismissal carries a reason
func Test_Inbox_Advice_DismissReason(t *testing.T) {
	verifies(t, "inbox-http-api", "Advice dismissal carries a reason")

	ctx, inst, feed := startInboxAdvice(t, nil, []int64{inboxGroupID})
	captureThenAdviceTick(ctx, t, inst, feed, inboxGroupID,
		harness.ObservedText(911, inboxGroupID, true, "@alice 週五前回覆報價", true),
	)
	_ = waitAdviceNotice(t, inst)
	id := int64(readNumber(t, listAdvice(ctx, t, inst)[0], "id"))
	dismiss := fmt.Sprintf("/api/inbox/advice/%d/dismiss", id)
	restore := fmt.Sprintf("/api/inbox/advice/%d/restore", id)

	// spectra-scenario: inbox-http-api / Unknown reason is refused
	inst.Console.Expect(ctx, t, http.StatusBadRequest, http.MethodPost, dismiss, map[string]any{"reason": "later"})
	if !adviceListed(ctx, t, inst, id) {
		t.Fatalf("advice %d left the inbox on an unknown reason", id)
	}

	// spectra-scenario: inbox-http-api / Dismiss as handled
	inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPost, dismiss, map[string]any{"reason": "handled"})
	if adviceListed(ctx, t, inst, id) {
		t.Fatalf("advice %d still listed after dismissing as handled", id)
	}
	inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPost, restore, nil)

	// spectra-scenario: inbox-http-api / Dismiss without a body
	inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPost, dismiss, nil)
	if adviceListed(ctx, t, inst, id) {
		t.Fatalf("advice %d still listed after dismissing without a body", id)
	}
}

// adviceListed reports whether GET /api/inbox lists advice id.
func adviceListed(ctx context.Context, t *testing.T, inst *harness.Instance, id int64) bool {
	t.Helper()
	for _, item := range listAdvice(ctx, t, inst) {
		if int64(readNumber(t, item, "id")) == id {
			return true
		}
	}
	return false
}
