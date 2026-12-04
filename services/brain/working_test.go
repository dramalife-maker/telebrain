package brain_test

import (
	"context"
	"strings"
	"testing"

	"telebrain/services/brain"
)

// Feature: 大腦是否正在工作
//
//	Scenario: 對話或話題的回合進行中算對話；建議討論進行中算建議；結束後都不算（desktop-self-update: Restart refused while work is running）
//	  Given 閒著的大腦
//	  When 主對話回合進行中、話題回合進行中、建議討論回合進行中、以及全部結束後各問一次
//	  Then 依序是 對話、對話、建議、都沒有
func Test_Brain_Working(t *testing.T) {
	type working struct{ conversation, advice bool }
	var during []working
	fixture := newFixture(t, func(options *brain.Options) { options.Advice = discussed() })
	observe := func(want string) {
		fixture.backend.script = func(_ context.Context, _ *fakeSession, prompt string) error {
			if strings.Contains(prompt, want) {
				conversation, advice := fixture.brain.Working()
				during = append(during, working{conversation, advice})
			}
			return nil
		}
	}
	topic := "11"

	idleConversation, idleAdvice := fixture.brain.Working()
	observe("ping")
	_ = fixture.brain.Handle(t.Context(), message("ping"))
	_ = fixture.brain.Handle(t.Context(), chatMessage("ping", &topic))
	observe("怎麼回")
	_ = fixture.brain.Handle(t.Context(), replyMessage("怎麼回"))
	afterConversation, afterAdvice := fixture.brain.Working()

	want := []working{{conversation: true}, {conversation: true}, {advice: true}}
	if idleConversation || idleAdvice || afterConversation || afterAdvice || len(during) != len(want) || during[0] != want[0] || during[1] != want[1] || during[2] != want[2] {
		t.Fatalf("idle %v %v, during %+v, after %v %v", idleConversation, idleAdvice, during, afterConversation, afterAdvice)
	}
}
