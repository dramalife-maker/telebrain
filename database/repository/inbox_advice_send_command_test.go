package repository

import (
	"context"
	"errors"
	"strings"
	"testing"

	"telebrain/application/inbox/command"
	"telebrain/domain/inbox"
	"telebrain/domain/userclient"
)

// senderFake is the user client of the owner's account: it records what is sent and never connects to Telegram.
type senderFake struct {
	calls   []sendCall
	failure error
	nextID  int64
}

type sendCall struct {
	chatID  int64
	topicID *int
	replyTo int64
	text    string
}

func (sender *senderFake) SendText(_ context.Context, chatID int64, topicID *int, replyTo int64, text string) (int64, error) {
	sender.calls = append(sender.calls, sendCall{chatID, topicID, replyTo, text})
	if sender.failure != nil {
		return 0, sender.failure
	}
	sender.nextID++
	return 7000 + sender.nextID, nil
}

type switchFake struct{ on bool }

func (flag switchFake) Enabled(context.Context) (bool, error) { return flag.on, nil }

type sendFixture struct {
	ctx      context.Context
	advice   *InboxAdviceRepository
	outbound *InboxAdviceOutboundRepository
	sender   *senderFake
	send     *command.SendAdviceOutbound
}

func newSendFixture(t *testing.T, enabled bool) sendFixture {
	t.Helper()
	ctx, db, advice := adviceDatabase(t)
	outbound, sender := NewInboxAdviceOutboundRepository(db), &senderFake{}
	return sendFixture{ctx: ctx, advice: advice, outbound: outbound, sender: sender, send: command.NewSendAdviceOutbound(switchFake{enabled}, advice, outbound, sender, adviceClock)}
}

func (fixture sendFixture) records(t *testing.T, adviceID int64) []inbox.OutboundRecord {
	t.Helper()
	records, err := fixture.outbound.ListForAdvice(fixture.ctx, adviceID)
	if err != nil {
		t.Fatal(err)
	}
	return records
}

func draftInput(adviceID int64, text, key string) command.SendAdviceInput {
	return command.SendAdviceInput{AdviceID: adviceID, Text: text, Kind: inbox.OutboundDraft, IdempotencyKey: key}
}

// Feature: 建議一鍵代發
//
//	Scenario: 回覆草稿以回覆方式送出並留下紀錄
//	  Given 開啟代發、一則來源在話題 42、對方最新訊息為 9001 的已送出建議
//	  When 送出草稿文字
//	  Then user client 收到該聊天、話題 42、回覆 9001 與原文各一次；回傳新訊息 id；紀錄為 manual、draft、sent 並帶訊息 id
//
// spectra-scenario: advice-send / Reply draft is sent as a reply
func Test_SendAdviceOutbound_SendsTheDraftAsAReply(t *testing.T) {
	fixture := newSendFixture(t, true)
	id := sentBatch(fixture.ctx, t, fixture.advice, 9001, 900)

	messageID, err := fixture.send.Handle(fixture.ctx, draftInput(id, "  好的，週五前給你  ", "k1"))

	records := fixture.records(t, id)
	topic := 42
	if err != nil || messageID != 7001 || len(fixture.sender.calls) != 1 {
		t.Fatalf("id %d, err %v, calls %+v", messageID, err, fixture.sender.calls)
	}
	call := fixture.sender.calls[0]
	if call.chatID != -100 || call.topicID == nil || *call.topicID != topic || call.replyTo != 9001 || call.text != "好的，週五前給你" {
		t.Fatalf("call %+v", call)
	}
	if len(records) != 1 || records[0].Origin != inbox.OutboundManual || records[0].Kind != inbox.OutboundDraft || records[0].Status != inbox.OutboundSent ||
		records[0].TelegramMessageID == nil || *records[0].TelegramMessageID != 7001 || records[0].ReplyToMessageID == nil || *records[0].ReplyToMessageID != 9001 || records[0].ThreadKey != "42" {
		t.Fatalf("records %+v", records)
	}
}

