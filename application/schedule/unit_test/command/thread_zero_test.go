package command_test

import (
	"testing"

	"telebrain/application/schedule/command"
	"telebrain/domain/schedule"
)

// Feature: 話題 0
//
//	Scenario: 建立與編輯排程時，話題 0 存成沒有話題
//	  Given 允許的聊天 1001
//	  When 以話題 "0" 建立；把話題 7 的排程用 schedule_edit 改成 "0"；另一筆話題 7 的排程用控制台的整筆取代改成 "0"
//	  Then 三筆存下的話題都是空的
//
// spectra-scenario: schedule-management / Thread zero is stored as no thread
func Test_ScheduleCommands_StoreThreadZeroAsNoThread(t *testing.T) {
	f := newFixture()
	input := schedule.NewInput{Title: "晨會", Kind: "static", Prompt: "喝水", Cron: "0 9 * * *", IsRecurring: true, Sphere: "personal", ChatID: "1001", ThreadID: text("0")}
	created, createErr := f.create().Handle(t.Context(), input)
	input.ThreadID = text("7")
	edited, editedSeedErr := f.create().Handle(t.Context(), input)
	replaced, replacedSeedErr := f.create().Handle(t.Context(), input)

	_, editErr := command.NewEditSchedule(f.repository, f.source, f.publisher, f.clock).Handle(t.Context(), command.EditInput{ID: edited, ThreadID: text("0")})
	replaceErr := command.NewReplaceSchedule(f.repository, f.source, f.publisher, f.clock).Handle(t.Context(), command.ReplaceInput{ID: replaced, Title: "晨會", Prompt: "喝水", Sphere: "personal", ChatID: "1001", ThreadID: text("0")})

	if createErr != nil || editedSeedErr != nil || replacedSeedErr != nil || editErr != nil || replaceErr != nil {
		t.Fatalf("errors %v %v %v %v %v", createErr, editedSeedErr, replacedSeedErr, editErr, replaceErr)
	}
	for _, id := range []int64{created, edited, replaced} {
		row, err := f.repository.Get(t.Context(), id)
		if err != nil || row.ThreadID != nil {
			t.Errorf("schedule %d: thread %v, %v", id, row.ThreadID, err)
		}
	}
}

// Feature: 話題 0
//
//	Scenario: 已存話題 0 的排程，原樣存回不算改目的地
//	  Given 資料庫裡話題 0、聊天已不在允許清單的排程
//	  When 控制台以同一個聊天與話題 0 整筆取代
//	  Then 不被拒絕
//
// spectra-scenario: schedule-management / Thread zero is stored as no thread
func Test_ReplaceSchedule_StoredThreadZeroIsTheSameTarget(t *testing.T) {
	f := newFixture()
	zero := int64(0)
	f.repository.Put(schedule.Schedule{ID: 9, Title: "舊", Kind: "static", Prompt: "p", Cron: "0 9 * * *", IsRecurring: true, Status: "active", Sphere: "personal", ChatID: 555, ThreadID: &zero})

	err := command.NewReplaceSchedule(f.repository, f.source, f.publisher, f.clock).Handle(t.Context(), command.ReplaceInput{ID: 9, Title: "新", Prompt: "p", Sphere: "personal", ChatID: "555", ThreadID: text("0")})

	if err != nil {
		t.Fatal(err)
	}
}
