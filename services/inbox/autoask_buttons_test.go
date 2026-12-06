package inbox_test

import (
	"testing"

	"telebrain/application/userclient/unit_test/fake"
	settingsdomain "telebrain/domain/settings"
	"telebrain/services/inbox"
	"telebrain/services/telegram"
)

// twoUserAllowlist lets both the owner (42) and a second user (43) press buttons in the home chat.
var twoUserAllowlist = telegram.NewAllowlist(settingsdomain.ChatConfig{Allowed: map[int64]settingsdomain.ChatAccess{-100777: {UserIDs: []int64{42, 43}}}})

// Feature: 自動詢問的暫停按鈕
//
//	Scenario: 只有擁有者按得動，按一次關掉功能，再按結果相同；別人按什麼都不改
//	  Given 開著自動詢問、擁有者是 42、允許名單有 42 與 43
//	  When 43 按「暫停自動詢問」，42 按兩次
//	  Then 43 得到「你沒有權限操作這個按鈕」且功能仍開；42 兩次都得到「已暫停自動詢問」、功能關閉、只存了一次設定
//
// spectra-scenario: advice-auto-ask / Owner pauses from Telegram
func Test_Buttons_OnlyTheOwnerPausesAutomaticAsking(t *testing.T) {
	config := settingsdomain.NewFirstRunConfig()
	config.Chat.AdminID = 42
	config.Features.AdviceAutoAsk = true
	settings := &fake.Settings{Result: settingsdomain.LoadResult{State: settingsdomain.LoadStateLoaded, Config: config}}
	asker := &inbox.AutoAsker{Settings: settings}
	buttons, bot := &inbox.Buttons{AutoAsk: asker}, &botFake{}

	buttons.Handle(t.Context(), bot, twoUserAllowlist, pressQuery(inbox.PauseAutoAskData, 43))
	stillOn := settings.Result.Config.Features.AdviceAutoAsk
	buttons.Handle(t.Context(), bot, twoUserAllowlist, pressQuery(inbox.PauseAutoAskData, 42))
	buttons.Handle(t.Context(), bot, twoUserAllowlist, pressQuery(inbox.PauseAutoAskData, 42))

	if !stillOn || settings.Result.Config.Features.AdviceAutoAsk || len(settings.Saved) != 1 ||
		len(bot.answers) != 3 || bot.answers[0] != "你沒有權限操作這個按鈕" || bot.answers[1] != "已暫停自動詢問" || bot.answers[2] != "已暫停自動詢問" {
		t.Fatalf("still on %v, saved %d, answers %v", stillOn, len(settings.Saved), bot.answers)
	}
}
