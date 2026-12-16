package repository

import (
	"slices"
	"testing"

	"telebrain/domain/inbox"
	"telebrain/domain/reminder"
)

// Feature: 共用提醒投遞層
//
//	Scenario: 每個來源對同一個對象只留最新一筆紀錄，讀取只回 since 之後的，清理只刪更早的
//	  Given Advice 在 10:00 和 11:00 提醒 advice:1，心跳在 10:00 提醒 advice:1、09:00 提醒 todo:2
//	  When 讀 10:00 之後的紀錄，再清掉 10:00 以前的
//	  Then 讀到 Advice 的 11:00 與心跳的 10:00；清理後 todo:2 不在了
//
// spectra-scenario: reminder-delivery / A subject is reminded once in four hours across sources
func Test_ReminderNotices_RecordKeepsTheLatestPerSource(t *testing.T) {
	ctx, db, _ := adviceDatabase(t)
	notices := NewReminderNoticeRepository(db)
	for _, step := range []struct {
		source  reminder.Source
		subject string
		hour    int
	}{
		{reminder.Advice, "advice:1", 10},
		{reminder.Advice, "advice:1", 11},
		{reminder.Heartbeat, "advice:1", 10},
		{reminder.Heartbeat, "todo:2", 9},
	} {
		if err := notices.Record(ctx, step.source, []string{step.subject}, heartbeatClock(step.hour, 0)); err != nil {
			t.Fatal(err)
		}
	}

	recent, err := notices.Notices(ctx, heartbeatClock(10, 0))
	pruneErr := notices.Prune(ctx, heartbeatClock(10, 0))
	all, allErr := notices.Notices(ctx, heartbeatClock(0, 0))

	if err != nil || pruneErr != nil || allErr != nil || len(recent) != 2 || len(all) != 2 {
		t.Fatalf("errors %v %v %v, recent %+v, after prune %+v", err, pruneErr, allErr, recent, all)
	}
	for _, notice := range recent {
		want := heartbeatClock(10, 0)
		if notice.Source == reminder.Advice {
			want = heartbeatClock(11, 0)
		}
		if notice.Subject != "advice:1" || !notice.At.Equal(want) {
			t.Errorf("notice %+v, want advice:1 at %v", notice, want)
		}
	}
}

// Feature: 共用提醒投遞層
//
//	Scenario: 留著的通知存在資料庫，重啟後依時間先後讀回，送出後刪掉
//	  Given 23:00 與 22:00 各留一則通知，22:00 那則帶兩個對象與暫停按鈕
//	  When 換一個 repository 讀回，再放掉 22:00 那則
//	  Then 先讀到 22:00 那則，內容、對象、暫停都相同；放掉後只剩 23:00 那則
//
// spectra-scenario: reminder-delivery / Held notices survive a restart
func Test_ReminderNotices_HeldNoticesSurviveARestart(t *testing.T) {
	ctx, db, _ := adviceDatabase(t)
	first := NewReminderNoticeRepository(db)
	late := reminder.Held{Source: reminder.AutoAsk, Text: "晚一點的", HeldAt: heartbeatClock(23, 0)}
	early := reminder.Held{Source: reminder.AutoAsk, Text: "早一點的", Subjects: []string{"advice:1", "advice:2"}, Pause: true, HeldAt: heartbeatClock(22, 0)}
	if err := first.Hold(ctx, late); err != nil {
		t.Fatal(err)
	}
	if err := first.Hold(ctx, early); err != nil {
		t.Fatal(err)
	}

	again := NewReminderNoticeRepository(db)
	held, err := again.Held(ctx)
	if err != nil || len(held) != 2 {
		t.Fatalf("error %v, held %+v", err, held)
	}
	got := held[0]
	if got.Text != early.Text || !got.Pause || got.Source != reminder.AutoAsk || !slices.Equal(got.Subjects, early.Subjects) || !got.HeldAt.Equal(early.HeldAt) {
		t.Fatalf("first held %+v", got)
	}
	if err := again.Release(ctx, []int64{got.ID}); err != nil {
		t.Fatal(err)
	}
	left, err := again.Held(ctx)
	if err != nil || len(left) != 1 || left[0].Text != late.Text || len(left[0].Subjects) != 0 {
		t.Fatalf("error %v, left %+v", err, left)
	}
}

// Feature: 每天整理習慣
//
//	Scenario: 還沒發出訊息的待定提議連同提議時間讀回
//	  Given 21:00 存了兩筆提議，其中一筆已記上訊息
//	  When 讀還沒發出的提議
//	  Then 只回沒記訊息的那筆，提議時間是 21:00
//
// spectra-scenario: reminder-delivery / Habit proposals wait for the window
func Test_HabitProposals_UnsentReturnsTheProposalTime(t *testing.T) {
	ctx, db, _ := adviceDatabase(t)
	habits := NewInboxHabitRepository(db)
	stored, err := habits.Propose(ctx, []inbox.HabitSuggestion{{RunDate: "2026-12-07", Slot: 1, Text: "一"}, {RunDate: "2026-12-07", Slot: 2, Text: "二"}}, heartbeatClock(21, 0))
	if err != nil {
		t.Fatal(err)
	}
	if err := habits.SetMessage(ctx, []int64{stored[0].ID}, -100, 9); err != nil {
		t.Fatal(err)
	}

	unsent, err := habits.Unsent(ctx)

	if err != nil || len(unsent) != 1 || unsent[0].Suggestion.ID != stored[1].ID || unsent[0].Suggestion.Text != "二" || !unsent[0].ProposedAt.Equal(heartbeatClock(21, 0)) {
		t.Fatalf("error %v, unsent %+v", err, unsent)
	}
}
