package selfupdate_test

import (
	"errors"
	"testing"

	"telebrain/services/desktop/selfupdate"
)

// Feature: 工作進行中拒絕重新啟動
//
//	Scenario: 每一類工作各自擋下重新啟動並說出是哪一類（desktop-self-update: Restart refused while work is running）
//	  Given 各種進行中的工作
//	  When 問名稱
//	  Then 依序是對話、建議討論、外部同步、排程、追蹤事項；沒有工作是空白
//
// spectra-scenario: desktop-self-update / Conversation turn running
func Test_Running_Name(t *testing.T) {
	for want, running := range map[string]selfupdate.Running{
		"":     {},
		"對話":   {Conversation: true, Advice: true},
		"建議討論": {Advice: true},
		"外部同步": {Sync: true},
		"排程":   {Schedule: true},
		"追蹤事項": {Followup: true},
	} {
		if got := running.Name(); got != want {
			t.Errorf("%+v = %q, want %q", running, got, want)
		}
	}
}

// Feature: 工作進行中拒絕重新啟動
//
//	Scenario: 下載好的版本在忙碌時不能重新啟動，仍保持 ready（desktop-self-update: Restart refused while work is running）
//	  Given ready 的更新與進行中的對話
//	  When 重新啟動
//	  Then 回 BusyError 帶「對話」；狀態仍 ready
//
// spectra-scenario: desktop-self-update / Conversation turn running
func Test_Restart_RefusedWhileBusy(t *testing.T) {
	f := newFixture(t, "0.16.0", &release{tag: "v0.16.1"})
	f.check(t)
	if err := f.manager.Download(); err != nil {
		t.Fatal(err)
	}
	f.waitState(t)
	f.busy = "對話"

	err := f.manager.Restart(t.Context())
	status := f.manager.Status(t.Context())

	var busy *selfupdate.BusyError
	if !errors.As(err, &busy) || busy.Work != "對話" || status.State != selfupdate.StateReady || status.Error != nil {
		t.Fatalf("err %v, status %+v", err, status)
	}
}
