package telegram_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	settingsdomain "telebrain/domain/settings"
	"telebrain/services/telegram"
)

const detectToken = "123456789:AAExampleTokenForDetection_x"

// detectAPI answers each method with a fixed status and body and records the raw request bodies by method.
type detectAPI struct {
	server *httptest.Server

	mutex  sync.Mutex
	paths  []string
	bodies map[string]string
}

type apiAnswer struct {
	status int
	body   string
}

func newDetectAPI(t *testing.T, answers map[string]apiAnswer) *detectAPI {
	t.Helper()
	api := &detectAPI{bodies: map[string]string{}}
	api.server = httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		content, _ := io.ReadAll(request.Body)
		method := request.URL.Path[strings.LastIndex(request.URL.Path, "/")+1:]
		api.mutex.Lock()
		api.paths = append(api.paths, request.URL.Path)
		api.bodies[method] = string(content)
		api.mutex.Unlock()
		answer := answers[method]
		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(answer.status)
		_, _ = writer.Write([]byte(answer.body))
	}))
	t.Cleanup(api.server.Close)
	return api
}

var okGetMe = apiAnswer{status: http.StatusOK, body: `{"ok":true,"result":{"id":1,"is_bot":true,"first_name":"My","username":"my_bot"}}`}

func okUpdates(updates ...string) apiAnswer {
	return apiAnswer{status: http.StatusOK, body: `{"ok":true,"result":[` + strings.Join(updates, ",") + `]}`}
}

func unixText(unix int64) string { return strconv.FormatInt(unix, 10) }

func detect(t *testing.T, api *detectAPI) (settingsdomain.ChatDetection, error) {
	t.Helper()
	return telegram.NewChatDetector(api.server.URL, 5*time.Second).DetectChats(context.Background(), detectToken)
}

// Feature: 首次設定的聊天偵測
//
//	Scenario: 依 chat id 去重保留最新、排除頻道、新到舊（settings-web-ui: Setup chat detection endpoint）
//	  Given 私訊 10000001 05:00、群組 -100200300 05:01、私訊 10000001 05:02、頻道 -1009 05:03
//	  When 偵測
//	  Then bot username 為 my_bot，聊天依序為 10000001（05:02）與 -100200300（05:01）
func Test_ChatDetector_DetectChats_DeduplicatesAndOrdersNewestFirst(t *testing.T) {
	base := time.Date(2026, 11, 8, 5, 0, 0, 0, time.UTC).Unix()
	private := `"chat":{"id":10000001,"type":"private","first_name":"Power","last_name":"Lin"},"from":{"id":10000001,"first_name":"Power","last_name":"Lin"}`
	api := newDetectAPI(t, map[string]apiAnswer{
		"getMe": okGetMe,
		"getUpdates": okUpdates(
			`{"update_id":1,"message":{"message_id":1,"date":`+unixText(base)+`,`+private+`}}`,
			`{"update_id":2,"message":{"message_id":2,"date":`+unixText(base+60)+`,"chat":{"id":-100200300,"type":"supergroup","title":"家"},"from":{"id":10000001,"first_name":"Power"}}}`,
			`{"update_id":3,"message":{"message_id":3,"date":`+unixText(base+120)+`,`+private+`}}`,
			`{"update_id":4,"message":{"message_id":4,"date":`+unixText(base+180)+`,"chat":{"id":-1009,"type":"channel","title":"news"}}}`,
		),
	})

	detection, err := detect(t, api)

	sender := int64(10000001)
	want := []settingsdomain.SeenChat{
		{ChatID: 10000001, Kind: settingsdomain.SeenChatPrivate, Title: "Power Lin", FromID: &sender, FromName: "Power Lin", LastAt: time.Unix(base+120, 0)},
		{ChatID: -100200300, Kind: settingsdomain.SeenChatSupergroup, Title: "家", FromID: &sender, FromName: "Power", LastAt: time.Unix(base+60, 0)},
	}
	if err != nil || detection.BotUsername != "my_bot" || !reflect.DeepEqual(detection.Chats, want) {
		t.Fatalf("err %v detection %+v", err, detection)
	}
}

