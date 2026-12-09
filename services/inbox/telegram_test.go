package inbox_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	domain "telebrain/domain/inbox"
	settingsdomain "telebrain/domain/settings"
	"telebrain/services/inbox"
	"telebrain/services/telegram"
)

type adderFake struct {
	reference string
	err       error
	calls     []inbox.Press
}

func (fake *adderFake) HandleByKey(_ context.Context, chatID int64, threadKey string, messageID int64) (string, error) {
	fake.calls = append(fake.calls, inbox.Press{Action: "add", ChatID: chatID, ThreadKey: threadKey, MessageID: messageID})
	return fake.reference, fake.err
}

type dismisserFake struct {
	err   error
	calls []inbox.Press
}

func (fake *dismisserFake) HandleByKey(_ context.Context, chatID int64, threadKey string, messageID int64) error {
	fake.calls = append(fake.calls, inbox.Press{Action: "dismiss", ChatID: chatID, ThreadKey: threadKey, MessageID: messageID})
	return fake.err
}

type botFake struct {
	answers   []string
	alerts    []bool
	keyboards []telegram.InlineKeyboardMarkup
}

func (fake *botFake) AnswerCallbackQuery(_ context.Context, _ string, text string, alert bool) error {
	fake.answers, fake.alerts = append(fake.answers, text), append(fake.alerts, alert)
	return nil
}

func (fake *botFake) EditReplyMarkup(_ context.Context, _ int64, _ int64, keyboard telegram.InlineKeyboardMarkup) error {
	fake.keyboards = append(fake.keyboards, keyboard)
	return nil
}

func pressQuery(data string, user int64) telegram.CallbackQuery {
	keyboard := telegram.InlineKeyboardMarkup{InlineKeyboard: [][]telegram.InlineKeyboardButton{
		{{Text: "進 todo", CallbackData: "inbox:add:-100777:42:9001"}, {Text: "略過", CallbackData: "inbox:dismiss:-100777:42:9001"}},
		{{Text: "進 todo", CallbackData: "inbox:add:-100777:_:9002"}, {Text: "略過", CallbackData: "inbox:dismiss:-100777:_:9002"}},
	}}
	return telegram.CallbackQuery{ID: "cb", From: telegram.User{ID: user}, Data: data, Message: &telegram.Message{MessageID: 77, Chat: telegram.Chat{ID: -100777}, ReplyMarkup: &keyboard}}
}

var buttonAllowlist = telegram.NewAllowlist(settingsdomain.ChatConfig{Allowed: map[int64]settingsdomain.ChatAccess{-100777: {UserIDs: []int64{42}}}})

// Feature: 確認清單按鈕
//
//	Scenario: callback_data 的格式與解析：inbox:<動作>:<chat>:<thread 或 _>:<message>（go-inbox-candidates: Digest and inbox API parity）
//	  Given 各種 callback_data
//	  When 解析
//	  Then 合法的解出動作、chat、thread key（_ 為空字串）與 message；格式不對或不是 inbox 的回 false；組出的資料與 Rust 相同
func Test_ButtonData_RoundTrip(t *testing.T) {
	tests := []struct {
		data string
		want inbox.Press
		ok   bool
	}{
		{data: "inbox:add:-100777:42:9001", want: inbox.Press{Action: "add", ChatID: -100777, ThreadKey: "42", MessageID: 9001}, ok: true},
		{data: "inbox:dismiss:111:_:1", want: inbox.Press{Action: "dismiss", ChatID: 111, MessageID: 1}, ok: true},
		{data: "inbox:done:111:_:1", want: inbox.Press{Action: "done", ChatID: 111, MessageID: 1}, ok: true},
		{data: "inbox:other:111:_:1"},
		{data: "inbox:add:x:_:1"},
		{data: "inbox:add:111:_"},
		{data: "advice:add:63"},
		{data: "a1b2c3d4e5f6:yes"},
	}
	for _, testCase := range tests {
		got, ok := inbox.ParseButtonData(testCase.data)
		if ok != testCase.ok || (ok && got != testCase.want) {
			t.Errorf("ParseButtonData(%q) = %+v, %v; want %+v, %v", testCase.data, got, ok, testCase.want, testCase.ok)
		}
	}
	if inbox.ButtonData("add", -100777, "42", 9001) != "inbox:add:-100777:42:9001" || inbox.ButtonData("dismiss", 111, inbox.ThreadKeyOf(nil), 1) != "inbox:dismiss:111:_:1" {
		t.Fatal("ButtonData")
	}
}

