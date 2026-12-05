package contracttests

import (
	"net/http"
	"testing"

	"telebrain/contract-tests/harness"
)

// Feature: inbox-http-api — advice follows its todo
//
//	Scenario: 助理以 mytodo_add 帶 advice_id 建的待辦連到建議，完成後建議離開收件匣
func Test_Inbox_Advice_LinkedByMytodoAdd(t *testing.T) {
	verifies(t, "inbox-http-api", "Advice follows its todo")

	ctx, inst, feed := startInboxAdvice(t, nil, []int64{inboxGroupID})
	captureThenAdviceTick(ctx, t, inst, feed, inboxGroupID,
		harness.ObservedText(930, inboxGroupID, true, "@alice 請建立待辦", true),
	)
	_ = waitAdviceNotice(t, inst)
	id := int64(readNumber(t, listAdvice(ctx, t, inst)[0], "id"))

	client := inst.NewMCPClient(ctx, t)
	answer := inst.CallTool(ctx, t, client, "mytodo_add", map[string]any{"title": "回覆交期", "advice_id": id})

	items := listAdvice(ctx, t, inst)
	reference, _ := items[0]["todo_ref"].(string)
	if len(items) != 1 || reference == "" {
		t.Fatalf("advice %v, mytodo_add answered %q", items, answer)
	}
	inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPatch, "/api/todos/"+reference, map[string]any{"status": "done"})
	if left := listAdvice(ctx, t, inst); len(left) != 0 {
		t.Fatalf("the advice of a done todo is still listed: %v", left)
	}
}

// Feature: inbox-http-api — advice follows its todo
//
//	Scenario: 加入待辦的建議不算待處理；待辦完成後離開收件匣，改回未完成後回來
func Test_Inbox_Advice_FollowsItsTodo(t *testing.T) {
	verifies(t, "inbox-http-api", "Advice follows its todo")

	ctx, inst, feed := startInboxAdvice(t, nil, []int64{inboxGroupID})
	captureThenAdviceTick(ctx, t, inst, feed, inboxGroupID,
		harness.ObservedText(920, inboxGroupID, true, "@alice 請建立待辦", true),
	)
	notice := waitAdviceNotice(t, inst)
	id := int64(readNumber(t, listAdvice(ctx, t, inst)[0], "id"))
	pendingBefore := readNumber(t, getInbox(ctx, t, inst), "pending_count")
	inst.Bot.PressButton(inst.ChatID, inst.UserID, notice.ResultMessageID, findCallbackPrefix(t, inst, "advice:add:"))
	reference := ""
	harness.Eventually(t, eventTimeout, "advice todo_ref set", func() bool {
		for _, item := range listAdvice(ctx, t, inst) {
			if int64(readNumber(t, item, "id")) == id {
				reference, _ = item["todo_ref"].(string)
			}
		}
		return reference != ""
	})
	isListed := func() bool {
		for _, item := range listAdvice(ctx, t, inst) {
			if int64(readNumber(t, item, "id")) == id {
				return true
			}
		}
		return false
	}

	if after := readNumber(t, getInbox(ctx, t, inst), "pending_count"); after >= pendingBefore {
		t.Fatalf("pending_count %v, was %v before the advice was added", after, pendingBefore)
	}
	inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPatch, "/api/todos/"+reference, map[string]any{"status": "done"})
	if isListed() {
		t.Fatal("the advice of a done todo is still listed")
	}
	inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPatch, "/api/todos/"+reference, map[string]any{"status": "open"})
	if !isListed() {
		t.Fatal("the advice of a reopened todo is not listed")
	}
}
