package query_test

import (
	"errors"
	"testing"

	"telebrain/application/inbox/query"
	"telebrain/application/userclient/unit_test/fake"
	settingsdomain "telebrain/domain/settings"
)

// Feature: 建議一鍵代發
//
//	Scenario: 開關只在設定可用且 features.advice_send 開啟時為真，每次呼叫都重讀
//	  Given 預設設定、開啟的設定、讀不到的設定與讀取失敗
//	  When 查開關
//	  Then 依序為 false、true、false、錯誤；改設定後下一次呼叫就反映
//
// spectra-scenario: advice-send / Disabled by default
func Test_AdviceSendFeature_Enabled(t *testing.T) {
	config := settingsdomain.NewFirstRunConfig()
	settings := &fake.Settings{Result: settingsdomain.LoadResult{State: settingsdomain.LoadStateLoaded, Config: config}}
	feature := query.NewAdviceSendFeature(settings)

	byDefault, defaultErr := feature.Enabled(t.Context())
	config.Features.AdviceSend = true
	settings.Result.Config = config
	switched, switchedErr := feature.Enabled(t.Context())
	settings.Result.State = settingsdomain.LoadStateInvalid
	unusable, unusableErr := feature.Enabled(t.Context())
	settings.LoadError = errors.New("disk")
	_, loadErr := feature.Enabled(t.Context())

	if defaultErr != nil || switchedErr != nil || unusableErr != nil || byDefault || !switched || unusable || loadErr == nil {
		t.Fatalf("default %v %v, switched %v %v, unusable %v %v, load error %v", byDefault, defaultErr, switched, switchedErr, unusable, unusableErr, loadErr)
	}
}