// Feature: 建議一鍵代發
//
//	Scenario: 沒有話題的來源不帶話題
//	  Given 來源聊天沒有話題的已送出建議
//	  When 送出一個問題
//	  Then user client 的話題為空，紀錄的 origin_kind 為 question
func Test_SendAdviceOutbound_SendsToAChatWithoutATopic(t *testing.T) {
	fixture := newSendFixture(t, true)
	batch := newBatch(5)
	batch.SourceThreadKey, batch.Sources[0].ThreadKey = "", ""
	created, _, err := fixture.advice.CreateBatch(fixture.ctx, batch, adviceNow)
	if err != nil {
		t.Fatal(err)
	}
	for _, statement := range []string{
		`UPDATE inbox_advice_batches SET status = 'ready', result_json = '{"decision":"suggest","summary":"s","questions":["q0"]}' WHERE id = ?`,
		`UPDATE inbox_advice_batches SET status = 'sent', sent_message_id = 900, sent_at = '2026-12-06 23:00:00+08:00' WHERE id = ?`,
	} {
		if err := fixture.advice.db.WithContext(fixture.ctx).Exec(statement, created).Error; err != nil {
			t.Fatal(err)
		}
	}
	index := 0

	_, sendErr := fixture.send.Handle(fixture.ctx, command.SendAdviceInput{AdviceID: created, Text: "數量大約多少？", Kind: inbox.OutboundQuestion, QuestionIndex: &index})

	records := fixture.records(t, created)
	if sendErr != nil || len(fixture.sender.calls) != 1 || fixture.sender.calls[0].topicID != nil || fixture.sender.calls[0].replyTo != 5 || len(records) != 1 || records[0].Kind != inbox.OutboundQuestion {
		t.Fatalf("err %v, calls %+v, records %+v", sendErr, fixture.sender.calls, records)
	}
}

// Feature: 建議一鍵代發
//
//	Scenario: 功能關閉時什麼都不送也不記
//	  Given 預設關閉的 features.advice_send
//	  When 送出
//	  Then 回 ErrAdviceSendDisabled，user client 沒被呼叫，沒有紀錄
//
// spectra-scenario: advice-send / Disabled by default
func Test_SendAdviceOutbound_RefusesWhileTheFeatureIsOff(t *testing.T) {
	fixture := newSendFixture(t, false)
	id := sentBatch(fixture.ctx, t, fixture.advice, 1, 900)

	_, err := fixture.send.Handle(fixture.ctx, draftInput(id, "好的", "k1"))

	if !errors.Is(err, inbox.ErrAdviceSendDisabled) || len(fixture.sender.calls) != 0 || len(fixture.records(t, id)) != 0 {
		t.Fatalf("err %v, calls %d", err, len(fixture.sender.calls))
	}
}

// Feature: 建議一鍵代發
//
//	Scenario: 內容、類型、識別與建議狀態不合格時都不送
//	  Given 開啟代發的一則已送出建議與一則已略過的建議
//	  When 送出含 [請填入、空白、超過 4096 字、錯誤類型、過長識別、不存在的題號的內容，與對已略過、不存在的建議送出
//	  Then 各回對應的錯誤，user client 沒被呼叫，沒有紀錄
//
// spectra-scenario: advice-send / Unfilled placeholder is refused
// spectra-scenario: advice-send / Dismissed Advice cannot be sent
func Test_SendAdviceOutbound_RefusesWhatIsNotSendable(t *testing.T) {
	fixture := newSendFixture(t, true)
	id := sentWithQuestions(fixture.ctx, t, fixture.advice)
	dismissed := sentBatch(fixture.ctx, t, fixture.advice, 2, 901)
	if err := fixture.advice.Dismiss(fixture.ctx, dismissed, adviceNow); err != nil {
		t.Fatal(err)
	}
	outOfRange := 5
	cases := []struct {
		name  string
		input command.SendAdviceInput
		want  error
	}{
		{"placeholder", draftInput(id, "單價是 [請填入單價]", ""), inbox.ErrSendPlaceholder},
		{"blank", draftInput(id, "  \n ", ""), inbox.ErrSendText},
		{"over 4096 characters", draftInput(id, strings.Repeat("字", 4097), ""), inbox.ErrSendText},
		{"unknown kind", command.SendAdviceInput{AdviceID: id, Text: "hi", Kind: "auto"}, inbox.ErrSendKind},
		{"question out of range", command.SendAdviceInput{AdviceID: id, Text: "hi", Kind: inbox.OutboundQuestion, QuestionIndex: &outOfRange}, inbox.ErrSendKind},
		{"key too long", draftInput(id, "hi", strings.Repeat("k", 65)), inbox.ErrSendKey},
		{"dismissed advice", draftInput(dismissed, "hi", ""), inbox.ErrAdviceInvalidState},
		{"missing advice", draftInput(9999, "hi", ""), inbox.ErrAdviceNotFound},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			_, err := fixture.send.Handle(fixture.ctx, testCase.input)

			if !errors.Is(err, testCase.want) {
				t.Fatalf("err %v, want %v", err, testCase.want)
			}
		})
	}
	if len(fixture.sender.calls) != 0 || len(fixture.records(t, id)) != 0 || len(fixture.records(t, dismissed)) != 0 {
		t.Fatalf("calls %+v", fixture.sender.calls)
	}
}

