package conversation

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"

	"telebrain/domain/agent"
	"telebrain/domain/chat"
)

const testAdminID = "7"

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

type recordingRunner struct {
	messages []chat.IncomingMessage
}

func (runner *recordingRunner) Run(_ context.Context, message chat.IncomingMessage) string {
	runner.messages = append(runner.messages, message)
	return "指令回覆"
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
//	Scenario: 斜線指令只有管理員能用，其餘訊息依提及閘門處理（go-commands-memory: Slash command parity）
//	  Given 管理員 7、需要提及與不需要提及的群組、私聊
//	  When 管理員與非管理員送指令，各種有無提及的一般訊息
//	  Then 管理員的指令交給指令執行器並把結果回在同一個聊天；非管理員的指令被丟棄（不回覆、不交給大腦）；需要提及卻沒提及的群組訊息被丟棄；其餘一般訊息交給大腦；指令不受提及閘門限制
func Test_Route_Table(t *testing.T) {
	tests := []struct {
		name           string
		message        chat.IncomingMessage
		requireMention bool
		wantHandled    bool
		wantCommand    bool
	}{
		{name: "private message", message: chat.IncomingMessage{SenderID: "9", Text: "hi"}, requireMention: true, wantHandled: true},
		{name: "group without mention when required", message: chat.IncomingMessage{SenderID: "9", Text: "hi", IsGroup: true}, requireMention: true},
		{name: "group with mention when required", message: chat.IncomingMessage{SenderID: "9", Text: "hi", IsGroup: true, Mentioned: true}, requireMention: true, wantHandled: true},
		{name: "group without mention when not required", message: chat.IncomingMessage{SenderID: "9", Text: "hi", IsGroup: true}, wantHandled: true},
		{name: "admin command", message: chat.IncomingMessage{SenderID: testAdminID, Text: "  /reset"}, wantCommand: true},
		{name: "admin command in a group without a mention", message: chat.IncomingMessage{SenderID: testAdminID, Text: "/help", IsGroup: true}, requireMention: true, wantCommand: true},
		{name: "non-admin command", message: chat.IncomingMessage{SenderID: "9", Text: "/reset"}},
		{name: "non-admin command in a group", message: chat.IncomingMessage{SenderID: "9", Text: "/help", IsGroup: true, Mentioned: true}},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			handler, runner, messenger := &recordingHandler{}, &recordingRunner{}, &recordingMessenger{}

			route(t.Context(), handler, runner, messenger, testAdminID, testCase.requireMention, testCase.message)

			handled, ranCommand := len(handler.messages) == 1, len(runner.messages) == 1
			if handled != testCase.wantHandled || ranCommand != testCase.wantCommand {
				t.Fatalf("handled=%v command=%v", handled, ranCommand)
			}
			wantReplies := 0
			if testCase.wantCommand {
				wantReplies = 1
			}
			if len(messenger.requests) != wantReplies {
				t.Fatalf("replies = %+v", messenger.requests)
			}
		})
	}
}

// Feature: 對話路由
//
//	Scenario: 指令結果回在原本的話題（go-commands-memory: Slash command parity）
//	  Given 管理員在話題 "42" 送出指令
//	  When 路由該訊息
//	  Then 指令結果以純文字送到同一個 chat 與話題
func Test_Route_RepliesToCommandInItsTopic(t *testing.T) {
	topic := "42"
	messenger := &recordingMessenger{}

	route(t.Context(), &recordingHandler{}, &recordingRunner{}, messenger, testAdminID, false,
		chat.IncomingMessage{ConversationID: "1001", ThreadID: &topic, SenderID: testAdminID, Text: "/help"})

	if len(messenger.requests) != 1 || messenger.requests[0].Text != "指令回覆" || messenger.requests[0].ChatID != "1001" ||
		messenger.requests[0].ThreadID == nil || *messenger.requests[0].ThreadID != "42" || messenger.requests[0].Format != chat.FormatPlain {
		t.Fatalf("requests = %+v", messenger.requests)
	}
}

// Feature: 對話路由
//
//	Scenario: 錯誤帶有給操作者的說明時，回覆就是那段說明（go-inbox-advice: Discussion still refused）
//	  Given 大腦回「建議討論被拒」的錯誤，Provider 是 Codex
//	  When 路由該訊息
//	  Then 送出的文字正是白話說明，沒有「處理這則訊息時出錯」前綴與內部錯誤文字
func Test_Route_TellsARefusedDiscussionInPlainWords(t *testing.T) {
	refused := fmt.Errorf("handle: %w", &agent.DiscussionRefusedError{AdviceID: 12, Provider: "Codex"})
	messenger := &recordingMessenger{}

	route(t.Context(), &recordingHandler{err: refused}, &recordingRunner{}, messenger, testAdminID, false,
		chat.IncomingMessage{ConversationID: "1001", SenderID: "9", Text: "怎麼回？"})

	want := "目前大腦用的 AI Provider「Codex」不支援建議討論；建議討論目前只支援 Claude Code。"
	if len(messenger.requests) != 1 || messenger.requests[0].Text != want {
		t.Fatalf("requests = %+v", messenger.requests)
	}
}

// Feature: 對話路由
//
//	Scenario: 處理失敗時回報給使用者（go-commands-memory: Slash command parity）
//	  Given 處理訊息會失敗的大腦，訊息在話題 "42"
//	  When 路由該訊息
//	  Then 在同一個話題送出「處理這則訊息時出錯：…」
func Test_Route_ReportsHandlerFailure(t *testing.T) {
	handler, messenger := &recordingHandler{err: errors.New("找不到 agent")}, &recordingMessenger{}
	topic := "42"

	route(t.Context(), handler, &recordingRunner{}, messenger, testAdminID, false,
		chat.IncomingMessage{ConversationID: "1001", ThreadID: &topic, SenderID: "9", Text: "hi"})

	if len(messenger.requests) != 1 || messenger.requests[0].Text != "處理這則訊息時出錯：找不到 agent" ||
		messenger.requests[0].ChatID != "1001" || messenger.requests[0].ThreadID == nil || *messenger.requests[0].ThreadID != "42" {
		t.Fatalf("requests = %+v", messenger.requests)
	}
}
