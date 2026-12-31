package inbox_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"telebrain/application/inbox/command"
)

// Feature: 採用提議
//
//	Scenario: 採用後原通知原地改成新內容、不送新訊息；改通知失敗不影響採用（inbox-advice-thread: Brain proposes drafts and answers）
//	  Given 已送到主場的建議與一份改下一步的提議
//	  When 採用（一次編輯成功、一次編輯失敗）
//	  Then 都採用成功；通知各被編輯一次（同一則訊息、帶新下一步與按鈕）；沒有任何新訊息
func Test_AdviceRunner_AdoptRewritesTheNotice(t *testing.T) {
	for name, editFailure := range map[string]error{"edited": nil, "edit fails": errors.New("telegram down")} {
		t.Run(name, func(t *testing.T) {
			fixture := newAdviceFixture(t)
			advice := fixture.delivered(t)
			fixture.chat.editFailure = editFailure
			now := func() time.Time { return fixture.now }
			next := "先回覆日期"
			if err := command.NewProposeAdvice(fixture.repository, now).Handle(t.Context(), command.ProposeAdviceInput{AdviceID: advice.ID, NextStep: &next}); err != nil {
				t.Fatal(err)
			}

			err := command.NewAdoptAdviceDraft(fixture.repository, nil, fixture.runner, now).Handle(t.Context(), advice.ID)

			stored, getErr := fixture.repository.Get(t.Context(), advice.ID)
			if err != nil || getErr != nil || stored.ProposalJSON != nil || !strings.Contains(*stored.ResultJSON, next) {
				t.Fatalf("adopt %v, stored %+v (%v)", err, stored, getErr)
			}
			if len(fixture.chat.edits) != 1 || len(fixture.chat.notices()) != 1 || len(fixture.chat.replies) != 0 {
				t.Fatalf("edits %d, notices %d, replies %d", len(fixture.chat.edits), len(fixture.chat.notices()), len(fixture.chat.replies))
			}
			edit := fixture.chat.edits[0]
			if edit.id != *advice.SentMessageID || !strings.Contains(edit.text, "👉 "+next) || !edit.html || len(edit.keyboard.InlineKeyboard) == 0 {
				t.Fatalf("edit %+v", edit)
			}
		})
	}
}