// Feature: 首次設定的聊天偵測
//
//	Scenario: 不確認更新（settings-web-ui: Updates are not acknowledged）
//	  Given 偵測用的 Bot API
//	  When 偵測
//	  Then 先呼叫 getMe 再呼叫 getUpdates，getUpdates 只帶 limit 100、timeout 0、allowed_updates message，沒有 offset
func Test_ChatDetector_DetectChats_DoesNotAcknowledgeUpdates(t *testing.T) {
	api := newDetectAPI(t, map[string]apiAnswer{"getMe": okGetMe, "getUpdates": okUpdates()})

	detection, err := detect(t, api)

	wantPaths := []string{"/bot" + detectToken + "/getMe", "/bot" + detectToken + "/getUpdates"}
	if err != nil || !reflect.DeepEqual(api.paths, wantPaths) {
		t.Fatalf("err %v paths %v", err, api.paths)
	}
	if body := api.bodies["getUpdates"]; body != `{"limit":100,"timeout":0,"allowed_updates":["message"]}` {
		t.Fatalf("getUpdates body = %s", body)
	}
	if detection.Chats == nil || len(detection.Chats) != 0 {
		t.Fatalf("chats = %#v, want an empty list", detection.Chats)
	}
}

// Feature: 首次設定的聊天偵測
//
//	Scenario: 只有真人能當傳送者；標題缺名稱時退回 username 與 chat id
//	  Given 群組最新一則是匿名管理員、較早一則是真人；另一群只有 bot；兩個私訊分別只有 username、什麼名稱都沒有
//	  When 偵測
//	  Then 第一個群組的傳送者是那位真人，第二個沒有傳送者，私訊標題依序為 username 與 chat id
func Test_ChatDetector_DetectChats_PicksOnlyPeopleAsSenders(t *testing.T) {
	api := newDetectAPI(t, map[string]apiAnswer{
		"getMe": okGetMe,
		"getUpdates": okUpdates(
			`{"update_id":1,"message":{"message_id":1,"date":100,"chat":{"id":-1,"type":"group","title":"A"},"from":{"id":7,"first_name":"Real"}}}`,
			`{"update_id":2,"message":{"message_id":2,"date":200,"chat":{"id":-1,"type":"group","title":"A"},"sender_chat":{"id":-1,"type":"group"},"from":{"id":1087968824,"is_bot":false,"first_name":"Group"}}}`,
			`{"update_id":3,"message":{"message_id":3,"date":150,"chat":{"id":-2,"type":"group","title":" "},"from":{"id":8,"is_bot":true,"first_name":"Robot"}}}`,
			`{"update_id":4,"message":{"message_id":4,"date":120,"chat":{"id":5,"type":"private","username":"handle"}}}`,
			`{"update_id":5,"message":{"message_id":5,"date":110,"chat":{"id":6,"type":"private"}}}`,
			`{"update_id":6}`,
		),
	})

	detection, err := detect(t, api)

	real := int64(7)
	want := []settingsdomain.SeenChat{
		{ChatID: -1, Kind: settingsdomain.SeenChatGroup, Title: "A", FromID: &real, FromName: "Real", LastAt: time.Unix(200, 0)},
		{ChatID: -2, Kind: settingsdomain.SeenChatGroup, Title: "-2", LastAt: time.Unix(150, 0)},
		{ChatID: 5, Kind: settingsdomain.SeenChatPrivate, Title: "handle", LastAt: time.Unix(120, 0)},
		{ChatID: 6, Kind: settingsdomain.SeenChatPrivate, Title: "6", LastAt: time.Unix(110, 0)},
	}
	if err != nil || !reflect.DeepEqual(detection.Chats, want) {
		t.Fatalf("err %v chats %+v", err, detection.Chats)
	}
}

