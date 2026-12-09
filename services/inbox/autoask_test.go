package inbox_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"telebrain/application/userclient/unit_test/fake"
	domain "telebrain/domain/inbox"
	settingsdomain "telebrain/domain/settings"
	"telebrain/domain/userclient"
	"telebrain/services/inbox"
)

// autoSender is the user client of the owner's account: it records every send and never connects to Telegram.
type autoSender struct {
	mutex   sync.Mutex
	failure error
	calls   []autoSend
	started chan struct{}
}

type autoSend struct {
	chatID  int64
	topicID *int
	replyTo int64
	text    string
}

func (sender *autoSender) SendText(_ context.Context, chatID int64, topicID *int, replyTo int64, text string) (int64, error) {
	sender.mutex.Lock()
	defer sender.mutex.Unlock()
	sender.calls = append(sender.calls, autoSend{chatID, topicID, replyTo, text})
	if sender.failure != nil {
		return 0, sender.failure
	}
	return int64(7000 + len(sender.calls)), nil
}

func (sender *autoSender) sent() []autoSend {
	sender.mutex.Lock()
	defer sender.mutex.Unlock()
	return append([]autoSend(nil), sender.calls...)
}

// questionWriter is the isolated turn: it answers from a function and keeps what it was asked with.
type questionWriter struct {
	answer    func(snapshot string) (string, error)
	snapshots []string
	habits    [][]string
}

func (writer *questionWriter) Write(_ context.Context, snapshot string, habits ...string) (string, error) {
	writer.habits = append(writer.habits, habits)
	writer.snapshots = append(writer.snapshots, snapshot)
	return writer.answer(snapshot)
}

type autoNotice struct {
	text  string
	pause bool
}

type autoNotifier struct{ notices []autoNotice }

func (notifier *autoNotifier) Notice(_ context.Context, text string, pause bool) {
	notifier.notices = append(notifier.notices, autoNotice{text, pause})
}

const goodQuestion = "想確認一下，這次需要報價的數量大約多少呢？"

type autoFixture struct {
	*adviceFixture
	asker    *inbox.AutoAsker
	sender   *autoSender
	writer   *questionWriter
	notifier *autoNotifier
	settings *fake.Settings
	id       int64
}

// newAutoFixture delivers one advice of the whitelisted group chat (one counterpart message, one question) and lets 15
// minutes pass, so the advice is eligible unless a test takes that away.
func newAutoFixture(t *testing.T) *autoFixture {
	t.Helper()
	base := newAdviceFixture(t)
	base.config.Features.AdviceAutoAsk = true
	base.config.Inbox.GroupWhitelist = []settingsdomain.InboxWhitelistEntry{{ChatID: adviceChatID, AllowAutoAsk: true}}
	base.capture(t, domain.In, 1, 30, "請幫我報價")
	base.tick(t)
	fixture := &autoFixture{
		adviceFixture: base, sender: &autoSender{}, notifier: &autoNotifier{},
		writer:   &questionWriter{answer: func(string) (string, error) { return goodQuestion, nil }},
		settings: &fake.Settings{Result: settingsdomain.LoadResult{State: settingsdomain.LoadStateLoaded, Config: base.config}},
		id:       base.active(t)[0].ID,
	}
	fixture.asker = &inbox.AutoAsker{
		Facts: base.repository, Advice: base.repository, Outbound: base.outbound, Counts: base.outbound, Sender: fixture.sender,
		Writer: fixture.writer, Store: base.store, Settings: fixture.settings, Now: func() time.Time { return base.now },
	}
	base.now = base.now.Add(15 * time.Minute)
	return fixture
}

func (fixture *autoFixture) tickAsk(t *testing.T) {
	t.Helper()
	if err := fixture.asker.Tick(t.Context(), fixture.settings.Result.Config, fixture.notifier); err != nil {
		t.Fatal(err)
	}
}

func (fixture *autoFixture) records(t *testing.T) []domain.OutboundRecord {
	t.Helper()
	records, err := fixture.outbound.ListForAdvice(t.Context(), fixture.id)
	if err != nil {
		t.Fatal(err)
	}
	return records
}

// seedAuto records an automatic send of another advice' chat at the time given.
func (fixture *autoFixture) seedAuto(t *testing.T, chatID int64, at time.Time) {
	t.Helper()
	id, _, err := fixture.outbound.Begin(t.Context(), domain.NewOutbound{AdviceID: fixture.id, Origin: domain.OutboundAuto, Kind: domain.OutboundQuestion, Text: "舊的", ChatID: chatID}, at)
	if err != nil || fixture.outbound.MarkSent(t.Context(), id, at.Unix()) != nil {
		t.Fatalf("seed: %v", err)
	}
}

