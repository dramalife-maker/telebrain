package inbox_test

import (
	"testing"
	"time"

	"telebrain/application/inbox/command"
	domain "telebrain/domain/inbox"
)

// Feature: 主動建議
//
//	Scenario: 標為不需要後在主控台復原，Telegram 通知的鍵盤放回加入待辦與已處理／不需要
//	  Given 已送到主場的建議，在 Telegram 標為不需要（鍵盤已移除）
//	  When 復原
//	  Then 同一則通知的鍵盤改回兩列：加入待辦，已處理與不需要；沒有新訊息
//
// spectra-scenario: inbox-proactive-advice / Restore puts the buttons back
func Test_AdviceRunner_RestorePutsTheKeyboardBack(t *testing.T) {
	fixture := newAdviceFixture(t)
	advice := fixture.delivered(t)
	notNeeded := domain.DismissNotNeeded
	if err := fixture.repository.Dismiss(t.Context(), advice.ID, &notNeeded, fixture.now); err != nil {
		t.Fatal(err)
	}

	err := command.NewRestoreAdvice(fixture.repository, fixture.runner, func() time.Time { return fixture.now }).Handle(t.Context(), advice.ID)

	markups := fixture.chat.keyboards()
	if err != nil || len(markups) != 1 || markups[0].id != *advice.SentMessageID || len(fixture.chat.notices()) != 1 {
		t.Fatalf("restore %v, markups %+v, notices %d", err, markups, len(fixture.chat.notices()))
	}
	rows := markups[0].keyboard.InlineKeyboard
	if len(rows) != 2 || rows[0][0].Text != "加入待辦" || rows[1][0].Text != "已處理" || rows[1][1].Text != "不需要" {
		t.Fatalf("keyboard = %+v", rows)
	}
}
