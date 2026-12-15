package heartbeat_test

import (
	"context"
	"strings"
	"testing"
	"time"

	domain "telebrain/domain/heartbeat"
	"telebrain/domain/reminder"
	reminders "telebrain/services/reminder"
)

// reminderStoreFake keeps the reminder records in memory.
type reminderStoreFake struct {
	records []reminder.Notice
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

func (store *reminderStoreFake) Hold(context.Context, reminder.Held) error     { return nil }
func (store *reminderStoreFake) Held(context.Context) ([]reminder.Held, error) { return nil, nil }
func (store *reminderStoreFake) Release(context.Context, []int64) error        { return nil }
func (store *reminderStoreFake) Prune(context.Context, time.Time) error        { return nil }

func (store *reminderStoreFake) has(source reminder.Source, subject string) bool {
	for _, record := range store.records {
		if record.Source == source && record.Subject == subject {
			return true
		}
	}
	return false
}

// Feature: 共用提醒投遞層
//
//	Scenario: 別的來源四小時內提醒過的事，心跳先不提；滿四小時後照常提
//	  Given 擁有者剛被 Advice 推送問過 advice:5（14:00），心跳發現 advice:5 擱著、todo:42 快到期
//	  When 15:30 tick，18:00 再 tick
//	  Then 15:30 的 prompt 只有 todo:42，送出後記下心跳的 todo:42；18:00 的 prompt 才提 advice:5
//
// spectra-scenario: heartbeat / Finding just reminded elsewhere waits
// spectra-scenario: reminder-delivery / Heartbeat leaves out an Advice just asked about
func Test_Tick_SkipsWhatAnotherReminderJustSent(t *testing.T) {
	f := newPresetFixture(t)
	store := &reminderStoreFake{records: []reminder.Notice{{Subject: reminder.AdviceSubject(5), Source: reminder.Advice, At: f.now.Add(-90 * time.Minute)}}}
	f.heartbeat.Reminders = reminders.NewDelivery(store)
	f.staleAdvice(5, "客戶群")
	f.dueIn(42, "備 release note", 90*time.Minute)
	f.runner.outcome = domain.Delivered

	f.tick(t, f.now)
	f.tick(t, f.now.Add(150*time.Minute))

	if len(f.runner.prompts) != 2 {
		t.Fatalf("prompts %q", f.runner.prompts)
	}
	first, second := f.runner.prompts[0], f.runner.prompts[1]
	if strings.Contains(first, "客戶群") || !strings.Contains(first, "備 release note") || !strings.Contains(second, "客戶群") {
		t.Fatalf("first:\n%s\nsecond:\n%s", first, second)
	}
	if !store.has(reminder.Heartbeat, reminder.TodoSubject(42)) || !store.has(reminder.Heartbeat, reminder.AdviceSubject(5)) || f.store.has("advice:5", domain.InboxStale) != true {
		t.Fatalf("records %+v", store.records)
	}
}

// Feature: 共用提醒投遞層
//
//	Scenario: 心跳唯一的發現剛在別處提醒過、也沒有清單時，這一輪不跑
//	  Given Advice 推送 30 分鐘前問過 advice:5，心跳只發現 advice:5
//	  When tick
//	  Then 結果是 EmptyChecklist，執行器沒被呼叫
//
// spectra-scenario: heartbeat / Finding just reminded elsewhere waits
func Test_Tick_NothingLeftAfterSkippingIsAnEmptyTick(t *testing.T) {
	f := newPresetFixture(t)
	f.heartbeat.Reminders = reminders.NewDelivery(&reminderStoreFake{records: []reminder.Notice{
		{Subject: reminder.AdviceSubject(5), Source: reminder.Advice, At: f.now.Add(-30 * time.Minute)},
	}})
	f.staleAdvice(5, "客戶群")

	tick, _ := f.tick(t, f.now)

	if tick != domain.EmptyChecklist || len(f.runner.prompts) != 0 {
		t.Fatalf("tick %v, prompts %q", tick, f.runner.prompts)
	}
}

// Feature: 共用提醒投遞層
//
//	Scenario: 每日簡報不記成提醒，也不被別處的提醒拿掉
//	  Given 簡報開著，Advice 推送 30 分鐘前問過 advice:5，今天有快到期的 todo:42
//	  When tick 並送出
//	  Then prompt 仍有簡報；記下的只有心跳的 todo:42，沒有 briefing 對象
//
// spectra-scenario: reminder-delivery / Briefing does not block a reminder
func Test_Tick_BriefingIsNeitherSkippedNorRecorded(t *testing.T) {
	f := newPresetFixture(t)
	f.config.CheckBriefing = true
	store := &reminderStoreFake{records: []reminder.Notice{{Subject: reminder.AdviceSubject(5), Source: reminder.Advice, At: f.now.Add(-30 * time.Minute)}}}
	f.heartbeat.Reminders = reminders.NewDelivery(store)
	f.dueIn(42, "備 release note", 90*time.Minute)
	f.runner.outcome = domain.Delivered

	f.tick(t, f.now)

	if len(f.runner.briefings) != 1 || !f.runner.briefings[0] {
		t.Fatalf("briefings %v, prompts %q", f.runner.briefings, f.runner.prompts)
	}
	for _, record := range store.records {
		if record.Source == reminder.Heartbeat && strings.HasPrefix(record.Subject, "briefing:") {
			t.Fatalf("briefing recorded: %+v", store.records)
		}
	}
}
