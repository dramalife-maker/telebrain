package inbox_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"telebrain/database/repository"
	domain "telebrain/domain/inbox"
	"telebrain/domain/reminder"
	"telebrain/services/inbox"
	reminders "telebrain/services/reminder"

	"gorm.io/gorm"
)

// reminderRecords reads every reminder record as "source subject".
func reminderRecords(t *testing.T, db *gorm.DB) []string {
	t.Helper()
	notices, err := repository.NewReminderNoticeRepository(db).Notices(t.Context(), at("2000-01-01 00:00:00"))
	if err != nil {
		t.Fatal(err)
	}
	records := make([]string, 0, len(notices))
	for _, notice := range notices {
		records = append(records, string(notice.Source)+" "+notice.Subject)
	}
	return records
}

// Feature: 共用提醒投遞層
//
//	Scenario: 晚上分析出的 Advice 等到早上才推送，推送後記下 advice 對象
//	  Given 提醒時段 08:00–21:00，白名單群組 21:30 有一則請求
//	  When 22:00 tick，隔天 08:00 再 tick
//	  Then 22:00 已分析但沒有推送；08:00 推送一則，並記下 advice 的對象
//
// spectra-scenario: reminder-delivery / Advice found at night waits for the morning
func Test_AdviceRunner_WaitsForTheReminderHours(t *testing.T) {
	fixture := newAdviceFixture(t)
	fixture.runner.Reminders = reminders.NewDelivery(repository.NewReminderNoticeRepository(fixture.db))
	fixture.now = at("2026-11-22 22:00:00")
	fixture.capture(t, domain.In, 500, 30, "@alice 請確認活動名單範圍")

	night := fixture.tick(t)
	analyzed, _, _ := fixture.script.counts()
	nightNotices := len(fixture.chat.notices())
	fixture.now = at("2026-11-23 08:00:00")
	morning := fixture.tick(t)

	active := fixture.active(t)
	if night != 0 || analyzed != 1 || nightNotices != 0 || morning != 1 || len(fixture.chat.notices()) != 1 || len(active) != 1 {
		t.Fatalf("night %d (analyzed %d, notices %d), morning %d, notices %d, active %d", night, analyzed, nightNotices, morning, len(fixture.chat.notices()), len(active))
	}
	records := reminderRecords(t, fixture.db)
	if len(records) != 1 || records[0] != "advice "+reminder.AdviceSubject(active[0].ID) {
		t.Fatalf("records %v", records)
	}
}

// Feature: 共用提醒投遞層
//
//	Scenario: 夜裡留著的自動詢問通知在時段開始時合成一則送出，帶暫停按鈕
//	  Given 夜裡留了兩則自動詢問通知，其中一則帶暫停按鈕
//	  When 時段內第一次 tick
//	  Then 主場收到一則訊息，開頭是安靜時段標題、含兩則內容、帶暫停按鈕；再 tick 不重送；兩則的對象都記下
//
// spectra-scenario: reminder-delivery / Night notices of automatic asking arrive together
func Test_AdviceRunner_SendsTheHeldNoticesAtTheOpening(t *testing.T) {
	fixture := newAdviceFixture(t)
	delivery := reminders.NewDelivery(repository.NewReminderNoticeRepository(fixture.db))
	fixture.runner.Reminders = delivery
	fixture.config.Inbox.AdviceEnabled = false
	for _, held := range []struct {
		text  string
		pause bool
		at    string
		id    int64
	}{
		{"自動詢問被拒絕了", true, "2026-11-22 23:00:00", 1},
		{"自動詢問發送失敗", false, "2026-11-23 02:00:00", 2},
	} {
		if err := delivery.Hold(t.Context(), reminder.AutoAsk, []string{reminder.AdviceSubject(held.id)}, held.text, held.pause, at(held.at)); err != nil {
			t.Fatal(err)
		}
	}
	fixture.now = at("2026-11-23 07:59:00")
	fixture.tick(t)
	before := len(fixture.chat.notices())
	fixture.now = at("2026-11-23 08:00:00")
	fixture.tick(t)
	fixture.tick(t)

	notices := fixture.chat.notices()
	if before != 0 || len(notices) != 1 {
		t.Fatalf("before %d, notices %+v", before, notices)
	}
	text := notices[0].text
	keyboard := notices[0].keyboard.InlineKeyboard
	if !strings.HasPrefix(text, "🌙") || !strings.Contains(text, "自動詢問被拒絕了\n\n自動詢問發送失敗") || notices[0].chatID != homeChatID ||
		len(keyboard) != 1 || keyboard[0][0].CallbackData != inbox.PauseAutoAskData {
		t.Fatalf("notice %q, keyboard %+v", text, keyboard)
	}
	if records := reminderRecords(t, fixture.db); len(records) != 2 {
		t.Fatalf("records %v", records)
	}
}

