package telegram_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"telebrain/domain/chat"
	"telebrain/services/telegram"
)

type rawCall struct {
	method string
	body   string
}

// rawAPI is a Bot API stub that records raw request bodies and answers per method.
type rawAPI struct {
	server *httptest.Server
	mutex  sync.Mutex
	calls  []rawCall
	// answers maps a method to its response body; sendMessage-like methods default to message id 77.
	answers map[string]string
}

func newRawAPI(t *testing.T, answers map[string]string) *rawAPI {
	t.Helper()
	api := &rawAPI{answers: answers}
	api.server = httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		content, _ := io.ReadAll(request.Body)
		method := request.URL.Path[strings.LastIndex(request.URL.Path, "/")+1:]
		api.mutex.Lock()
		api.calls = append(api.calls, rawCall{method: method, body: string(content)})
		answer, hasAnswer := api.answers[method]
		api.mutex.Unlock()
		if !hasAnswer {
			answer = `{"ok":true,"result":{"message_id":77}}`
		}
		writer.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(writer, answer)
	}))
	t.Cleanup(api.server.Close)
	return api
}

func (api *rawAPI) setAnswer(method, answer string) {
	api.mutex.Lock()
	defer api.mutex.Unlock()
	api.answers[method] = answer
}

func (api *rawAPI) lastCall(t *testing.T) rawCall {
	t.Helper()
	api.mutex.Lock()
	defer api.mutex.Unlock()
	if len(api.calls) == 0 {
		t.Fatal("no call recorded")
	}
	return api.calls[len(api.calls)-1]
}

func decodeBody(t *testing.T, body string) map[string]json.RawMessage {
	t.Helper()
	var decoded map[string]json.RawMessage
	if err := json.Unmarshal([]byte(body), &decoded); err != nil {
		t.Fatalf("body %q: %v", body, err)
	}
	return decoded
}

// Feature: Telegram 訊息送出
//
//	Scenario: 依格式送出新訊息並回傳訊息編號（go-telegram-brain: Agent session and brain round trip parity）
//	  Given Bot API 與各種格式、話題、回覆目標
//	  When 呼叫 Messenger.Send
//	  Then plain 與 html 用 sendMessage（html 帶 parse_mode），General 話題省略 message_thread_id，回覆目標帶 reply_parameters；richMessage 用 sendRichMessage 帶 markdown，或以 JSON 區塊陣列帶 blocks
func Test_Messenger_Send_Table(t *testing.T) {
	topic, general, replyTo := "42", "1", "9"
	tests := []struct {
		name       string
		request    chat.SendRequest
		wantMethod string
		wantFields map[string]string
		wantAbsent []string
	}{
		{
			name:       "plain in a topic with a reply target",
			request:    chat.SendRequest{ChatID: "-100", ThreadID: &topic, ReplyToMessageID: &replyTo, Text: "hi", Format: chat.FormatPlain},
			wantMethod: "sendMessage",
			wantFields: map[string]string{"chat_id": "-100", "text": `"hi"`, "message_thread_id": "42", "reply_parameters": `{"message_id":9}`},
			wantAbsent: []string{"parse_mode"},
		},
		{
			name:       "html in General",
			request:    chat.SendRequest{ChatID: "1001", ThreadID: &general, Text: "<b>x</b>", Format: chat.FormatHTML},
			wantMethod: "sendMessage",
			wantFields: map[string]string{"parse_mode": `"HTML"`},
			wantAbsent: []string{"message_thread_id"},
		},
		{
			name:       "rich message markdown",
			request:    chat.SendRequest{ChatID: "1001", Text: "**粗**", Format: chat.FormatRichMessage},
			wantMethod: "sendRichMessage",
			wantFields: map[string]string{"chat_id": "1001", "rich_message": `{"markdown":"**粗**"}`},
		},
		{
			name:       "rich message blocks",
			request:    chat.SendRequest{ChatID: "1001", Text: `[{"type":"paragraph","text":"x"}]`, Format: chat.FormatRichMessage},
			wantMethod: "sendRichMessage",
			wantFields: map[string]string{"rich_message": `{"blocks":[{"type":"paragraph","text":"x"}]}`},
		},
		{
			name:       "rich message with an array that is not blocks",
			request:    chat.SendRequest{ChatID: "1001", Text: "[1, 2]", Format: chat.FormatRichMessage},
			wantMethod: "sendRichMessage",
			wantFields: map[string]string{"rich_message": `{"markdown":"[1, 2]"}`},
		},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			api := newRawAPI(t, nil)
			messenger := telegram.NewMessenger(telegram.NewClient(api.server.URL, "123:token"))

			id, err := messenger.Send(context.Background(), testCase.request)

			call := api.lastCall(t)
			if err != nil || id != "77" || call.method != testCase.wantMethod {
				t.Fatalf("id=%q err=%v call=%+v", id, err, call)
			}
			body := decodeBody(t, call.body)
			for field, want := range testCase.wantFields {
				if string(body[field]) != want {
					t.Fatalf("%s = %s, want %s (body %s)", field, body[field], want, call.body)
				}
			}
			for _, field := range testCase.wantAbsent {
				if _, isPresent := body[field]; isPresent {
					t.Fatalf("%s must be absent: %s", field, call.body)
				}
			}
		})
	}
}

// Feature: Telegram 訊息編輯與刪除
//
//	Scenario: 編輯、刪除，以及文字沒變不算錯（go-telegram-brain: Agent session and brain round trip parity）
//	  Given Bot API
//	  When 編輯訊息 5（plain、html）、刪除訊息 5、編輯時 Telegram 回「message is not modified」
//	  Then 送出 editMessageText 與 deleteMessage，html 帶 parse_mode；沒變不回傳錯誤；其他錯誤照回
func Test_Messenger_EditAndDelete(t *testing.T) {
	api := newRawAPI(t, map[string]string{})
	messenger := telegram.NewMessenger(telegram.NewClient(api.server.URL, "123:token"))

	editErr := messenger.Edit(context.Background(), "1001", "5", "新文字", chat.FormatHTML)
	edit := api.lastCall(t)
	deleteErr := messenger.Delete(context.Background(), "1001", "5")
	deleted := api.lastCall(t)

	body := decodeBody(t, edit.body)
	if editErr != nil || edit.method != "editMessageText" || string(body["message_id"]) != "5" || string(body["parse_mode"]) != `"HTML"` || string(body["text"]) != `"新文字"` {
		t.Fatalf("edit: err=%v call=%+v", editErr, edit)
	}
	if deleteErr != nil || deleted.method != "deleteMessage" || string(decodeBody(t, deleted.body)["message_id"]) != "5" {
		t.Fatalf("delete: err=%v call=%+v", deleteErr, deleted)
	}

	api.setAnswer("editMessageText", `{"ok":false,"description":"Bad Request: message is not modified"}`)
	if err := messenger.Edit(context.Background(), "1001", "5", "新文字", chat.FormatPlain); err != nil {
		t.Fatalf("unchanged text must not be an error: %v", err)
	}
	api.setAnswer("editMessageText", `{"ok":false,"description":"Bad Request: message to edit not found"}`)
	if err := messenger.Edit(context.Background(), "1001", "5", "x", chat.FormatPlain); err == nil {
		t.Fatal("other errors must be returned")
	}
	if got := messenger.MaxMessageLength(); got != 4096 {
		t.Fatalf("MaxMessageLength = %d", got)
	}
}