// Feature: 自動詢問
//
//	Scenario: 符合條件的建議以重寫的問題回覆對方最後一則訊息，並留下紀錄
//	  Given 開啟自動詢問、聊天允許、內容已 15 分鐘沒人處理的一則建議，重寫結果通過檢查
//	  When tick
//	  Then 送出「（助理代問）」加問題，回覆對方的訊息 1；紀錄為 auto、sent；重寫只拿到這則建議的輸入快照，沒有分析的問題；沒有任何通知
//
// spectra-scenario: advice-auto-ask / Successful automatic question
func Test_AutoAsker_SendsTheQuestionAsAReply(t *testing.T) {
	fixture := newAutoFixture(t)

	fixture.tickAsk(t)

	records := fixture.records(t)
	sent := fixture.sender.sent()
	if len(sent) != 1 || sent[0].chatID != adviceChatID || sent[0].replyTo != 1 || sent[0].topicID != nil || sent[0].text != "（助理代問）"+goodQuestion {
		t.Fatalf("sent %+v", sent)
	}
	if len(records) != 1 || records[0].Origin != domain.OutboundAuto || records[0].Status != domain.OutboundSent || records[0].TelegramMessageID == nil || records[0].Text != sent[0].text {
		t.Fatalf("records %+v", records)
	}
	batch := fixture.active(t)[0]
	if len(fixture.writer.snapshots) != 1 || fixture.writer.snapshots[0] != batch.InputSnapshot || strings.Contains(fixture.writer.snapshots[0], "範圍是什麼") || len(fixture.notifier.notices) != 0 {
		t.Fatalf("snapshots %q, notices %v", fixture.writer.snapshots, fixture.notifier.notices)
	}
	if batch.AutoAskFingerprint == nil || *batch.AutoAskFingerprint != domain.ContentFingerprint(batch.ResultJSON) {
		t.Fatalf("fingerprint %v", batch.AutoAskFingerprint)
	}
}

// Feature: 自動詢問
//
//	Scenario: 不合格的問題不送、記 rejected、通知一次，內容沒變時之後的 tick 不再嘗試
//	  Given 重寫結果是含電話號碼的問題
//	  When tick 兩次
//	  Then 沒有送出；一筆 rejected（原因 digits、帶問題文字供查看）；通知一次且帶暫停按鈕、不含問題文字；重寫只被呼叫一次
//
// spectra-scenario: advice-auto-ask / Question with a number run is rejected and not retried
func Test_AutoAsker_RejectsAQuestionThatFailsTheChecksOnlyOnce(t *testing.T) {
	fixture := newAutoFixture(t)
	fixture.writer.answer = func(string) (string, error) { return "請問電話 0912345678 方便嗎？", nil }

	fixture.tickAsk(t)
	fixture.now = fixture.now.Add(30 * time.Minute)
	fixture.tickAsk(t)

	records := fixture.records(t)
	if len(fixture.sender.sent()) != 0 || len(fixture.writer.snapshots) != 1 || len(records) != 1 || records[0].Status != domain.OutboundRejected || records[0].Error == nil || *records[0].Error != "digits" {
		t.Fatalf("sent %v, written %d, records %+v", fixture.sender.sent(), len(fixture.writer.snapshots), records)
	}
	if len(fixture.notifier.notices) != 1 || !fixture.notifier.notices[0].pause || strings.Contains(fixture.notifier.notices[0].text, "0912") || !strings.Contains(fixture.notifier.notices[0].text, "建議 A-") {
		t.Fatalf("notices %+v", fixture.notifier.notices)
	}
}

// Feature: 自動詢問
//
//	Scenario: 重寫失敗也算嘗試過：記 rejected（rewrite_failed）、通知一次、不重試
//	  Given 重寫的 turn 失敗
//	  When tick 兩次
//	  Then 沒有送出、一筆 rejected、一則通知、重寫只被呼叫一次
//
// spectra-scenario: advice-auto-ask / Question with a number run is rejected and not retried
func Test_AutoAsker_ARewriteFailureIsAnAttemptToo(t *testing.T) {
	fixture := newAutoFixture(t)
	fixture.writer.answer = func(string) (string, error) { return "", errors.New("agent exploded") }

	fixture.tickAsk(t)
	fixture.tickAsk(t)

	records := fixture.records(t)
	if len(fixture.sender.sent()) != 0 || len(fixture.writer.snapshots) != 1 || len(records) != 1 || *records[0].Error != "rewrite_failed" || len(fixture.notifier.notices) != 1 {
		t.Fatalf("records %+v, notices %v", records, fixture.notifier.notices)
	}
}

