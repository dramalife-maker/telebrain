package telegram_test

import (
	"context"
	"testing"

	"telebrain/domain/chat"
	"telebrain/services/telegram"
)

var _ chat.TopicManager = (*telegram.Messenger)(nil)

// Feature: Telegram forum topic 結束
//
//	Scenario: 私聊（正 chat_id）刪除 topic，超群（負 chat_id）關閉 topic（go-task-close-topics: Close command parity）
//	  Given 私聊 1001 與超群 -2001
//	  When 結束兩邊的 topic 42
//	  Then 私聊只呼叫 deleteForumTopic、超群只呼叫 closeForumTopic，都帶 chat_id 與 message_thread_id；壞的 id 不呼叫 API 並回錯誤
func Test_Messenger_CloseThread_Table(t *testing.T) {
	tests := []struct {
		name       string
		chatID     string
		threadID   string
		wantMethod string
		wantErr    bool
	}{
		{name: "private chat deletes", chatID: "1001", threadID: "42", wantMethod: "deleteForumTopic"},
		{name: "forum chat closes", chatID: "-2001", threadID: "42", wantMethod: "closeForumTopic"},
		{name: "bad chat id", chatID: "abc", threadID: "42", wantErr: true},
		{name: "bad thread id", chatID: "1001", threadID: "x", wantErr: true},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			api := newRawAPI(t, map[string]string{"deleteForumTopic": `{"ok":true,"result":true}`, "closeForumTopic": `{"ok":true,"result":true}`})
			messenger := telegram.NewMessenger(telegram.NewClient(api.server.URL, "123:token"))

			err := messenger.CloseThread(context.Background(), testCase.chatID, testCase.threadID)

			if testCase.wantErr {
				if err == nil || len(api.calls) != 0 {
					t.Fatalf("err = %v, calls = %+v", err, api.calls)
				}
				return
			}
			call := api.lastCall(t)
			body := decodeBody(t, call.body)
			if err != nil || call.method != testCase.wantMethod || len(api.calls) != 1 ||
				string(body["chat_id"]) != testCase.chatID || string(body["message_thread_id"]) != testCase.threadID {
				t.Fatalf("err=%v call=%+v", err, call)
			}
		})
	}
}
