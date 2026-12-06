package supervisor

import (
	"context"
	"errors"
	"reflect"
	"testing"

	settingsdomain "telebrain/domain/settings"
	"telebrain/services/telegram"
)

type recordedMenuCall struct {
	chatID int64
	button telegram.MenuButton
}

type menuRecorder struct {
	calls []recordedMenuCall
	err   error
}

func (recorder *menuRecorder) SetChatMenuButton(_ context.Context, chatID int64, button telegram.MenuButton) error {
	recorder.calls = append(recorder.calls, recordedMenuCall{chatID: chatID, button: button})
	return recorder.err
}

// Feature: Telegram 選單入口
//
//	Scenario: 啟用且有網址時把擁有者私訊的選單設成 web_app；關閉或網址清空時設回預設；失敗只記日誌
//	  Given 啟用、關閉、啟用但網址空白三種設定，與一個一律失敗的 Bot API
//	  When 套用選單
//	  Then 啟用的對 admin_id 設 web_app 按鈕（文字 telebrain、網址為對外網址）；其餘對 admin_id 設 default；失敗不 panic 也不回錯誤
//
// spectra-scenario: telegram-mini-app / Enabling sets the menu button
// spectra-scenario: telegram-mini-app / Disabling restores the default menu button
func Test_SyncMenuButton_Table(t *testing.T) {
	const ownerID = 4242
	tests := []struct {
		name   string
		config settingsdomain.MiniAppConfig
		want   telegram.MenuButton
	}{
		{name: "enabled", config: settingsdomain.MiniAppConfig{Enabled: true, PublicURL: "https://tb.example.com"}, want: telegram.WebAppMenuButton("telebrain", "https://tb.example.com")},
		{name: "disabled", config: settingsdomain.MiniAppConfig{PublicURL: "https://tb.example.com"}, want: telegram.DefaultMenuButton()},
		{name: "enabled with a blank url", config: settingsdomain.MiniAppConfig{Enabled: true, PublicURL: " "}, want: telegram.DefaultMenuButton()},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			recorder := &menuRecorder{}
			config := settingsdomain.Config{MiniApp: testCase.config}
			config.Chat.AdminID = ownerID

			syncMenuButton(t.Context(), recorder, config)

			if len(recorder.calls) != 1 || recorder.calls[0].chatID != ownerID || !reflect.DeepEqual(recorder.calls[0].button, testCase.want) {
				t.Fatalf("calls = %+v, want %+v", recorder.calls, testCase.want)
			}
		})
	}
}

// Feature: Telegram 選單入口
//
//	Scenario: 選單設定失敗不影響其他流程
//	  Given 一律失敗的 Bot API
//	  When 套用選單
//	  Then 照常回來，已嘗試過一次
func Test_SyncMenuButton_FailureIsOnlyLogged(t *testing.T) {
	recorder := &menuRecorder{err: errors.New("telegram is down")}
	config := settingsdomain.Config{MiniApp: settingsdomain.MiniAppConfig{Enabled: true, PublicURL: "https://tb.example.com"}}

	syncMenuButton(t.Context(), recorder, config)

	if len(recorder.calls) != 1 {
		t.Fatalf("calls = %+v", recorder.calls)
	}
}