// Feature: 共用提醒投遞層
//
//	Scenario: 21:00 的習慣提議先存著，時段開始時才送，送過不重送
//	  Given 提醒時段 08:00–21:00，今天有一筆決定
//	  When 21:01 整理、隔天 07:59、08:00、08:01 各 tick 一次
//	  Then 21:01 存了待定提議但沒發訊息；08:00 發出一則提議訊息並記下；08:01 不重送
//
// spectra-scenario: reminder-delivery / Habit proposals wait for the window
func Test_Habits_ProposalsWaitForTheReminderHours(t *testing.T) {
	fixture := newHabitFixture(t)
	fixture.runner.Reminders = reminders.NewDelivery(repository.NewReminderNoticeRepository(fixture.db))
	fixture.decided(t, 1)
	fixture.script.answer = oneHabit

	night := fixture.tick(t)
	stored := fixture.statuses(t)
	nightSent := len(fixture.chat.sent)
	var sent []int
	for _, moment := range []string{"2026-11-23 07:59:00", "2026-11-23 08:00:00", "2026-11-23 08:01:00"} {
		fixture.now = at(moment)
		if err := fixture.tick(t); err != nil {
			t.Fatal(err)
		}
		sent = append(sent, len(fixture.chat.sent))
	}

	if night != nil || len(stored) != 1 || stored[0] != "pending" || nightSent != 0 || sent[0] != 0 || sent[1] != 1 || sent[2] != 1 {
		t.Fatalf("night %v, stored %v, sent at night %d, sent %v", night, stored, nightSent, sent)
	}
	var messages []int64
	if err := fixture.db.Raw(`SELECT message_id FROM inbox_habit_proposals WHERE message_id IS NOT NULL`).Scan(&messages).Error; err != nil || len(messages) != 1 || messages[0] != fixture.chat.sent[0].id {
		t.Fatalf("error %v, messages %v", err, messages)
	}
	if !strings.Contains(fixture.chat.sent[0].text, "打卡、早安") {
		t.Fatalf("text %q", fixture.chat.sent[0].text)
	}
}

// Feature: 共用提醒投遞層
//
//	Scenario: 沒設提醒時段時習慣提議照舊 21:00 發
//	  Given 沒有作用時段
//	  When 21:01 整理
//	  Then 立刻發出提議
//
// spectra-scenario: reminder-delivery / No window sends all day
func Test_Habits_NoReminderHoursSendAtNine(t *testing.T) {
	fixture := newHabitFixture(t)
	fixture.runner.Reminders = reminders.NewDelivery(repository.NewReminderNoticeRepository(fixture.db))
	fixture.config.Heartbeat.ActiveHours = nil
	fixture.decided(t, 1)
	fixture.script.answer = oneHabit

	if err := fixture.tick(t); err != nil || len(fixture.chat.sent) != 1 {
		t.Fatalf("tick %v, sent %d", err, len(fixture.chat.sent))
	}
}

