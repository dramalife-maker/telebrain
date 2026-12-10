package telegram_test

import (
	"testing"

	"telebrain/domain/chat"
)

// Feature: Telegram 收訊分派
//
//	Scenario: 新版排版格式的訊息讀得到文字與提及（go-telegram-brain: Telegram message dispatch parity）
//	  Given 只有 rich_message 的私訊與群組訊息，以及另帶 text 的訊息
//	  When 分派
//	  Then 沒有 text 時以區塊文字為內容並剝除開頭提及；有 text 時保留 text；提及機器人時 Mentioned 為真
func Test_Dispatcher_Handle_ReadsRichMessages(t *testing.T) {
	var delivered []chat.IncomingMessage
	dispatcher := newDispatcher(t, func(message chat.IncomingMessage) { delivered = append(delivered, message) })

	dispatcher.Handle(decodeUpdate(t, `{"update_id":1,"message":{"message_id":1,"chat":{"id":1001,"type":"group"},"from":{"id":7},"rich_message":{"blocks":[{"type":"paragraph","text":[{"type":"mention","username":"Contract_Bot","text":"@Contract_Bot"}," 看一下"]},{"type":"paragraph","text":"第二段"}]}}}`))
	dispatcher.Handle(decodeUpdate(t, `{"update_id":2,"message":{"message_id":2,"chat":{"id":1001,"type":"private"},"from":{"id":7},"rich_message":{"blocks":[{"type":"paragraph","text":"沒有提及"}]}}}`))
	dispatcher.Handle(decodeUpdate(t, `{"update_id":3,"message":{"message_id":3,"chat":{"id":1001,"type":"private"},"from":{"id":7},"text":"原文","rich_message":{"blocks":[{"type":"paragraph","text":"區塊"}]}}}`))
	dispatcher.Handle(decodeUpdate(t, `{"update_id":4,"message":{"message_id":4,"chat":{"id":1001,"type":"private"},"from":{"id":7},"rich_message":{"blocks":[{"type":"divider"}]}}}`))

	if len(delivered) != 3 {
		t.Fatalf("delivered %d: %+v", len(delivered), delivered)
	}
	wantText := []string{"看一下\n第二段", "沒有提及", "原文"}
	wantMentioned := []bool{true, false, false}
	for index, message := range delivered {
		if message.Text != wantText[index] || message.Mentioned != wantMentioned[index] {
			t.Fatalf("message %d = %+v", index, message)
		}
	}
}
