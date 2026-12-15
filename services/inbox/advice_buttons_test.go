package inbox_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"testing"

	"telebrain/application/inbox/command"
	domain "telebrain/domain/inbox"
	"telebrain/services/inbox"
	"telebrain/services/telegram"
)

type adviceAcceptFake struct {
	result command.AdviceAccepted
	err    error
	calls  []int64
}

func (fake *adviceAcceptFake) Handle(_ context.Context, id int64) (command.AdviceAccepted, error) {
	fake.calls = append(fake.calls, id)
	return fake.result, fake.err
}

type adviceReaderFake struct{ batches map[int64]domain.AdviceBatch }

func (fake adviceReaderFake) Get(_ context.Context, id int64) (domain.AdviceBatch, error) {
	batch, found := fake.batches[id]
	if !found {
		return domain.AdviceBatch{}, domain.ErrAdviceNotFound
	}
	return batch, nil
}

func i64(value int64) *int64 { return &value }

// isDismissRow reports whether row is the two dismiss buttons of advice id.
func isDismissRow(row []telegram.InlineKeyboardButton, id int64) bool {
	return len(row) == 2 && row[0].Text == "已處理" && row[0].CallbackData == fmt.Sprintf("advice:handled:%d", id) &&
		row[1].Text == "不需要" && row[1].CallbackData == fmt.Sprintf("advice:not_needed:%d", id)
}

// sentAdvice is an open advice whose notice is message 77 of the chat the presses come from.
func sentAdvice(todo *string) domain.AdviceBatch {
	batch := domain.AdviceBatch{ID: 5, Status: domain.AdviceSent, HomeChatID: -100777, SentMessageID: i64(77)}
	if todo != nil {
		id, _ := strconv.ParseInt(*todo, 10, 64)
		batch.TodoRef, batch.TodoIDs = todo, []int64{id}
	}
	return batch
}

func adviceButtons(accept *adviceAcceptFake, batches ...domain.AdviceBatch) *inbox.Buttons {
	reader := adviceReaderFake{batches: map[int64]domain.AdviceBatch{}}
	for _, batch := range batches {
		reader.batches[batch.ID] = batch
	}
	return &inbox.Buttons{AdviceAccept: accept, Advice: reader}
}

// Feature: 建議通知按鈕
//
//	Scenario: 沒有權限的人按建議按鈕被拒絕，不會呼叫加入待辦（go-inbox-advice: Telegram button callbacks are authorized）
//	  Given 允許名單裡只有使用者 42，建議按鈕
//	  When 使用者 43 按 advice:add:5；訊息 chat 不在名單的 42 也按
//	  Then 兩次都回「你沒有權限操作這個按鈕」；加入待辦沒有被呼叫
func Test_Buttons_AdviceRefusesAnUnauthorizedPresser(t *testing.T) {
	accept := &adviceAcceptFake{result: command.AdviceAccepted{Outcome: command.AdviceAdded, Ref: "42"}}
	buttons, bot := adviceButtons(accept, sentAdvice(nil)), &botFake{}
	outside := pressQuery("advice:add:5", 42)
	outside.Message.Chat.ID = -999

	buttons.Handle(t.Context(), bot, buttonAllowlist, pressQuery("advice:add:5", 43))
	buttons.Handle(t.Context(), bot, buttonAllowlist, outside)

	if len(accept.calls) != 0 || len(bot.answers) != 2 || bot.answers[0] != "你沒有權限操作這個按鈕" || bot.answers[1] != "你沒有權限操作這個按鈕" || len(bot.keyboards) != 0 {
		t.Fatalf("calls %v, answers %v", accept.calls, bot.answers)
	}
}

