package telegram_test

import (
	"encoding/json"
	"strings"
	"testing"

	"telebrain/domain/chat"
	settingsdomain "telebrain/domain/settings"
	"telebrain/services/telegram"
)

func newDispatcher(t *testing.T, deliver func(chat.IncomingMessage)) *telegram.Dispatcher {
	t.Helper()
	config := settingsdomain.ChatConfig{Allowed: map[int64]settingsdomain.ChatAccess{
		1001: {UserIDs: []int64{7}},
		-100: {UserIDs: []int64{7}, ThreadIDs: []*int64{int64Pointer(42)}},
	}}
	return telegram.NewDispatcher(telegram.NewAllowlist(config), "contract_bot", deliver)
}

func decodeUpdate(t *testing.T, raw string) telegram.Update {
	t.Helper()
	var update telegram.Update
	if err := json.NewDecoder(strings.NewReader(raw)).Decode(&update); err != nil {
		t.Fatal(err)
	}
	return update
}

// Feature: Telegram 收訊分派
//
//	Scenario: 名單外與非文字訊息不送出（go-telegram-brain: Telegram intake and allowlist parity）
//	  Given 只允許 chat 1001 的使用者 7
//	  When 名單外 chat、名單外使用者、沒有 from、沒有文字的更新各來一則，再來一則允許的訊息
//	  Then 只有允許的那則被送出，內容欄位轉成內部格式
func Test_Dispatcher_Handle_DeliversOnlyAdmittedMessages(t *testing.T) {
	var delivered []chat.IncomingMessage
	dispatcher := newDispatcher(t, func(message chat.IncomingMessage) { delivered = append(delivered, message) })

	dispatcher.Handle(decodeUpdate(t, `{"update_id":1,"message":{"message_id":10,"chat":{"id":2002,"type":"private"},"from":{"id":7},"text":"ping"}}`))
	dispatcher.Handle(decodeUpdate(t, `{"update_id":2,"message":{"message_id":11,"chat":{"id":1001,"type":"private"},"from":{"id":8},"text":"ping"}}`))
	dispatcher.Handle(decodeUpdate(t, `{"update_id":3,"message":{"message_id":12,"chat":{"id":1001,"type":"private"},"text":"ping"}}`))
	dispatcher.Handle(decodeUpdate(t, `{"update_id":4,"message":{"message_id":13,"chat":{"id":1001,"type":"private"},"from":{"id":7}}}`))
	dispatcher.Handle(decodeUpdate(t, `{"update_id":5}`))
	dispatcher.Handle(decodeUpdate(t, `{"update_id":6,"message":{"message_id":14,"chat":{"id":1001,"type":"private"},"from":{"id":7},"text":"ping","reply_to_message":{"message_id":9}}}`))

	if len(delivered) != 1 {
		t.Fatalf("delivered %d messages: %+v", len(delivered), delivered)
	}
	got := delivered[0]
	if got.ConversationID != "1001" || got.MessageID != "14" || got.SenderID != "7" || got.Text != "ping" || got.ThreadID != nil ||
		got.ReplyToMessageID == nil || *got.ReplyToMessageID != "9" || got.IsGroup || got.Mentioned {
		t.Fatalf("message = %+v", got)
	}
}

// Feature: Telegram 收訊分派
//
//	Scenario: 話題限制套用在分派（go-telegram-brain: Telegram intake and allowlist parity）
//	  Given chat -100 只允許話題 42
//	  When 使用者 7 分別在話題 42、話題 99 與 General 發言
//	  Then 只有話題 42 的訊息被送出，thread_id 為 "42"，且標為群組訊息
func Test_Dispatcher_Handle_AppliesThreadLimit(t *testing.T) {
	var delivered []chat.IncomingMessage
	dispatcher := newDispatcher(t, func(message chat.IncomingMessage) { delivered = append(delivered, message) })

	dispatcher.Handle(decodeUpdate(t, `{"update_id":1,"message":{"message_id":1,"message_thread_id":42,"chat":{"id":-100,"type":"supergroup"},"from":{"id":7},"text":"in topic"}}`))
	dispatcher.Handle(decodeUpdate(t, `{"update_id":2,"message":{"message_id":2,"message_thread_id":99,"chat":{"id":-100,"type":"supergroup"},"from":{"id":7},"text":"wrong topic"}}`))
	dispatcher.Handle(decodeUpdate(t, `{"update_id":3,"message":{"message_id":3,"chat":{"id":-100,"type":"supergroup"},"from":{"id":7},"text":"general"}}`))

	if len(delivered) != 1 || delivered[0].Text != "in topic" || delivered[0].ThreadID == nil || *delivered[0].ThreadID != "42" || !delivered[0].IsGroup {
		t.Fatalf("delivered = %+v", delivered)
	}
}

