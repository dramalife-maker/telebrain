package brain_test

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"telebrain/domain/chat"
	"telebrain/services/brain"
)

type turnRecorder struct{ turns []string }

func (recorder *turnRecorder) RecordReply() { recorder.turns = append(recorder.turns, "reply") }

func (recorder *turnRecorder) RecordFailure(agent, reason string) {
	recorder.turns = append(recorder.turns, "failure "+agent+": "+reason)
}

// brokenEdits is a messenger whose edits fail, so a reply never reaches the chat.
type brokenEdits struct{ *fakeMessenger }

func (brokenEdits) Edit(context.Context, string, string, string, chat.Format) error {
	return errors.New("edit refused")
}

func recordingFixture(t *testing.T, recorder *turnRecorder) *fixture {
	t.Helper()
	return newFixture(t, func(options *brain.Options) { options.Turns = recorder })
}

// Feature: 大腦回合紀錄
//
//	Scenario: 回覆送出算回覆過；開場說明不算回合（setup-wizard: First reply checks the item）
//	  Given 新 session
//	  When 使用者送一則訊息
//	  Then 只記一次回覆
func Test_Brain_Handle_RecordsADeliveredReply(t *testing.T) {
	recorder := &turnRecorder{}
	fixture := recordingFixture(t, recorder)
	fixture.queueReply("好", "plain")

	if err := fixture.brain.Handle(t.Context(), message("hi")); err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(recorder.turns, []string{"reply"}) {
		t.Fatalf("turns = %q", recorder.turns)
	}
}

// Feature: 大腦回合紀錄
//
//	Scenario: 回合失敗記下 agent 與原因（setup-wizard: Brain not logged in）
//	  Given agent 在回合中回報登入過期
//	  When 使用者送一則訊息
//	  Then 記一次失敗，原因含登入提示與原始錯誤
func Test_Brain_Handle_RecordsAFailedTurn(t *testing.T) {
	recorder := &turnRecorder{}
	fixture := recordingFixture(t, recorder)
	fixture.backend.script = func(_ context.Context, _ *fakeSession, prompt string) error {
		if strings.Contains(prompt, "[chat_id=") {
			return errors.New("dispatch failure")
		}
		return nil
	}

	if err := fixture.brain.Handle(t.Context(), message("hi")); err != nil {
		t.Fatal(err)
	}

	if want := []string{"failure fake: ⚠️ 可能是 agent CLI 登入過期，請重新登入後再試。\ndispatch failure"}; !reflect.DeepEqual(recorder.turns, want) {
		t.Fatalf("turns = %q", recorder.turns)
	}
}

// Feature: 大腦回合紀錄
//
//	Scenario: session 開不起來也是失敗的回合（setup-wizard: Brain not logged in）
//	  Given 開 session 就失敗
//	  When 使用者送一則訊息
//	  Then Handle 回錯誤並記一次該 agent 的失敗
func Test_Brain_Handle_RecordsASessionThatCannotOpen(t *testing.T) {
	recorder := &turnRecorder{}
	fixture := recordingFixture(t, recorder)
	fixture.backend.openErr = errors.New("authentication required")

	err := fixture.brain.Handle(t.Context(), message("hi"))

	if want := []string{"failure fake: authentication required"}; err == nil || !reflect.DeepEqual(recorder.turns, want) {
		t.Fatalf("err %v turns %q", err, recorder.turns)
	}
}

// Feature: 大腦回合紀錄
//
//	Scenario: 回覆送不到聊天室不算回覆過
//	  Given 編輯佔位訊息一律失敗
//	  When 使用者送一則訊息
//	  Then 沒有任何紀錄
func Test_Brain_Handle_RecordsNothing_UndeliveredReply(t *testing.T) {
	recorder := &turnRecorder{}
	messenger := &fakeMessenger{}
	fixture := newFixture(t, func(options *brain.Options) {
		options.Turns = recorder
		options.Messenger = brokenEdits{messenger}
	})
	fixture.queueReply("好", "plain")

	if err := fixture.brain.Handle(t.Context(), message("hi")); err != nil {
		t.Fatal(err)
	}

	if len(recorder.turns) != 0 {
		t.Fatalf("turns = %q", recorder.turns)
	}
}