// Feature: 建議通知按鈕
//
//	Scenario: 加入待辦的按鈕結果：成功與已加入換成「已加入待辦」狀態鈕；處理中、各種不能加入的狀態與失敗各有回答（go-inbox-advice: Telegram add-to-todo from the Advice notice）
//	  Given 授權使用者按 advice:add:5，加入待辦依序回 Added T-12、AlreadyAdded、Processing、InvalidState、NoSource、NotFound、SourceMissing、Failed、資料庫錯誤
//	  When 逐一按
//	  Then 前兩個回「已加入待辦 T-12」且鍵盤換成 advice:done:5 的狀態鈕；Processing 回「正在加入，請稍候」不動鍵盤；InvalidState／NoSource／NotFound／SourceMissing 回對應文字且鍵盤清空；Failed 與資料庫錯誤都回彈窗「加入待辦失敗，請到控制台查看」，不洩漏原因、不動鍵盤
func Test_Buttons_AdviceAddOutcomes(t *testing.T) {
	cases := []struct {
		name     string
		result   command.AdviceAccepted
		err      error
		text     string
		alert    bool
		keyboard string
	}{
		{name: "added", result: command.AdviceAccepted{Outcome: command.AdviceAdded, Ref: "12"}, text: "已加入待辦 T-12", keyboard: "advice:done:5"},
		{name: "already added", result: command.AdviceAccepted{Outcome: command.AdviceAlreadyAdded, Ref: "https://notion.example/p1"}, text: "已加入待辦 https://notion.example/p1", keyboard: "advice:done:5"},
		{name: "processing", result: command.AdviceAccepted{Outcome: command.AdviceProcessing}, text: "正在加入，請稍候"},
		{name: "invalid state", result: command.AdviceAccepted{Outcome: command.AdviceInvalidState}, text: "狀態不符", keyboard: "empty"},
		{name: "no source", result: command.AdviceAccepted{Outcome: command.AdviceNoSource}, text: "沒有可加入的來源訊息", keyboard: "empty"},
		{name: "not found", result: command.AdviceAccepted{Outcome: command.AdviceNotFound}, text: "找不到建議", keyboard: "empty"},
		{name: "source missing", result: command.AdviceAccepted{Outcome: command.AdviceSourceMissing}, text: "找不到來源訊息", keyboard: "empty"},
		{name: "destination failed", result: command.AdviceAccepted{Outcome: command.AdviceFailed, Reason: "notion token secret"}, text: "加入待辦失敗，請到控制台查看", alert: true},
		{name: "database error", err: errors.New("database is locked"), text: "加入待辦失敗，請到控制台查看", alert: true},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			accept := &adviceAcceptFake{result: testCase.result, err: testCase.err}
			bot := &botFake{}

			adviceButtons(accept, sentAdvice(nil)).Handle(t.Context(), bot, buttonAllowlist, pressQuery("advice:add:5", 42))

			if len(accept.calls) != 1 || accept.calls[0] != 5 || len(bot.answers) != 1 || bot.answers[0] != testCase.text || bot.alerts[0] != testCase.alert {
				t.Fatalf("calls %v, answers %v, alerts %v", accept.calls, bot.answers, bot.alerts)
			}
			switch testCase.keyboard {
			case "":
				if len(bot.keyboards) != 0 {
					t.Fatalf("keyboards = %+v", bot.keyboards)
				}
			case "empty":
				if len(bot.keyboards) != 1 || len(bot.keyboards[0].InlineKeyboard) != 0 {
					t.Fatalf("keyboards = %+v", bot.keyboards)
				}
			default:
				rows := bot.keyboards[0].InlineKeyboard
				if len(bot.keyboards) != 1 || len(rows) != 2 || len(rows[0]) != 1 || rows[0][0].CallbackData != testCase.keyboard || rows[0][0].Text != testCase.text ||
					!isDismissRow(rows[1], 5) {
					t.Fatalf("keyboards = %+v", bot.keyboards)
				}
			}
		})
	}
}

