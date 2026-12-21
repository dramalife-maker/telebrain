package inbox_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"telebrain/application/userclient/unit_test/fake"
	settingsdomain "telebrain/domain/settings"
	"telebrain/domain/userclient"
	"telebrain/services/inbox"
)

func inboxSettings(configure func(*settingsdomain.InboxConfig)) *fake.Settings {
	config := settingsdomain.NewFirstRunConfig()
	config.Inbox.UserClientConfigured = true
	config.Inbox.DMWhitelist = []settingsdomain.InboxWhitelistEntry{{ChatID: 111}}
	config.Inbox.GroupWhitelist = []settingsdomain.InboxWhitelistEntry{{ChatID: -100777}}
	if configure != nil {
		configure(&config.Inbox)
	}
	return &fake.Settings{Result: settingsdomain.LoadResult{State: settingsdomain.LoadStateLoaded, Config: config}}
}

func newCaptureIn(t *testing.T, settings *fake.Settings, sessionValid, feed bool) (*inbox.Capture, *inbox.Store) {
	t.Helper()
	store := inbox.NewStore(inbox.Root(t.TempDir()))
	return &inbox.Capture{Settings: settings, Sessions: fake.Sessions{IsValid: sessionValid}, SessionPath: "telegram_user.session", FeedOverride: feed, Store: store}, store
}

func observed(chatID, messageID int64, isGroup bool, mention bool) userclient.Observed {
	return userclient.Observed{MessageID: messageID, ChatID: chatID, IsGroup: isGroup, MentionsOperator: mention, Text: str("內容"), Date: "2026-11-22T03:00:00+08:00"}
}

// Feature: 收件匣擷取
//
//	Scenario: 觀測訊息依啟用條件與白名單寫入該聊天的 JSONL（go-inbox-capture: Inbox capture parity）
//	  Given DM 白名單 [111]、群組白名單 [-100777]，與各種啟用狀態
//	  When 觀測訊息交給 Capture
//	  Then 有效 session 或 feed 覆寫且 user_client_configured 為真時，名單內的私訊與群組訊息（有沒有 mention 都算）被寫入；名單外的聊天、未啟用時都不寫入
func Test_Capture_Table(t *testing.T) {
	tests := []struct {
		name         string
		configure    func(*settingsdomain.InboxConfig)
		sessionValid bool
		feed         bool
		message      userclient.Observed
		wantRows     int
	}{
		{name: "dm with a valid session", sessionValid: true, message: observed(111, 1, false, false), wantRows: 1},
		{name: "dm in feed mode without a session", feed: true, message: observed(111, 1, false, false), wantRows: 1},
		{name: "dm without session or feed", message: observed(111, 1, false, false)},
		{name: "dm with the flag off", feed: true, configure: func(inbox *settingsdomain.InboxConfig) { inbox.UserClientConfigured = false }, message: observed(111, 1, false, false)},
		{name: "group mention", feed: true, message: observed(-100777, 1, true, true), wantRows: 1},
		{name: "group chatter", feed: true, message: observed(-100777, 1, true, false), wantRows: 1},
		{name: "chat off the whitelist", feed: true, message: observed(222, 1, false, false)},
		{name: "empty whitelists", feed: true, configure: func(inbox *settingsdomain.InboxConfig) { inbox.DMWhitelist, inbox.GroupWhitelist = nil, nil }, message: observed(111, 1, false, false)},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			capture, store := newCaptureIn(t, inboxSettings(testCase.configure), testCase.sessionValid, testCase.feed)

			capture.Observe(t.Context(), testCase.message)

			rows, err := store.Read(testCase.message.ChatID)
			if err != nil || len(rows) != testCase.wantRows {
				t.Fatalf("rows %d, err %v; want %d", len(rows), err, testCase.wantRows)
			}
		})
	}
}

