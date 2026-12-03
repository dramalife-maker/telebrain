package repository

import (
	"reflect"
	"testing"

	settingsdomain "telebrain/domain/settings"
	"telebrain/domain/todo"
)

// Feature: 外部同步總開關
//
//	Scenario: 把開關關掉再打開，連接器、同步連結與同步設定都不變（todo-sync-feature-toggle: Sync data is kept while disabled）
//	  Given 暫存資料庫裡的一個連接器、一條同步連結、改過的同步間隔，開關開啟
//	  When 儲存設定把開關關掉，再儲存一次打開
//	  Then 連接器、連結與同步設定與原本相同
//
// spectra-scenario: todo-sync-feature-toggle / Data survives a toggle
func Test_SettingsRepository_TodoSyncToggleKeepsTheSyncData(t *testing.T) {
	ctx, sync, todos, _ := newSyncFixture(t)
	settings := NewSettingsRepository(sync.db)
	config := buildStoredConfig()
	config.Features.TodoSync = true
	connector, addErr := sync.Add(ctx, sampleConnector("fxg_notion"))
	todoID, createErr := todos.Create(ctx, todo.Draft{Title: "a", At: testNow})
	activateErr := sync.Activate(ctx, todoID, connector, "EXT-1", "h1", testNow)
	syncSettings, readErr := sync.Settings(ctx)
	syncSettings.IntervalHours, syncSettings.DefaultConnectorID = 7, &connector
	storeErr := sync.SaveSettings(ctx, syncSettings)
	connectorsBefore, _ := sync.List(ctx)
	linksBefore, _ := sync.Links(ctx)
	settingsBefore, _ := sync.Settings(ctx)
	if addErr != nil || createErr != nil || activateErr != nil || readErr != nil || storeErr != nil || len(linksBefore) != 1 {
		t.Fatalf("arrange: %v %v %v %v %v, links %+v", addErr, createErr, activateErr, readErr, storeErr, linksBefore)
	}

	var loaded []settingsdomain.LoadResult
	for _, on := range []bool{true, false, true} {
		config.Features.TodoSync = on
		if err := settings.Save(ctx, config); err != nil {
			t.Fatal(err)
		}
		result, err := settings.Load(ctx)
		if err != nil {
			t.Fatal(err)
		}
		loaded = append(loaded, result)
	}

	connectorsAfter, _ := sync.List(ctx)
	linksAfter, _ := sync.Links(ctx)
	settingsAfter, _ := sync.Settings(ctx)
	if !loaded[0].Config.Features.TodoSync || loaded[1].Config.Features.TodoSync || !loaded[2].Config.Features.TodoSync {
		t.Fatalf("switch read back %v %v %v", loaded[0].Config.Features, loaded[1].Config.Features, loaded[2].Config.Features)
	}
	if !reflect.DeepEqual(connectorsAfter, connectorsBefore) || !reflect.DeepEqual(linksAfter, linksBefore) || !reflect.DeepEqual(settingsAfter, settingsBefore) {
		t.Fatalf("connectors %+v / %+v, links %+v / %+v, settings %+v / %+v", connectorsBefore, connectorsAfter, linksBefore, linksAfter, settingsBefore, settingsAfter)
	}
}
