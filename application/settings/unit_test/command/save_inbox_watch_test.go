package command_test

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"telebrain/application/settings/command"
	"telebrain/application/settings/dto"
	settingsdomain "telebrain/domain/settings"
)

func entry(chatID int64, label string) settingsdomain.InboxWhitelistEntry {
	return settingsdomain.InboxWhitelistEntry{ChatID: chatID, Label: &label}
}

// Feature: 收件匣精靈步驟存檔
//
//	Scenario: 只改白名單與主動建議（setup-wizard: Inbox wizard step）
//	  Given 已儲存的設定，含舊白名單
//	  When 儲存新的白名單與主動建議開
//	  Then 只有這三項改變，其他設定原封不動
func Test_SaveInboxWatch_Handle_ChangesOnlyTheWatch(t *testing.T) {
	stored := buildValidConfig()
	stored.Inbox.DMWhitelist = []settingsdomain.InboxWhitelistEntry{entry(1, "old")}
	stored.Inbox.UserClientConfigured = true
	repository := &memoryRepository{result: settingsdomain.LoadResult{State: settingsdomain.LoadStateLoaded, Config: stored}}
	watch := command.InboxWatch{DMs: []settingsdomain.InboxWhitelistEntry{entry(5, "小美")}, Groups: []settingsdomain.InboxWhitelistEntry{entry(-100, "家")}, AdviceEnabled: true}

	err := command.NewSaveInboxWatch(repository).Handle(context.Background(), watch)

	want := stored
	want.Inbox.DMWhitelist, want.Inbox.GroupWhitelist, want.Inbox.AdviceEnabled = watch.DMs, watch.Groups, true
	if err != nil || repository.saved == nil || !reflect.DeepEqual(*repository.saved, want) {
		t.Fatalf("err %v saved %+v", err, repository.saved)
	}
}

// Feature: 收件匣精靈步驟存檔
//
//	Scenario: 仍在監聽的聊天保留「允許自動詢問」，新加的聊天預設不允許
//	  Given 已儲存的白名單裡群組 -100 允許自動詢問、群組 -200 不允許
//	  When 精靈步驟儲存 -100、-200 與新的 -300（請求沒帶 allow_auto_ask），並把 -200 拿掉
//	  Then -100 仍允許、-300 不允許、-200 已不在名單
//
// spectra-scenario: advice-auto-ask / Chat not allowed is never asked
func Test_SaveInboxWatch_Handle_KeepsAutoAskPermissionOfWatchedChats(t *testing.T) {
	stored := buildValidConfig()
	stored.Inbox.GroupWhitelist = []settingsdomain.InboxWhitelistEntry{{ChatID: -100, AllowAutoAsk: true}, {ChatID: -200}, {ChatID: -400}}
	repository := &memoryRepository{result: settingsdomain.LoadResult{State: settingsdomain.LoadStateLoaded, Config: stored}}
	explicit := entry(-400, "明說")
	explicit.AllowAutoAsk, explicit.AutoAskSet = true, true
	watch := command.InboxWatch{Groups: []settingsdomain.InboxWhitelistEntry{entry(-100, "業務群"), entry(-300, "新群"), explicit}}

	err := command.NewSaveInboxWatch(repository).Handle(context.Background(), watch)

	if err != nil || repository.saved == nil || len(repository.saved.Inbox.GroupWhitelist) != 3 {
		t.Fatalf("err %v saved %+v", err, repository.saved)
	}
	groups := repository.saved.Inbox.GroupWhitelist
	if groups[0].ChatID != -100 || !groups[0].AllowAutoAsk || groups[1].ChatID != -300 || groups[1].AllowAutoAsk || groups[2].ChatID != -400 || !groups[2].AllowAutoAsk || groups[2].AutoAskSet {
		t.Fatalf("groups %+v", groups)
	}
}

// Feature: 收件匣精靈步驟存檔
//
//	Scenario: 沒有完整設定或項目不合法時不寫入
//	  Given 沒有設定、設定無效、chat id 為 0、同一清單重複
//	  When 儲存
//	  Then 分別回無設定錯誤或欄位錯誤，沒有寫入
func Test_SaveInboxWatch_Handle_Refuses(t *testing.T) {
	loaded := settingsdomain.LoadResult{State: settingsdomain.LoadStateLoaded, Config: buildValidConfig()}
	tests := []struct {
		name      string
		stored    settingsdomain.LoadResult
		watch     command.InboxWatch
		wantField string
	}{
		{name: "no settings"},
		{name: "invalid settings", stored: settingsdomain.LoadResult{State: settingsdomain.LoadStateInvalid}},
		{name: "zero id", stored: loaded, watch: command.InboxWatch{DMs: []settingsdomain.InboxWhitelistEntry{entry(0, "x")}}, wantField: "inbox.dm_whitelist"},
		{name: "duplicate group", stored: loaded, watch: command.InboxWatch{Groups: []settingsdomain.InboxWhitelistEntry{entry(-1, "a"), entry(-1, "b")}}, wantField: "inbox.group_whitelist"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			repository := &memoryRepository{result: testCase.stored}

			err := command.NewSaveInboxWatch(repository).Handle(context.Background(), testCase.watch)

			var validation *dto.ValidationError
			if testCase.wantField == "" && !errors.Is(err, command.ErrNoStoredSettings) {
				t.Fatalf("err = %v", err)
			}
			if testCase.wantField != "" && (!errors.As(err, &validation) || validation.Fields[0].Field != testCase.wantField) {
				t.Fatalf("err = %v", err)
			}
			if repository.saved != nil {
				t.Fatalf("saved %+v", repository.saved)
			}
		})
	}
}