// Feature: 確認清單按鈕
//
//	Scenario: 按鈕結果的回答與鍵盤標記與 Rust 一致（go-inbox-candidates: Digest and inbox API parity）
//	  Given 被允許的使用者按下進 todo／略過，結果為成功、已處理、處理中、找不到、失敗
//	  When 處理按鈕
//	  Then 回答依序為「已加入待辦 T-12」「已略過」「這則已處理過」「處理中」「找不到這則訊息」「加入待辦失敗，請到控制台查看」（最後一個是彈窗，不洩漏原因）；成功／略過／已處理會把該列換成單顆 inbox:done 狀態按鈕，其餘不動鍵盤
func Test_Buttons_AnswerAndMarkTheKeyboard(t *testing.T) {
	tests := []struct {
		name      string
		data      string
		add       *adderFake
		dismiss   *dismisserFake
		answer    string
		alert     bool
		wantLabel string
	}{
		{name: "added", data: "inbox:add:-100777:42:9001", add: &adderFake{reference: "12"}, dismiss: &dismisserFake{}, answer: "已加入待辦 T-12", wantLabel: "✅ 已加入待辦 T-12"},
		{name: "added with a link as reference", data: "inbox:add:-100777:42:9001", add: &adderFake{reference: "https://example.test/1"}, dismiss: &dismisserFake{}, answer: "已加入待辦 https://example.test/1", wantLabel: "✅ 已加入待辦 https://example.test/1"},
		{name: "dismissed", data: "inbox:dismiss:-100777:42:9001", add: &adderFake{}, dismiss: &dismisserFake{}, answer: "已略過", wantLabel: "⏭ 已略過"},
		{name: "already processed", data: "inbox:add:-100777:42:9001", add: &adderFake{err: domain.ErrAlreadyProcessed}, dismiss: &dismisserFake{}, answer: "這則已處理過", wantLabel: "✔ 已處理過"},
		{name: "processing keeps the keyboard", data: "inbox:dismiss:-100777:42:9001", add: &adderFake{}, dismiss: &dismisserFake{err: domain.ErrProcessing}, answer: "處理中"},
		{name: "not found keeps the keyboard", data: "inbox:add:-100777:42:9001", add: &adderFake{err: domain.ErrCandidateNotFound}, dismiss: &dismisserFake{}, answer: "找不到這則訊息"},
		{name: "failure is a pop-up without the reason", data: "inbox:add:-100777:42:9001", add: &adderFake{err: errors.New("notion token secret-db-url")}, dismiss: &dismisserFake{}, answer: "加入待辦失敗，請到控制台查看", alert: true},
		{name: "a done button only answers", data: "inbox:done:-100777:42:9001", add: &adderFake{}, dismiss: &dismisserFake{}, answer: "這則已處理過"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			bot := &botFake{}
			buttons := &inbox.Buttons{Add: testCase.add, Dismiss: testCase.dismiss}

			buttons.Handle(t.Context(), bot, buttonAllowlist, pressQuery(testCase.data, 42))

			if len(bot.answers) != 1 || bot.answers[0] != testCase.answer || bot.alerts[0] != testCase.alert {
				t.Fatalf("answers %q alerts %v", bot.answers, bot.alerts)
			}
			if testCase.wantLabel == "" {
				if len(bot.keyboards) != 0 {
					t.Fatalf("the keyboard was edited: %+v", bot.keyboards)
				}
				return
			}
			if len(bot.keyboards) != 1 || len(bot.keyboards[0].InlineKeyboard) != 2 || len(bot.keyboards[0].InlineKeyboard[0]) != 1 ||
				bot.keyboards[0].InlineKeyboard[0][0].Text != testCase.wantLabel || bot.keyboards[0].InlineKeyboard[0][0].CallbackData != "inbox:done:-100777:42:9001" ||
				bot.keyboards[0].InlineKeyboard[1][0].CallbackData != "inbox:add:-100777:_:9002" {
				t.Fatalf("keyboard %+v", bot.keyboards)
			}
		})
	}
}

// Feature: 確認清單按鈕
//
//	Scenario: 不在允許名單的人按按鈕被拒絕，不執行動作；不是 inbox 的按鈕只回覆不做事；長回答被截到 200 字（go-inbox-candidates: Digest and inbox API parity）
//	  Given 聊天 -100777 只允許使用者 42
//	  When 使用者 43 按進 todo；使用者 42 按不是 inbox 的按鈕；沒有所在訊息的按壓
//	  Then 前者與沒有訊息者回「你沒有權限操作這個按鈕」且 Add 沒被呼叫；不是 inbox 的按鈕空白回覆
func Test_Buttons_RefuseStrangersAndForeignButtons(t *testing.T) {
	add, dismiss := &adderFake{reference: "1"}, &dismisserFake{}
	buttons := &inbox.Buttons{Add: add, Dismiss: dismiss}
	bot := &botFake{}

	buttons.Handle(t.Context(), bot, buttonAllowlist, pressQuery("inbox:add:-100777:42:9001", 43))
	buttons.Handle(t.Context(), bot, buttonAllowlist, pressQuery("a1b2c3d4e5f6:yes", 42))
	buttons.Handle(t.Context(), bot, buttonAllowlist, telegram.CallbackQuery{ID: "x", From: telegram.User{ID: 42}, Data: "inbox:add:-100777:42:9001"})

	if len(add.calls) != 0 || len(dismiss.calls) != 0 || len(bot.answers) != 3 || bot.answers[0] != "你沒有權限操作這個按鈕" || bot.answers[1] != "" || bot.answers[2] != "你沒有權限操作這個按鈕" {
		t.Fatalf("answers %q, add calls %d", bot.answers, len(add.calls))
	}
}

// Feature: 確認清單按鈕
//
//	Scenario: 按下的鍵會以訊息中的 chat、thread 與 message id 對應到候選；超過 200 字的回答被截斷（go-inbox-candidates: Digest and inbox API parity）
//	  Given 進 todo 的 callback_data 與一個很長的 ref
//	  When 處理按鈕
//	  Then Add 收到 chat -100777、thread 42、message 9001；回答不超過 200 字且以 … 結尾
func Test_Buttons_PassTheKeyAndCutLongAnswers(t *testing.T) {
	add := &adderFake{reference: strings.Repeat("長", 300)}
	bot := &botFake{}

	(&inbox.Buttons{Add: add, Dismiss: &dismisserFake{}}).Handle(t.Context(), bot, buttonAllowlist, pressQuery("inbox:add:-100777:42:9001", 42))

	if len(add.calls) != 1 || add.calls[0] != (inbox.Press{Action: "add", ChatID: -100777, ThreadKey: "42", MessageID: 9001}) {
		t.Fatalf("calls %+v", add.calls)
	}
	if len([]rune(bot.answers[0])) != 200 || !strings.HasSuffix(bot.answers[0], "…") {
		t.Fatalf("answer length %d", len([]rune(bot.answers[0])))
	}
}
