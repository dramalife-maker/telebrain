package setup_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	settingsquery "telebrain/application/settings/query"
	"telebrain/controllers/handler"
	"telebrain/controllers/middleware"
	setupctrl "telebrain/controllers/setup"
	runtimedomain "telebrain/domain/runtime"
	settingsdomain "telebrain/domain/settings"
	"telebrain/entity"
	"telebrain/services/telegram"

	"github.com/gofiber/fiber/v3"
)

const detectBotToken = "123456789:AAExampleTokenForDetection_x"

type setupMode entity.Mode

func (mode setupMode) Snapshot() runtimedomain.Snapshot {
	return runtimedomain.Snapshot{Mode: entity.Mode(mode)}
}

type noSettings struct{ loadErr error }

func (repository noSettings) Load(context.Context) (settingsdomain.LoadResult, error) {
	return settingsdomain.LoadResult{}, repository.loadErr
}

func (noSettings) Save(context.Context, settingsdomain.Config) error { return nil }

type detectorStub struct {
	detection settingsdomain.ChatDetection
	err       error
}

func (stub detectorStub) DetectChats(context.Context, string) (settingsdomain.ChatDetection, error) {
	return stub.detection, stub.err
}

// postDetect sends body to the detect route and returns the status, the response body and the log written meanwhile.
func postDetect(t *testing.T, mode entity.Mode, repository settingsdomain.Repository, detector settingsdomain.ChatDetector, body string) (int, string, string) {
	t.Helper()
	var logged bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logged, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(previous) })

	controller := setupctrl.NewController(nil, nil, settingsquery.NewListSetupChats(repository, setupMode(mode), detector), nil, nil, nil, nil)
	app := fiber.New(fiber.Config{ErrorHandler: middleware.ErrorHandler})
	app.Post("/settings/api/setup/detect", handler.BodyHandler(controller.Detect))
	request := httptest.NewRequest(http.MethodPost, "/settings/api/setup/detect", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	response, err := app.Test(request, fiber.TestConfig{Timeout: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	content, _ := io.ReadAll(response.Body)
	return response.StatusCode, string(content), logged.String()
}

// Feature: 聊天偵測 API
//
//	Scenario: 回傳 bot username 與聊天，時間為台灣時間（settings-web-ui: Setup chat detection endpoint）
//	  Given 偵測到一個私訊與一個沒有真人傳送者的群組
//	  When POST detect
//	  Then 200，每筆含 chat_id、kind、title、from_id、from_name、last_at；沒有傳送者時 from_id 為 null
func Test_Controller_Detect_ReturnsChats(t *testing.T) {
	sender := int64(10000001)
	detector := detectorStub{detection: settingsdomain.ChatDetection{BotUsername: "my_bot", Chats: []settingsdomain.SeenChat{
		{ChatID: 10000001, Kind: settingsdomain.SeenChatPrivate, Title: "Power", FromID: &sender, FromName: "Power", LastAt: time.Date(2026, 11, 8, 5, 2, 0, 0, time.UTC)},
		{ChatID: -100200300, Kind: settingsdomain.SeenChatSupergroup, Title: "家", LastAt: time.Date(2026, 11, 8, 5, 1, 0, 0, time.UTC)},
	}}}

	status, body, _ := postDetect(t, entity.ModeSetup, noSettings{}, detector, `{"token":"`+detectBotToken+`"}`)

	want := `{"ok":true,"bot":{"username":"my_bot"},"chats":[` +
		`{"chat_id":10000001,"kind":"private","title":"Power","from_id":10000001,"from_name":"Power","last_at":"2026-11-08T13:02:00+08:00"},` +
		`{"chat_id":-100200300,"kind":"supergroup","title":"家","from_id":null,"from_name":"","last_at":"2026-11-08T13:01:00+08:00"}]}`
	if status != http.StatusOK || body != want {
		t.Fatalf("status %d body %s", status, body)
	}
}

// Feature: 聊天偵測 API
//
//	Scenario: 沒有訊息時回空清單
//	  Given bot 沒看過任何訊息
//	  When POST detect
//	  Then 200，chats 為空陣列
func Test_Controller_Detect_ReturnsEmptyList(t *testing.T) {
	status, body, _ := postDetect(t, entity.ModeSetup, noSettings{}, detectorStub{detection: settingsdomain.ChatDetection{BotUsername: "my_bot"}}, `{"token":"`+detectBotToken+`"}`)

	if status != http.StatusOK || body != `{"ok":true,"bot":{"username":"my_bot"},"chats":[]}` {
		t.Fatalf("status %d body %s", status, body)
	}
}

// Feature: 聊天偵測 API
//
//	Scenario: 失敗以狀態碼與 error 訊息回應
//	  Given 執行模式、token 格式錯誤、Telegram 拒絕 token、webhook、連不到
//	  When POST detect
//	  Then 依序回 409、400、400、400、502 與對應訊息，body 為 {ok:false,error}
func Test_Controller_Detect_MapsFailures(t *testing.T) {
	wrapped := func(kind error) error { return fmt.Errorf("%w: %w", kind, errors.New("getMe: boom")) }
	tests := []struct {
		name       string
		mode       entity.Mode
		token      string
		err        error
		wantStatus int
		wantError  string
	}{
		{name: "running", mode: entity.ModeRunning, token: detectBotToken, wantStatus: http.StatusConflict, wantError: "bot 正在執行，偵測只在首次設定時可用"},
		{name: "format", mode: entity.ModeSetup, token: "abc", wantStatus: http.StatusBadRequest, wantError: "Bot token 格式不正確"},
		{name: "rejected", mode: entity.ModeSetup, token: detectBotToken, err: wrapped(settingsdomain.ErrBotTokenRejected), wantStatus: http.StatusBadRequest, wantError: "Bot token 無效，請到 @BotFather 確認"},
		{name: "webhook", mode: entity.ModeSetup, token: detectBotToken, err: wrapped(settingsdomain.ErrBotWebhookActive), wantStatus: http.StatusBadRequest, wantError: "這個 bot 設定了 webhook，請先移除 webhook 再偵測"},
		{name: "unreachable", mode: entity.ModeSetup, token: detectBotToken, err: wrapped(settingsdomain.ErrTelegramUnreachable), wantStatus: http.StatusBadGateway, wantError: "連不到 Telegram，請檢查網路後再試"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			status, body, _ := postDetect(t, testCase.mode, noSettings{}, detectorStub{err: testCase.err}, `{"token":"`+testCase.token+`"}`)

			if status != testCase.wantStatus || body != `{"ok":false,"error":"`+testCase.wantError+`"}` {
				t.Fatalf("status %d body %s", status, body)
			}
		})
	}
}

// Feature: 聊天偵測 API
//
//	Scenario: 讀不到已存的 token 是伺服器錯誤
//	  Given 讀取設定失敗
//	  When 以遮罩值偵測
//	  Then 500
func Test_Controller_Detect_ReportsUnreadableSettings(t *testing.T) {
	status, _, _ := postDetect(t, entity.ModeSetup, noSettings{loadErr: errors.New("disk")}, detectorStub{}, `{"token":"`+settingsdomain.SecretMask+`"}`)

	if status != http.StatusInternalServerError {
		t.Fatalf("status %d", status)
	}
}

// Feature: 聊天偵測 API
//
//	Scenario: token 不出現在回應與 log（settings-web-ui: Setup chat detection endpoint）
//	  Given 把網址或 token 回吐在錯誤說明裡的 Bot API，以及連不上的 Bot API
//	  When 偵測失敗
//	  Then 有寫 log，回應與 log 都不含 token
func Test_Controller_Detect_KeepsTheTokenOutOfResponseAndLog(t *testing.T) {
	echo := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.WriteHeader(http.StatusInternalServerError)
		_, _ = writer.Write([]byte(`{"ok":false,"error_code":500,"description":"failed ` + request.URL.Path + `"}`))
	}))
	t.Cleanup(echo.Close)
	closed := httptest.NewServer(http.NotFoundHandler())
	closed.Close()

	for name, baseURL := range map[string]string{"echoing": echo.URL, "unreachable": closed.URL} {
		t.Run(name, func(t *testing.T) {
			status, body, logged := postDetect(t, entity.ModeSetup, noSettings{}, telegram.NewChatDetector(baseURL, time.Second), `{"token":"`+detectBotToken+`"}`)

			if status != http.StatusBadGateway || !strings.Contains(logged, "getMe") {
				t.Fatalf("status %d log %q", status, logged)
			}
			if strings.Contains(body, detectBotToken) || strings.Contains(logged, detectBotToken) {
				t.Fatalf("token leaked: body %s log %s", body, logged)
			}
		})
	}
}
