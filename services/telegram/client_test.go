package telegram_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"telebrain/services/telegram"
)

// requestBody is the part of a Bot API request the tests assert on; ThreadID is nil when the field is absent.
type requestBody struct {
	ChatID   int64  `json:"chat_id"`
	Text     string `json:"text"`
	ThreadID *int64 `json:"message_thread_id"`
	Offset   int64  `json:"offset"`
}

type recordedCall struct {
	path string
	body requestBody
}

// fakeAPI is an httptest Telegram Bot API that replays queued results per method.
type fakeAPI struct {
	server *httptest.Server

	mutex   sync.Mutex
	calls   []recordedCall
	results map[string][]string
}

func newFakeAPI(t *testing.T, results map[string][]string) *fakeAPI {
	t.Helper()
	api := &fakeAPI{results: results}
	api.server = httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		content, _ := io.ReadAll(request.Body)
		var body requestBody
		_ = json.Unmarshal(content, &body)
		api.mutex.Lock()
		api.calls = append(api.calls, recordedCall{path: request.URL.Path, body: body})
		method := request.URL.Path[strings.LastIndex(request.URL.Path, "/")+1:]
		queue := api.results[method]
		response := `{"ok":true,"result":true}`
		if len(queue) > 0 {
			response = queue[0]
			if len(queue) > 1 {
				api.results[method] = queue[1:]
			}
		}
		api.mutex.Unlock()
		writer.Header().Set("Content-Type", "application/json")
		_, _ = writer.Write([]byte(response))
	}))
	t.Cleanup(api.server.Close)
	return api
}

func (api *fakeAPI) listCalls() []recordedCall {
	api.mutex.Lock()
	defer api.mutex.Unlock()
	return append([]recordedCall(nil), api.calls...)
}

// Feature: Telegram 連線
//
//	Scenario: getMe 驗證 token（go-runtime-skeleton: Running mode status and Telegram connection）
//	  Given 回應 bot 身分的 Bot API
//	  When 呼叫 GetMe
//	  Then 回傳 bot 的 id 與 username，且請求路徑含 /bot<token>/getMe
func Test_Client_GetMe_ReturnsBotIdentity(t *testing.T) {
	api := newFakeAPI(t, map[string][]string{"getMe": {`{"ok":true,"result":{"id":900001,"is_bot":true,"first_name":"B","username":"contract_bot"}}`}})
	client := telegram.NewClient(api.server.URL, "123:TOKEN")

	user, err := client.GetMe(context.Background())

	if err != nil || user.ID != 900001 || user.Username != "contract_bot" {
		t.Fatalf("GetMe = %+v, %v", user, err)
	}
	if calls := api.listCalls(); len(calls) != 1 || calls[0].path != "/bot123:TOKEN/getMe" {
		t.Fatalf("calls = %+v", calls)
	}
}

// Feature: Telegram 連線
//
//	Scenario: Bot API 回報失敗
//	  Given ok 為 false 的回應或非 JSON 的回應
//	  When 呼叫 GetMe
//	  Then 回傳錯誤，訊息含 Bot API 的 description
func Test_Client_GetMe_ReturnsError_Table(t *testing.T) {
	tests := []struct {
		name     string
		response string
		wantText string
	}{
		{name: "api error", response: `{"ok":false,"error_code":401,"description":"Unauthorized"}`, wantText: "Unauthorized"},
		{name: "not json", response: `<html>`, wantText: "decode"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			api := newFakeAPI(t, map[string][]string{"getMe": {testCase.response}})

			_, err := telegram.NewClient(api.server.URL, "t").GetMe(context.Background())

			if err == nil || !strings.Contains(err.Error(), testCase.wantText) {
				t.Fatalf("err = %v, want text %q", err, testCase.wantText)
			}
		})
	}
}

// Feature: Telegram 連線
//
//	Scenario: 送出訊息帶 topic
//	  Given 家聊天與 topic 77
//	  When 呼叫 SendMessage
//	  Then 請求帶 chat_id、text 與 message_thread_id；沒有 topic 時省略 message_thread_id
func Test_Client_SendMessage_IncludesThread_Table(t *testing.T) {
	threadID := int64(77)
	tests := []struct {
		name       string
		threadID   *int64
		wantThread bool
	}{
		{name: "with topic", threadID: &threadID, wantThread: true},
		{name: "general topic", threadID: nil, wantThread: false},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			api := newFakeAPI(t, map[string][]string{"sendMessage": {`{"ok":true,"result":{"message_id":1}}`}})

			err := telegram.NewClient(api.server.URL, "t").SendMessage(context.Background(), 1001, testCase.threadID, "hello")

			call := api.listCalls()[0]
			hasThread := call.body.ThreadID != nil
			if err != nil || call.body.ChatID != 1001 || call.body.Text != "hello" || hasThread != testCase.wantThread {
				t.Fatalf("err=%v call=%+v", err, call)
			}
		})
	}
}

