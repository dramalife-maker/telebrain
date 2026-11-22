package contracttests

import (
	"fmt"
	"net/http"
	"testing"

	"telebrain/contract-tests/harness"
)

// Feature: inbox-http-api
//
//	Scenario: Inbox listing API after digest
func Test_Inbox_API_ListAndActions(t *testing.T) {
	verifies(t, "inbox-http-api", "Inbox listing API")
	verifies(t, "inbox-http-api", "Shared inbox actions")
	verifies(t, "contract-tests", "Inbox listing API")

	ctx, inst, feed := startInbox(t, nil, []int64{inboxGroupID})
	feed.Push(harness.ObservedText(200, inboxGroupID, true, "@alice 請準備報價單", true))
	inst.WaitChatJSONL(t, inboxGroupID, 1, eventTimeout)
	_ = runDigest(ctx, t, inst)
	inst.Bot.WaitDelivered(t, inst.ChatID, "待確認", eventTimeout)

	listing := getInbox(ctx, t, inst)
	if listing["ok"] != true {
		t.Fatalf("inbox = %v", listing)
	}
	if listing["enabled"] == false {
		t.Fatalf("inbox disabled: %v", listing)
	}
	candidates := readList(t, listing, "candidates")
	if len(candidates) < 1 {
		t.Fatalf("candidates empty: %v", listing)
	}
	first, _ := candidates[0].(map[string]any)
	id := int64(readNumber(t, first, "id"))
	if readString(t, first, "text") == "" && first["text"] != nil {
		t.Fatalf("candidate text missing: %v", first)
	}
	if first["label"] == nil || first["label"] == "" {
		t.Fatalf("candidate label missing: %v", first)
	}

	// Dismiss then restore.
	inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPost,
		fmt.Sprintf("/api/inbox/candidates/%d/dismiss", id), nil)
	listing = getInbox(ctx, t, inst)
	for _, entry := range readList(t, listing, "candidates") {
		obj, _ := entry.(map[string]any)
		if int64(readNumber(t, obj, "id")) == id {
			t.Fatalf("dismissed candidate still listed: %v", obj)
		}
	}

	inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPost,
		fmt.Sprintf("/api/inbox/candidates/%d/restore", id), nil)
	listing = getInbox(ctx, t, inst)
	found := false
	for _, entry := range readList(t, listing, "candidates") {
		obj, _ := entry.(map[string]any)
		if int64(readNumber(t, obj, "id")) == id {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("restored candidate missing: %v", listing)
	}

	// Accept → captured / todo.
	inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPost,
		fmt.Sprintf("/api/inbox/candidates/%d/accept", id), nil)
	harness.Eventually(t, eventTimeout, "todo after accept", func() bool {
		body := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodGet, "/api/todos", nil).DecodeObject(t)
		return len(readList(t, body, "todos")) >= 1
	})
}

// Feature: inbox-http-api disabled when not configured
func Test_Inbox_API_DisabledWithoutInbox(t *testing.T) {
	verifies(t, "inbox-http-api", "Inbox listing API")

	ctx, inst := startInstance(t)
	body := getInbox(ctx, t, inst)
	if body["ok"] != true || body["enabled"] != false {
		t.Fatalf("want enabled=false, got %v", body)
	}
}
