package telegram_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	settingsdomain "telebrain/domain/settings"
	"telebrain/services/telegram"
)

// inlineAPI is a Bot API fake that keeps the raw JSON of every request.
type inlineAPI struct {
	server *httptest.Server
	mutex  sync.Mutex
	bodies map[string][]map[string]any
	result map[string]string
}

func newInlineAPI(t *testing.T, result map[string]string) *inlineAPI {
	t.Helper()
	api := &inlineAPI{bodies: map[string][]map[string]any{}, result: result}
	api.server = httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		content, _ := io.ReadAll(request.Body)
		var body map[string]any
		_ = json.Unmarshal(content, &body)
		method := request.URL.Path[strings.LastIndex(request.URL.Path, "/")+1:]
		api.mutex.Lock()
		api.bodies[method] = append(api.bodies[method], body)
		response := api.result[method]
		api.mutex.Unlock()
		if response == "" {
			response = `{"ok":true,"result":true}`
		}
		writer.Header().Set("Content-Type", "application/json")
		_, _ = writer.Write([]byte(response))
	}))
	t.Cleanup(api.server.Close)
	return api
}

func (api *inlineAPI) calls(method string) []map[string]any {
	api.mutex.Lock()
	defer api.mutex.Unlock()
	return append([]map[string]any(nil), api.bodies[method]...)
}

// Feature: 行內鍵盤與按鈕回呼
//
//	Scenario: 送出帶行內鍵盤的訊息並取得 message_id；回答 callback；編輯鍵盤時「內容未變」不算錯（go-inbox-candidates: Digest and inbox API parity）
//	  Given 會回 message_id 的 Bot API
//	  When 在 topic 內送出帶兩顆按鈕的訊息、回答 callback（附文字與 show_alert）、編輯鍵盤
//	  Then 請求帶 chat_id、message_thread_id、reply_markup.inline_keyboard 與 callback_data；回傳 message_id 為 77；answerCallbackQuery 帶 callback_query_id、text、show_alert；editMessageReplyMarkup 帶 chat_id、message_id 與新鍵盤；Bot API 回「message is not modified」時 EditReplyMarkup 不回錯
func Test_Client_InlineKeyboardCalls(t *testing.T) {
	api := newInlineAPI(t, map[string]string{"sendMessage": `{"ok":true,"result":{"message_id":77}}`})
	client := telegram.NewClient(api.server.URL, "token")
	thread := int64(5)
	keyboard := telegram.InlineKeyboardMarkup{InlineKeyboard: [][]telegram.InlineKeyboardButton{{{Text: "進 todo", CallbackData: "inbox:add:1:_:2"}, {Text: "略過", CallbackData: "inbox:dismiss:1:_:2"}}}}

	messageID, sendErr := client.SendInlineKeyboard(t.Context(), -100777, &thread, "Inbox 待確認", keyboard)
	answerErr := client.AnswerCallbackQuery(t.Context(), "cb-1", "已略過", true)
	editErr := client.EditReplyMarkup(t.Context(), -100777, 77, telegram.InlineKeyboardMarkup{InlineKeyboard: [][]telegram.InlineKeyboardButton{{{Text: "⏭ 已略過", CallbackData: "inbox:done:1:_:2"}}}})
	api.result["editMessageReplyMarkup"] = `{"ok":false,"error_code":400,"description":"Bad Request: message is not modified"}`
	unchangedErr := client.EditReplyMarkup(t.Context(), -100777, 77, keyboard)

	sent := api.calls("sendMessage")[0]
	markup, _ := sent["reply_markup"].(map[string]any)
	rows, _ := markup["inline_keyboard"].([]any)
	firstRow, _ := rows[0].([]any)
	firstButton, _ := firstRow[0].(map[string]any)
	answered := api.calls("answerCallbackQuery")[0]
	edited := api.calls("editMessageReplyMarkup")[0]
	if sendErr != nil || messageID != 77 || sent["chat_id"] != float64(-100777) || sent["message_thread_id"] != float64(5) || sent["text"] != "Inbox 待確認" || len(firstRow) != 2 || firstButton["callback_data"] != "inbox:add:1:_:2" || firstButton["text"] != "進 todo" {
		t.Fatalf("send: %v %d %v", sendErr, messageID, sent)
	}
	if answerErr != nil || answered["callback_query_id"] != "cb-1" || answered["text"] != "已略過" || answered["show_alert"] != true {
		t.Fatalf("answer: %v %v", answerErr, answered)
	}
	if editErr != nil || edited["chat_id"] != float64(-100777) || edited["message_id"] != float64(77) || edited["reply_markup"] == nil || unchangedErr != nil {
		t.Fatalf("edit: %v %v, unchanged %v", editErr, edited, unchangedErr)
	}
}

