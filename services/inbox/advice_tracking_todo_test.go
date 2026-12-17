package inbox_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"telebrain/application/todo/dto"
	domain "telebrain/domain/inbox"
)

// linkTodo makes a new todo of the advice.
func (fixture *adviceFixture) linkTodo(t *testing.T, id int64) {
	t.Helper()
	if _, err := fixture.runner.Todos.Handle(t.Context(), dto.CreateTodoInput{Title: "回覆交期", Source: dto.Source{AdviceID: &id}}); err != nil {
		t.Errorf("link a todo: %v", err)
	}
}

const trackDecision = `"decision":"track","summary":"等陳經理回覆","facts":[],"questions":[],"next_step":"","reply_draft":null,"tracking":{"waiting_on":"陳經理","waiting_for":"設計圖","due_date":null}`

// replied is a delivered action advice the owner then answered in its topic; aged sends it down the single path.
func (fixture *adviceFixture) replied(t *testing.T, aged bool) int64 {
	t.Helper()
	id := fixture.delivered(t).ID
	if aged {
		fixture.age(t, id)
	}
	fixture.now = fixture.now.Add(5 * time.Minute)
	fixture.capture(t, domain.Out, 520, 1, "圖哪天會好？")
	return id
}

// answerTrack answers the re-evaluation of the advice with track on either path and runs before first.
func (fixture *adviceFixture) answerTrack(id int64, before func()) {
	fixture.script.group = func(context.Context, string, bool) (string, error) {
		before()
		return fmt.Sprintf(`{"assignments":[],"suggestions":[{"advice_id":%d,%s}]}`, id, trackDecision), nil
	}
	fixture.script.reevaluat = func(context.Context, string, bool) (string, error) {
		before()
		return "{" + trackDecision + "}", nil
	}
}

// reevalLevelOf is the level of the last re-evaluation of the advice.
func (fixture *adviceFixture) reevalLevelOf(id int64, aged bool) domain.ReevalLevel {
	if aged {
		return fixture.script.level
	}
	return fixture.script.levels[len(fixture.script.levels)-1][id]
}

// Feature: 追蹤與待辦互斥
//
//	Scenario: 有待辦的建議重新評估時不允許 track
//	  Given 已轉待辦的建議，擁有者在原話題反問
//	  When tick，分析仍回 track
//	  Then 給分析的等級不允許 track；建議仍是待辦分類、沒有下次提醒
//
// spectra-scenario: inbox-tracking / Switching an Advice with a todo is refused
func Test_AdviceRunner_AdviceWithATodoIsNotOfferedTrack_Table(t *testing.T) {
	for name, aged := range map[string]bool{"group": false, "single": true} {
		t.Run(name, func(t *testing.T) {
			fixture := newAdviceFixture(t)
			id := fixture.replied(t, aged)
			fixture.linkTodo(t, id)
			fixture.answerTrack(id, func() {})

			fixture.tick(t)

			batch := fixture.batch(t, id)
			if level := fixture.reevalLevelOf(id, aged); level.AllowsTrack() || !level.AllowsResolved() || !level.AllowsTodo() {
				t.Fatalf("level %v", level)
			}
			if domain.StoredKind(batch.ResultJSON) != domain.KindAction || batch.TrackNextRemindAt != nil {
				t.Fatalf("result %s, remind %v", *batch.ResultJSON, batch.TrackNextRemindAt)
			}
		})
	}
}

// Feature: 追蹤與待辦互斥
//
//	Scenario: 分析途中轉了待辦，回來的 track 丟棄
//	  Given 擁有者回覆過、還沒有待辦的建議
//	  When 分析途中轉待辦，分析回 track
//	  Then 建議仍是待辦分類、沒有下次提醒、watermark 不動、不算一次嘗試
//
// spectra-scenario: inbox-tracking / Switching an Advice with a todo is refused
func Test_AdviceRunner_TodoLinkedDuringAnEvaluationRefusesTrack_Table(t *testing.T) {
	for name, aged := range map[string]bool{"group": false, "single": true} {
		t.Run(name, func(t *testing.T) {
			fixture := newAdviceFixture(t)
			id := fixture.replied(t, aged)
			before, _, _ := fixture.watermarkAndAttempts(t, id)
			fixture.answerTrack(id, func() { fixture.linkTodo(t, id) })

			fixture.tick(t)

			batch := fixture.batch(t, id)
			watermark, attempts, waiting := fixture.watermarkAndAttempts(t, id)
			if domain.StoredKind(batch.ResultJSON) != domain.KindAction || batch.TrackNextRemindAt != nil || watermark != before || (name == "group" && (attempts != 0 || waiting)) {
				t.Fatalf("result %s, remind %v, watermark %d, attempts %d, waiting %v", *batch.ResultJSON, batch.TrackNextRemindAt, watermark, attempts, waiting)
			}
		})
	}
}
