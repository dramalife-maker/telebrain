package inbox_test

import (
	"context"
	"fmt"
	"testing"
	"time"
)

// Feature: 追蹤提醒的按鈕
//
//	Scenario: 聊天允許但不是擁有者的使用者按任何一個 track: 按鈕都不改任何東西、不發訊、鍵盤與草稿保留
//	  Given 一則追蹤建議與一份等待送出的催促草稿；使用者 43 可在聊天按按鈕，擁有者是 42
//	  When 43 按催、再等、結案、送出、取消
//	  Then 每次只回「只有擁有者可以操作這個按鈕」；建議、提醒、鍵盤不變、沒有新草稿、沒有送出；之後 42 按送出仍送得出那份草稿
//
// spectra-scenario: inbox-tracking / Another allowed user presses a button
func Test_Buttons_TrackingIsOnlyForTheOwner_Table(t *testing.T) {
	for _, action := range []string{"nudge", "wait", "close", "send", "cancel"} {
		t.Run(action, func(t *testing.T) {
			fixture := newAdviceFixture(t)
			id := fixture.tracked(t, 600, "", fixture.now.Add(-48*time.Hour), fixture.now)
			drafted := 0
			fixture.script.nudge = func(context.Context, string) (string, error) {
				drafted++
				return `{"nudge":"請問報價單進度如何？"}`, nil
			}
			buttons, sender := fixture.trackingButtons()
			bot := &botFake{}
			press := func(data string, user int64) {
				buttons.Handle(t.Context(), bot, twoUserAllowlist, pressQuery(data, user))
			}
			press(fmt.Sprintf("track:nudge:%d", id), 42)
			draft := draftIDOf(fixture.chat.notices()[0], id)
			data := fmt.Sprintf("track:%s:%d", action, id)
			if action == "send" || action == "cancel" {
				data += ":" + draft
			}
			before := fixture.batch(t, id)
			answered, cleared := len(bot.answers), len(bot.keyboards)

			press(data, 43)

			after := fixture.batch(t, id)
			if len(bot.answers) != answered+1 || bot.answers[answered] != "只有擁有者可以操作這個按鈕" || len(bot.keyboards) != cleared || drafted != 1 || len(sender.sent()) != 0 ||
				after.DismissedAt != nil || !after.TrackNextRemindAt.Equal(*before.TrackNextRemindAt) || len(fixture.chat.notices()) != 1 {
				t.Fatalf("answers %v, keyboards %d, drafted %d, sent %d, batch %+v", bot.answers, len(bot.keyboards), drafted, len(sender.sent()), after)
			}
			press(fmt.Sprintf("track:send:%d:%s", id, draft), 42)
			if len(sender.sent()) != 1 {
				t.Fatalf("the owner sent %d, answers %v", len(sender.sent()), bot.answers)
			}
		})
	}
}