// Feature: Telegram 輪詢
//
//	Scenario: 輪詢依序交付更新並推進 offset
//	  Given 第一次回傳兩個更新、之後回傳空清單的 Bot API
//	  When 執行 Poll
//	  Then 處理函式依序收到兩個更新，下一次 getUpdates 的 offset 為最後一個 update_id + 1；取消 context 後 Poll 結束
func Test_Poll_DeliversUpdatesAndAdvancesOffset(t *testing.T) {
	first := `{"ok":true,"result":[{"update_id":10,"message":{"message_id":1,"chat":{"id":1001},"from":{"id":1001},"text":"a"}},{"update_id":11,"message":{"message_id":2,"chat":{"id":1001},"from":{"id":1001},"text":"b"}}]}`
	api := newFakeAPI(t, map[string][]string{"getUpdates": {first, `{"ok":true,"result":[]}`}})
	client := telegram.NewClient(api.server.URL, "t")
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	var received []string
	var receivedMutex sync.Mutex
	done := make(chan struct{})

	go func() {
		defer close(done)
		client.Poll(ctx, func(update telegram.Update) {
			receivedMutex.Lock()
			received = append(received, update.Message.Text)
			receivedMutex.Unlock()
		})
	}()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) && len(api.listCalls()) < 2 {
		time.Sleep(20 * time.Millisecond)
	}
	cancel()
	<-done

	receivedMutex.Lock()
	defer receivedMutex.Unlock()
	if len(received) != 2 || received[0] != "a" || received[1] != "b" {
		t.Fatalf("received = %v", received)
	}
	calls := api.listCalls()
	if len(calls) < 2 || calls[1].body.Offset != 12 {
		t.Fatalf("second getUpdates body = %+v", calls)
	}
}

// Feature: Telegram 輪詢
//
//	Scenario: 暫時性錯誤後繼續輪詢
//	  Given 第一次回錯誤、第二次回更新的 Bot API
//	  When 執行 Poll
//	  Then 錯誤被略過，之後的更新仍被交付
func Test_Poll_ContinuesAfterError_TransientFailure(t *testing.T) {
	api := newFakeAPI(t, map[string][]string{"getUpdates": {
		`{"ok":false,"description":"boom"}`,
		`{"ok":true,"result":[{"update_id":5,"message":{"message_id":1,"chat":{"id":1},"text":"late"}}]}`,
		`{"ok":true,"result":[]}`,
	}})
	client := telegram.NewClient(api.server.URL, "t")
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	delivered := make(chan string, 1)

	go client.Poll(ctx, func(update telegram.Update) {
		select {
		case delivered <- update.Message.Text:
		default:
		}
	})

	select {
	case text := <-delivered:
		if text != "late" {
			t.Fatalf("text = %q", text)
		}
	case <-ctx.Done():
		t.Fatal("update was never delivered after the transient error")
	}
}

// Feature: Telegram 連線
//
//	Scenario: 錯誤訊息不含 bot token（go-runtime-skeleton: Running mode status and Telegram connection）
//	  Given 連不上的 Bot API 位址、無法解析的位址、回報失敗的 Bot API
//	  When 呼叫 GetMe、SendMessage 與 GetUpdates
//	  Then 回傳的錯誤字串都不含 token，也取不出帶網址的 *url.Error
func Test_Client_Errors_OmitToken_Table(t *testing.T) {
	const token = "123456:SECRETTOKEN"
	failing := newFakeAPI(t, map[string][]string{"getMe": {`{"ok":false,"description":"Unauthorized"}`}})
	tests := []struct {
		name    string
		baseURL string
	}{
		{name: "connection refused", baseURL: "http://127.0.0.1:1"},
		{name: "unparsable base url", baseURL: "http://[::1"},
		{name: "api error", baseURL: failing.server.URL},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			client := telegram.NewClient(testCase.baseURL, token)
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			_, getMeErr := client.GetMe(ctx)
			sendErr := client.SendMessage(ctx, 1, nil, "x")
			_, updatesErr := client.GetUpdates(ctx, 0, 0)

			for name, err := range map[string]error{"GetMe": getMeErr, "SendMessage": sendErr, "GetUpdates": updatesErr} {
				if err == nil {
					continue
				}
				var urlErr *url.Error
				if strings.Contains(err.Error(), token) || strings.Contains(err.Error(), "SECRETTOKEN") || errors.As(err, &urlErr) {
					t.Errorf("%s error leaks the token: %v", name, err)
				}
			}
			if getMeErr == nil {
				t.Fatal("GetMe unexpectedly succeeded")
			}
		})
	}
}

// Feature: Telegram 連線
//
//	Scenario: getMe 成功後記住 bot 帳號的 id，之前是 0（go-remaining-parity: Oversized documents fall back to the user client）
//	  Given 回應 bot 身分的 Bot API
//	  When 呼叫 GetMe 前後讀 BotUserID
//	  Then 之前為 0、之後為 900001；getMe 失敗不改變它
func Test_Client_BotUserID_IsKnownAfterGetMe(t *testing.T) {
	api := newFakeAPI(t, map[string][]string{"getMe": {
		`{"ok":true,"result":{"id":900001,"is_bot":true,"first_name":"B","username":"contract_bot"}}`,
		`{"ok":false,"description":"Unauthorized"}`,
	}})
	client := telegram.NewClient(api.server.URL, "123:TOKEN")
	before := client.BotUserID()

	_, firstErr := client.GetMe(context.Background())
	afterFirst := client.BotUserID()
	_, secondErr := client.GetMe(context.Background())

	if before != 0 || firstErr != nil || afterFirst != 900001 || secondErr == nil || client.BotUserID() != 900001 {
		t.Fatalf("before %d, first %v after %d, second %v now %d", before, firstErr, afterFirst, secondErr, client.BotUserID())
	}
}