// Feature: 行內鍵盤與按鈕回呼
//
//	Scenario: getUpdates 的 callback_query 解碼出按鈕資料、按的人、所在訊息與鍵盤（go-inbox-candidates: Digest and inbox API parity）
//	  Given 一個含 callback_query 的 update
//	  When 解碼並交給 Dispatcher
//	  Then Dispatcher 的 callback 處理收到 data、from.id、message.chat.id、message.message_id 與目前的鍵盤；一般訊息不走 callback；沒有設定 callback 處理時 callback_query 被丟棄
func Test_Dispatcher_RoutesCallbackQueries(t *testing.T) {
	raw := `{"update_id":9,"callback_query":{"id":"cb-9","from":{"id":42},"data":"inbox:add:-100777:42:9001","message":{"message_id":77,"chat":{"id":-100777,"type":"supergroup"},"reply_markup":{"inline_keyboard":[[{"text":"進 todo","callback_data":"inbox:add:-100777:42:9001"}]]}}}}`
	var update telegram.Update
	if err := json.Unmarshal([]byte(raw), &update); err != nil {
		t.Fatal(err)
	}
	var got []telegram.CallbackQuery
	withHandler := telegram.NewDispatcher(telegram.NewAllowlist(settingsdomain.ChatConfig{}), "bot", nil)
	withHandler.OnCallback(func(query telegram.CallbackQuery) { got = append(got, query) })
	withoutHandler := telegram.NewDispatcher(telegram.NewAllowlist(settingsdomain.ChatConfig{}), "bot", nil)

	withHandler.Handle(update)
	withoutHandler.Handle(update)

	if len(got) != 1 || got[0].ID != "cb-9" || got[0].Data != "inbox:add:-100777:42:9001" || got[0].From.ID != 42 || got[0].Message == nil || got[0].Message.Chat.ID != -100777 || got[0].Message.MessageID != 77 ||
		got[0].Message.ReplyMarkup == nil || got[0].Message.ReplyMarkup.InlineKeyboard[0][0].CallbackData != "inbox:add:-100777:42:9001" {
		t.Fatalf("callbacks %+v", got)
	}
}

// Feature: 行內鍵盤與按鈕回呼
//
//	Scenario: 按按鈕的人只要在該聊天的允許使用者名單內，不看 topic 限制（go-inbox-candidates: Digest and inbox API parity）
//	  Given 聊天 -100777 允許使用者 42，且限制在 topic 7
//	  When 檢查不同的人與聊天
//	  Then 42 在 -100777 可以，43 不行，42 在其他聊天不行
func Test_Allowlist_AdmitPresser(t *testing.T) {
	allowlist := telegram.NewAllowlist(settingsdomain.ChatConfig{Allowed: map[int64]settingsdomain.ChatAccess{-100777: {UserIDs: []int64{42}, ThreadIDs: []*int64{ptr(7)}}}})

	if !allowlist.AdmitPresser(-100777, 42) || allowlist.AdmitPresser(-100777, 43) || allowlist.AdmitPresser(-100888, 42) {
		t.Fatal("presser admission")
	}
}

func ptr(value int64) *int64 { return &value }