// Feature: 共用提醒投遞層
//
//	Scenario: 落在時段外的 digest 時刻移到時段開始時才發，發出後記下清單裡的訊息
//	  Given 提醒時段 08:00–21:00，digest 時刻 07:00，06:00 有一則請求
//	  When 07:30 tick，08:00 與 08:00:30 再各 tick 一次
//	  Then 07:30 不跑；08:00 起發出一張確認清單（前一天 07:00 的視窗先跑、沒有請求），並記下那則訊息的對象
//
// spectra-scenario: reminder-delivery / Digest time outside the window moves to the opening
func Test_Digest_TimeOutsideTheHoursMovesToTheOpening(t *testing.T) {
	fixture := newDigest(t)
	store := &reminderStoreFake{}
	fixture.digest.Reminders = reminders.NewDelivery(store)
	fixture.settings.Result.Config.Inbox.DigestTimes = []string{"07:00"}
	fixture.capture(t, domain.In, -100777, nil, 1, "2026-11-22T06:00:00+08:00", "請安排下週簡報")
	tick := func(now string) {
		fixture.now = at(now)
		if err := fixture.digest.Tick(t.Context()); err != nil {
			t.Fatal(err)
		}
	}

	tick("2026-11-22 07:30:00")
	early := len(fixture.confirm.lists)
	tick("2026-11-22 08:00:00")
	tick("2026-11-22 08:00:30")

	if early != 0 || len(fixture.confirm.lists) != 1 || len(store.records) != 1 ||
		store.records[0].Source != reminder.Digest || !strings.HasPrefix(store.records[0].Subject, "message:-100777:") {
		t.Fatalf("lists early %d, after %d, records %+v", early, len(fixture.confirm.lists), store.records)
	}
}

// Feature: 共用提醒投遞層
//
//	Scenario: 從沒跑過摘要、時刻 07:00 與 22:00 都在提醒時段外：時段一開，前一天的時刻先跑，再跑當天的，每則請求只進一張清單（reminder-delivery: First digest ever waits for the opening too）
//	  Given 提醒時段 08:00–21:00，digest 時刻 07:00 與 22:00，從沒跑過，昨天 20:00 與今天 06:00 各一則請求
//	  When 隔天 08:00 起每 30 秒 tick 一次，共四次
//	  Then 兩則請求都進了確認清單，各出現一次
//
// spectra-scenario: reminder-delivery / First digest ever waits for the opening too
func Test_Digest_FirstDigestEverRunsTheSlotsOfYesterdayFirst(t *testing.T) {
	fixture := newDigest(t)
	fixture.digest.Reminders = reminders.NewDelivery(&reminderStoreFake{})
	fixture.settings.Result.Config.Inbox.DigestTimes = []string{"07:00", "22:00"}
	fixture.capture(t, domain.In, -100777, nil, 1, "2026-11-21T20:00:00+08:00", "請安排下週簡報")
	fixture.capture(t, domain.In, -100777, nil, 2, "2026-11-22T06:00:00+08:00", "請處理合約")
	for _, now := range []string{"2026-11-22 08:00:00", "2026-11-22 08:00:30", "2026-11-22 08:01:00", "2026-11-22 08:01:30"} {
		fixture.now = at(now)
		if err := fixture.digest.Tick(t.Context()); err != nil {
			t.Fatal(err)
		}
	}

	var listed []int64
	for _, list := range fixture.confirm.lists {
		for _, entry := range list.Entries {
			listed = append(listed, entry.MessageID)
		}
	}
	slices.Sort(listed)
	if !slices.Equal(listed, []int64{1, 2}) {
		t.Fatalf("listed %v in %d lists", listed, len(fixture.confirm.lists))
	}
}