// Feature: 建議一鍵代發
//
//	Scenario: Telegram 限流與未連線回明確錯誤並記錄代碼，不重試、不記訊息內容
//	  Given 假的 user client 回 FLOOD_WAIT 120、PEER_FLOOD、未連線與一般錯誤
//	  When 各送一次
//	  Then 分別回原錯誤、原錯誤、ErrNotConnected、ErrSendFailed；紀錄 failed 且 error 為 flood_wait_120、peer_flood、not_connected、send_failed；每次只呼叫一次
//
// spectra-scenario: advice-send / Flood wait is reported and recorded
func Test_SendAdviceOutbound_RecordsEachFailureByCode(t *testing.T) {
	cases := []struct {
		name     string
		failure  error
		check    func(error) bool
		wantCode string
	}{
		{"flood wait", &userclient.FloodWaitError{Seconds: 120}, func(err error) bool {
			var wait *userclient.FloodWaitError
			return errors.As(err, &wait) && wait.Seconds == 120
		}, "flood_wait_120"},
		{"peer flood", &userclient.PeerFloodError{}, func(err error) bool {
			var flood *userclient.PeerFloodError
			return errors.As(err, &flood)
		}, "peer_flood"},
		{"not connected", userclient.ErrNotConnected, func(err error) bool { return errors.Is(err, userclient.ErrNotConnected) }, "not_connected"},
		{"other", errors.New("rpc error mentions 機密內文 in text"), func(err error) bool { return errors.Is(err, inbox.ErrSendFailed) }, "send_failed"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			fixture := newSendFixture(t, true)
			fixture.sender.failure = testCase.failure
			id := sentBatch(fixture.ctx, t, fixture.advice, 1, 900)

			messageID, err := fixture.send.Handle(fixture.ctx, draftInput(id, "機密內文", "k1"))

			records := fixture.records(t, id)
			if messageID != 0 || !testCase.check(err) || len(fixture.sender.calls) != 1 || len(records) != 1 {
				t.Fatalf("id %d, err %v, calls %d, records %d", messageID, err, len(fixture.sender.calls), len(records))
			}
			if records[0].Status != inbox.OutboundFailed || records[0].Error == nil || *records[0].Error != testCase.wantCode || records[0].TelegramMessageID != nil {
				t.Fatalf("record %+v (error %v)", records[0], records[0].Error)
			}
		})
	}
}

// Feature: 建議一鍵代發
//
//	Scenario: 送出後建議已被處理，同一個 key 的重複請求仍回第一次的結果
//	  Given 用 key k1 成功送出的訊息，之後建議被略過
//	  When 以同一個 key 再送一次
//	  Then 回第一次的訊息 id，不是「狀態不符」；user client 只被呼叫一次
//
// spectra-scenario: advice-send / Repeated request is not sent twice
func Test_SendAdviceOutbound_RepeatedKeyAnswersEvenAfterTheAdviceIsHandled(t *testing.T) {
	fixture := newSendFixture(t, true)
	id := sentBatch(fixture.ctx, t, fixture.advice, 1, 900)
	first, firstErr := fixture.send.Handle(fixture.ctx, draftInput(id, "好的", "k1"))
	if err := fixture.advice.Dismiss(fixture.ctx, id, adviceNow); err != nil {
		t.Fatal(err)
	}

	again, againErr := fixture.send.Handle(fixture.ctx, draftInput(id, "好的", "k1"))
	_, other := fixture.send.Handle(fixture.ctx, draftInput(id, "好的", "k9"))

	if firstErr != nil || againErr != nil || again != first || !errors.Is(other, inbox.ErrAdviceInvalidState) || len(fixture.sender.calls) != 1 {
		t.Fatalf("first %d %v, again %d %v, other %v, calls %d", first, firstErr, again, againErr, other, len(fixture.sender.calls))
	}
}

type recordFinderFake struct{ text string }

func (finder recordFinderFake) Find(chatID int64, _ *string, messageID int64) (inbox.Record, bool, error) {
	return inbox.Record{ChatID: chatID, MessageID: messageID, Text: &finder.text}, true, nil
}

