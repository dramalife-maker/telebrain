package inbox_test

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"telebrain/application/inbox/command"
	"telebrain/controllers/handler"
	"telebrain/database/repository"
	domain "telebrain/domain/inbox"
	"telebrain/domain/userclient"
)

// ownerSender is the user client of the owner's account; it records the sends and never connects to Telegram.
type ownerSender struct {
	failure error
	calls   []string
	replyTo []int64
}

func (sender *ownerSender) SendText(_ context.Context, _ int64, _ *int, replyTo int64, text string) (int64, error) {
	sender.calls, sender.replyTo = append(sender.calls, text), append(sender.replyTo, replyTo)
	if sender.failure != nil {
		return 0, sender.failure
	}
	return 7001, nil
}

type onSwitch bool

func (flag onSwitch) Enabled(context.Context) (bool, error) { return bool(flag), nil }

// withSend serves the send route over the real repositories and a fake user client.
func (f *fixture) withSend(enabled bool) *ownerSender {
	sender := &ownerSender{}
	f.controller.WithAdviceSend(command.NewSendAdviceOutbound(onSwitch(enabled), f.advice, repository.NewInboxAdviceOutboundRepository(f.db), sender, func() time.Time { return f.now }))
	f.app.Post("/api/inbox/advice/:id/send", handler.EmptyHandler(f.controller.SendAsOwner))
	return sender
}

// Feature: 建議一鍵代發
//
//	Scenario: API 在開啟時送出並回訊息 id，關閉時 403
//	  Given 一則已送出的建議，來源訊息 7
//	  When 關閉時送出，再開啟後送出
//	  Then 關閉時 403「建議一鍵代發未開啟」且沒送；開啟後 {ok:true, message_id:7001}，user client 收到原文並回覆 7
//
// spectra-scenario: advice-send / Disabled by default
// spectra-scenario: advice-send / Reply draft is sent as a reply
func Test_SendAsOwner_ServesTheSendRoute(t *testing.T) {
	off, on := newFixture(t), newFixture(t)
	offSender, onSender := off.withSend(false), on.withSend(true)
	offID, onID := off.sentAdvice(t), on.sentAdvice(t)
	body := `{"text":"請問細部範圍？","origin_kind":"draft","idempotency_key":"k1"}`

	offStatus, offBody := off.callWith(t, http.MethodPost, "/api/inbox/advice/"+itoa(offID)+"/send", body)
	onStatus, onBody := on.callWith(t, http.MethodPost, "/api/inbox/advice/"+itoa(onID)+"/send", body)

	if offStatus != 403 || offBody["error"] != "建議一鍵代發未開啟" || len(offSender.calls) != 0 {
		t.Fatalf("off: %d %v, calls %v", offStatus, offBody, offSender.calls)
	}
	if onStatus != 200 || onBody["ok"] != true || onBody["message_id"] != float64(7001) || len(onSender.calls) != 1 || onSender.calls[0] != "請問細部範圍？" || onSender.replyTo[0] != 7 {
		t.Fatalf("on: %d %v, calls %v %v", onStatus, onBody, onSender.calls, onSender.replyTo)
	}
}

// Feature: 建議一鍵代發
//
//	Scenario: 拒絕與失敗各有狀態碼與文字，且不回傳訊息內容
//	  Given 開啟代發與一則已送出的建議
//	  When 送出含 [請填入、壞掉的本文、不存在的建議，與限流、PEER_FLOOD、未連線、一般錯誤
//	  Then 依序 400、400、404、429「Telegram 要求暫緩 120 秒再送」、429「Telegram 暫時限制這個帳號發訊，請稍後再試」、503「個人帳號未連線」、502「送出失敗」；錯誤文字不含訊息內容
//
// spectra-scenario: advice-send / Unfilled placeholder is refused
// spectra-scenario: advice-send / Flood wait is reported and recorded
func Test_SendAsOwner_AnswersEachRefusalAndFailure(t *testing.T) {
	tests := []struct {
		name    string
		target  string
		body    string
		failure error
		status  int
		message string
	}{
		{"placeholder", "", `{"text":"單價 [請填入單價]","origin_kind":"draft"}`, nil, 400, "內容還有未填的 [請填入…]"},
		{"unreadable body", "", `{`, nil, 400, "無效的請求內容"},
		{"missing advice", "9999", `{"text":"hi","origin_kind":"draft"}`, nil, 404, "找不到建議"},
		{"flood wait", "", `{"text":"機密內文","origin_kind":"draft"}`, &userclient.FloodWaitError{Seconds: 120}, 429, "Telegram 要求暫緩 120 秒再送"},
		{"peer flood", "", `{"text":"機密內文","origin_kind":"draft"}`, &userclient.PeerFloodError{}, 429, "Telegram 暫時限制這個帳號發訊，請稍後再試"},
		{"not connected", "", `{"text":"機密內文","origin_kind":"draft"}`, userclient.ErrNotConnected, 503, "個人帳號未連線"},
		{"other failure", "", `{"text":"機密內文","origin_kind":"draft"}`, errors.New("rpc says 機密內文"), 502, "送出失敗"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			f := newFixture(t)
			sender := f.withSend(true)
			sender.failure = testCase.failure
			id := itoa(f.sentAdvice(t))
			if testCase.target != "" {
				id = testCase.target
			}

			status, body := f.callWith(t, http.MethodPost, "/api/inbox/advice/"+id+"/send", testCase.body)

			message, _ := body["error"].(string)
			if status != testCase.status || message != testCase.message || strings.Contains(message, "機密內文") {
				t.Fatalf("status %d, body %v", status, body)
			}
		})
	}
}

