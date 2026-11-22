package contracttests

import (
	"net/http"
	"strings"
	"testing"

	"telebrain/contract-tests/harness"
)

// Feature: inbox-digest
//
//	Scenario: Digest asks for confirmation before adding a todo
func Test_Inbox_Digest_ConfirmBeforeTodo(t *testing.T) {
	verifies(t, "inbox-digest", "Digest asks the home chat to confirm before writing mytodo")
	verifies(t, "contract-tests", "Digest asks for confirmation before adding a todo")

	ctx, inst, feed := startInbox(t, nil, []int64{inboxGroupID})
	feed.Push(harness.ObservedText(100, inboxGroupID, true, "@alice 請安排下週簡報", true))
	inst.WaitChatJSONL(t, inboxGroupID, 1, eventTimeout)

	beforeTodos := len(inst.Console.Expect(ctx, t, http.StatusOK, http.MethodGet, "/api/todos", nil).DecodeObject(t))
	_ = beforeTodos

	reply := runDigest(ctx, t, inst)
	if strings.Contains(strings.ToLower(reply), "錯誤") && !strings.Contains(reply, "完成") {
		// Soft check: tool may return status text; continue to bot assertions.
		t.Logf("digest_run reply: %s", reply)
	}

	confirm := inst.Bot.WaitDelivered(t, inst.ChatID, "待確認", eventTimeout)
	if confirm.Text() == "" {
		t.Fatal("expected confirmation message text")
	}
	// No todo until confirm callback.
	todosBody := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodGet, "/api/todos", nil).DecodeObject(t)
	todos := readList(t, todosBody, "todos")
	if len(todos) != 0 {
		t.Fatalf("todos before confirm = %v", todos)
	}

	// Press add on the first inbox button if present.
	data := findInboxCallback(t, inst, "inbox:add:")
	if confirm.ResultMessageID == 0 {
		t.Fatal("confirm sendMessage missing ResultMessageID")
	}
	inst.Bot.PressButton(inst.ChatID, inst.UserID, confirm.ResultMessageID, data)
	harness.Eventually(t, eventTimeout, "todo created after confirm", func() bool {
		body := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodGet, "/api/todos", nil).DecodeObject(t)
		return len(readList(t, body, "todos")) >= 1
	})
}

// Feature: inbox-digest schedule MCP
func Test_Inbox_Digest_ScheduleGetSet(t *testing.T) {
	verifies(t, "inbox-digest", "Built-in digest runs at configured local times")

	ctx, inst, _ := startInbox(t, nil, []int64{inboxGroupID})
	client := inst.NewMCPClient(ctx, t)
	got := inst.CallTool(ctx, t, client, "inbox_schedule_get", nil)
	if !strings.Contains(got, "digest_times") {
		t.Fatalf("schedule_get = %q", got)
	}
	set := inst.CallTool(ctx, t, client, "inbox_schedule_set", map[string]any{
		"times": []any{"09:00", "18:00"},
	})
	if !strings.Contains(set, "09:00") {
		t.Fatalf("schedule_set = %q", set)
	}
	again := inst.CallTool(ctx, t, client, "inbox_schedule_get", nil)
	if !strings.Contains(again, "09:00") || !strings.Contains(again, "18:00") {
		t.Fatalf("schedule_get after set = %q", again)
	}
}

// Feature: inbox-digest classifier strict parse
func Test_Inbox_Digest_ClassifierGarbageFailsSoftly(t *testing.T) {
	verifies(t, "inbox-digest", "Classifier replies are parsed strictly")

	ctx, inst, feed := startInbox(t, nil, []int64{inboxGroupID})
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{
		harness.ClassifierGarbageRule(),
		pingRule(),
	}})
	feed.Push(harness.ObservedText(101, inboxGroupID, true, "@alice 請處理合約", true))
	inst.WaitChatJSONL(t, inboxGroupID, 1, eventTimeout)

	_ = runDigest(ctx, t, inst)
	// Analysis failure should not wipe JSONL.
	rows := inst.ReadChatJSONL(t, inboxGroupID)
	if len(rows) != 1 {
		t.Fatalf("jsonl after failed analysis = %d", len(rows))
	}
}

func findInboxCallback(t *testing.T, inst *harness.Instance, prefix string) string {
	t.Helper()
	for _, req := range inst.Bot.ListDelivered(inst.ChatID) {
		params := req.Params
		markup, _ := params["reply_markup"].(map[string]any)
		if markup == nil {
			continue
		}
		rows, _ := markup["inline_keyboard"].([]any)
		for _, row := range rows {
			buttons, _ := row.([]any)
			for _, button := range buttons {
				obj, _ := button.(map[string]any)
				data, _ := obj["callback_data"].(string)
				if strings.HasPrefix(data, prefix) {
					return data
				}
			}
		}
	}
	t.Fatalf("no callback_data with prefix %q in delivered messages", prefix)
	return ""
}