// Feature: 收件匣擷取
//
//	Scenario: Captures 回報收件匣會不會收這則訊息，和 Observe 的判斷相同（go-inbox-capture: Inbox capture parity）
//	  Given 與 Test_Capture_Table 相同的設定
//	  When 詢問白名單內的 mention、群組閒聊、名單外聊天與未啟用時的訊息
//	  Then 白名單群組的 mention 與閒聊回 true，名單外與未啟用回 false
func Test_Capture_Captures(t *testing.T) {
	capture, _ := newCaptureIn(t, inboxSettings(nil), false, true)
	off, _ := newCaptureIn(t, inboxSettings(nil), false, false)

	mention := capture.Captures(t.Context(), observed(-100777, 1, true, true))
	chatter := capture.Captures(t.Context(), observed(-100777, 2, true, false))
	unlisted := capture.Captures(t.Context(), observed(222, 3, false, false))
	inactive := off.Captures(t.Context(), observed(-100777, 4, true, true))

	if !mention || !chatter || unlisted || inactive {
		t.Fatalf("mention %v, chatter %v, unlisted %v, inactive %v", mention, chatter, unlisted, inactive)
	}
}

// Feature: 收件匣擷取
//
//	Scenario: 設定每則訊息重新讀取：白名單改動立即生效；同一則訊息送兩次只寫一次（go-inbox-capture: Inbox capture parity）
//	  Given 一開始白名單為空
//	  When 送一則私訊，加入白名單後再送兩次
//	  Then 第一次沒寫入，其後只寫入一行
func Test_Capture_ReadsTheSettingsForEveryMessage_AndIsIdempotent(t *testing.T) {
	settings := inboxSettings(func(config *settingsdomain.InboxConfig) { config.DMWhitelist = nil })
	capture, store := newCaptureIn(t, settings, false, true)

	capture.Observe(t.Context(), observed(111, 1, false, false))
	settings.Result.Config.Inbox.DMWhitelist = []settingsdomain.InboxWhitelistEntry{{ChatID: 111}}
	capture.Observe(t.Context(), observed(111, 1, false, false))
	capture.Observe(t.Context(), observed(111, 1, false, false))

	rows, err := store.Read(111)
	if err != nil || len(rows) != 1 {
		t.Fatalf("rows %d, err %v", len(rows), err)
	}
}

// Feature: 收件匣擷取
//
//	Scenario: 設定讀取失敗、設定無效與寫檔失敗只略過該則，不中斷（go-inbox-capture: Inbox capture parity）
//	  Given 讀取失敗的設定；尚未建立的設定；收件匣根目錄位置被一個檔案佔住
//	  When 觀測訊息交給 Capture
//	  Then 不 panic、不寫入任何東西
func Test_Capture_SkipsWhatItCannotStore(t *testing.T) {
	broken := inboxSettings(nil)
	broken.LoadError = errors.New("database is locked")
	capture, store := newCaptureIn(t, broken, false, true)
	capture.Observe(t.Context(), observed(111, 1, false, false))
	brokenRows, _ := store.Read(111)

	empty := inboxSettings(nil)
	empty.Result = settingsdomain.LoadResult{State: settingsdomain.LoadStateEmpty}
	capture, store = newCaptureIn(t, empty, false, true)
	capture.Observe(t.Context(), observed(111, 1, false, false))
	emptyRows, _ := store.Read(111)

	blocked := filepath.Join(t.TempDir(), "occupied")
	if err := os.WriteFile(blocked, []byte("file"), 0o600); err != nil {
		t.Fatal(err)
	}
	capture = &inbox.Capture{Settings: inboxSettings(nil), Sessions: fake.Sessions{}, FeedOverride: true, Store: inbox.NewStore(inbox.Root(blocked))}
	capture.Observe(t.Context(), observed(111, 1, false, false))

	if len(brokenRows) != 0 || len(emptyRows) != 0 {
		t.Fatalf("rows after failures: %d, %d", len(brokenRows), len(emptyRows))
	}
}
