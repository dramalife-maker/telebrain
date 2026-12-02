package query_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"telebrain/application/userclient/query"
	"telebrain/application/userclient/unit_test/fake"
	settingsdomain "telebrain/domain/settings"
	"telebrain/domain/userclient"
)

func source(configured, sessionValid bool) (query.Source, *userclient.Hub, *userclient.Pending) {
	config := settingsdomain.NewFirstRunConfig()
	id := int32(12345)
	config.Inbox.UserClientConfigured, config.Inbox.UserClientAPIID, config.Inbox.UserClientAPIHash = configured, &id, "SECRET-API-HASH"
	hub, pending := userclient.NewHub(), userclient.NewPending()
	return query.Source{
		SessionPath: "data/telegram_user.session",
		Settings:    &fake.Settings{Result: settingsdomain.LoadResult{State: settingsdomain.LoadStateLoaded, Config: config}},
		Sessions:    fake.Sessions{IsValid: sessionValid},
		Pending:     pending,
		Hub:         hub,
	}, hub, pending
}

// Feature: 使用者帳號狀態
//
//	Scenario: connected 要旗標為真且 session 有效；登入進行中與收訊健康一併回報；狀態不含 session 與 api_hash（go-user-client: User-client login API parity）
//	  Given 旗標／session 各種組合、一次進行中的登入與收訊健康（active、最近更新時間、重連 3 次）
//	  When 取狀態
//	  Then 只有兩者都成立才 connected；configured 只看旗標；InProgress、ReceiveActive、LastUpdateAt、StallReconnectCount 照實；狀態序列化後不含 api_hash 內容與 session 路徑
func Test_GetStatus(t *testing.T) {
	both, hub, pending := source(true, true)
	pending.Put(userclient.Attempt{Login: &fake.Login{}})
	at := time.Date(2026, 11, 22, 10, 0, 0, 0, time.UTC)
	hub.SetReceiveActive(true)
	hub.NoteProgress(at)
	for range 3 {
		hub.NoteStallReconnect()
	}
	flagOnly, _, _ := source(true, false)
	sessionOnly, _, _ := source(false, true)

	connected := query.NewGetStatus(both).Handle(t.Context())
	noSession := query.NewGetStatus(flagOnly).Handle(t.Context())
	noFlag := query.NewGetStatus(sessionOnly).Handle(t.Context())

	if !connected.Connected || !connected.Configured || !connected.InProgress || !connected.ReceiveActive || connected.LastUpdateAt == nil || !connected.LastUpdateAt.Equal(at) || connected.StallReconnectCount != 3 {
		t.Fatalf("connected status %+v", connected)
	}
	if noSession.Connected || !noSession.Configured || noFlag.Connected || noFlag.Configured || noSession.InProgress {
		t.Fatalf("no session %+v, no flag %+v", noSession, noFlag)
	}
	encoded, _ := json.Marshal(connected)
	if strings.Contains(string(encoded), "SECRET-API-HASH") || strings.Contains(string(encoded), "telegram_user.session") {
		t.Fatalf("status leaks a secret: %s", encoded)
	}
}

// Feature: 使用者帳號狀態（憑證）
//
//	Scenario: credentials_stored 只看 api_id 與 api_hash 是否已保存，與登入旗標和 session 無關
//	  Given 旗標關掉但 api_id、api_hash 都在；api_hash 為空；api_id 缺；設定未載入
//	  When 取狀態
//	  Then 只有第一種為 true，其餘為 false
func Test_GetStatus_CredentialsStored(t *testing.T) {
	kept, _, _ := source(false, false)
	noHash, _, _ := source(false, false)
	noID, _, _ := source(false, false)
	unloaded, _, _ := source(false, false)
	noHashConfig, noIDConfig := settingsdomain.NewFirstRunConfig(), settingsdomain.NewFirstRunConfig()
	id := int32(12345)
	noHashConfig.Inbox.UserClientAPIID = &id
	noHash.Settings = &fake.Settings{Result: settingsdomain.LoadResult{State: settingsdomain.LoadStateLoaded, Config: noHashConfig}}
	noIDConfig.Inbox.UserClientAPIHash = "hash"
	noID.Settings = &fake.Settings{Result: settingsdomain.LoadResult{State: settingsdomain.LoadStateLoaded, Config: noIDConfig}}
	unloaded.Settings = &fake.Settings{Result: settingsdomain.LoadResult{State: settingsdomain.LoadStateEmpty}}

	got := []query.Status{
		query.NewGetStatus(kept).Handle(t.Context()), query.NewGetStatus(noHash).Handle(t.Context()),
		query.NewGetStatus(noID).Handle(t.Context()), query.NewGetStatus(unloaded).Handle(t.Context()),
	}

	if !got[0].CredentialsStored || got[0].Configured || got[0].Connected || got[1].CredentialsStored || got[2].CredentialsStored || got[3].CredentialsStored {
		t.Fatalf("statuses %+v", got)
	}
}

// Feature: 最近對話
//
//	Scenario: 連線時回收訊任務列出的對話，未連線回 connected=false 與空清單（go-user-client: Recent dialogs are listed）
//	  Given 收訊任務列出兩個對話（一個群組有標題、一個私訊沒有標題）；另一個未連線的設定
//	  When 取最近對話
//	  Then 連線時 connected=true 並帶兩筆欄位（chat_id、title、is_group）；未連線時 connected=false 且沒有對話，即使 hub 裡有快取
func Test_ListDialogs(t *testing.T) {
	connectedSource, hub, _ := source(true, true)
	title := "工作群"
	hub.SetDialogs([]userclient.Dialog{{ChatID: -1001, Title: &title, IsGroup: true}, {ChatID: 555}})
	offline, offlineHub, _ := source(true, false)
	offlineHub.SetDialogs([]userclient.Dialog{{ChatID: -1001, Title: &title, IsGroup: true}})

	connected := query.NewListDialogs(connectedSource).Handle(t.Context())
	disconnected := query.NewListDialogs(offline).Handle(t.Context())

	if !connected.Connected || len(connected.Dialogs) != 2 || connected.Dialogs[0].ChatID != -1001 || *connected.Dialogs[0].Title != "工作群" || !connected.Dialogs[0].IsGroup ||
		connected.Dialogs[1].Title != nil || connected.Dialogs[1].IsGroup {
		t.Fatalf("connected %+v", connected)
	}
	if disconnected.Connected || len(disconnected.Dialogs) != 0 {
		t.Fatalf("disconnected %+v", disconnected)
	}
}