// Feature: 建議通知按鈕
//
//	Scenario: 按鈕必須按在該建議的主場通知上；狀態鈕只回報目前狀態，不加入待辦（go-inbox-advice: Telegram add-to-todo from the Advice notice）
//	  Given 建議 5 的通知是訊息 77；已加入、尚未加入、已結案與不存在的建議的狀態鈕
//	  When 在別的訊息（78）上按 advice:add:5；按 advice:done:5（已加入／尚未／已結案）與 advice:done:9（不存在）
//	  Then 別的訊息回「這個按鈕已失效」且不呼叫加入待辦；已加入回「已加入待辦 T-7」；尚未回「尚未加入待辦」並還原加入鈕；已結案回「這則建議已結案」鍵盤清空；不存在的建議沒有主場通知可比對，回「這個按鈕已失效」；加入待辦從未被呼叫
func Test_Buttons_AdviceNoticeMatchAndStatusButton(t *testing.T) {
	ref := "7"
	resolved := at("2026-11-22 14:00:00")
	closed := sentAdvice(nil)
	closed.ResolvedAt = &resolved
	accept := &adviceAcceptFake{}
	bot := &botFake{}
	wrongMessage := pressQuery("advice:add:5", 42)
	wrongMessage.Message.MessageID = 78

	adviceButtons(accept, sentAdvice(&ref)).Handle(t.Context(), bot, buttonAllowlist, wrongMessage)
	adviceButtons(accept, sentAdvice(&ref)).Handle(t.Context(), bot, buttonAllowlist, pressQuery("advice:done:5", 42))
	adviceButtons(accept, sentAdvice(nil)).Handle(t.Context(), bot, buttonAllowlist, pressQuery("advice:done:5", 42))
	adviceButtons(accept, closed).Handle(t.Context(), bot, buttonAllowlist, pressQuery("advice:done:5", 42))
	adviceButtons(accept, sentAdvice(&ref)).Handle(t.Context(), bot, buttonAllowlist, pressQuery("advice:done:9", 42))

	want := []string{"這個按鈕已失效", "已加入待辦 T-7", "尚未加入待辦", "這則建議已結案", "這個按鈕已失效"}
	if len(accept.calls) != 0 || len(bot.answers) != len(want) {
		t.Fatalf("calls %v, answers %v", accept.calls, bot.answers)
	}
	for index, text := range want {
		if bot.answers[index] != text {
			t.Fatalf("answers = %v, want %v", bot.answers, want)
		}
	}
	if len(bot.keyboards) != 3 || bot.keyboards[1].InlineKeyboard[0][0].CallbackData != "advice:add:5" || len(bot.keyboards[2].InlineKeyboard) != 0 {
		t.Fatalf("keyboards = %+v", bot.keyboards)
	}
}

// Feature: 建議通知按鈕
//
//	Scenario: 沒有建議功能時（沒有注入處理器）按建議按鈕回「收件匣未在執行中」；不是建議也不是收件匣的按鈕仍被忽略（go-inbox-advice: Telegram button callbacks are authorized）
//	  Given 沒有建議處理器的按鈕處理器
//	  When 授權使用者按 advice:add:5
//	  Then 回「收件匣未在執行中」
func Test_Buttons_AdviceWithoutHandlers(t *testing.T) {
	bot := &botFake{}

	(&inbox.Buttons{}).Handle(t.Context(), bot, buttonAllowlist, pressQuery("advice:add:5", 42))
	(&inbox.Buttons{AdviceAccept: &adviceAcceptFake{}, Advice: adviceReaderFake{}}).Handle(t.Context(), bot, buttonAllowlist, pressQuery("advice:add:not-a-number", 42))

	if len(bot.answers) != 2 || bot.answers[0] != "收件匣未在執行中" || bot.answers[1] != "" {
		t.Fatalf("answers = %v", bot.answers)
	}
}

// Feature: 建議通知按鈕
//
//	Scenario: 連著多筆待辦時，狀態鈕與鍵盤寫「已加入待辦 T-12 等 2 筆」
//	  Given 建議 5 連著待辦 12 與 15
//	  When 按 advice:done:5
//	  Then 回「已加入待辦 T-12 等 2 筆」，鍵盤上的狀態鈕是同一句
func Test_Buttons_AdviceStatusNamesSeveralTodos(t *testing.T) {
	batch := sentAdvice(nil)
	batch.TodoIDs = []int64{12, 15}
	bot := &botFake{}

	adviceButtons(&adviceAcceptFake{}, batch).Handle(t.Context(), bot, buttonAllowlist, pressQuery("advice:done:5", 42))

	if len(bot.answers) != 1 || bot.answers[0] != "已加入待辦 T-12 等 2 筆" || len(bot.keyboards) != 1 || bot.keyboards[0].InlineKeyboard[0][0].Text != "已加入待辦 T-12 等 2 筆" {
		t.Fatalf("answers %v, keyboards %+v", bot.answers, bot.keyboards)
	}
}

