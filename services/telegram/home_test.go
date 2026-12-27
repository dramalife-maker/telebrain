package telegram_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"telebrain/domain/chat"
	"telebrain/domain/hometopic"
	settingsdomain "telebrain/domain/settings"
	"telebrain/services/telegram"
)

// Feature: Bot API 的主題
//
//	Scenario: 建立主題帶聊天與名稱，回傳編號；沒有編號的回答是錯誤；不響的訊息帶 disable_notification
//	  Given 會回編號 310 的 Bot API
//	  When 建立「工作室回報」、送一則不響的訊息，再遇到沒有編號的回答
//	  Then 請求欄位都對；第二次建立回錯
//
// spectra-scenario: telegram-home-topics / First start creates five topics
func Test_Client_CreateTopicAndSendSilently(t *testing.T) {
	api := newInlineAPI(t, map[string]string{
		"createForumTopic": `{"ok":true,"result":{"message_thread_id":310,"name":"工作室回報"}}`, "sendMessage": `{"ok":true,"result":{"message_id":77}}`,
	})
	client := telegram.NewClient(api.server.URL, "token")

	thread, createErr := client.CreateTopic(t.Context(), 1001, "工作室回報")
	message, sendErr := client.SendSilently(t.Context(), 1001, &thread, "開場")
	api.result["createForumTopic"] = `{"ok":true,"result":{}}`
	_, missingErr := client.CreateTopic(t.Context(), 1001, "收件匣")

	created, sent := api.calls("createForumTopic")[0], api.calls("sendMessage")[0]
	if createErr != nil || thread != 310 || created["chat_id"] != float64(1001) || created["name"] != "工作室回報" {
		t.Fatalf("create %v %d %v", createErr, thread, created)
	}
	if sendErr != nil || message != 77 || sent["message_thread_id"] != float64(310) || sent["disable_notification"] != true || sent["text"] != "開場" {
		t.Fatalf("send %v %d %v", sendErr, message, sent)
	}
	if missingErr == nil {
		t.Fatal("an answer without a thread id is not an error")
	}
}

// Feature: 分辨主題錯誤
//
//	Scenario: 只有 HTTP 400 加四種說明算主題的問題；限流、伺服器錯誤、其他 400、連不上都不算
//	  Given 各種 Bot API 回答
//	  When 送一則訊息並問 IsTopicError
//	  Then 只有四種說明的 400 是
//
// spectra-scenario: telegram-home-topics / Network error keeps the topic
// spectra-scenario: telegram-home-topics / Owner deleted a topic
func Test_IsTopicError(t *testing.T) {
	for _, testCase := range []struct {
		code        int
		description string
		want        bool
	}{
		{400, "Bad Request: message thread not found", true},
		{400, "Bad Request: TOPIC_DELETED", true},
		{400, "Bad Request: TOPIC_CLOSED", true},
		{400, "Bad Request: TOPIC_ID_INVALID", true},
		{400, "Bad Request: can't parse entities", false},
		{400, "Bad Request: chat not found", false},
		{429, "Too Many Requests: message thread not found", false},
		{500, "Internal Server Error: TOPIC_CLOSED", false},
	} {
		encoded, _ := json.Marshal(map[string]any{"ok": false, "error_code": testCase.code, "description": testCase.description})
		api := newInlineAPI(t, map[string]string{"sendMessage": string(encoded)})
		err := telegram.NewClient(api.server.URL, "token").SendMessage(t.Context(), 1001, nil, "x")
		if got := telegram.IsTopicError(err); err == nil || got != testCase.want {
			t.Errorf("%d %s: %v, want %v", testCase.code, testCase.description, got, testCase.want)
		}
	}
	unreachable := telegram.NewClient("http://127.0.0.1:1", "token").SendMessage(t.Context(), 1001, nil, "x")
	if telegram.IsTopicError(unreachable) || telegram.IsTopicError(nil) || telegram.IsTopicError(errors.New("message thread not found")) {
		t.Error("an error that is not an answer of Telegram counts as a topic error")
	}
}

// splitHome is a home chat 1001 whose topic 312 is the studio topic and 310 a former coordinator topic.
type splitHome struct{ home *string }

func (splitHome) Route(_ context.Context, _ int64, threadID *int64, send func(telegram.Destination) (int64, error)) (int64, error) {
	return send(telegram.Destination{ThreadID: threadID})
}

func (splitHome) Written(chatID int64, threadID *string) (hometopic.Kind, bool) {
	kinds := map[string]hometopic.Kind{"": hometopic.Main, "310": hometopic.Coordinator, "312": hometopic.Studio}
	thread := ""
	if threadID != nil {
		thread = *threadID
	}
	kind, isHome := kinds[thread]
	return kind, isHome && chatID == 1001
}

func (split splitHome) HomeThread() *string { return split.home }

// Feature: 主場主題收訊
//
//	Scenario: 主聊天與主場主題打的字都收，話題名單沒列也收，並換成主對話的 thread；名單外的人不收；自己開的話題照名單
//	  Given 私聊 1001 只允許話題 88，home_thread_id 沒設或是 42
//	  When 使用者 7 在主聊天、312、舊的 310、88、99 各寫一則，使用者 8 在 312 寫一則
//	  Then 前三則收到，thread 是主對話的、記著寫在哪；88 照舊是自己的 thread；99 與使用者 8 不收
//
// spectra-scenario: telegram-home-topics / A topic the owner opened stays separate
// spectra-scenario: telegram-home-topics / Conversation survives the upgrade
// spectra-scenario: configurable-home-thread / Home topics are main-chat
func Test_Dispatcher_Handle_HomeTopicsAreTheMainConversation(t *testing.T) {
	configured := "42"
	for name, home := range map[string]*string{"no home thread": nil, "home thread 42": &configured} {
		t.Run(name, func(t *testing.T) {
			var delivered []chat.IncomingMessage
			allowlist := telegram.NewAllowlist(settingsdomain.ChatConfig{Allowed: map[int64]settingsdomain.ChatAccess{
				1001: {UserIDs: []int64{7}, ThreadIDs: []*int64{int64Pointer(88)}},
			}})
			dispatcher := telegram.NewDispatcher(allowlist, "contract_bot", func(message chat.IncomingMessage) { delivered = append(delivered, message) })
			dispatcher.SplitHome(splitHome{home: home})
			write := func(user, thread, text string) {
				field := ""
				if thread != "" {
					field = `"message_thread_id":` + thread + `,`
				}
				dispatcher.Handle(decodeUpdate(t, `{"update_id":1,"message":{"message_id":10,`+field+`"chat":{"id":1001,"type":"private"},"from":{"id":`+user+`},"text":"`+text+`"}}`))
			}

			write("7", "", "main")
			write("7", "312", "studio")
			write("7", "310", "former")
			write("7", "88", "own")
			write("7", "99", "not listed")
			write("8", "312", "stranger")

			if len(delivered) != 4 {
				t.Fatalf("delivered %+v", delivered)
			}
			for index, want := range []struct {
				text  string
				topic hometopic.Kind
			}{{"main", hometopic.Main}, {"studio", hometopic.Studio}, {"former", hometopic.Coordinator}} {
				if got := delivered[index]; got.Text != want.text || got.HomeTopic != want.topic || got.ThreadID != home {
					t.Errorf("message %d is %+v", index, got)
				}
			}
			if own := delivered[3]; own.Text != "own" || own.HomeTopic != "" || own.ThreadID == nil || *own.ThreadID != "88" {
				t.Errorf("the owner's topic: %+v", own)
			}
		})
	}
}