// Feature: Telegram 收訊分派
//
//	Scenario: 提及機器人與開頭的 @BotName（go-telegram-brain: Telegram intake and allowlist parity）
//	  Given 機器人 @contract_bot
//	  When 訊息開頭提及機器人、提及別人、沒有提及
//	  Then 只有提及機器人的訊息 Mentioned 為真，且開頭的 @contract_bot 被剝除
func Test_Dispatcher_Handle_DetectsAndStripsMention(t *testing.T) {
	var delivered []chat.IncomingMessage
	dispatcher := newDispatcher(t, func(message chat.IncomingMessage) { delivered = append(delivered, message) })

	dispatcher.Handle(decodeUpdate(t, `{"update_id":1,"message":{"message_id":1,"chat":{"id":1001,"type":"group"},"from":{"id":7},"text":"@Contract_Bot 你好","entities":[{"type":"mention","offset":0,"length":13}]}}`))
	dispatcher.Handle(decodeUpdate(t, `{"update_id":2,"message":{"message_id":2,"chat":{"id":1001,"type":"group"},"from":{"id":7},"text":"@someone 你好","entities":[{"type":"mention","offset":0,"length":8}]}}`))
	dispatcher.Handle(decodeUpdate(t, `{"update_id":3,"message":{"message_id":3,"chat":{"id":1001,"type":"group"},"from":{"id":7},"text":"你好 @contract_bot","entities":[{"type":"mention","offset":3,"length":13}]}}`))
	dispatcher.Handle(decodeUpdate(t, `{"update_id":4,"message":{"message_id":4,"chat":{"id":1001,"type":"group"},"from":{"id":7},"text":"哈囉"}}`))

	if len(delivered) != 4 {
		t.Fatalf("delivered %d", len(delivered))
	}
	wantText := []string{"你好", "@someone 你好", "你好 @contract_bot", "哈囉"}
	wantMentioned := []bool{true, false, true, false}
	for index, message := range delivered {
		if message.Text != wantText[index] || message.Mentioned != wantMentioned[index] {
			t.Fatalf("message %d = %+v", index, message)
		}
	}
}

// Feature: Telegram 收訊分派
//
//	Scenario: 轉傳訊息加上 FYR 前綴（go-telegram-brain: Telegram intake and allowlist parity）
//	  Given 帶 forward_origin 的訊息，來源為使用者、隱藏使用者、頻道與缺損的使用者
//	  When 分派
//	  Then 文字前加上「[FYR | 來自 …]」一行，來源缺損時為「未知來源」
func Test_Dispatcher_Handle_PrefixesForwardOrigin_Table(t *testing.T) {
	tests := []struct {
		name   string
		origin string
		want   string
	}{
		{name: "user full name", origin: `{"type":"user","sender_user":{"id":9,"first_name":"Ada","last_name":"Lovelace"}}`, want: "[FYR | 來自 Ada Lovelace]\nhi"},
		{name: "user with username only", origin: `{"type":"user","sender_user":{"id":9,"username":"ada"}}`, want: "[FYR | 來自 @ada]\nhi"},
		{name: "hidden user", origin: `{"type":"hidden_user","sender_user_name":"匿名"}`, want: "[FYR | 來自 匿名]\nhi"},
		{name: "channel", origin: `{"type":"channel","chat":{"id":5,"title":"新聞台"}}`, want: "[FYR | 來自 新聞台]\nhi"},
		{name: "chat without title", origin: `{"type":"chat","sender_chat":{"id":5}}`, want: "[FYR | 來自 未知來源]\nhi"},
		{name: "user without any name", origin: `{"type":"user","sender_user":{"id":9}}`, want: "[FYR | 來自 未知來源]\nhi"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			var delivered []chat.IncomingMessage
			dispatcher := newDispatcher(t, func(message chat.IncomingMessage) { delivered = append(delivered, message) })

			dispatcher.Handle(decodeUpdate(t, `{"update_id":1,"message":{"message_id":1,"chat":{"id":1001,"type":"private"},"from":{"id":7},"text":"hi","forward_origin":`+testCase.origin+`}}`))

			if len(delivered) != 1 || delivered[0].Text != testCase.want {
				t.Fatalf("delivered = %+v", delivered)
			}
		})
	}
}
