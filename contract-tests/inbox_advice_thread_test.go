package contracttests

import (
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
	got := inst.CallTool(ctx, t, client, "inbox_advice_dismiss", map[string]any{"advice_id": id})
	if !strings.Contains(got, "已略過建議") {
		t.Fatalf("dismiss = %q", got)
	}
	inst.WaitAdviceAbsent(t, func() map[string]any { return getInbox(ctx, t, inst) }, id, eventTimeout)

	again := inst.CallTool(ctx, t, client, "inbox_advice_dismiss", map[string]any{"advice_id": id})
	if !strings.Contains(again, "目前無法略過") {
		t.Fatalf("second dismiss = %q", again)
	}

	inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPost,
		fmt.Sprintf("/api/inbox/advice/%d/restore", id), nil)
	items := listAdvice(ctx, t, inst)
	found := false
	for _, item := range items {
		if int64(readNumber(t, item, "id")) == id {
			found = true
		}
	}
	if !found {
		t.Fatalf("restored advice missing: %v", items)
	}
}
