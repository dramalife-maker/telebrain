package scheduler_test

import (
	"strings"
	"testing"
	"time"

	"telebrain/domain/followup"
	"telebrain/domain/schedule"
)

// Feature: 同事群組不能當目標
//
//	Scenario: 聊天改成同事群組後，原有的排程與追蹤到期時略過並記錄，什麼都不送；手動執行也拒絕
//	  Given chat 1001 是同事群組，有一筆到期的固定文字排程與一筆到期的追蹤
//	  When tick，再手動執行該排程
//	  Then 沒有訊息、沒有 agent session；排程記為 skipped；手動執行回「同事群組不能當排程或通知的目標」
//
// spectra-scenario: coworker-bot / Existing schedule is skipped after the kind change
func Test_Scheduler_SkipsCoworkerTargets(t *testing.T) {
	f := newFixture(t)
	f.coworkers = []int64{1001}
	due := utc("2026-08-01 01:00")
	id, err := f.repository.Add(t.Context(), schedule.Draft{
		Title: "晨會", Kind: schedule.KindStatic, Prompt: "喝水", Cron: "0 9 * * *", IsRecurring: true, Sphere: "personal", ChatID: 1001, NextRun: due,
	}, due.Add(-time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	last := f.putFollowup(followup.Followup{AttemptCount: followup.MaxAttempts - 1})
	runner := f.scheduler()

	runner.Tick(t.Context())
	manual := runner.ExecuteNow(t.Context(), id)

	if len(f.messenger.texts()) != 0 || len(f.backend.sessions) != 0 || !strings.Contains(manual, schedule.CoworkerTarget) {
		t.Fatalf("sent %q, sessions %d, manual %q", f.messenger.texts(), len(f.backend.sessions), manual)
	}
	row, err := f.repository.Get(t.Context(), id)
	if err != nil || row.LastResult == nil || *row.LastResult != schedule.ResultSkipped {
		t.Fatalf("row %+v %v", row, err)
	}
	if status := f.followup(t, last).Status; status == followup.StatusActive {
		t.Fatalf("a followup out of attempts stayed %s", status)
	}
}
