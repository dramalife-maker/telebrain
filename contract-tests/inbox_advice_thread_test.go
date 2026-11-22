package contracttests

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"telebrain/contract-tests/harness"
)

// Feature: inbox-advice-thread — thread API, propose/adopt, panel message, dismiss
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

	client := inst.NewMCPClient(ctx, t)
	propose := inst.CallTool(ctx, t, client, "inbox_advice_propose", map[string]any{
		"advice_id":   id,
		"reply_draft": "B",
	})
	if strings.Contains(propose, "錯誤") {
		t.Fatalf("propose = %q", propose)
	}
	thread = getAdviceThread(ctx, t, inst, id, http.StatusOK)
	if thread["proposal"] == nil {
		t.Fatalf("expected pending proposal: %v", thread)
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

// Feature: inbox-advice-thread — brain dismiss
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

// Feature: inbox-advice-thread — read-only project access during discussion
func Test_Inbox_Advice_DiscussionReadGate(t *testing.T) {
	verifies(t, "inbox-advice-thread", "Read-only project access during advice discussion turns")

	projectDir := t.TempDir()
	readPath := filepath.Join(projectDir, "src", "rank.ts")
	if err := os.MkdirAll(filepath.Dir(readPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(readPath, []byte("export {}"), 0o644); err != nil {
		t.Fatal(err)
	}
	feed := harness.NewFakeInboxFeed(t)
	ctx := harness.NewContext(t, 3*time.Minute)
	inst := harness.Start(ctx, t, harness.Options{
		InboxFeed:    feed,
		MutateConfig: harness.EnableInboxAdvice(nil, []int64{inboxGroupID}),
		Projects: []harness.ProjectSpec{{
			Name: "crm", Path: projectDir, Writable: false,
		}},
	})
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{
		harness.AdviceSuggestRule(),
		harness.ClassifierYesRule(),
		pingRule(),
	}})
	captureThenAdviceTick(ctx, t, inst, feed, inboxGroupID,
		harness.ObservedText(920, inboxGroupID, true, "@alice 討論專案路徑", true),
	)
	notice := waitAdviceNotice(t, inst)

	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{
		harness.PermissionAskPathRule("補一句", "read", readPath, "讀到了"),
		harness.PermissionAskPathRule("寫入", "edit", readPath, "不該寫"),
		pingRule(),
	}})
	inst.Bot.SendTextReply(inst.ChatID, inst.UserID, notice.ResultMessageID, "補一句：請讀專案")
	allowed := inst.Agent.WaitPermission(t, "read", readPath, adviceTimeout)
	if !allowed.Allowed {
		t.Fatalf("read inside project denied: %+v", allowed)
	}

	inst.Bot.SendTextReply(inst.ChatID, inst.UserID, notice.ResultMessageID, "寫入：請改檔")
	denied := inst.Agent.WaitPermission(t, "edit", readPath, adviceTimeout)
	if denied.Allowed {
		t.Fatalf("edit during advice discussion allowed: %+v", denied)
	}
}