// Feature: 自動詢問
//
//	Scenario: 對方的新訊息讓內容改變、再安靜 10 分鐘後，被拒絕過的建議再嘗試一次
//	  Given 一則已被拒絕過的建議
//	  When 重新評估讓內容改變並認領新訊息，10 分鐘內 tick，之後再過 2 分鐘 tick
//	  Then 前一次沒有嘗試；後一次再嘗試，這次通過而送出
//
// spectra-scenario: advice-auto-ask / New counterpart message allows one more attempt
func Test_AutoAsker_ChangedContentGetsOneMoreAttempt(t *testing.T) {
	fixture := newAutoFixture(t)
	answers := []string{"請問電話 0912345678 方便嗎？", goodQuestion}
	fixture.writer.answer = func(string) (string, error) { next := answers[0]; answers = answers[1:]; return next, nil }
	fixture.tickAsk(t)
	updated := `{"decision":"suggest","duplicate_of":null,"summary":"對方補充了數量","facts":["要 500 台"],"questions":["交期是什麼時候？"],"next_step":"回覆","reply_draft":null}`
	changed, err := fixture.repository.CommitReevalUpdate(t.Context(), fixture.id, updated, 2, []domain.SourceRef{{ChatID: adviceChatID, MessageID: 2}}, fixture.now)

	fixture.now = fixture.now.Add(9 * time.Minute)
	fixture.tickAsk(t)
	tooEarly := len(fixture.writer.snapshots)
	fixture.now = fixture.now.Add(2 * time.Minute)
	fixture.tickAsk(t)

	if err != nil || !changed || tooEarly != 1 || len(fixture.writer.snapshots) != 2 || len(fixture.sender.sent()) != 1 {
		t.Fatalf("changed %v %v, written %d then %d, sent %v", changed, err, tooEarly, len(fixture.writer.snapshots), fixture.sender.sent())
	}
}

// Feature: 自動詢問
//
//	Scenario: 每天 50 則的上限擋住送出，而且不把內容標成已嘗試
//	  Given 今天已有 50 則自動送出（各隔 2 分鐘以上）
//	  When tick
//	  Then 沒有重寫、沒有送出、卡片沒有被標記已嘗試；上限過了（隔天）就會送
//
// spectra-scenario: advice-auto-ask / Daily limit stops sending
func Test_AutoAsker_TheDailyLimitStopsSendingWithoutMarkingAnAttempt(t *testing.T) {
	fixture := newAutoFixture(t)
	for index := range 50 {
		fixture.seedAuto(t, int64(-1000-index), fixture.now.Add(-time.Duration(2+index)*time.Minute))
	}
	// all fifty fall on the Taiwan day of now only while now is late enough in the day
	fixture.now = time.Date(2026, 11, 22, 23, 0, 0, 0, fixture.now.Location())

	fixture.tickAsk(t)

	if len(fixture.writer.snapshots) != 0 || len(fixture.sender.sent()) != 0 || fixture.active(t)[0].AutoAskFingerprint != nil {
		t.Fatalf("written %d, sent %v", len(fixture.writer.snapshots), fixture.sender.sent())
	}
}

// Feature: 自動詢問
//
//	Scenario: 每聊天每小時 6 則與 60 秒間隔
//	  Given 同一聊天一小時內已有 6 則自動送出；另一個情境是別的聊天 30 秒前剛送過
//	  When tick
//	  Then 前者不送、也不標記；後者不送，一分鐘後才送
//
// spectra-scenario: advice-auto-ask / Daily limit stops sending
func Test_AutoAsker_ChatHourAndGapLimits(t *testing.T) {
	crowded := newAutoFixture(t)
	for index := range 6 {
		crowded.seedAuto(t, adviceChatID, crowded.now.Add(-time.Duration(5+index*5)*time.Minute))
	}
	crowded.tickAsk(t)
	if len(crowded.sender.sent()) != 0 || crowded.active(t)[0].AutoAskFingerprint != nil {
		t.Fatalf("six in the chat: sent %v", crowded.sender.sent())
	}

	gap := newAutoFixture(t)
	gap.seedAuto(t, -999, gap.now.Add(-30*time.Second))
	gap.tickAsk(t)
	beforeGap := len(gap.sender.sent())
	gap.now = gap.now.Add(time.Minute)
	gap.tickAsk(t)
	if beforeGap != 0 || len(gap.sender.sent()) != 1 {
		t.Fatalf("gap: sent %d then %d", beforeGap, len(gap.sender.sent()))
	}
}

