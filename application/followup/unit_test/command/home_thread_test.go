package command_test

import (
	"testing"

	followupcommand "telebrain/application/followup/command"
	followupquery "telebrain/application/followup/query"
	"telebrain/application/followup/unit_test/fake"
	scheduling "telebrain/application/schedule"
	settingsfake "telebrain/application/userclient/unit_test/fake"
	"telebrain/domain/followup"
	"telebrain/domain/relay"
	settingsdomain "telebrain/domain/settings"
)

// homeThreads resolves with the home group -100 and the home thread 42.
func homeThreads() *scheduling.HomeThreads {
	config := settingsdomain.NewFirstRunConfig()
	thread := int64(42)
	config.Chat.GroupID, config.Chat.HomeThreadID = -100, &thread
	return scheduling.NewHomeThreads(&settingsfake.Settings{Result: settingsdomain.LoadResult{State: settingsdomain.LoadStateLoaded, Config: config}})
}

// Feature: 家用群組沒指定話題的追蹤
//
//	Scenario: 完成沒有話題的家用群組追蹤，結果排進主場話題的回覆、通知主場話題的對話；待轉交給大腦的結果也算在主場話題
//	  Given 家用群組 -100、主場話題 42，一筆沒有話題的追蹤
//	  When 完成它，再列出待轉交的結果
//	  Then relay 的回覆排在話題 42；通知 -100/42；列出的追蹤話題是 42，資料庫的列不變
//
// spectra-scenario: schedule-management / Home group schedule without topic goes to the home thread
func Test_CompleteFollowup_UsesTheHomeThreadOfTheHomeGroup(t *testing.T) {
	repository := fake.NewFollowups()
	id := repository.Put(followup.Followup{ChatID: -100, NextRun: now})
	replies := relay.New()
	notices := &deliveries{}
	command := followupcommand.NewCompleteFollowup(repository, replies, notices, homeThreads())

	_, err := command.Handle(t.Context(), id, "好了")
	pending, pendingErr := followupquery.NewListPendingNotices(repository, homeThreads()).Handle(t.Context())
	stored, storedErr := repository.Get(t.Context(), id)

	if err != nil || pendingErr != nil || storedErr != nil {
		t.Fatalf("errors %v %v %v", err, pendingErr, storedErr)
	}
	if replies.PutIfAbsent("-100", ptr("42"), "other", "plain") {
		t.Fatal("the result was not queued under the home thread")
	}
	if len(notices.calls) != 1 || notices.calls[0] != "-100/42" {
		t.Fatalf("notified %v", notices.calls)
	}
	if len(pending) != 1 || pending[0].ThreadID == nil || *pending[0].ThreadID != 42 || stored.ThreadID != nil {
		t.Fatalf("pending %+v, stored %+v", pending, stored)
	}
}