// Feature: 行內鍵盤與按鈕回呼
//
//	Scenario: 編輯帶鍵盤的訊息與回覆某則訊息；編輯結果「內容未變」不算錯（go-inbox-advice: Telegram add-to-todo from the Advice notice）
//	  Given 會回 message_id 的 Bot API
//	  When 編輯訊息文字與鍵盤（含清空鍵盤）、在 topic 內回覆訊息 9
//	  Then editMessageText 帶 chat_id、message_id、text 與 reply_markup；清空時 inline_keyboard 為空陣列；sendMessage 帶 reply_parameters.message_id=9 與 message_thread_id，回傳 message_id；Bot API 回「message is not modified」時 EditMessageText 不回錯
func Test_Client_EditMessageTextAndReply(t *testing.T) {
	api := newInlineAPI(t, map[string]string{"sendMessage": `{"ok":true,"result":{"message_id":78}}`})
	client := telegram.NewClient(api.server.URL, "token")
	thread := int64(5)
	keyboard := telegram.InlineKeyboardMarkup{InlineKeyboard: [][]telegram.InlineKeyboardButton{{{Text: "加入待辦", CallbackData: "advice:add:3"}}}}

	editErr := client.EditMessageText(t.Context(), -100777, 77, "新的內容", keyboard)
	clearErr := client.EditMessageText(t.Context(), -100777, 77, "結束", telegram.InlineKeyboardMarkup{})
	replyID, replyErr := client.SendReply(t.Context(), -100777, &thread, 9, "建議 #3 有新進展")
	api.result["editMessageText"] = `{"ok":false,"error_code":400,"description":"Bad Request: message is not modified"}`
	unchangedErr := client.EditMessageText(t.Context(), -100777, 77, "新的內容", keyboard)

	edits := api.calls("editMessageText")
	markup := func(call map[string]any) []any {
		return call["reply_markup"].(map[string]any)["inline_keyboard"].([]any)
	}
	reply := api.calls("sendMessage")[0]
	if editErr != nil || clearErr != nil || replyErr != nil || unchangedErr != nil || replyID != 78 || len(edits) != 3 {
		t.Fatalf("errors %v %v %v %v, reply id %d, edits %d", editErr, clearErr, replyErr, unchangedErr, replyID, len(edits))
	}
	if edits[0]["text"] != "新的內容" || edits[0]["message_id"] != float64(77) || len(markup(edits[0])) != 1 || len(markup(edits[1])) != 0 {
		t.Fatalf("edits = %v", edits)
	}
	parameters, _ := reply["reply_parameters"].(map[string]any)
	if reply["text"] != "建議 #3 有新進展" || reply["message_thread_id"] != float64(5) || parameters["message_id"] != float64(9) {
		t.Fatalf("reply = %v", reply)
	}
}