// Feature: 自動詢問
//
//	Scenario: 每張卡片最多 3 次、聊天沒勾選或功能關閉、擁有者介入後都不送
//	  Given 已送過 3 次的建議；另有聊天未勾選、功能關閉、擁有者之後在聊天發言、擁有者之後討論的情況
//	  When tick
//	  Then 都沒有重寫也沒有送出
//
// spectra-scenario: advice-auto-ask / Chat not allowed is never asked
// spectra-scenario: advice-auto-ask / Owner acted, so no automatic question
func Test_AutoAsker_StaysQuietWhenAnyConditionFails(t *testing.T) {
	tests := []struct {
		name  string
		setup func(*testing.T, *autoFixture)
	}{
		{"three asked already", func(t *testing.T, f *autoFixture) {
			for index := range 3 {
				f.seedAuto(t, -2000-int64(index), f.now.Add(-time.Duration(120+index)*time.Minute))
			}
		}},
		{"chat not allowed", func(_ *testing.T, f *autoFixture) {
			f.settings.Result.Config.Inbox.GroupWhitelist = []settingsdomain.InboxWhitelistEntry{{ChatID: adviceChatID}}
		}},
		{"feature off", func(_ *testing.T, f *autoFixture) { f.settings.Result.Config.Features.AdviceAutoAsk = false }},
		{"owner spoke in the chat", func(t *testing.T, f *autoFixture) { f.capture(t, domain.Out, 5, 5, "我自己回了") }},
		{"owner discussed the advice", func(t *testing.T, f *autoFixture) {
			if _, err := f.repository.RecordDiscussionMessage(t.Context(), domain.AdviceDiscussionMessage{AdviceID: f.id, Role: "user", Text: "討論", Via: "console", ChatID: homeChatID}, f.now.Add(-5*time.Minute)); err != nil {
				t.Fatal(err)
			}
		}},
		{"owner sent by hand", func(t *testing.T, f *autoFixture) {
			if _, _, err := f.outbound.Begin(t.Context(), domain.NewOutbound{AdviceID: f.id, Origin: domain.OutboundManual, Kind: domain.OutboundQuestion, Text: "手動", ChatID: adviceChatID}, f.now.Add(-5*time.Minute)); err != nil {
				t.Fatal(err)
			}
		}},
		{"owner changed the kind", func(t *testing.T, f *autoFixture) {
			if err := f.repository.SetKind(t.Context(), f.id, domain.KindAction, f.now.Add(-5*time.Minute)); err != nil {
				t.Fatal(err)
			}
		}},
		{"content is nine minutes old", func(_ *testing.T, f *autoFixture) { f.now = f.now.Add(-6 * time.Minute) }},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			fixture := newAutoFixture(t)
			testCase.setup(t, fixture)

			fixture.tickAsk(t)

			if len(fixture.writer.snapshots) != 0 || len(fixture.sender.sent()) != 0 {
				t.Fatalf("written %d, sent %v", len(fixture.writer.snapshots), fixture.sender.sent())
			}
		})
	}
}