// Feature: 首次設定的聊天偵測
//
//	Scenario: Telegram 的失敗分成 token 無效、webhook 與連不到
//	  Given getMe 回 401 或 404、getUpdates 回 409（HTTP 狀態或 error_code）、伺服器回 500、回應不是 JSON
//	  When 偵測
//	  Then 得到對應的錯誤，錯誤文字不含 token
func Test_ChatDetector_DetectChats_ClassifiesTelegramFailures(t *testing.T) {
	unauthorized := apiAnswer{status: http.StatusUnauthorized, body: `{"ok":false,"error_code":401,"description":"Unauthorized"}`}
	tests := []struct {
		name    string
		answers map[string]apiAnswer
		want    error
	}{
		{name: "getMe 401", answers: map[string]apiAnswer{"getMe": unauthorized}, want: settingsdomain.ErrBotTokenRejected},
		{name: "getMe 404", answers: map[string]apiAnswer{"getMe": {status: http.StatusNotFound, body: `{"ok":false,"error_code":404,"description":"Not Found"}`}}, want: settingsdomain.ErrBotTokenRejected},
		{name: "getUpdates 409", answers: map[string]apiAnswer{"getMe": okGetMe, "getUpdates": {status: http.StatusConflict, body: `{"ok":false,"error_code":409,"description":"Conflict: webhook is active"}`}}, want: settingsdomain.ErrBotWebhookActive},
		{name: "getUpdates error_code 409", answers: map[string]apiAnswer{"getMe": okGetMe, "getUpdates": {status: http.StatusOK, body: `{"ok":false,"error_code":409,"description":"Conflict"}`}}, want: settingsdomain.ErrBotWebhookActive},
		{name: "getMe 500", answers: map[string]apiAnswer{"getMe": {status: http.StatusInternalServerError, body: `{"ok":false,"error_code":500,"description":"` + detectToken + `"}`}}, want: settingsdomain.ErrTelegramUnreachable},
		{name: "getUpdates not JSON", answers: map[string]apiAnswer{"getMe": okGetMe, "getUpdates": {status: http.StatusBadGateway, body: `<html>`}}, want: settingsdomain.ErrTelegramUnreachable},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			_, err := detect(t, newDetectAPI(t, testCase.answers))

			if !errors.Is(err, testCase.want) {
				t.Fatalf("err = %v, want %v", err, testCase.want)
			}
			if strings.Contains(err.Error(), detectToken) {
				t.Fatalf("token in error: %v", err)
			}
		})
	}
}

// Feature: 首次設定的聊天偵測
//
//	Scenario: Telegram 沒回應時在逾時後放棄
//	  Given 一直不回應的 Bot API 與 50ms 的逾時
//	  When 偵測
//	  Then 得到「連不到」，原因是 deadline exceeded，錯誤文字不含 token
func Test_ChatDetector_DetectChats_TimesOut(t *testing.T) {
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-release }))
	t.Cleanup(server.Close)
	t.Cleanup(func() { close(release) })
	guard, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	_, err := telegram.NewChatDetector(server.URL, 50*time.Millisecond).DetectChats(guard, detectToken)

	if !errors.Is(err, settingsdomain.ErrTelegramUnreachable) || !errors.Is(err, context.DeadlineExceeded) || guard.Err() != nil {
		t.Fatalf("err = %v, guard = %v", err, guard.Err())
	}
	if strings.Contains(err.Error(), detectToken) {
		t.Fatalf("token in error: %v", err)
	}
}

// Feature: Telegram 長輪詢
//
//	Scenario: polling 明確要求 message 與 callback_query
//	  Given Telegram 沿用上一次 getUpdates 設定的 allowed_updates
//	  When 呼叫 GetUpdates
//	  Then 請求帶 allowed_updates message 與 callback_query
func Test_Client_GetUpdates_AsksForMessagesAndButtonPresses(t *testing.T) {
	api := newDetectAPI(t, map[string]apiAnswer{"getUpdates": okUpdates()})

	_, err := telegram.NewClient(api.server.URL, detectToken).GetUpdates(context.Background(), 7, 0)

	if body := api.bodies["getUpdates"]; err != nil || body != `{"offset":7,"timeout":0,"allowed_updates":["message","callback_query"]}` {
		t.Fatalf("err %v body %s", err, body)
	}
}
