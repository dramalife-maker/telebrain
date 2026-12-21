package contracttests

import (
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"telebrain/contract-tests/harness"
)

// Feature: inbox capture via test feed
//
//	Scenario: Whitelisted group mention is captured
//	Scenario: Group message without mention or reply is captured unmarked
func Test_Inbox_Capture_WhitelistAndMention(t *testing.T) {
	verifies(t, "inbox-capture", "Whitelisted group messages are all captured")
	verifies(t, "inbox-capture", "Inbox listen lists are separate DM and group whitelists")
	verifies(t, "contract-tests", "Whitelisted group mention is captured")

	ctx, inst, feed := startInbox(t, nil, []int64{inboxGroupID})
	_ = ctx

	mentioned := harness.ObservedText(1, inboxGroupID, true, "@alice 明天開會", true)
	chatter := harness.ObservedText(2, inboxGroupID, true, "無關閒聊", false)
	feed.Push(mentioned, chatter)

	rows := inst.WaitChatJSONL(t, inboxGroupID, 2, eventTimeout)
	if len(rows) != 2 {
		t.Fatalf("rows = %d, want both messages: %+v", len(rows), rows)
	}
	if rows[0]["group"] != true || rows[1]["group"] != true || rows[0]["to_owner"] == nil || rows[1]["to_owner"] != nil {
		t.Fatalf("rows = %+v, want both marked group and only the mention addressed", rows)
	}
	if rows[0]["text"] != "@alice 明天開會" {
		t.Fatalf("text = %v", rows[0]["text"])
	}
	if rows[0]["chat_title"] != "工作群" {
		t.Fatalf("chat_title = %v", rows[0]["chat_title"])
	}
	if rows[0]["direction"] != "in" {
		t.Fatalf("direction = %v", rows[0]["direction"])
	}
}

// Feature: inbox capture
//
//	Scenario: Whitelisted DM is captured; empty group list independent
func Test_Inbox_Capture_DMAndIdempotent(t *testing.T) {
	verifies(t, "inbox-capture", "Inbox listen lists are separate DM and group whitelists")
	verifies(t, "inbox-capture", "Per-chat JSONL records inbound and operator outbound traffic")
	verifies(t, "inbox-capture", "Capture is driven by the live user-client receive loop")

	_, inst, feed := startInbox(t, []int64{inboxDMID}, nil)

	msg := harness.ObservedText(10, inboxDMID, false, "私訊你好", false)
	feed.Push(msg)
	rows := inst.WaitChatJSONL(t, inboxDMID, 1, eventTimeout)
	if rows[0]["text"] != "私訊你好" || rows[0]["thread_id"] != nil {
		t.Fatalf("dm row = %+v", rows[0])
	}

	// Same identity again → still one line (idempotent).
	feed.Push(msg)
	harness.Eventually(t, eventTimeout, "feed polled again", func() bool {
		return feed.PollCount() >= 2
	})
	rows = inst.ReadChatJSONL(t, inboxDMID)
	if len(rows) != 1 {
		t.Fatalf("after duplicate push rows = %d", len(rows))
	}

	root := inst.InboxRoot()
	if !strings.Contains(filepath.ToSlash(root), "/.brain/inbox") {
		t.Fatalf("inbox root = %s, want under .brain/inbox", root)
	}
}

// Feature: inbox-whitelist-labels
//
//	Scenario: Label round-trips; blank becomes absent; gating ignores label
func Test_Inbox_WhitelistLabels_RoundTripAndCapture(t *testing.T) {
	verifies(t, "inbox-whitelist-labels", "Inbox whitelist entries may carry a display label")

	feed := harness.NewFakeInboxFeed(t)
	ctx := harness.NewContext(t, testTimeout)
	inst := harness.Start(ctx, t, harness.Options{
		InboxFeed: feed,
		MutateConfig: harness.EnableInboxLabeled(
			[]map[string]any{
				{"chat_id": inboxDMID, "label": "小美"},
				{"chat_id": int64(222), "label": "   "},
			},
			nil,
		),
	})

	cfg := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodGet, "/settings/api/config", nil).DecodeObject(t)
	inbox := readObject(t, readObject(t, cfg, "config"), "inbox")
	dm := readList(t, inbox, "dm_whitelist")
	foundMei := false
	for _, entry := range dm {
		obj, _ := entry.(map[string]any)
		id := int64(readNumber(t, obj, "chat_id"))
		if id == inboxDMID {
			foundMei = true
			if obj["label"] != "小美" {
				t.Fatalf("label for 111 = %v", obj["label"])
			}
		}
		if id == 222 {
			if label, ok := obj["label"]; ok && label != nil && label != "" {
				t.Fatalf("blank label should be absent, got %v", label)
			}
		}
	}
	if !foundMei {
		t.Fatalf("dm whitelist missing 111: %v", dm)
	}

	feed.Push(harness.ObservedText(11, inboxDMID, false, "有標籤仍擷取", false))
	rows := inst.WaitChatJSONL(t, inboxDMID, 1, eventTimeout)
	if rows[0]["text"] != "有標籤仍擷取" {
		t.Fatalf("captured = %+v", rows[0])
	}
}

// Feature: inbox capture media metadata
func Test_Inbox_Capture_MediaMetadata(t *testing.T) {
	verifies(t, "inbox-capture", "Per-chat JSONL records inbound and operator outbound traffic")

	_, inst, feed := startInbox(t, []int64{inboxDMID}, nil)
	kind := "document"
	name := "spec.pdf"
	msg := harness.ObservedText(20, inboxDMID, false, "", false)
	msg.Text = nil
	msg.MediaKind = &kind
	msg.MediaFileName = &name
	feed.Push(msg)

	rows := inst.WaitChatJSONL(t, inboxDMID, 1, eventTimeout)
	media, _ := rows[0]["media"].(map[string]any)
	if media["kind"] != "document" || media["file_name"] != "spec.pdf" {
		t.Fatalf("media = %v", rows[0]["media"])
	}
}

// Feature: forward-fyr-label
//
//	Scenario: Forwarded bot text carries FYR prefix into the brain prompt
func Test_Inbox_ForwardFYR_PrefixInPrompt(t *testing.T) {
	verifies(t, "forward-fyr-label", "Forwarded text messages carry an FYR source prefix")

	ctx, inst := startInstance(t)
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{pingRule()}})
	inst.Bot.SendForwardedText(inst.ChatID, inst.UserID, "請幫我改設定", "小美")
	prompt := inst.Agent.WaitPrompt(t, "[FYR | 來自 小美]", eventTimeout)
	if !strings.Contains(prompt, "請幫我改設定") {
		t.Fatalf("prompt missing body: %q", prompt)
	}
	_ = ctx
}

// Feature: forum thread_id in JSONL
func Test_Inbox_Capture_ForumThreadID(t *testing.T) {
	verifies(t, "inbox-capture", "Per-chat JSONL records inbound and operator outbound traffic")

	_, inst, feed := startInbox(t, nil, []int64{inboxGroupID})
	msg := harness.ObservedText(30, inboxGroupID, true, "@alice topic 訊息", true)
	msg.ThreadID = harness.PtrInt32(42)
	feed.Push(msg)
	rows := inst.WaitChatJSONL(t, inboxGroupID, 1, eventTimeout)
	if rows[0]["thread_id"] != "42" {
		t.Fatalf("thread_id = %v", rows[0]["thread_id"])
	}
}
