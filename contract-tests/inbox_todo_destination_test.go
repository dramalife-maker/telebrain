package contracttests

import (
	"net/http"
	"strings"
	"testing"

	"telebrain/contract-tests/harness"
)

// Feature: inbox-todo-destination — the destination setting is gone
//
//	Scenario: 設定沒有待辦目的地欄位；帶舊欄位的儲存被當成未知欄位拒絕且設定不變
//
//	對應 openspec inbox-todo-destination: Confirmed inbox items are always written to mytodo
func Test_Inbox_TodoDestination_RemovedFromSettings(t *testing.T) {
	verifies(t, "inbox-todo-destination", "Confirmed inbox items are always written to mytodo")

	ctx, inst := startInstance(t)
	cfg := loadConfigObject(ctx, t, inst)
	inbox := cfg["inbox"].(map[string]any)
	for _, key := range []string{"todo_destination", "todo_mcp_name", "todo_mcp_url", "todo_mcp_token", "todo_instruction"} {
		if _, present := inbox[key]; present {
			t.Fatalf("settings still carry inbox.%s", key)
		}
	}

	inbox["todo_destination"] = "mytodo"
	putInboxConfig(ctx, t, inst, cfg, http.StatusBadRequest)

	after := loadConfigObject(ctx, t, inst)["inbox"].(map[string]any)
	if _, present := after["todo_destination"]; present {
		t.Fatalf("the rejected save left inbox.todo_destination behind: %v", after)
	}
}

// Feature: inbox-todo-destination — mytodo marker via advice accept
func Test_Inbox_TodoDestination_MytodoMarker(t *testing.T) {
	verifies(t, "inbox-todo-destination", "Todo content carries a record id marker")
	verifies(t, "inbox-proactive-advice", "Todo added from an advice carries the advice's summary")
	verifies(t, "inbox-todo-destination", "Sinks return an opaque ref and failures leave the record unprocessed")

	ctx, inst, feed := startInboxAdvice(t, nil, []int64{inboxGroupID})
	captureThenAdviceTick(ctx, t, inst, feed, inboxGroupID,
		harness.ObservedText(930, inboxGroupID, true, "@alice 請加入待辦標記", true),
	)
	_ = waitAdviceNotice(t, inst)
	advice := listAdvice(ctx, t, inst)[0]
	adviceID := int64(readNumber(t, advice, "id"))
	summary := readString(t, advice, "summary")

	inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPost,
		"/api/inbox/advice/"+formatTodoID(float64(adviceID))+"/accept", nil)
	harness.Eventually(t, eventTimeout, "todo with id marker", func() bool {
		body := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodGet, "/api/todos", nil).DecodeObject(t)
		for _, item := range readList(t, body, "todos") {
			todo, _ := item.(map[string]any)
			content := formatAny(todo["content"])
			if strings.HasPrefix(content, "摘要\n"+summary+"\n\n") && strings.Contains(content, "---\n原始訊息\n[inbox] ") &&
				strings.Contains(content, "id: ") && strings.Contains(content, formatTodoID(float64(inboxGroupID))) {
				return true
			}
		}
		return false
	})
	items := listAdvice(ctx, t, inst)
	for _, item := range items {
		if int64(readNumber(t, item, "id")) == adviceID {
			if item["todo_ref"] == nil || item["todo_ref"] == "" {
				t.Fatalf("todo_ref missing after mytodo accept: %v", item)
			}
			return
		}
	}
	t.Fatalf("advice %d missing after accept", adviceID)
}