// Feature: 建議一鍵代發
//
//	Scenario: 討論串列出代發紀錄，並在開啟時說明會送到哪裡
//	  Given 一則來源在「-100」話題 42、最新對方訊息 9001（內文超過 60 字）的建議，一筆成功與一筆失敗的代發
//	  When 開啟與關閉代發時讀討論串
//	  Then 兩次都列出兩筆紀錄；開啟時 Send 有聊天 id、標題與被回覆訊息的前 60 字；關閉時 Send 為空
//
// spectra-scenario: advice-send / Discussion lists a manual send
func Test_GetAdviceThread_ListsTheOwnerSends(t *testing.T) {
	ctx, db, advice := adviceDatabase(t)
	outbound := NewInboxAdviceOutboundRepository(db)
	id := sentBatch(ctx, t, advice, 9001, 900)
	first, _, _ := outbound.Begin(ctx, manualDraft(id, "好的", "k1"), adviceNow)
	_ = outbound.MarkSent(ctx, first, 7001)
	second, _, _ := outbound.Begin(ctx, manualDraft(id, "再問", "k2"), adviceNow)
	_ = outbound.MarkFailed(ctx, second, "peer_flood")
	finder := recordFinderFake{text: strings.Repeat("字", 80)}
	on := command.NewGetAdviceThread(advice, &portFake{}).WithSend(switchFake{true}, outbound, finder)
	off := command.NewGetAdviceThread(advice, &portFake{}).WithSend(switchFake{false}, outbound, finder)

	enabled, enabledErr := on.Handle(ctx, id)
	disabled, disabledErr := off.Handle(ctx, id)

	if enabledErr != nil || disabledErr != nil || len(enabled.Outbound) != 2 || len(disabled.Outbound) != 2 || disabled.Send != nil {
		t.Fatalf("errors %v %v, outbound %d %d, disabled send %+v", enabledErr, disabledErr, len(enabled.Outbound), len(disabled.Outbound), disabled.Send)
	}
	send := enabled.Send
	if send == nil || send.ChatID != -100 || send.ChatTitle != "Chat -100" || send.ReplyToText == nil || *send.ReplyToText != strings.Repeat("字", 60) {
		t.Fatalf("send %+v", send)
	}
}

// Feature: 建議一鍵代發
//
//	Scenario: 同一個 idempotency key 不會送兩次
//	  Given 用 key k1 成功送出的訊息，與用 key k2 限流失敗的送出，與一筆用 key k3 還在 pending 的送出
//	  When 各以同一個 key 再送一次
//	  Then 第一個回同一個訊息 id、第二個回同樣的限流錯誤、第三個回 ErrSendInProgress；user client 總共只被呼叫兩次
//
// spectra-scenario: advice-send / Repeated request is not sent twice
func Test_SendAdviceOutbound_RepeatedKeyReturnsTheEarlierResult(t *testing.T) {
	fixture := newSendFixture(t, true)
	id := sentBatch(fixture.ctx, t, fixture.advice, 1, 900)
	first, firstErr := fixture.send.Handle(fixture.ctx, draftInput(id, "好的", "k1"))
	fixture.sender.failure = &userclient.FloodWaitError{Seconds: 120}
	_, _ = fixture.send.Handle(fixture.ctx, draftInput(id, "再問", "k2"))
	fixture.sender.failure = nil
	if _, _, err := fixture.outbound.Begin(fixture.ctx, manualDraft(id, "進行中", "k3"), adviceNow); err != nil {
		t.Fatal(err)
	}

	again, againErr := fixture.send.Handle(fixture.ctx, draftInput(id, "好的", "k1"))
	_, failedAgain := fixture.send.Handle(fixture.ctx, draftInput(id, "再問", "k2"))
	_, pendingAgain := fixture.send.Handle(fixture.ctx, draftInput(id, "進行中", "k3"))

	var wait *userclient.FloodWaitError
	if firstErr != nil || againErr != nil || again != first || !errors.As(failedAgain, &wait) || wait.Seconds != 120 || !errors.Is(pendingAgain, inbox.ErrSendInProgress) || len(fixture.sender.calls) != 2 {
		t.Fatalf("first %d %v, again %d %v, failed again %v, pending again %v, calls %d", first, firstErr, again, againErr, failedAgain, pendingAgain, len(fixture.sender.calls))
	}
}
