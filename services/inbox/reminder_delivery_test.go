package inbox_test

import (
	"context"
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
//	  When 07:30 tick，08:00 再 tick
//	  Then 07:30 不跑；08:00 發出確認清單，並記下那則訊息的對象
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

	if early != 0 || len(fixture.confirm.lists) != 1 || len(store.records) != 1 ||
		store.records[0].Source != reminder.Digest || !strings.HasPrefix(store.records[0].Subject, "message:-100777:") {
		t.Fatalf("lists early %d, after %d, records %+v", early, len(fixture.confirm.lists), store.records)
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
