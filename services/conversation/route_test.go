package conversation

import (
	"context"
	"errors"
	"sync"
	"testing"

	"telebrain/domain/chat"
)

type recordingHandler struct {
	mutex    sync.Mutex
	messages []chat.IncomingMessage
	err      error
}

func (handler *recordingHandler) Handle(_ context.Context, message chat.IncomingMessage) error {
	handler.mutex.Lock()
	defer handler.mutex.Unlock()
	handler.messages = append(handler.messages, message)
	return handler.err
}

type recordingMessenger struct {
	requests []chat.SendRequest
}

func (messenger *recordingMessenger) MaxMessageLength() int { return 4096 }

func (messenger *recordingMessenger) Send(_ context.Context, request chat.SendRequest) (string, error) {
	messenger.requests = append(messenger.requests, request)
	return "1", nil
}

func (messenger *recordingMessenger) Edit(context.Context, string, string, string, chat.Format) error {
	return nil
}

func (messenger *recordingMessenger) Delete(context.Context, string, string) error { return nil }

// Feature: 對話路由
//
//	Scenario: 群組訊息的提及閘門與斜線指令（go-telegram-brain: Telegram intake and allowlist parity）
//	  Given 需要提及的群組、不需要提及的群組與私聊
//	  When 送入有無提及的訊息與斜線指令
//	  Then 需要提及卻沒提及的群組訊息與斜線指令被丟棄；其餘交給大腦
func Test_Route_Table(t *testing.T) {
	tests := []struct {
		name           string
		message        chat.IncomingMessage
		requireMention bool
		wantHandled    bool
	}{
		{name: "private message", message: chat.IncomingMessage{Text: "hi"}, requireMention: true, wantHandled: true},
		{name: "group without mention when required", message: chat.IncomingMessage{Text: "hi", IsGroup: true}, requireMention: true},
		{name: "group with mention when required", message: chat.IncomingMessage{Text: "hi", IsGroup: true, Mentioned: true}, requireMention: true, wantHandled: true},
		{name: "group without mention when not required", message: chat.IncomingMessage{Text: "hi", IsGroup: true}, wantHandled: true},
		{name: "slash command", message: chat.IncomingMessage{Text: "  /reset"}, wantHandled: false},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			handler, messenger := &recordingHandler{}, &recordingMessenger{}

			route(t.Context(), handler, messenger, testCase.requireMention, testCase.message)

			if handled := len(handler.messages) == 1; handled != testCase.wantHandled || len(messenger.requests) != 0 {
				t.Fatalf("handled=%v requests=%+v", handled, messenger.requests)
			}
		})
	}
}

// Feature: 對話路由
//
//	Scenario: 處理失敗時回報給使用者（go-telegram-brain: Agent session and brain round trip parity）
//	  Given 處理訊息會失敗的大腦，訊息在話題 "42"
//	  When 路由該訊息
//	  Then 在同一個話題送出「處理這則訊息時出錯：…」
func Test_Route_ReportsHandlerFailure(t *testing.T) {
	handler, messenger := &recordingHandler{err: errors.New("找不到 agent")}, &recordingMessenger{}
	topic := "42"

	route(t.Context(), handler, messenger, false, chat.IncomingMessage{ConversationID: "1001", ThreadID: &topic, Text: "hi"})

	if len(messenger.requests) != 1 || messenger.requests[0].Text != "處理這則訊息時出錯：找不到 agent" ||
		messenger.requests[0].ChatID != "1001" || messenger.requests[0].ThreadID == nil || *messenger.requests[0].ThreadID != "42" {
		t.Fatalf("requests = %+v", messenger.requests)
	}
}