type adviceDismissFake struct {
	err     error
	ids     []int64
	reasons []domain.DismissReason
}

func (fake *adviceDismissFake) Handle(_ context.Context, id int64, reason *domain.DismissReason) error {
	fake.ids = append(fake.ids, id)
	if reason != nil {
		fake.reasons = append(fake.reasons, *reason)
	}
	return fake.err
}

// Feature: 建議通知按鈕
//
//	Scenario: 按已處理／不需要就帶原因略過並移除鍵盤；已略過、已結案的建議只回狀態並移除鍵盤，不再略過；沒有略過處理器時回「收件匣未在執行中」
//	  Given 建議 5 的通知是訊息 77
//	  When 開著的建議按 advice:handled:5 與 advice:not_needed:5；已略過與已結案的建議按 advice:not_needed:5；略過時資料庫回狀態不符；沒有略過處理器時按 advice:handled:5
//	  Then 依序回「已標為已處理」「已標為不需要」「這則建議已略過」「這則建議已結案」「狀態不符」「收件匣未在執行中」；略過處理器只收到前兩次與狀態不符那次，原因分別是 handled、not_needed、not_needed；除了沒有處理器那次，每次鍵盤都清空
//
// spectra-scenario: inbox-proactive-advice / Mark as handled from Telegram
// spectra-scenario: inbox-proactive-advice / Already dismissed in the console
func Test_Buttons_AdviceDismissWithAReason(t *testing.T) {
	stamp := at("2026-11-22 14:00:00")
	dismissed, resolved := sentAdvice(nil), sentAdvice(nil)
	dismissed.DismissedAt, resolved.ResolvedAt = &stamp, &stamp
	dismiss := &adviceDismissFake{}
	refused := &adviceDismissFake{err: domain.ErrAdviceInvalidState}
	bot := &botFake{}
	with := func(dismisser inbox.AdviceDismisser, batch domain.AdviceBatch) *inbox.Buttons {
		buttons := adviceButtons(&adviceAcceptFake{}, batch)
		if dismisser != nil {
			buttons.AdviceDismiss = dismisser
		}
		return buttons
	}

	with(dismiss, sentAdvice(nil)).Handle(t.Context(), bot, buttonAllowlist, pressQuery("advice:handled:5", 42))
	with(dismiss, sentAdvice(nil)).Handle(t.Context(), bot, buttonAllowlist, pressQuery("advice:not_needed:5", 42))
	with(dismiss, dismissed).Handle(t.Context(), bot, buttonAllowlist, pressQuery("advice:not_needed:5", 42))
	with(dismiss, resolved).Handle(t.Context(), bot, buttonAllowlist, pressQuery("advice:not_needed:5", 42))
	with(refused, sentAdvice(nil)).Handle(t.Context(), bot, buttonAllowlist, pressQuery("advice:not_needed:5", 42))
	with(nil, sentAdvice(nil)).Handle(t.Context(), bot, buttonAllowlist, pressQuery("advice:handled:5", 42))

	want := []string{"已標為已處理", "已標為不需要", "這則建議已略過", "這則建議已結案", "狀態不符", "收件匣未在執行中"}
	if !slices.Equal(bot.answers, want) {
		t.Fatalf("answers = %v, want %v", bot.answers, want)
	}
	if !slices.Equal(dismiss.ids, []int64{5, 5}) || !slices.Equal(dismiss.reasons, []domain.DismissReason{domain.DismissHandled, domain.DismissNotNeeded}) ||
		!slices.Equal(refused.reasons, []domain.DismissReason{domain.DismissNotNeeded}) {
		t.Fatalf("dismissed %v %v, refused %v", dismiss.ids, dismiss.reasons, refused.reasons)
	}
	if len(bot.keyboards) != 5 || slices.ContainsFunc(bot.keyboards, func(keyboard telegram.InlineKeyboardMarkup) bool { return len(keyboard.InlineKeyboard) != 0 }) {
		t.Fatalf("keyboards = %+v", bot.keyboards)
	}
}