// Feature: 建議一鍵代發
//
//	Scenario: 討論串 API 帶代發紀錄（失敗的附原因文字、不含代碼）與送出目的地
//	  Given 開啟代發、一則一筆成功與一筆限流失敗代發的建議，來源訊息 7（內文「請安排簡報」）
//	  When GET 討論串
//	  Then outbound 兩筆：第一筆 sent、error 為空、目的地「工作群」；第二筆 failed、error「Telegram 要求暫緩 120 秒再送」；send 有 chat_id、chat_title「工作群」與 reply_to_text「請安排簡報」
//
// spectra-scenario: advice-send / Discussion lists a manual send
func Test_Thread_ListsTheOwnerSends(t *testing.T) {
	f := newFixture(t)
	f.withSend(true)
	outbound := repository.NewInboxAdviceOutboundRepository(f.db)
	f.thread.WithSend(onSwitch(true), outbound, recordsFake{})
	id := f.sentAdvice(t)
	sent, _, _ := outbound.Begin(t.Context(), domain.NewOutbound{AdviceID: id, Origin: domain.OutboundManual, Kind: domain.OutboundDraft, Text: "好的", ChatID: -100777}, f.now)
	_ = outbound.MarkSent(t.Context(), sent, 7001)
	failed, _, _ := outbound.Begin(t.Context(), domain.NewOutbound{AdviceID: id, Origin: domain.OutboundManual, Kind: domain.OutboundQuestion, Text: "再問", ChatID: -100777}, f.now)
	_ = outbound.MarkFailed(t.Context(), failed, "flood_wait_120")

	status, body := f.call(t, http.MethodGet, "/api/inbox/advice/"+itoa(id)+"/thread")

	list, _ := body["outbound"].([]any)
	send, _ := body["send"].(map[string]any)
	if status != 200 || len(list) != 2 || send["chat_id"] != float64(-100777) || send["chat_title"] != "工作群" || send["reply_to_text"] != "請安排簡報" {
		t.Fatalf("status %d, body %v", status, body)
	}
	first, _ := list[0].(map[string]any)
	second, _ := list[1].(map[string]any)
	if first["status"] != "sent" || first["error"] != nil || first["destination"] != "工作群" || first["origin"] != "manual" || first["text"] != "好的" ||
		second["status"] != "failed" || second["error"] != "Telegram 要求暫緩 120 秒再送" {
		t.Fatalf("outbound %v", list)
	}
}

// Feature: 建議一鍵代發
//
//	Scenario: 沒有開啟代發時討論串的 send 是空的
//	  Given 預設關閉的代發
//	  When GET 討論串
//	  Then send 為 null，outbound 為空陣列
//
// spectra-scenario: advice-send / Disabled by default
func Test_Thread_HidesTheSendTargetWhileTheFeatureIsOff(t *testing.T) {
	f := newFixture(t)
	f.thread.WithSend(onSwitch(false), repository.NewInboxAdviceOutboundRepository(f.db), recordsFake{})
	id := f.sentAdvice(t)

	status, body := f.call(t, http.MethodGet, "/api/inbox/advice/"+itoa(id)+"/thread")

	list, isList := body["outbound"].([]any)
	if status != 200 || body["send"] != nil || !isList || len(list) != 0 {
		t.Fatalf("status %d, body %v", status, body)
	}
}

// Feature: 建議一鍵代發
//
//	Scenario: 同一個 idempotency key 的第二次請求回第一次的結果、不再送
//	  Given 已用 key k1 送出的一則
//	  When 以同一個 key 再送一次
//	  Then 回同樣的訊息 id，user client 只被呼叫一次
//
// spectra-scenario: advice-send / Repeated request is not sent twice
func Test_SendAsOwner_RepeatedKeyIsNotSentTwice(t *testing.T) {
	f := newFixture(t)
	sender := f.withSend(true)
	path := "/api/inbox/advice/" + itoa(f.sentAdvice(t)) + "/send"
	body := `{"text":"好的","origin_kind":"draft","idempotency_key":"k1"}`

	firstStatus, first := f.callWith(t, http.MethodPost, path, body)
	secondStatus, second := f.callWith(t, http.MethodPost, path, body)

	if firstStatus != 200 || secondStatus != 200 || first["message_id"] != second["message_id"] || len(sender.calls) != 1 {
		t.Fatalf("first %d %v, second %d %v, calls %d", firstStatus, first, secondStatus, second, len(sender.calls))
	}
}
