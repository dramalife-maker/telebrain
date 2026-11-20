package query_test

import (
	"context"
	"testing"

	"telebrain/application/settings/dto"
	"telebrain/application/settings/query"
	settingsdomain "telebrain/domain/settings"
)

type fakeRepository struct{ result settingsdomain.LoadResult }

func (repository fakeRepository) Load(context.Context) (settingsdomain.LoadResult, error) {
	return repository.result, nil
}

func (repository fakeRepository) Save(context.Context, settingsdomain.Config) error { return nil }

// Feature: 讀取設定
//
//	Scenario: 沒有設定時回傳範本（go-runtime-skeleton: Setup mode and settings API）
//	  Given 空的設定
//	  When 查詢
//	  Then source 為 template、帶首次設定提示，mcp token 遮罩，defaults 含預設 briefing
func Test_GetConfig_Handle_ReturnsTemplate_Empty(t *testing.T) {
	handler := query.NewGetConfig(fakeRepository{})

	result, err := handler.Handle(context.Background())

	if err != nil || result.Source != dto.SourceTemplate || result.Notice == nil || *result.Notice != dto.NoticeFirstRun {
		t.Fatalf("result = %+v, err = %v", result, err)
	}
	if result.Config.MCP.Token != settingsdomain.SecretMask || result.Defaults["brain_briefing"] != settingsdomain.DefaultBrainBriefing() {
		t.Fatalf("result = %+v", result)
	}
}

// Feature: 讀取設定
//
//	Scenario: 已有完整設定時回傳遮罩後的設定
//	  Given 已儲存的完整設定
//	  When 查詢
//	  Then source 為 store、沒有提示、token 遮罩、提示給末四碼
func Test_GetConfig_Handle_ReturnsMaskedStoredConfig_Loaded(t *testing.T) {
	config := settingsdomain.NewFirstRunConfig()
	config.Chat.Token = "123456:ABCDEFGH"
	handler := query.NewGetConfig(fakeRepository{result: settingsdomain.LoadResult{State: settingsdomain.LoadStateLoaded, Config: config}})

	result, err := handler.Handle(context.Background())

	if err != nil || result.Source != dto.SourceStore || result.Notice != nil {
		t.Fatalf("result = %+v, err = %v", result, err)
	}
	if result.Config.Chat.Token != settingsdomain.SecretMask || result.SecretHints["chat.token"] == nil || *result.SecretHints["chat.token"] != "EFGH" {
		t.Fatalf("result = %+v", result)
	}
}

// Feature: 讀取設定
//
//	Scenario: 設定不完整時退回範本並提示
//	  Given 結構不完整的設定
//	  When 查詢
//	  Then source 為 template，提示說明設定讀不到
func Test_GetConfig_Handle_ReturnsTemplate_InvalidStored(t *testing.T) {
	handler := query.NewGetConfig(fakeRepository{result: settingsdomain.LoadResult{State: settingsdomain.LoadStateInvalid, Reason: "x"}})

	result, err := handler.Handle(context.Background())

	if err != nil || result.Source != dto.SourceTemplate || result.Notice == nil || *result.Notice != dto.NoticeUnreadable {
		t.Fatalf("result = %+v, err = %v", result, err)
	}
}
