package query_test

import (
	"errors"
	"testing"

	"telebrain/application/todosync/query"
	userclientfake "telebrain/application/userclient/unit_test/fake"
	settingsdomain "telebrain/domain/settings"
)

// Feature: 外部同步總開關
//
//	Scenario: 開關每次讀已儲存的設定；沒有可用的設定時為關閉；讀取失敗回錯誤（todo-sync-feature-toggle: External sync is off unless enabled）
//	  Given 已儲存的設定、沒有設定、讀取失敗的設定庫
//	  When 讀開關，改存開啟後再讀一次
//	  Then 預設為關閉、改存後立刻為開啟；沒有設定時為關閉（即使欄位是開的）；讀取失敗回錯誤且為關閉
func Test_FeatureSwitch_ReadsTheStoredSettingEachTime(t *testing.T) {
	stored := settingsdomain.NewFirstRunConfig()
	settings := &userclientfake.Settings{Result: settingsdomain.LoadResult{State: settingsdomain.LoadStateLoaded, Config: stored}}
	feature := query.NewFeatureSwitch(settings)

	before, beforeErr := feature.Enabled(t.Context())
	stored.Features.TodoSync = true
	settings.Result.Config = stored
	after, afterErr := feature.Enabled(t.Context())
	settings.Result.State = settingsdomain.LoadStateEmpty
	empty, emptyErr := feature.Enabled(t.Context())
	settings.Result.State, settings.LoadError = settingsdomain.LoadStateLoaded, errors.New("database is locked")
	failed, failedErr := feature.Enabled(t.Context())

	if beforeErr != nil || afterErr != nil || emptyErr != nil || before || !after || empty {
		t.Fatalf("before %v, after %v, empty %v (errors %v %v %v)", before, after, empty, beforeErr, afterErr, emptyErr)
	}
	if failed || failedErr == nil {
		t.Fatalf("unreadable settings: %v, %v", failed, failedErr)
	}
}
