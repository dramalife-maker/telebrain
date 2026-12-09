package contracttests

import (
	"net/http"
	"strconv"
	"strings"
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

// Feature: inbox-proactive-advice — an advice can have several todos
//
//	Scenario: 一張建議以 mytodo_add 連兩筆待辦，一筆完成不結案、兩筆都完成才結案；mytodo_update 解除連結後依剩下的待辦重新判斷，找不到的建議有固定回答
func Test_Inbox_Advice_SeveralTodos(t *testing.T) {
	verifies(t, "inbox-proactive-advice", "An Advice can have several todos")

	ctx, inst, feed := startInboxAdvice(t, nil, []int64{inboxGroupID})
	captureThenAdviceTick(ctx, t, inst, feed, inboxGroupID,
		harness.ObservedText(940, inboxGroupID, true, "@alice 請拆成兩件事", true),
	)
	_ = waitAdviceNotice(t, inst)
	id := int64(readNumber(t, listAdvice(ctx, t, inst)[0], "id"))
	client := inst.NewMCPClient(ctx, t)
	todoIDs := func() []float64 {
		items := listAdvice(ctx, t, inst)
		if len(items) == 0 {
			return nil
		}
		raw, _ := items[0]["todo_ids"].([]any)
		ids := make([]float64, 0, len(raw))
		for _, one := range raw {
			ids = append(ids, one.(float64))
		}
		return ids
	}
	done := func(todo float64) {
		inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPatch, "/api/todos/"+strconv.FormatInt(int64(todo), 10), map[string]any{"status": "done"})
	}

	inst.CallTool(ctx, t, client, "mytodo_add", map[string]any{"title": "報價", "advice_id": id})
	inst.CallTool(ctx, t, client, "mytodo_add", map[string]any{"title": "交期", "advice_id": id})
	both := todoIDs()
	if len(both) != 2 {
		t.Fatalf("todo_ids %v", both)
	}
	done(both[0])
	if len(listAdvice(ctx, t, inst)) != 1 {
		t.Fatal("the advice was resolved while one todo was still open")
	}
	done(both[1])
	if left := listAdvice(ctx, t, inst); len(left) != 0 {
		t.Fatalf("the advice of two done todos is still listed: %v", left)
	}

	// the advice stays resolved when a done todo is unlinked; reopening the last one brings it back with that one link
	unlink := inst.CallTool(ctx, t, client, "mytodo_update", map[string]any{"todo_id": both[1], "advice_id": ""})
	if left := listAdvice(ctx, t, inst); len(left) != 0 {
		t.Fatalf("unlinking a done todo reopened the advice: %v (%q)", left, unlink)
	}
	inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPatch, "/api/todos/"+strconv.FormatInt(int64(both[0]), 10), map[string]any{"status": "open"})
	if ids := todoIDs(); len(ids) != 1 || ids[0] != both[0] {
		t.Fatalf("after reopening the last todo: %v", ids)
	}
	inst.CallTool(ctx, t, client, "mytodo_update", map[string]any{"todo_id": both[0], "advice_id": ""})
	if items := listAdvice(ctx, t, inst); len(items) != 1 || len(todoIDs()) != 0 {
		t.Fatalf("an advice without any todo is not back as pending: %v", items)
	}
	unknown := inst.CallTool(ctx, t, client, "mytodo_update", map[string]any{"todo_id": both[1], "advice_id": 99999})
	if !strings.Contains(unknown, "找不到建議 A-99999") {
		t.Fatalf("unknown advice answered %q", unknown)
	}
}