// Feature: 自動詢問
//
//	Scenario: 待釐清問題全部已回答的建議不自動詢問；還有一題沒回答時照常詢問
//	  Given 兩題待釐清問題的建議，一張兩題都已回答、一張只回答第一題
//	  When tick
//	  Then 全部已回答的沒有重寫也沒有送出；部分回答的送出一次
//
// spectra-scenario: advice-auto-ask / All questions answered, no automatic question
func Test_AutoAsker_AsksOnlyWhileAQuestionIsUnanswered(t *testing.T) {
	const twoQuestions = `{"decision":"suggest","summary":"對方請確認範圍","questions":["範圍是什麼？","交期呢？"],"next_step":"回覆釐清"}`
	for _, testCase := range []struct {
		name    string
		answers string
		want    int
	}{
		{"every question answered", `{"0":"整批","1":"週五"}`, 0},
		{"one question left", `{"0":"整批"}`, 1},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			fixture := newAutoFixture(t)
			proposal, answers := `{}`, testCase.answers
			set, setErr := fixture.repository.SetProposal(t.Context(), fixture.id, &proposal, &answers, fixture.now)
			adopted, adoptErr := fixture.repository.AdoptDraft(t.Context(), fixture.id, twoQuestions, false, fixture.now.Add(-time.Hour))
			if setErr != nil || adoptErr != nil || !set || !adopted {
				t.Fatalf("set %v (%v), adopted %v (%v)", set, setErr, adopted, adoptErr)
			}

			fixture.tickAsk(t)

			if len(fixture.writer.snapshots) != testCase.want || len(fixture.sender.sent()) != testCase.want {
				t.Fatalf("written %d, sent %v, want %d", len(fixture.writer.snapshots), fixture.sender.sent(), testCase.want)
			}
		})
	}
}

// Feature: 自動詢問
//
//	Scenario: 產生的文字前面帶說明時，只檢查並送出最後一個非空白行
//	  Given 重寫結果是說明段落、「我的提問：」與最後一行問題
//	  When tick
//	  Then 送出「（助理代問）」加最後一行；紀錄為 sent；沒有通知
//
// spectra-scenario: advice-auto-ask / Explanation before the question is dropped
func Test_AutoAsker_SendsOnlyTheLastLineOfTheAnswer(t *testing.T) {
	fixture := newAutoFixture(t)
	const question = "想確認一下，新版要以哪一份規格為準呢？"
	fixture.writer.answer = func(string) (string, error) {
		return "對方請擁有者重做，需要先知道規格。\n\n我的提問：\n" + question + "\n", nil
	}

	fixture.tickAsk(t)

	sent, records := fixture.sender.sent(), fixture.records(t)
	if len(sent) != 1 || sent[0].text != "（助理代問）"+question || len(records) != 1 || records[0].Status != domain.OutboundSent || len(fixture.notifier.notices) != 0 {
		t.Fatalf("sent %+v, records %+v, notices %v", sent, records, fixture.notifier.notices)
	}
}

// Feature: 自動詢問
//
//	Scenario: Telegram 限流（flood wait、peer flood）記 failed、把功能存成關閉並立刻通知「自動詢問已暫停」；其他失敗通知一次、功能不關；都不重試
//	  Given 假的 user client 回 flood wait 120、peer flood 與一般錯誤
//	  When tick 兩次
//	  Then 前兩者：failed、設定被存成 features.advice_auto_ask=false、一則不帶按鈕的「自動詢問已暫停」通知、只呼叫送出一次；後者：failed、設定仍開、一則帶按鈕的通知
//
// spectra-scenario: advice-auto-ask / Flood wait pauses automatic asking
func Test_AutoAsker_TelegramLimitsPauseTheFeature(t *testing.T) {
	tests := []struct {
		name    string
		failure error
		code    string
		paused  bool
	}{
		{"flood wait", &userclient.FloodWaitError{Seconds: 120}, "flood_wait_120", true},
		{"peer flood", &userclient.PeerFloodError{}, "peer_flood", true},
		{"other failure", errors.New("rpc boom"), "send_failed", false},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			fixture := newAutoFixture(t)
			fixture.sender.failure = testCase.failure

			fixture.tickAsk(t)
			fixture.tickAsk(t)

			records := fixture.records(t)
			stillOn := fixture.settings.Result.Config.Features.AdviceAutoAsk
			if len(fixture.sender.sent()) != 1 || len(records) != 1 || records[0].Status != domain.OutboundFailed || *records[0].Error != testCase.code || stillOn == testCase.paused || len(fixture.notifier.notices) != 1 {
				t.Fatalf("sent %d, records %+v, still on %v, notices %v", len(fixture.sender.sent()), records, stillOn, fixture.notifier.notices)
			}
			notice := fixture.notifier.notices[0]
			if testCase.paused && (notice.pause || !strings.Contains(notice.text, "自動詢問已暫停")) || !testCase.paused && !notice.pause {
				t.Fatalf("notice %+v", notice)
			}
		})
	}
}

