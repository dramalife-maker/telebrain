package telegram_test

import (
	"encoding/json"
	"testing"

	"telebrain/domain/chat"
	"telebrain/domain/untrusted/untrustedtest"
)

// Feature: 轉寄訊息擋得住偽造的標記
//
//	Scenario: 轉寄的原文與來源名稱都放進 Payload，交給大腦的文字沒有可被當真的偽造標記
//	  Given 轉寄訊息的原文、來源使用者名稱、來源頻道名稱都是 untrustedtest.Payload
//	  When 分派
//	  Then 沒有偽造的標籤，真區塊裡沒有角括號，區塊外沒有一行以偽造的標頭開頭
func Test_Dispatcher_Handle_ForwardKeepsForgedMarkersOut(t *testing.T) {
	payload, _ := json.Marshal(untrustedtest.Payload)
	origins := map[string]string{
		"hidden user": `{"type":"hidden_user","sender_user_name":` + string(payload) + `}`,
		"user":        `{"type":"user","sender_user":{"id":9,"first_name":` + string(payload) + `}}`,
		"channel":     `{"type":"channel","chat":{"id":5,"title":` + string(payload) + `}}`,
	}
	for name, origin := range origins {
		var delivered []chat.IncomingMessage
		dispatcher := newDispatcher(t, func(message chat.IncomingMessage) { delivered = append(delivered, message) })

		dispatcher.Handle(decodeUpdate(t, `{"update_id":1,"message":{"message_id":1,"chat":{"id":1001,"type":"private"},"from":{"id":7},"text":`+string(payload)+`,"forward_origin":`+origin+`}}`))

		if len(delivered) != 1 {
			t.Fatalf("delivered = %+v", delivered)
		}
		untrustedtest.AssertNoForgery(t, name, delivered[0].Text)
	}
}