// Feature: 建議通知按鈕
//
//	Scenario: 已略過或已結案的建議按加入待辦，回答與已處理／不需要相同並移除鍵盤，不呼叫加入待辦；加入時才變成已略過的建議也一樣
//	  Given 建議 5 已略過；另一份已結案；第三份按下時還開著，但加入待辦回狀態不符，之後讀到已略過
//	  When 各按 advice:add:5
//	  Then 依序回「這則建議已略過」「這則建議已結案」「這則建議已略過」，每次鍵盤都清空；加入待辦只在第三次被呼叫
//
// spectra-scenario: inbox-proactive-advice / Add on a dismissed advice
func Test_Buttons_AdviceAddOnAClosedAdvice(t *testing.T) {
	stamp := at("2026-11-22 14:00:00")
	dismissed, resolved := sentAdvice(nil), sentAdvice(nil)
	dismissed.DismissedAt, resolved.ResolvedAt = &stamp, &stamp
	accept := &adviceAcceptFake{}
	closing := &adviceAcceptFake{result: command.AdviceAccepted{Outcome: command.AdviceInvalidState}}
	bot := &botFake{}

	adviceButtons(accept, dismissed).Handle(t.Context(), bot, buttonAllowlist, pressQuery("advice:add:5", 42))
	adviceButtons(accept, resolved).Handle(t.Context(), bot, buttonAllowlist, pressQuery("advice:add:5", 42))
	closingButtons := adviceButtons(closing, sentAdvice(nil))
	closingButtons.Advice = &closingReaderFake{first: sentAdvice(nil), then: dismissed}
	closingButtons.Handle(t.Context(), bot, buttonAllowlist, pressQuery("advice:add:5", 42))

	want := []string{"這則建議已略過", "這則建議已結案", "這則建議已略過"}
	if !slices.Equal(bot.answers, want) || len(accept.calls) != 0 || len(closing.calls) != 1 {
		t.Fatalf("answers %v, calls %v %v", bot.answers, accept.calls, closing.calls)
	}
	if len(bot.keyboards) != 3 || slices.ContainsFunc(bot.keyboards, func(keyboard telegram.InlineKeyboardMarkup) bool { return len(keyboard.InlineKeyboard) != 0 }) {
		t.Fatalf("keyboards = %+v", bot.keyboards)
	}
}

// closingReaderFake reads first on the first Get and then on every later one.
type closingReaderFake struct {
	first, then domain.AdviceBatch
	reads       int
}

func (fake *closingReaderFake) Get(context.Context, int64) (domain.AdviceBatch, error) {
	fake.reads++
	if fake.reads == 1 {
		return fake.first, nil
	}
	return fake.then, nil
}

// Feature: 建議通知按鈕
//
//	Scenario: 來源正在加入待辦時按不需要，回「正在加入，請稍候」，鍵盤不變
//	  Given 開著的建議 5，略過處理器回 ErrProcessing
//	  When 按 advice:not_needed:5
//	  Then 回「正在加入，請稍候」，沒有改鍵盤
//
// spectra-scenario: inbox-proactive-advice / Dismiss while the source is being added
func Test_Buttons_AdviceDismissWhileAdding(t *testing.T) {
	buttons, bot := adviceButtons(&adviceAcceptFake{}, sentAdvice(nil)), &botFake{}
	buttons.AdviceDismiss = &adviceDismissFake{err: domain.ErrProcessing}

	buttons.Handle(t.Context(), bot, buttonAllowlist, pressQuery("advice:not_needed:5", 42))

	if !slices.Equal(bot.answers, []string{"正在加入，請稍候"}) || len(bot.keyboards) != 0 {
		t.Fatalf("answers %v, keyboards %+v", bot.answers, bot.keyboards)
	}
}
