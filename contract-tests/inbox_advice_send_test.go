package contracttests

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"telebrain/contract-tests/harness"
)

// sendAdviceHeaders are what the console page carries to send from the owner's account.
func sendAdviceHeaders(inst *harness.Instance, token string) harness.RequestOpts {
	opts := harness.RequestOpts{Origin: inst.Console.Base}
	if token != "" {
		opts.Headers = map[string]string{"X-Telebrain-Send-Token": token}
	}
	return opts
}

func enableAdviceSend(config map[string]any) {
	config["features"] = map[string]any{"todo_sync": false, "advice_send": true}
}

// startAdviceWithSend delivers one advice of the group chat and returns its id; the user client is the fake feed, so
// nothing reaches Telegram.
func startAdviceWithSend(t *testing.T, enabled bool) (context.Context, *harness.Instance, *harness.FakeInboxFeed, int64) {
	t.Helper()
	var extra []func(map[string]any)
	if enabled {
		extra = append(extra, enableAdviceSend)
	}
	ctx, inst, feed := startInboxAdvice(t, nil, []int64{inboxGroupID}, extra...)
	captureThenAdviceTick(ctx, t, inst, feed, inboxGroupID, harness.ObservedText(900, inboxGroupID, true, "@alice 請確認交期", true))
	waitAdviceNotice(t, inst)
	advice := listAdvice(ctx, t, inst)
	return ctx, inst, feed, int64(readNumber(t, advice[0], "id"))
}

// Feature: advice-send — the owner sends a reply draft from their account (fake user client only)
// spectra-scenario: advice-send / Reply draft is sent as a reply
// spectra-scenario: advice-send / Flood wait is reported and recorded
// spectra-scenario: advice-send / Request without the send token is refused
// spectra-scenario: advice-send / Repeated request is not sent twice
// spectra-scenario: advice-send / Discussion lists a manual send
func Test_Inbox_Advice_SendFromTheOwnersAccount(t *testing.T) {
	ctx, inst, feed, id := startAdviceWithSend(t, true)
	path := fmt.Sprintf("/api/inbox/advice/%d/send", id)
	body := map[string]any{"text": "請問細部範圍？", "origin_kind": "draft", "idempotency_key": "k1"}
	token := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodGet, "/api/inbox/send-token", nil).DecodeObject(t)["token"].(string)

	noToken := inst.Console.Call(ctx, t, http.MethodPost, path, body, sendAdviceHeaders(inst, ""))
	noOrigin := inst.Console.Call(ctx, t, http.MethodPost, path, body, harness.RequestOpts{Headers: map[string]string{"X-Telebrain-Send-Token": token}})
	sent := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPost, path, body, sendAdviceHeaders(inst, token)).DecodeObject(t)
	again := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPost, path, body, sendAdviceHeaders(inst, token)).DecodeObject(t)

	if noToken.Status != http.StatusForbidden || noOrigin.Status != http.StatusForbidden {
		t.Fatalf("without the token %d, without the origin %d", noToken.Status, noOrigin.Status)
	}
	messages := feed.Sent()
	if sent["ok"] != true || sent["message_id"] != again["message_id"] || len(messages) != 1 {
		t.Fatalf("sent %v, again %v, feed %+v", sent, again, messages)
	}
	if messages[0].ChatID != inboxGroupID || messages[0].ReplyTo != 900 || messages[0].Text != "請問細部範圍？" || messages[0].TopicID != nil {
		t.Fatalf("feed received %+v", messages[0])
	}

	feed.FailNextSendWithFloodWait(120)
	limited := inst.Console.Call(ctx, t, http.MethodPost, path, map[string]any{"text": "再問一次", "origin_kind": "question", "question_index": 0, "idempotency_key": "k2"}, sendAdviceHeaders(inst, token))

	thread := getAdviceThread(ctx, t, inst, id, http.StatusOK)
	outbound := readList(t, thread, "outbound")
	if limited.Status != http.StatusTooManyRequests || !strings.Contains(string(limited.Body), "Telegram 要求暫緩 120 秒再送") || len(feed.Sent()) != 1 || len(outbound) != 2 {
		t.Fatalf("limited %d %s, feed %d, outbound %v", limited.Status, limited.Body, len(feed.Sent()), outbound)
	}
	first, _ := outbound[0].(map[string]any)
	second, _ := outbound[1].(map[string]any)
	if first["status"] != "sent" || first["text"] != "請問細部範圍？" || first["origin"] != "manual" || second["status"] != "failed" || second["error"] != "Telegram 要求暫緩 120 秒再送" {
		t.Fatalf("outbound %v", outbound)
	}
	if send, _ := thread["send"].(map[string]any); send == nil || send["chat_id"] != float64(inboxGroupID) || send["reply_to_text"] != "@alice 請確認交期" {
		t.Fatalf("send target %v", thread["send"])
	}
}

// Feature: advice-send — off by default
// spectra-scenario: advice-send / Disabled by default
func Test_Inbox_Advice_SendIsOffByDefault(t *testing.T) {
	ctx, inst, feed, id := startAdviceWithSend(t, false)
	path := fmt.Sprintf("/api/inbox/advice/%d/send", id)

	tokenResponse := inst.Console.Call(ctx, t, http.MethodGet, "/api/inbox/send-token", nil)
	sendResponse := inst.Console.Call(ctx, t, http.MethodPost, path, map[string]any{"text": "好的", "origin_kind": "draft"}, sendAdviceHeaders(inst, "anything"))

	thread := getAdviceThread(ctx, t, inst, id, http.StatusOK)
	if tokenResponse.Status != http.StatusForbidden || len(feed.Sent()) != 0 || thread["send"] != nil {
		t.Fatalf("token %d, sent %d, send target %v", tokenResponse.Status, len(feed.Sent()), thread["send"])
	}
	if sendResponse.Status != http.StatusForbidden {
		t.Fatalf("send %d %s", sendResponse.Status, sendResponse.Body)
	}
}
