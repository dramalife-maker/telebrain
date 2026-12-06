package inbox_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"telebrain/domain/userclient"
	"telebrain/services/inbox"
)

// Feature: 建議一鍵代發
//
//	Scenario: 測試 feed 模式的送出交給 feed，不碰 Telegram，並把 feed 回的限流轉成型別
//	  Given 一個本機假 feed，依請求內容回訊息 id、限流或 PEER_FLOOD
//	  When 以 feed 連線的 Sender 送出
//	  Then 成功回 feed 給的訊息 id 且 feed 收到聊天、話題、回覆與原文；限流回 FloodWaitError、PEER_FLOOD 回 PeerFloodError
func Test_FeedSource_SendText_GoesToTheFeedOnly(t *testing.T) {
	var received []map[string]any
	feed := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(request.Body).Decode(&body)
		received = append(received, body)
		switch body["text"] {
		case "flood":
			_, _ = writer.Write([]byte(`{"flood_wait_seconds":120}`))
		case "peer":
			writer.WriteHeader(http.StatusBadRequest)
			_, _ = writer.Write([]byte(`{"error":"peer_flood"}`))
		default:
			_, _ = writer.Write([]byte(`{"message_id":8123}`))
		}
	}))
	t.Cleanup(feed.Close)
	base, _ := url.Parse(feed.URL + "/")
	source, err := inbox.NewFeedConnector(base, inbox.FeedOptions{})(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	sender, isSender := source.(userclient.Sender)
	topic := 42

	id, sendErr := sender.SendText(t.Context(), -100777, &topic, 900, "請問數量？")
	_, floodErr := sender.SendText(t.Context(), -100777, nil, 0, "flood")
	_, peerErr := sender.SendText(t.Context(), -100777, nil, 0, "peer")

	var wait *userclient.FloodWaitError
	var flood *userclient.PeerFloodError
	if !isSender || sendErr != nil || id != 8123 || !errors.As(floodErr, &wait) || wait.Seconds != 120 || !errors.As(peerErr, &flood) {
		t.Fatalf("sender %v, id %d, errors %v / %v / %v", isSender, id, sendErr, floodErr, peerErr)
	}
	first := received[0]
	if first["chat_id"] != float64(-100777) || first["topic_id"] != float64(42) || first["reply_to"] != float64(900) || first["text"] != "請問數量？" {
		t.Fatalf("feed received %v", first)
	}
}
