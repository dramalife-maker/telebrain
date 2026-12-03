package telegram_test

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"telebrain/domain/chat"
	"telebrain/services/telegram"
)

// preflightAPI answers getChat and getChatMember with the given results.
func preflightAPI(t *testing.T, getChat, getChatMember string) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		_, _ = io.Copy(io.Discard, request.Body)
		switch {
		case strings.HasSuffix(request.URL.Path, "/getChat"):
			_, _ = io.WriteString(writer, getChat)
		case strings.HasSuffix(request.URL.Path, "/getChatMember"):
			_, _ = io.WriteString(writer, getChatMember)
		default:
			http.NotFound(writer, request)
		}
	}))
	t.Cleanup(server.Close)
	return server
}

// captureLog sends the default logger to a buffer until the test ends.
func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buffer bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buffer, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	return &buffer
}

// Feature: group_id 啟動預檢
//
//	Scenario: 讀群組與 bot 的成員資格後分類，並依結果記錄；forum 缺權限回錯誤，其餘不中止啟動（go-remaining-parity: Group id preflight and browser launch parity）
//	  Given 假 Bot API 回 forum 或一般群組或私訊，bot 是 creator、可管理話題的管理員、不能管理話題的管理員或一般成員
//	  When 對 group_id 預檢
//	  Then forum 的 creator 與可管理話題的管理員通過並記錄 topics can be managed；forum 的其他身分回錯誤；私訊開 topics 通過且不警告 has no manageable topics；私訊沒開 topics 與非 forum 群組通過並警告 has no manageable topics
func Test_Client_Preflight_Table(t *testing.T) {
	forum := `{"ok":true,"result":{"id":-1001,"type":"supergroup","is_forum":true}}`
	group := `{"ok":true,"result":{"id":-100,"type":"supergroup"}}`
	private := `{"ok":true,"result":{"id":555,"type":"private"}}`
	creator := `{"ok":true,"result":{"status":"creator"}}`
	manager := `{"ok":true,"result":{"status":"administrator","can_manage_topics":true}}`
	limited := `{"ok":true,"result":{"status":"administrator","can_manage_topics":false}}`
	member := `{"ok":true,"result":{"status":"member"}}`
	tests := []struct {
		name       string
		getChat    string
		member     string
		topics     bool
		chatID     int64
		want       chat.TopicsStatus
		wantErr    bool
		wantLog    string
		wantNoWarn bool
	}{
		{name: "forum creator", getChat: forum, member: creator, chatID: -1001, want: chat.TopicsReady, wantLog: "topics can be managed"},
		{name: "forum manager", getChat: forum, member: manager, chatID: -1001, want: chat.TopicsReady, wantLog: "topics can be managed"},
		{name: "forum administrator without manage topics", getChat: forum, member: limited, chatID: -1001, wantErr: true},
		{name: "forum member", getChat: forum, member: member, chatID: -1001, wantErr: true},
		{name: "non-forum group", getChat: group, member: creator, topics: true, chatID: -100, want: chat.TopicsUnavailable, wantLog: "has no manageable topics"},
		{name: "private chat with topics", getChat: private, member: member, topics: true, chatID: 555, want: chat.PrivateTopicsReady, wantLog: "topics mode is on", wantNoWarn: true},
		{name: "private chat without topics", getChat: private, member: member, chatID: 555, want: chat.TopicsUnavailable, wantLog: "has no manageable topics"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			logged := captureLog(t)
			server := preflightAPI(t, testCase.getChat, testCase.member)
			client := telegram.NewClient(server.URL, "123:TOKEN")

			got, err := client.Preflight(context.Background(), testCase.chatID, telegram.User{ID: 900001, HasTopicsEnabled: testCase.topics})

			if (err != nil) != testCase.wantErr || (err == nil && got != testCase.want) {
				t.Fatalf("status %v err %v, want %v (error %v)", got, err, testCase.want, testCase.wantErr)
			}
			text := logged.String()
			if testCase.wantLog != "" && !strings.Contains(text, testCase.wantLog) {
				t.Fatalf("log lacks %q:\n%s", testCase.wantLog, text)
			}
			if testCase.wantNoWarn && strings.Contains(text, "has no manageable topics") {
				t.Fatalf("log warns about topics:\n%s", text)
			}
		})
	}
}

// Feature: group_id 啟動預檢
//
//	Scenario: Bot API 讀不到群組時預檢回錯誤（go-remaining-parity: Group id preflight and browser launch parity）
//	  Given getChat 回 chat not found
//	  When 預檢
//	  Then 回錯誤
func Test_Client_Preflight_ChatLookupFails(t *testing.T) {
	server := preflightAPI(t, `{"ok":false,"error_code":400,"description":"Bad Request: chat not found"}`, `{"ok":true,"result":{"status":"creator"}}`)

	_, err := telegram.NewClient(server.URL, "123:TOKEN").Preflight(context.Background(), -1001, telegram.User{ID: 1})

	if err == nil || !strings.Contains(err.Error(), "chat not found") {
		t.Fatalf("err = %v", err)
	}
}