// Feature: 打開 Mini App 的按鈕
//
//	Scenario: web_app 按鈕只帶網址、不帶 callback_data；不響的送法帶 disable_notification；沒有按鈕時送空的鍵盤；改訊息時訊息不在了認得出來
//	  Given 會回 message_id 的 Bot API
//	  When 響與不響各送一則帶 web_app 按鈕的訊息，送一則沒有按鈕的，再改一則已刪除、不能改、內容沒變、網路外的失敗
//	  Then 請求如上；已刪除與不能改的是 IsGoneError，內容沒變不是錯誤，其他失敗不是 IsGoneError
//
// spectra-scenario: studio-decisions / First decision
// spectra-scenario: studio-decisions / Decision at night
// spectra-scenario: studio-decisions / Owner deleted the notice
func Test_Client_WebAppButtonAndGoneMessage(t *testing.T) {
	api := newInlineAPI(t, map[string]string{"sendMessage": `{"ok":true,"result":{"message_id":77}}`})
	client := telegram.NewClient(api.server.URL, "token")
	keyboard := telegram.InlineKeyboardMarkup{InlineKeyboard: [][]telegram.InlineKeyboardButton{{{Text: "去 Mini App 處理", WebApp: &telegram.WebAppInfo{URL: "https://tb.example.com?open=studio/501"}}}}}

	_, loudErr := client.SendInlineKeyboard(t.Context(), 1001, nil, "一項", keyboard)
	sent, quietErr := client.SendInlineKeyboardQuietly(t.Context(), 1001, nil, "一項", keyboard)
	_, plainErr := client.SendInlineKeyboard(t.Context(), 1001, nil, "一項", telegram.InlineKeyboardMarkup{})

	messages := api.calls("sendMessage")
	if loudErr != nil || quietErr != nil || plainErr != nil || sent != 77 || len(messages) != 3 {
		t.Fatalf("sent %d, %v %v %v, %d messages", sent, loudErr, quietErr, plainErr, len(messages))
	}
	markup := func(message map[string]any) string {
		encoded, _ := json.Marshal(message["reply_markup"])
		return string(encoded)
	}
	const want = `{"inline_keyboard":[[{"text":"去 Mini App 處理","web_app":{"url":"https://tb.example.com?open=studio/501"}}]]}`
	if markup(messages[0]) != want || markup(messages[1]) != want || markup(messages[2]) != `{"inline_keyboard":[]}` {
		t.Errorf("keyboards %s, %s, %s", markup(messages[0]), markup(messages[1]), markup(messages[2]))
	}
	if messages[0]["disable_notification"] != nil || messages[1]["disable_notification"] != true {
		t.Errorf("silent: %v, %v", messages[0]["disable_notification"], messages[1]["disable_notification"])
	}

	for description, isGone := range map[string]bool{"Bad Request: message to edit not found": true, "Bad Request: message can't be edited": true, "Bad Request: MESSAGE_ID_INVALID": true, "Bad Request: chat not found": false} {
		answer, _ := json.Marshal(map[string]any{"ok": false, "error_code": 400, "description": description})
		refusing := newInlineAPI(t, map[string]string{"editMessageText": string(answer)})
		err := telegram.NewClient(refusing.server.URL, "token").EditMessageText(t.Context(), 1001, 77, "兩項", keyboard)
		if err == nil || telegram.IsGoneError(err) != isGone {
			t.Errorf("%s: %v, gone %v", description, err, telegram.IsGoneError(err))
		}
	}
	unchanged := newInlineAPI(t, map[string]string{"editMessageText": `{"ok":false,"error_code":400,"description":"Bad Request: message is not modified"}`})
	if err := telegram.NewClient(unchanged.server.URL, "token").EditMessageText(t.Context(), 1001, 77, "一項", keyboard); err != nil || telegram.IsGoneError(nil) {
		t.Errorf("unchanged: %v", err)
	}
}

// Feature: 行內鍵盤與按鈕回呼
//
//	Scenario: HTML 版本的送出與編輯帶 parse_mode，純文字版本不帶
//	  Given 會回 message_id 的 Bot API
//	  When 用 HTML 與純文字各送出、編輯一則帶按鈕的訊息
//	  Then HTML 的請求 parse_mode 為 HTML、文字原樣；純文字的請求沒有 parse_mode
func Test_Client_InlineKeyboardHTML(t *testing.T) {
	api := newInlineAPI(t, map[string]string{"sendMessage": `{"ok":true,"result":{"message_id":79}}`})
	client := telegram.NewClient(api.server.URL, "token")
	keyboard := telegram.InlineKeyboardMarkup{InlineKeyboard: [][]telegram.InlineKeyboardButton{{{Text: "加入待辦", CallbackData: "advice:add:3"}}}}

	id, sendErr := client.SendInlineKeyboardHTML(t.Context(), -100777, nil, "<b>標題</b>", keyboard)
	_, plainErr := client.SendInlineKeyboard(t.Context(), -100777, nil, "標題", keyboard)
	editErr := client.EditMessageHTML(t.Context(), -100777, 79, "<b>新</b>", keyboard)
	plainEditErr := client.EditMessageText(t.Context(), -100777, 79, "新", keyboard)

	if sendErr != nil || plainErr != nil || editErr != nil || plainEditErr != nil || id != 79 {
		t.Fatalf("errors %v %v %v %v, id %d", sendErr, plainErr, editErr, plainEditErr, id)
	}
	for method, html := range map[string]string{"sendMessage": "<b>標題</b>", "editMessageText": "<b>新</b>"} {
		calls := api.calls(method)
		if len(calls) != 2 || calls[0]["parse_mode"] != "HTML" || calls[0]["text"] != html || calls[0]["reply_markup"] == nil {
			t.Fatalf("%s = %v", method, calls)
		}
		if _, carries := calls[1]["parse_mode"]; carries {
			t.Fatalf("plain %s carries parse_mode: %v", method, calls[1])
		}
	}
}