// Feature: 共用提醒投遞層
//
//	Scenario: 從沒跑過摘要、唯一的時刻在提醒時段外：時段一開就跑那個時刻（reminder-delivery: First digest ever waits for the opening too）
//	  Given 提醒時段 08:00–21:00，digest 時刻只有 22:00，從沒跑過，21:30 有一則請求
//	  When 22:00 tick，隔天 08:00 再 tick
//	  Then 22:00 不跑；08:00 跑 22:00 那個時刻的視窗，發出含那則請求的確認清單
//
// spectra-scenario: reminder-delivery / First digest ever waits for the opening too
func Test_Digest_FirstDigestEverWaitsForTheOpening(t *testing.T) {
	fixture := newDigest(t)
	store := &reminderStoreFake{}
	fixture.digest.Reminders = reminders.NewDelivery(store)
	fixture.settings.Result.Config.Inbox.DigestTimes = []string{"22:00"}
	fixture.capture(t, domain.In, -100777, nil, 1, "2026-11-21T21:30:00+08:00", "請安排下週簡報")
	tick := func(now string) {
		fixture.now = at(now)
		if err := fixture.digest.Tick(t.Context()); err != nil {
			t.Fatal(err)
		}
	}

	tick("2026-11-21 22:00:00")
	atNight := len(fixture.confirm.lists)
	tick("2026-11-22 08:00:00")
	watermark, _ := fixture.repository.LastEnd(t.Context())

	if atNight != 0 || len(fixture.confirm.lists) != 1 || watermark == nil || !watermark.Equal(at("2026-11-21 22:00:00")) {
		t.Fatalf("lists at night %d, after %d, watermark %v", atNight, len(fixture.confirm.lists), watermark)
	}
}

// Feature: 共用提醒投遞層
//
//	Scenario: 提醒時段放寬後，之前存著沒送的習慣提議照樣送出，只送一次
//	  Given 提醒時段 08:00–21:00，21:01 存下提議但沒送
//	  When 21:05 把時段改成 08:00–22:00，21:06 與 21:07 各 tick 一次
//	  Then 21:06 送出一則，21:07 不重送
//
// spectra-scenario: reminder-delivery / Widened hours still send the kept proposals
func Test_Habits_WidenedHoursStillSendTheKeptProposals(t *testing.T) {
	fixture := newHabitFixture(t)
	fixture.runner.Reminders = reminders.NewDelivery(repository.NewReminderNoticeRepository(fixture.db))
	fixture.decided(t, 1)
	fixture.script.answer = oneHabit
	if err := fixture.tick(t); err != nil || len(fixture.chat.sent) != 0 {
		t.Fatalf("tick %v, sent %d", err, len(fixture.chat.sent))
	}
	widened := "08:00-22:00"
	fixture.config.Heartbeat.ActiveHours = &widened
	var sent []int
	for _, moment := range []string{"2026-11-22 21:06:00", "2026-11-22 21:07:00"} {
		fixture.now = at(moment)
		if err := fixture.tick(t); err != nil {
			t.Fatal(err)
		}
		sent = append(sent, len(fixture.chat.sent))
	}

	if sent[0] != 1 || sent[1] != 1 {
		t.Fatalf("sent %v", sent)
	}
}

// Feature: 共用提醒投遞層
//
//	Scenario: 送失敗後隔 10 分鐘才再試，再試成功就送一次；提出超過 24 小時的不送
//	  Given 沒有提醒時段，21:01 送提議失敗
//	  When 之後 bot 恢復，21:02、21:10、21:12、21:13 各 tick 一次；另一天提議放了 24 小時才 tick
//	  Then 21:02 與 21:10 不送，21:12 送出一則，21:13 不重送；超過 24 小時的提議不送且過期
//
// spectra-scenario: habit-learning / Failed send is tried again later
func Test_Habits_AFailedSendIsTriedAgainLater(t *testing.T) {
	fixture := newHabitFixture(t)
	fixture.config.Heartbeat.ActiveHours = nil
	fixture.decided(t, 1)
	fixture.script.answer = oneHabit
	fixture.chat.failure = errors.New("telegram unavailable")
	if err := fixture.tick(t); err == nil {
		t.Fatal("the failed send was not reported")
	}
	fixture.chat.failure = nil
	var sent []int
	for _, moment := range []string{"2026-11-22 21:02:00", "2026-11-22 21:10:00", "2026-11-22 21:12:00", "2026-11-22 21:13:00"} {
		fixture.now = at(moment)
		if err := fixture.tick(t); err != nil {
			t.Fatal(err)
		}
		sent = append(sent, len(fixture.chat.sent))
	}

	if !slices.Equal(sent, []int{0, 0, 1, 1}) {
		t.Fatalf("sent %v", sent)
	}
}

