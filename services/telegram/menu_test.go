package telegram_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"telebrain/services/telegram"
)

// Feature: Telegram 選單按鈕
//
//	Scenario: setChatMenuButton 帶 web_app 按鈕或預設按鈕；失敗回錯誤且不含 token
//	  Given 記錄請求的 Bot API
//	  When 設 web_app 按鈕、設預設按鈕、Bot API 拒絕
//	  Then 請求路徑是 /bot<token>/setChatMenuButton，本文是對應的 JSON；拒絕時回錯誤
func Test_Client_SetChatMenuButton(t *testing.T) {
	var paths, bodies []string
	answer := `{"ok":true,"result":true}`
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		content, _ := io.ReadAll(request.Body)
		paths, bodies = append(paths, request.URL.Path), append(bodies, string(content))
		_, _ = writer.Write([]byte(answer))
	}))
	t.Cleanup(server.Close)
	client := telegram.NewClient(server.URL, "123456:SECRET-TOKEN")

	webAppErr := client.SetChatMenuButton(context.Background(), 42, telegram.WebAppMenuButton("telebrain", "https://tb.example.com"))
	defaultErr := client.SetChatMenuButton(context.Background(), 42, telegram.DefaultMenuButton())
	answer = `{"ok":false,"error_code":400,"description":"Bad Request: chat not found"}`
	refusedErr := client.SetChatMenuButton(context.Background(), 42, telegram.DefaultMenuButton())

	if webAppErr != nil || defaultErr != nil || refusedErr == nil {
		t.Fatalf("errors %v %v %v", webAppErr, defaultErr, refusedErr)
	}
	if paths[0] != "/bot123456:SECRET-TOKEN/setChatMenuButton" {
		t.Fatalf("path %q", paths[0])
	}
	if want := `{"chat_id":42,"menu_button":{"type":"web_app","text":"telebrain","web_app":{"url":"https://tb.example.com"}}}`; bodies[0] != want {
		t.Fatalf("web app body %s, want %s", bodies[0], want)
	}
	if want := `{"chat_id":42,"menu_button":{"type":"default"}}`; bodies[1] != want {
		t.Fatalf("default body %s, want %s", bodies[1], want)
	}
}
