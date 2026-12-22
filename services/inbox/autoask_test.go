package inbox_test

import (
	"context"
	"encoding/json"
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

type autoNotice struct {
	text     string
	pause    bool
	subjects []string
}

type autoNotifier struct{ notices []autoNotice }

func (notifier *autoNotifier) Notice(_ context.Context, text string, pause bool, subjects []string) {
	notifier.notices = append(notifier.notices, autoNotice{text, pause, subjects})
}

// goodDraft is the reply draft of the advice every fixture delivers.
const goodDraft = "想確認一下，這次需要報價的數量大約多少呢？"

// draftResult is an analysis result holding the draft.
func draftResult(draft string) string {
	encoded, _ := json.Marshal(draft)
	return `{"decision":"suggest","title":"確認活動範圍","duplicate_of":null,"summary":"對方請確認範圍","facts":["來源有請求"],"questions":["範圍是什麼？"],"next_step":"回覆釐清","reply_draft":` + string(encoded) + `}`
}

type autoFixture struct {
	*adviceFixture
	asker    *inbox.AutoAsker
	sender   *autoSender
	notifier *autoNotifier
	settings *fake.Settings
	id       int64
}

// newAutoFixture delivers one advice of the whitelisted group chat (one counterpart message, the draft goodDraft) and
// lets 15 minutes pass, so the advice is eligible unless a test takes that away.
func newAutoFixture(t *testing.T) *autoFixture { return newAutoFixtureWithDraft(t, goodDraft) }

func newAutoFixtureWithDraft(t *testing.T, draft string) *autoFixture {
	return newAutoFixtureAnalyzed(t, draft, true)
}

// newAutoFixtureAnalyzed lets the chat allow automatic asking already at the analysis, or only after it.
func newAutoFixtureAnalyzed(t *testing.T, draft string, allowedAtAnalysis bool) *autoFixture {
	t.Helper()
	return newAutoFixtureSeeded(t, draft, allowedAtAnalysis, func(base *adviceFixture) { base.capture(t, domain.In, 1, 30, "請幫我報價") })
}

// newAutoFixtureSeeded is newAutoFixtureAnalyzed with the first message of the chat captured by seed.
func newAutoFixtureSeeded(t *testing.T, draft string, allowedAtAnalysis bool, seed func(*adviceFixture)) *autoFixture {
	t.Helper()
	base := newAdviceFixture(t)
	base.config.Features.AdviceAutoAsk = true
	base.config.Inbox.GroupWhitelist = []settingsdomain.InboxWhitelistEntry{{ChatID: adviceChatID, AllowAutoAsk: allowedAtAnalysis}}
	base.script.analyze = func(context.Context, string, []domain.OpenSuggestion) (string, error) { return draftResult(draft), nil }
	seed(base)
	base.tick(t)
	base.config.Inbox.GroupWhitelist[0].AllowAutoAsk = true
	fixture := &autoFixture{
		adviceFixture: base, sender: &autoSender{}, notifier: &autoNotifier{},
		settings: &fake.Settings{Result: settingsdomain.LoadResult{State: settingsdomain.LoadStateLoaded, Config: base.config}},
		id:       base.active(t)[0].ID,
	}
	fixture.asker = &inbox.AutoAsker{
		Facts: base.repository, Advice: base.repository, Outbound: base.outbound, Counts: base.outbound, Sender: fixture.sender,
		Store: base.store, Settings: fixture.settings, Now: func() time.Time { return base.now },
	}
	base.now = base.now.Add(15 * time.Minute)
	return fixture
}

// redraft is a re-evaluation that replaces the draft and takes in message 2.
func (fixture *autoFixture) redraft(t *testing.T, draft string) {
	t.Helper()
	changed, err := fixture.repository.CommitReevalUpdate(t.Context(), fixture.id, domain.AdviceState{}, draftResult(draft), 2, []domain.SourceRef{{ChatID: adviceChatID, MessageID: 2}}, fixture.now)
	if err != nil || !changed {
		t.Fatalf("redraft: %v %v", changed, err)
	}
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

// Feature: 自動送出回覆草稿
//
//	Scenario: 符合條件的建議把回覆草稿加前綴回覆對方最後一則訊息，並留下紀錄（advice-auto-ask: Automatic question is sent with limits）
//	  Given 開啟自動詢問、聊天允許、內容 15 分鐘沒人處理、草稿兩行含日期與問句
//	  When tick
//	  Then 送出「（助理代回）」加草稿（換行保留），回覆訊息 1；紀錄為 auto、draft、sent；沒有通知
//
// spectra-scenario: advice-auto-ask / Successful automatic question
// spectra-scenario: advice-auto-ask / Multi-line draft with a date passes
func Test_AutoAsker_SendsTheDraftAsAReply(t *testing.T) {
	const draft = "我排在 12/11，文件 Friday 前給你。\n這樣排可以嗎？"
	fixture := newAutoFixtureWithDraft(t, draft)

	fixture.tickAsk(t)

	records, sent := fixture.records(t), fixture.sender.sent()
	if len(sent) != 1 || sent[0].chatID != adviceChatID || sent[0].replyTo != 1 || sent[0].topicID != nil || sent[0].text != "（助理代回）"+draft {
		t.Fatalf("sent %+v", sent)
	}
	if len(records) != 1 || records[0].Origin != domain.OutboundAuto || records[0].Kind != domain.OutboundDraft || records[0].Status != domain.OutboundSent || records[0].TelegramMessageID == nil || records[0].Text != sent[0].text {
		t.Fatalf("records %+v", records)
	}
	batch := fixture.active(t)[0]
	if len(fixture.notifier.notices) != 0 || batch.AutoAskFingerprint == nil || *batch.AutoAskFingerprint != domain.ContentFingerprint(batch.ResultJSON) {
		t.Fatalf("notices %v, fingerprint %v", fixture.notifier.notices, batch.AutoAskFingerprint)
	}
}

// Feature: 自動送出回覆草稿
//
//	Scenario: 不合格的草稿不送、記 rejected、通知一次，草稿沒變不再試，改了才試（advice-auto-ask: Reply draft is strictly checked before an automatic send）
//	  Given 含電話號碼的草稿
//	  When tick 兩次，之後重新評估換成合格草稿、再安靜 11 分鐘後 tick
//	  Then 前兩次只有一筆 rejected（long_number）與一則帶原因、不含草稿文字、帶暫停按鈕的通知；換草稿後送出一次
//
// spectra-scenario: advice-auto-ask / Phone number is rejected
func Test_AutoAsker_RejectsADraftOnceUntilItChanges(t *testing.T) {
	fixture := newAutoFixtureWithDraft(t, "方便留個電話嗎？我的是 0912-345-678")

	fixture.tickAsk(t)
	fixture.now = fixture.now.Add(30 * time.Minute)
	fixture.tickAsk(t)

	records := fixture.records(t)
	if len(fixture.sender.sent()) != 0 || len(records) != 1 || records[0].Status != domain.OutboundRejected || records[0].Error == nil || *records[0].Error != "long_number" {
		t.Fatalf("sent %v, records %+v", fixture.sender.sent(), records)
	}
	if len(fixture.notifier.notices) != 1 {
		t.Fatalf("notices %+v", fixture.notifier.notices)
	}
	notice := fixture.notifier.notices[0]
	if !notice.pause || strings.Contains(notice.text, "0912") || !strings.Contains(notice.text, "建議 A-1 的草稿沒自動送：含 5 位以上的數字") {
		t.Fatalf("notice %+v", notice)
	}

	fixture.redraft(t, goodDraft)
	fixture.now = fixture.now.Add(11 * time.Minute)
	fixture.tickAsk(t)

	if sent := fixture.sender.sent(); len(sent) != 1 || sent[0].text != "（助理代回）"+goodDraft {
		t.Fatalf("sent %+v", sent)
	}
}

// Feature: 自動送出回覆草稿
//
//	Scenario: 沒有問句或沒有草稿的建議不符合資格（advice-auto-ask: Eligibility for an automatic question）
//	  Given 草稿沒有問號，或沒有草稿
//	  When tick
//	  Then 不送、不記錄、不標記嘗試、不通知
//
// spectra-scenario: advice-auto-ask / Draft without a question is not sent
func Test_AutoAsker_LeavesADraftWithoutAQuestion(t *testing.T) {
	for _, draft := range []string{"好的，我這邊先處理", ""} {
		fixture := newAutoFixtureWithDraft(t, draft)

		fixture.tickAsk(t)

		if len(fixture.sender.sent()) != 0 || len(fixture.records(t)) != 0 || fixture.active(t)[0].AutoAskFingerprint != nil || len(fixture.notifier.notices) != 0 {
			t.Errorf("draft %q: sent %v, records %+v", draft, fixture.sender.sent(), fixture.records(t))
		}
	}
}

// Feature: 自動送出回覆草稿
//
//	Scenario: 對話裡的助理訊息（新舊前綴）不再自動回（advice-auto-ask: Eligibility for an automatic question）
//	  Given 建議的輸入是以「（助理代問）」或「（助理代回）」開頭的對方訊息
//	  When tick
//	  Then 不送
func Test_AutoAsker_DoesNotAnswerAnotherAssistant(t *testing.T) {
	for _, prefix := range []string{"（助理代問）", "（助理代回）"} {
		base := newAdviceFixture(t)
		base.config.Features.AdviceAutoAsk = true
		base.config.Inbox.GroupWhitelist = []settingsdomain.InboxWhitelistEntry{{ChatID: adviceChatID, AllowAutoAsk: true}}
		base.script.analyze = func(context.Context, string, []domain.OpenSuggestion) (string, error) {
			return draftResult(goodDraft), nil
		}
		base.capture(t, domain.In, 1, 30, prefix+"請問何時方便？")
		base.tick(t)
		sender := &autoSender{}
		asker := &inbox.AutoAsker{
			Facts: base.repository, Advice: base.repository, Outbound: base.outbound, Counts: base.outbound, Sender: sender,
			Store: base.store, Settings: &fake.Settings{Result: settingsdomain.LoadResult{State: settingsdomain.LoadStateLoaded, Config: base.config}},
			Now: func() time.Time { return base.now },
		}
		base.now = base.now.Add(15 * time.Minute)

		if err := asker.Tick(t.Context(), base.config, &autoNotifier{}); err != nil || len(sender.sent()) != 0 {
			t.Errorf("%s: sent %v (%v)", prefix, sender.sent(), err)
		}
	}
}

// Feature: 自動送出回覆草稿
//
//	Scenario: 每天 50 則的上限擋住送出，而且不把內容標成已嘗試（advice-auto-ask: Automatic question is sent with limits）
//	  Given 今天已有 50 則自動送出
//	  When tick
//	  Then 沒有送出、卡片沒有被標記已嘗試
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

	if len(fixture.sender.sent()) != 0 || fixture.active(t)[0].AutoAskFingerprint != nil {
		t.Fatalf("sent %v", fixture.sender.sent())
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
//	  Then 都沒有送出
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

			if len(fixture.sender.sent()) != 0 {
				t.Fatalf("sent %v", fixture.sender.sent())
			}
		})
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

// Feature: 自動送出回覆草稿
//
//	Scenario: 送出前重讀開關：已被關掉就不送、記 rejected（paused）、不通知（advice-auto-ask: Automatic question is sent with limits）
//	  Given 儲存的設定已關閉自動詢問，這一輪拿到的仍是開啟
//	  When tick
//	  Then 沒有送出；一筆 rejected 原因 paused；沒有通知
//
// spectra-scenario: advice-auto-ask / Successful automatic question
func Test_AutoAsker_ReadsTheSwitchAgainRightBeforeSending(t *testing.T) {
	fixture := newAutoFixture(t)
	read := fixture.settings.Result.Config
	stored := read
	stored.Features.AdviceAutoAsk = false
	if err := fixture.settings.Save(t.Context(), stored); err != nil {
		t.Fatal(err)
	}

	if err := fixture.asker.Tick(t.Context(), read, fixture.notifier); err != nil {
		t.Fatal(err)
	}

	records := fixture.records(t)
	if len(fixture.sender.sent()) != 0 || len(records) != 1 || records[0].Status != domain.OutboundRejected || *records[0].Error != "paused" || len(fixture.notifier.notices) != 0 {
		t.Fatalf("records %+v, notices %v", records, fixture.notifier.notices)
	}
}

// Feature: 自動送出回覆草稿
//
//	Scenario: 建議的 tick 結尾跑自動詢問，通知經過綁定的 bot 送到主話題並帶暫停按鈕（advice-auto-ask: Reply draft is strictly checked before an automatic send）
//	  Given 綁了 bot 的 runner 與草稿不合格的建議
//	  When runner tick
//	  Then 主話題多一則「沒有自動送出」的通知，按鈕的資料是固定的暫停代碼
//
// spectra-scenario: advice-auto-ask / Phone number is rejected
func Test_AdviceRunner_Tick_RunsAutomaticAsking(t *testing.T) {
	fixture := newAutoFixtureWithDraft(t, "請問電話 0912345678 方便嗎？")
	fixture.runner.AutoAsk = fixture.asker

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
//	  Given 啟動前一小時有一筆自動送出，14:15 第一輪 tick 送了一則草稿
//	  When 15:05 tick、15:30 tick、16:05 tick
//	  Then 第一輪沒有彙整；15:05 發一則彙整（14:00–15:00、工作群、問題、建議編號 2/3（連同啟動前那一筆）、今天已代回 2/50、帶暫停按鈕）；15:30 與 16:05 都沒有新的彙整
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
	for _, want := range []string{"14:00–15:00", "工作群", goodDraft, "建議 A-", "2/3", "今天已代回 2/50"} {
		if !strings.Contains(digest.text, want) {
			t.Errorf("the digest lacks %q:\n%s", want, digest.text)
		}
	}
	if !digest.pause || strings.Contains(digest.text, "（助理代回）") {
		t.Fatalf("digest %+v", digest)
	}
}

// Feature: 自動送過的建議不自動結案
//
//	Scenario: 對方回覆後重新評估判結束，建議仍開著等擁有者，不改通知、不再自動送（advice-auto-ask: Advice with automatic sends is not auto-resolved）
//	  Given 已自動送出一次的建議，一小時後對方回「好的，那麻煩你週五前給我」
//	  When tick 重新評估回 resolved（整組路徑；單則路徑要擁有者也回過話），之後草稿換新、安靜兩小時再 tick
//	  Then 判定等級是「自動送出後」（單則是「有擁有者回覆」）；建議沒結案、標記等擁有者、通知沒被改成已結案；沒有第二次送出
//
// spectra-scenario: advice-auto-ask / Finished conversation stays in the inbox
// spectra-scenario: inbox-proactive-advice / Finished conversation after an automatic send is marked, not resolved
func Test_AutoAsker_AFinishedConversationWaitsForTheOwner(t *testing.T) {
	for _, single := range []bool{false, true} {
		fixture := newAutoFixture(t)
		fixture.runner.Outbound = fixture.outbound
		fixture.tickAsk(t)
		fixture.now = fixture.now.Add(time.Hour)
		fixture.capture(t, domain.In, 2, 1, "好的，那麻煩你週五前給我")
		fixture.decide(fixture.id, `"decision":"resolved"`, 2)
		level, want := domain.ReevalFollowUp, domain.ReevalAfterAutoSend
		if single {
			want = domain.ReevalWithReply
			fixture.capture(t, domain.Out, 3, 1, "收到")
			fixture.age(t, fixture.id)
			fixture.script.reevaluat = func(context.Context, string, bool) (string, error) { return `{"decision":"resolved"}`, nil }
		}

		fixture.tick(t)

		if single {
			level = fixture.script.level
		} else if len(fixture.script.levels) == 1 {
			level = fixture.script.levels[0][fixture.id]
		}
		after := statusOf(t, fixture.adviceFixture, fixture.id)
		if level != want || after.ResolvedAt != nil || !after.AwaitingOwner() || after.LastError != nil || len(fixture.chat.edits) != 0 {
			t.Fatalf("single %v: level %v, resolved %v, awaiting %v, error %v, edits %v", single, level, after.ResolvedAt, after.AwaitingOwner(), after.LastError, fixture.chat.edits)
		}

		fixture.redraft(t, "週五前給你，格式用 PDF 可以嗎？")
		fixture.now = fixture.now.Add(2 * time.Hour)
		fixture.tickAsk(t)

		if records := fixture.records(t); len(records) != 1 {
			t.Fatalf("single %v: records %+v", single, records)
		}
	}
}

// Feature: 自動送出的草稿只看自己的聊天
//
//	Scenario: 限縮前分析出的草稿永遠不自動送，重新評估換稿也不會；限縮下分析的建議換稿後仍可送（advice-auto-ask: Drafts that may be sent automatically see only their own chat）
//	  Given 一則在聊天允許自動詢問之前分析的建議，與一則在允許之後分析的
//	  When 允許自動詢問後 tick，重新評估換稿，安靜 11 分鐘後再 tick
//	  Then 前者沒有任何寄送紀錄；後者兩次各送出一則
//
// spectra-scenario: advice-auto-ask / Draft written before the restriction is not sent
func Test_AutoAsker_SendsOnlyDraftsWrittenKnowingTheirOwnChatOnly(t *testing.T) {
	for _, allowedAtAnalysis := range []bool{false, true} {
		fixture := newAutoFixtureAnalyzed(t, goodDraft, allowedAtAnalysis)

		fixture.tickAsk(t)
		fixture.redraft(t, "數量改成一批可以嗎？")
		fixture.now = fixture.now.Add(11 * time.Minute)
		fixture.tickAsk(t)

		want := 0
		if allowedAtAnalysis {
			want = 2
		}
		if records := fixture.records(t); len(records) != want {
			t.Fatalf("allowed at analysis %v: records %+v", allowedAtAnalysis, records)
		}
	}
}

// unaddressedFixture is an advice that owns only an unaddressed group message, as the earlier screening could make: the
// advice is made from message 1 addressed to the owner, and the chat log the asker reads holds message 1 unaddressed.
func unaddressedFixture(t *testing.T) *autoFixture {
	t.Helper()
	fixture := newAutoFixtureSeeded(t, goodDraft, true, func(base *adviceFixture) {
		base.captureGroup(t, 1, nil, 30, "請幫我報價", &domain.ToOwner{Kind: domain.AddressedByMention})
	})
	fixture.asker.Store = inbox.NewStore(inbox.Root(t.TempDir()))
	fixture.logGroup(t, 1, 30, "請幫我報價", nil)
	return fixture
}

// logGroup stores a group message of someone else in the chat log the asker reads, addressed as to says.
func (fixture *autoFixture) logGroup(t *testing.T, id int64, minutesAgo int, text string, to *domain.ToOwner) {
	t.Helper()
	if _, err := fixture.asker.Store.Append(groupRecord(fixture.now, id, nil, minutesAgo, text, to)); err != nil {
		t.Fatal(err)
	}
}

// attempted is whether an automatic attempt was marked for the advice.
func (fixture *autoFixture) attempted(t *testing.T) bool {
	t.Helper()
	batch, err := fixture.repository.Get(t.Context(), fixture.id)
	if err != nil {
		t.Fatal(err)
	}
	return batch.AutoAskFingerprint != nil
}

// Feature: 自動詢問只回應點名擁有者的訊息
//
//	Scenario: 建議擁有的訊息全是沒點名擁有者的群組訊息時，不用擁有者帳號發訊、不記嘗試，之後有點名的訊息併進來才可能自動問；時間到了也一樣
//	  Given 群組允許自動詢問，建議 1 只擁有沒點名的訊息 1（之前的初篩做出來的建議），草稿有問句，內容已放超過等待時間
//	  When 自動詢問 tick，之後一則點名擁有者的訊息 2 併進建議再 tick
//	  Then 第一次沒送出、沒有送出紀錄、沒記嘗試；第二次送出
//
// spectra-scenario: advice-auto-ask / Talk between others is never answered automatically
// spectra-scenario: advice-auto-ask / Naming the owner later allows it
func Test_AutoAsker_NeverAnswersTalkBetweenOthers(t *testing.T) {
	fixture := unaddressedFixture(t)

	fixture.tickAsk(t)
	quiet := len(fixture.sender.sent()) == 0 && len(fixture.records(t)) == 0 && !fixture.attempted(t)
	fixture.logGroup(t, 2, 10, "Power 報價好了嗎", &domain.ToOwner{Kind: domain.AddressedByAlias, Alias: "Power"})
	fixture.redraft(t, goodDraft)
	fixture.now = fixture.now.Add(15 * time.Minute)
	fixture.tickAsk(t)

	if !quiet {
		t.Fatalf("an advice of unaddressed talk was asked: sent %v, attempted %v", fixture.sender.sent(), fixture.attempted(t))
	}
	if sent := fixture.sender.sent(); len(sent) != 1 {
		t.Fatalf("after the owner was named, sent %v", sent)
	}
}

// Feature: 自動詢問只回應點名擁有者的訊息
//
//	Scenario: 找不到建議擁有的訊息時不送、不記嘗試；直接聊天的建議不受這條影響
//	  Given 群組建議擁有沒點名的訊息；聊天紀錄讀不到那則訊息；另一次同一則建議在直接聊天的白名單
//	  When 自動詢問 tick
//	  Then 讀不到時沒送出、沒記嘗試；直接聊天照常送出
//
// spectra-scenario: advice-auto-ask / Talk between others is never answered automatically
func Test_AutoAsker_NeedsAMessageItCanFindAndDirectChatsAreNotAffected(t *testing.T) {
	missing := unaddressedFixture(t)
	missing.asker.Store = inbox.NewStore(inbox.Root(t.TempDir()))
	direct := unaddressedFixture(t)
	direct.settings.Result.Config.Inbox.GroupWhitelist = nil
	direct.settings.Result.Config.Inbox.DMWhitelist = []settingsdomain.InboxWhitelistEntry{{ChatID: adviceChatID, AllowAutoAsk: true}}

	missing.tickAsk(t)
	direct.tickAsk(t)

	if len(missing.sender.sent()) != 0 || missing.attempted(t) {
		t.Errorf("asked about messages that cannot be found: sent %v", missing.sender.sent())
	}
	if len(direct.sender.sent()) != 1 {
		t.Errorf("a direct chat was held back: sent %v", direct.sender.sent())
	}
}
