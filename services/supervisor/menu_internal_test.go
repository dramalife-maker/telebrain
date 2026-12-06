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

const menuOwnerID = 4242

func menuConfig(enabled bool, publicURL string) settingsdomain.Config {
	config := settingsdomain.Config{MiniApp: settingsdomain.MiniAppConfig{Enabled: enabled, PublicURL: publicURL}}
	config.Chat.AdminID = menuOwnerID
	return config
}

// Feature: Telegram 選單入口
//
//	Scenario: 啟用且有網址時把擁有者私訊的選單設成 web_app
//	  Given 啟用且有對外網址的設定
//	  When 套用選單
//	  Then 對 admin_id 設 web_app 按鈕（文字 telebrain、網址為對外網址），只一次
//
// spectra-scenario: telegram-mini-app / Enabling sets the menu button
func Test_MenuButton_EnabledSetsTheWebAppButton(t *testing.T) {
	recorder := &menuRecorder{}
	var menu menuButton

	menu.apply(t.Context(), recorder, menuConfig(true, "https://tb.example.com"))

	want := []recordedMenuCall{{chatID: menuOwnerID, button: telegram.WebAppMenuButton("telebrain", "https://tb.example.com")}}
	if !reflect.DeepEqual(recorder.calls, want) {
		t.Fatalf("calls = %+v, want %+v", recorder.calls, want)
	}
}

// Feature: Telegram 選單入口
//
//	Scenario: 啟動時本來就停用不送任何選單設定，不蓋掉擁有者自訂的選單按鈕
//	  Given 停用的設定，或啟用但網址空白
//	  When 套用選單
//	  Then 沒有任何 setChatMenuButton 呼叫
func Test_MenuButton_DisabledAtStartSendsNothing(t *testing.T) {
	for name, config := range map[string]settingsdomain.Config{"disabled": menuConfig(false, "https://tb.example.com"), "blank url": menuConfig(true, " ")} {
		recorder := &menuRecorder{}
		var menu menuButton

		menu.apply(t.Context(), recorder, config)

		if len(recorder.calls) != 0 {
			t.Errorf("%s: calls = %+v", name, recorder.calls)
		}
	}
}

// Feature: Telegram 選單入口
//
//	Scenario: 執行期間由啟用變停用或清空網址時設回預設，只一次
//	  Given 這個行程已設過 web_app 按鈕
//	  When 之後以停用的設定（或啟用但網址清空）套用，再套用一次停用
//	  Then 設回預設各一次，第二次停用不再呼叫
//
// spectra-scenario: telegram-mini-app / Disabling restores the default menu button
func Test_MenuButton_DisablingAfterEnablingRestoresTheDefault(t *testing.T) {
	for name, after := range map[string]settingsdomain.Config{"disabled": menuConfig(false, "https://tb.example.com"), "url cleared": menuConfig(true, "")} {
		recorder := &menuRecorder{}
		var menu menuButton

		menu.apply(t.Context(), recorder, menuConfig(true, "https://tb.example.com"))
		menu.apply(t.Context(), recorder, after)
		menu.apply(t.Context(), recorder, after)

		want := []recordedMenuCall{
			{chatID: menuOwnerID, button: telegram.WebAppMenuButton("telebrain", "https://tb.example.com")},
			{chatID: menuOwnerID, button: telegram.DefaultMenuButton()},
		}
		if !reflect.DeepEqual(recorder.calls, want) {
			t.Errorf("%s: calls = %+v, want %+v", name, recorder.calls, want)
		}
	}
}

// Feature: Telegram 選單入口
//
//	Scenario: 選單設定失敗只記日誌；設回預設失敗時下次還會再試
//	  Given 一律失敗的 Bot API
//	  When 啟用後停用，再停用一次
//	  Then 照常回來，設回預設共嘗試兩次
func Test_MenuButton_FailureIsOnlyLoggedAndRetried(t *testing.T) {
	recorder := &menuRecorder{err: errors.New("telegram is down")}
	var menu menuButton

	menu.apply(t.Context(), recorder, menuConfig(true, "https://tb.example.com"))
	menu.apply(t.Context(), recorder, menuConfig(false, ""))
	menu.apply(t.Context(), recorder, menuConfig(false, ""))

	if len(recorder.calls) != 3 {
		t.Fatalf("calls = %+v", recorder.calls)
	}
}