// Feature: 自動詢問
//
//	Scenario: 重寫期間功能被關掉時送出前重讀開關，不送、記 rejected（paused）、不通知
//	  Given 重寫的 turn 回來之前擁有者把功能關了
//	  When tick
//	  Then 沒有送出；一筆 rejected 原因 paused；沒有通知
//
// spectra-scenario: advice-auto-ask / Successful automatic question
func Test_AutoAsker_ReadsTheSwitchAgainRightBeforeSending(t *testing.T) {
	fixture := newAutoFixture(t)
	fixture.writer.answer = func(string) (string, error) {
		config := fixture.settings.Result.Config
		config.Features.AdviceAutoAsk = false
		_ = fixture.settings.Save(context.Background(), config)
		return goodQuestion, nil
	}

	fixture.tickAsk(t)

	records := fixture.records(t)
	if len(fixture.sender.sent()) != 0 || len(records) != 1 || records[0].Status != domain.OutboundRejected || *records[0].Error != "paused" || len(fixture.notifier.notices) != 0 {
		t.Fatalf("records %+v, notices %v", records, fixture.notifier.notices)
	}
}

// Feature: 自動詢問
//
//	Scenario: 建議的 tick 結尾跑自動詢問，通知經過綁定的 bot 送到主話題並帶暫停按鈕
//	  Given 綁了 bot 的 runner 與重寫結果不合格的建議
//	  When runner tick
//	  Then 主話題多一則「沒有自動送出」的通知，按鈕的資料是固定的暫停代碼
//
// spectra-scenario: advice-auto-ask / Question with a number run is rejected and not retried
func Test_AdviceRunner_Tick_RunsAutomaticAsking(t *testing.T) {
	fixture := newAutoFixture(t)
	fixture.runner.AutoAsk = fixture.asker
	fixture.writer.answer = func(string) (string, error) { return "請問電話 0912345678 方便嗎？", nil }

	fixture.tick(t)

	notices := fixture.chat.notices()
	last := notices[len(notices)-1]
	if !strings.Contains(last.text, "這則沒有自動送出") || last.chatID != homeChatID || len(last.keyboard.InlineKeyboard) != 1 || last.keyboard.InlineKeyboard[0][0].CallbackData != inbox.PauseAutoAskData {
		t.Fatalf("notices %+v", notices)
	}
}

// Feature: 自動詢問的每小時彙整
//
//	Scenario: 過了整點，上一小時有自動送出就彙整成一則（聊天、問題、建議編號 n/3、今天累計）帶暫停按鈕；同一小時只發一次；沒有自動送出的整點不發；程序剛啟動那一輪只記下時間
//	  Given 啟動前一小時有一筆自動送出，14:15 第一輪 tick 送了一則問題
//	  When 15:05 tick、15:30 tick、16:05 tick
//	  Then 第一輪沒有彙整；15:05 發一則彙整（14:00–15:00、工作群、問題、建議編號 2/3（連同啟動前那一筆）、今天已代問 2/50、帶暫停按鈕）；15:30 與 16:05 都沒有新的彙整
//
// spectra-scenario: advice-auto-ask / Quiet hour sends no digest
func Test_AutoAsker_SendsOneDigestAfterAnHourWithAutomaticSends(t *testing.T) {
	fixture := newAutoFixture(t)
	fixture.seedAuto(t, -999, fixture.now.Add(-45*time.Minute))
	fixture.tickAsk(t)
	atStart := len(fixture.notifier.notices)

	fixture.now = fixture.now.Add(50 * time.Minute)
	fixture.tickAsk(t)
	afterTheHour := append([]autoNotice(nil), fixture.notifier.notices...)
	fixture.now = fixture.now.Add(25 * time.Minute)
	fixture.tickAsk(t)
	sameHour := len(fixture.notifier.notices)
	fixture.now = fixture.now.Add(35 * time.Minute)
	fixture.tickAsk(t)

	if atStart != 0 || len(afterTheHour) != 1 || sameHour != 1 || len(fixture.notifier.notices) != 1 {
		t.Fatalf("notices at start %d, after the hour %v, same hour %d, quiet hour %d", atStart, afterTheHour, sameHour, len(fixture.notifier.notices))
	}
	digest := afterTheHour[0]
	for _, want := range []string{"14:00–15:00", "工作群", goodQuestion, "建議 A-", "2/3", "今天已代問 2/50"} {
		if !strings.Contains(digest.text, want) {
			t.Errorf("the digest lacks %q:\n%s", want, digest.text)
		}
	}
	if !digest.pause || strings.Contains(digest.text, "（助理代問）") {
		t.Fatalf("digest %+v", digest)
	}
}
