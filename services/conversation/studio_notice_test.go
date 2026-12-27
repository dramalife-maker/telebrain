package conversation

import (
	"testing"

	settingsdomain "telebrain/domain/settings"
)

// Feature: 決定通知的按鈕網址
//
//	Scenario: 只有主場是私聊、Mini App 開著而且有對外網址時才有按鈕
//	  Given 主場是私聊或群組，Mini App 開或關，有或沒有對外網址
//	  When 問按鈕要開的網址
//	  Then 只有三個條件都成立時是對外網址，其他都是空的
//
// spectra-scenario: studio-decisions / Mini App is off
func Test_NoticeMiniAppURL(t *testing.T) {
	const address = "https://tb.example.com"
	for name, one := range map[string]struct {
		chatID  int64
		miniApp settingsdomain.MiniAppConfig
		want    string
	}{
		"private chat": {1001, settingsdomain.MiniAppConfig{Enabled: true, PublicURL: " " + address + " "}, address},
		"group":        {-1001234, settingsdomain.MiniAppConfig{Enabled: true, PublicURL: address}, ""},
		"off":          {1001, settingsdomain.MiniAppConfig{PublicURL: address}, ""},
		"no address":   {1001, settingsdomain.MiniAppConfig{Enabled: true}, ""},
	} {
		config := settingsdomain.Config{Chat: settingsdomain.ChatConfig{GroupID: one.chatID}, MiniApp: one.miniApp}
		if got := noticeMiniAppURL(config); got != one.want {
			t.Errorf("%s: %q, want %q", name, got, one.want)
		}
	}
}