// Feature: 共用提醒投遞層
//
//	Scenario: 提出超過 24 小時的提議不再送
//	  Given 沒有提醒時段，提議在 21:01 存下但一直沒送出
//	  When 隔天 21:01 之後 bot 才恢復並 tick
//	  Then 不送，提議過期
func Test_Habits_ProposalsOlderThanADayAreNotSent(t *testing.T) {
	fixture := newHabitFixture(t)
	fixture.config.Heartbeat.ActiveHours = nil
	fixture.decided(t, 1)
	fixture.script.answer = oneHabit
	fixture.chat.failure = errors.New("telegram unavailable")
	if err := fixture.tick(t); err == nil {
		t.Fatal("the failed send was not reported")
	}
	fixture.chat.failure = nil
	fixture.now = at("2026-11-23 21:01:30")

	err := fixture.tick(t)

	if err != nil || len(fixture.chat.sent) != 0 || !slices.Equal(fixture.statuses(t), []string{"expired"}) {
		t.Fatalf("tick %v, sent %d, statuses %v", err, len(fixture.chat.sent), fixture.statuses(t))
	}
}

// failingSetMessage is a habit repository that cannot record the message of the proposals.
type failingSetMessage struct{ domain.HabitRepository }

func (failingSetMessage) SetMessage(context.Context, []int64, int64, int64) error {
	return errors.New("database is locked")
}

// Feature: 共用提醒投遞層
//
//	Scenario: 訊息已送出但記不下來時，同一個行程內不重送
//	  Given 沒有提醒時段，記錄訊息會失敗
//	  When 21:01 送出，之後 21:30、21:50 再 tick
//	  Then 只送過一則
func Test_Habits_AMessageThatCannotBeRecordedIsNotSentAgain(t *testing.T) {
	fixture := newHabitFixture(t)
	fixture.config.Heartbeat.ActiveHours = nil
	fixture.runner.Repo = failingSetMessage{fixture.repo}
	fixture.decided(t, 1)
	fixture.script.answer = oneHabit
	if err := fixture.tick(t); err == nil {
		t.Fatal("the failed record was not reported")
	}
	for _, moment := range []string{"2026-11-22 21:30:00", "2026-11-22 21:50:00"} {
		fixture.now = at(moment)
		_ = fixture.tick(t)
	}

	if len(fixture.chat.sent) != 1 {
		t.Fatalf("sent %d", len(fixture.chat.sent))
	}
}

// reminderStoreFake keeps the records and held notices in memory.
type reminderStoreFake struct {
	records []reminder.Notice
	held    []reminder.Held
}

func (store *reminderStoreFake) Notices(_ context.Context, since time.Time) ([]reminder.Notice, error) {
	var notices []reminder.Notice
	for _, notice := range store.records {
		if !notice.At.Before(since) {
			notices = append(notices, notice)
		}
	}
	return notices, nil
}

func (store *reminderStoreFake) Record(_ context.Context, source reminder.Source, subjects []string, at time.Time) error {
	for _, subject := range subjects {
		store.records = append(store.records, reminder.Notice{Subject: subject, Source: source, At: at})
	}
	return nil
}

func (store *reminderStoreFake) Hold(_ context.Context, notice reminder.Held) error {
	notice.ID = int64(len(store.held) + 1)
	store.held = append(store.held, notice)
	return nil
}

func (store *reminderStoreFake) Held(context.Context) ([]reminder.Held, error) {
	return store.held, nil
}

func (store *reminderStoreFake) Release(context.Context, []int64) error {
	store.held = nil
	return nil
}

func (store *reminderStoreFake) Prune(context.Context, time.Time) error { return nil }
