package inbox_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"telebrain/application/inbox/command"
	domain "telebrain/domain/inbox"
)

// ownerEdits saves what the advice waits for as the owner does.
func (fixture *adviceFixture) ownerEdits(t *testing.T, id int64, waitingOn, waitingFor, due string) {
	t.Helper()
	save := command.NewSaveAdviceTracking(fixture.repository, func() time.Time { return fixture.now })
	if _, err := save.Handle(t.Context(), id, command.AdviceTrackingInput{WaitingOn: waitingOn, WaitingFor: waitingFor, DueDate: due}); err != nil {
		t.Errorf("save the tracking: %v", err)
	}
}

// ownerSetsKind changes the kind of the advice as the owner does.
func (fixture *adviceFixture) ownerSetsKind(t *testing.T, id int64, kind domain.AdviceKind) {
	t.Helper()
	set := command.NewSetAdviceKind(fixture.repository, fixture.store, fixture.runner, func() time.Time { return fixture.now })
	if err := set.Handle(t.Context(), id, kind); err != nil {
		t.Errorf("set the kind: %v", err)
	}
}

// watermarkAndAttempts are the re-evaluation watermark, attempts and next attempt of the advice.
func (fixture *adviceFixture) watermarkAndAttempts(t *testing.T, id int64) (watermark int64, attempts int, waiting bool) {
	t.Helper()
	batch := fixture.batch(t, id)
	if batch.ReevalWatermark != nil {
		watermark = *batch.ReevalWatermark
	}
	return watermark, batch.ReevalAttempts, batch.ReevalNextAttemptAt != nil
}

// trackedSuggestion is one member of a group re-evaluation answer about a tracked advice; an update carries the tracking
// 王小明, 報價單 and due.
func trackedSuggestion(id int64, decision, due string) string {
	tracking := ""
	if decision == "update" {
		tracking = fmt.Sprintf(`,"tracking":{"waiting_on":"王小明","waiting_for":"報價單","due_date":"%s"}`, due)
	}
	return fmt.Sprintf(`{"advice_id":%d,"decision":"%s","summary":"新摘要","facts":[],"questions":[],"next_step":"","reply_draft":null%s}`, id, decision, tracking)
}

// groupAnswer assigns message 610 to the advice owner and carries the suggestions.
func groupAnswer(owner int64, suggestions ...string) string {
	return fmt.Sprintf(`{"assignments":[{"message_id":610,"advice_id":%d}],"suggestions":[%s]}`, owner, strings.Join(suggestions, ","))
}

// Feature: 重新評估不蓋掉擁有者的修改
//
//	Scenario: 評估進行中擁有者改了等誰、等什麼、期限、類型，或改掉類型又改回追蹤，這一則的結果丟棄
//	  Given 追蹤中的建議，對方在同一話題送來新訊息
//	  When 分析途中擁有者修改，分析回 update 或 resolved
//	  Then 擁有者的值保留、摘要不變、建議未結案、評估不改通知；watermark 不動、不算一次嘗試；下一個 tick 再評估
//
// spectra-scenario: inbox-tracking / Owner edit during an evaluation is kept
// spectra-scenario: inbox-tracking / Kind changed during an evaluation is kept
func Test_AdviceRunner_GroupResultIsDroppedAfterAnOwnerChange_Table(t *testing.T) {
	const due = "2026-11-30"
	tests := []struct {
		name  string
		owner func(t *testing.T, fixture *adviceFixture, id int64)
		kind  domain.AdviceKind
		want  domain.AdviceTracking
	}{
		{name: "waiting_for", kind: domain.KindTrack, want: domain.AdviceTracking{WaitingOn: "王小明", WaitingFor: "正式報價單", DueDate: due},
			owner: func(t *testing.T, fixture *adviceFixture, id int64) {
				fixture.ownerEdits(t, id, "王小明", "正式報價單", due)
			}},
		{name: "waiting_on", kind: domain.KindTrack, want: domain.AdviceTracking{WaitingOn: "陳經理", WaitingFor: "報價單", DueDate: due},
			owner: func(t *testing.T, fixture *adviceFixture, id int64) {
				fixture.ownerEdits(t, id, "陳經理", "報價單", due)
			}},
		{name: "due date", kind: domain.KindTrack, want: domain.AdviceTracking{WaitingOn: "王小明", WaitingFor: "報價單", DueDate: "2026-12-05"},
			owner: func(t *testing.T, fixture *adviceFixture, id int64) {
				fixture.ownerEdits(t, id, "王小明", "報價單", "2026-12-05")
			}},
		{name: "due date cleared", kind: domain.KindTrack, want: domain.AdviceTracking{WaitingOn: "王小明", WaitingFor: "報價單"},
			owner: func(t *testing.T, fixture *adviceFixture, id int64) {
				fixture.ownerEdits(t, id, "王小明", "報價單", "")
			}},
		{name: "kind", kind: domain.KindAction, want: domain.AdviceTracking{WaitingOn: "王小明", WaitingFor: "報價單", DueDate: due},
			owner: func(t *testing.T, fixture *adviceFixture, id int64) { fixture.ownerSetsKind(t, id, domain.KindAction) }},
		{name: "tracked again", kind: domain.KindTrack, want: domain.AdviceTracking{WaitingOn: "王小明", WaitingFor: "報價單", DueDate: due},
			owner: func(t *testing.T, fixture *adviceFixture, id int64) {
				fixture.ownerSetsKind(t, id, domain.KindAction)
				fixture.now = fixture.now.Add(time.Minute)
				fixture.ownerSetsKind(t, id, domain.KindTrack)
			}},
	}
	for _, testCase := range tests {
		for _, decision := range []string{"update", "resolved"} {
			t.Run(testCase.name+"/"+decision, func(t *testing.T) {
				fixture := newAdviceFixture(t)
				id := fixture.tracked(t, 600, due, fixture.now.Add(-2*time.Hour), fixture.now.Add(48*time.Hour))
				fixture.capture(t, domain.In, 610, 1, "報價單如附件")
				calls, ownerNotices := 0, 0
				before, _, _ := fixture.watermarkAndAttempts(t, id)
				fixture.script.group = func(context.Context, string, bool) (string, error) {
					calls++
					if calls == 1 {
						testCase.owner(t, fixture, id)
						ownerNotices = len(fixture.chat.edits)
						return groupAnswer(id, trackedSuggestion(id, decision, due)), nil
					}
					return groupAnswer(id, trackedSuggestion(id, "unchanged", due)), nil
				}

				fixture.tick(t)

				batch := fixture.batch(t, id)
				tracking := domain.StoredTracking(batch.ResultJSON)
				if !batch.Open() || domain.StoredKind(batch.ResultJSON) != testCase.kind || tracking == nil || tracking.WaitingOn != testCase.want.WaitingOn ||
					tracking.WaitingFor != testCase.want.WaitingFor || tracking.DueDate != testCase.want.DueDate || strings.Contains(*batch.ResultJSON, "新摘要") {
					t.Fatalf("batch open %v, result %s", batch.Open(), *batch.ResultJSON)
				}
				watermark, attempts, waiting := fixture.watermarkAndAttempts(t, id)
				if watermark != before || attempts != 0 || waiting || len(fixture.chat.edits) != ownerNotices {
					t.Fatalf("watermark %d, attempts %d, waiting %v, edits %+v", watermark, attempts, waiting, fixture.chat.edits)
				}
				fixture.tick(t)
				if calls != 2 {
					t.Fatalf("group re-evaluations %d", calls)
				}
			})
		}
	}
}

// Feature: 重新評估不蓋掉擁有者的修改
//
//	Scenario: 同一組裡只有被擁有者改過的那一則被丟棄
//	  Given 同一話題兩則追蹤建議
//	  When 分析途中擁有者改了第一則，分析把新訊息歸給第一則並 update 兩則
//	  Then 第一則保留擁有者的值、watermark 不動、沒有拿到新訊息；第二則照常更新、watermark 前進
//
// spectra-scenario: inbox-tracking / Owner edit during an evaluation is kept
func Test_AdviceRunner_GroupWritesTheOtherMembersAfterAnOwnerChange(t *testing.T) {
	const due = "2026-11-30"
	fixture := newAdviceFixture(t)
	edited := fixture.tracked(t, 600, due, fixture.now.Add(-2*time.Hour), fixture.now.Add(48*time.Hour))
	other := fixture.tracked(t, 601, due, fixture.now.Add(-2*time.Hour), fixture.now.Add(48*time.Hour))
	fixture.capture(t, domain.In, 610, 1, "報價單如附件")
	fixture.script.group = func(context.Context, string, bool) (string, error) {
		fixture.ownerEdits(t, edited, "王小明", "正式報價單", due)
		return groupAnswer(edited, trackedSuggestion(edited, "update", due), trackedSuggestion(other, "update", due)), nil
	}

	fixture.tick(t)

	owned, err := fixture.repository.OwnedInbound(t.Context(), edited)
	editedMark, _, _ := fixture.watermarkAndAttempts(t, edited)
	otherMark, _, _ := fixture.watermarkAndAttempts(t, other)
	if err != nil || len(owned) != 1 || editedMark != 600 || otherMark != 610 || !strings.Contains(*fixture.batch(t, other).ResultJSON, "新摘要") ||
		!strings.Contains(*fixture.batch(t, edited).ResultJSON, "正式報價單") || strings.Contains(*fixture.batch(t, edited).ResultJSON, "新摘要") {
		t.Fatalf("owned %+v %v, watermarks %d %d, edited %s", owned, err, editedMark, otherMark, *fixture.batch(t, edited).ResultJSON)
	}
	if len(fixture.chat.edits) != 1 {
		t.Fatalf("edits %+v", fixture.chat.edits)
	}
}

// Feature: 重新評估不蓋掉擁有者的修改
//
//	Scenario: 單則重新評估途中擁有者改了類型，不論分析回什麼都丟棄
//	  Given 超過話題組時間窗的待辦建議，擁有者在原話題回覆
//	  When 分析途中擁有者改成 fyi，分析回 resolved、update、unchanged 或 separate
//	  Then 建議仍開啟、類型是 fyi、摘要不變、watermark 不動、不算一次嘗試
//
// spectra-scenario: inbox-tracking / Kind changed during an evaluation is kept
func Test_AdviceRunner_SingleResultIsDroppedAfterAKindChange_Table(t *testing.T) {
	answers := map[string]string{
		"resolved":  resolvedJSON,
		"update":    `{"decision":"update","summary":"新摘要","facts":[],"questions":[],"next_step":"回覆對方","reply_draft":"我看看再回你"}`,
		"unchanged": unchangedJSON,
		"separate":  `{"decision":"separate","summary":"","facts":[],"questions":[],"next_step":"","reply_draft":null}`,
	}
	for decision, answer := range answers {
		t.Run(decision, func(t *testing.T) {
			fixture := newAdviceFixture(t)
			id := fixture.delivered(t).ID
			fixture.age(t, id)
			fixture.now = fixture.now.Add(5 * time.Minute)
			fixture.capture(t, domain.Out, 520, 1, "我看看")
			before, _, _ := fixture.watermarkAndAttempts(t, id)
			fixture.script.reevaluat = func(context.Context, string, bool) (string, error) {
				fixture.ownerSetsKind(t, id, domain.KindFYI)
				return answer, nil
			}

			fixture.tick(t)

			batch := fixture.batch(t, id)
			watermark, attempts, waiting := fixture.watermarkAndAttempts(t, id)
			_, _, singled := fixture.script.counts()
			if singled != 1 || !batch.Open() || domain.StoredKind(batch.ResultJSON) != domain.KindFYI || strings.Contains(*batch.ResultJSON, "新摘要") ||
				watermark != before || attempts != 0 || waiting {
				t.Fatalf("singled %d, open %v, watermark %d, attempts %d, waiting %v, result %s", singled, batch.Open(), watermark, attempts, waiting, *batch.ResultJSON)
			}
		})
	}
}

// Feature: 重新評估只在要移動時寫下次提醒
//
//	Scenario: 分析途中擁有者按再等，分析回同一期限的 update，下次提醒是按下時間加 48 小時
//	  Given 期限在未來的追蹤建議
//	  When 分析途中按再等，分析回 update、期限不變
//	  Then 內容照常更新；下次提醒仍是按下時間加 48 小時
//
// spectra-scenario: inbox-tracking / Waiting longer during an evaluation is kept
func Test_AdviceRunner_WaitLongerDuringAnEvaluationIsKept(t *testing.T) {
	const due = "2026-11-30"
	fixture := newAdviceFixture(t)
	id := fixture.tracked(t, 600, due, fixture.now.Add(-2*time.Hour), fixture.now.Add(48*time.Hour))
	fixture.capture(t, domain.In, 610, 1, "還在處理中")
	var pressed time.Time
	fixture.script.group = func(context.Context, string, bool) (string, error) {
		fixture.now = fixture.now.Add(time.Minute)
		pressed = fixture.now
		if _, ok, err := fixture.runner.WaitLonger(t.Context(), id); err != nil || !ok {
			t.Errorf("wait %v %v", ok, err)
		}
		return groupAnswer(id, trackedSuggestion(id, "update", due)), nil
	}

	fixture.tick(t)

	if remind := fixture.remindAt(t, id); !remind.Equal(pressed.Add(48*time.Hour)) || !strings.Contains(*fixture.batch(t, id).ResultJSON, "新摘要") {
		t.Fatalf("remind %s, pressed %s, result %s", remind, pressed, *fixture.batch(t, id).ResultJSON)
	}
}

// Feature: 重新評估只在要移動時寫下次提醒
//
//	Scenario: 分析改了期限時依新期限移動提醒
//	  Given 期限 11/30 的追蹤建議
//	  When 分析回 update、期限 12/10
//	  Then 下次提醒是 12/11 09:00
func Test_AdviceRunner_AChangedDueDateMovesTheReminder(t *testing.T) {
	fixture := newAdviceFixture(t)
	id := fixture.tracked(t, 600, "2026-11-30", fixture.now.Add(-2*time.Hour), fixture.now.Add(48*time.Hour))
	fixture.capture(t, domain.In, 610, 1, "改到 12/10 給你")
	fixture.script.group = func(context.Context, string, bool) (string, error) {
		return groupAnswer(id, trackedSuggestion(id, "update", "2026-12-10")), nil
	}

	fixture.tick(t)

	if remind := fixture.remindAt(t, id); !remind.Equal(at("2026-12-11 09:00:00")) {
		t.Fatalf("remind %s", remind)
	}
}

// Feature: 別處回覆的檢查不蓋掉擁有者的修改
//
//	Scenario: 分析途中擁有者改了等什麼，結果丟棄、訊息不記為已檢查，下一個 tick 再檢查
//	  Given 追蹤建議，對方在私訊回覆
//	  When 分析途中擁有者修改，分析回 resolved、update 或 unchanged
//	  Then 建議仍開啟、保留擁有者的值、沒有已檢查的訊息；下一個 tick 再分析一次
//
// spectra-scenario: inbox-tracking / Owner edit during an evaluation is kept
func Test_AdviceRunner_CounterpartResultIsDroppedAfterAnOwnerChange_Table(t *testing.T) {
	update := `{"decision":"update","summary":"新摘要","facts":[],"questions":[],"next_step":"","reply_draft":null,"tracking":{"waiting_on":"王小明","waiting_for":"報價單","due_date":null}}`
	for name, answer := range map[string]string{"resolved": resolvedJSON, "update": update, "unchanged": unchangedJSON} {
		t.Run(name, func(t *testing.T) {
			fixture := newAdviceFixture(t)
			fixture.directChat()
			id := fixture.tracked(t, 600, "", fixture.now.Add(-2*time.Hour), fixture.now.Add(48*time.Hour))
			fixture.directMessage(t, counterpartID, counterpartID, 71, 1, "報價單如附件")
			calls := 0
			fixture.script.reevaluat = func(context.Context, string, bool) (string, error) {
				calls++
				if calls == 1 {
					fixture.ownerEdits(t, id, "王小明", "正式報價單", "")
					return answer, nil
				}
				return unchangedJSON, nil
			}

			fixture.tick(t)

			batch := fixture.batch(t, id)
			tracking := domain.StoredTracking(batch.ResultJSON)
			if !batch.Open() || tracking == nil || tracking.WaitingFor != "正式報價單" || len(tracking.Seen) != 0 || strings.Contains(*batch.ResultJSON, "新摘要") {
				t.Fatalf("open %v, result %s", batch.Open(), *batch.ResultJSON)
			}
			fixture.tick(t)
			tracking = domain.StoredTracking(fixture.batch(t, id).ResultJSON)
			if calls != 2 || !slices.Equal(tracking.Seen, []string{domain.SeenKey(counterpartID, 71)}) {
				t.Fatalf("calls %d, seen %v", calls, tracking.Seen)
			}
		})
	}
}

// Feature: 別處回覆的檢查不蓋掉擁有者的修改
//
//	Scenario: 分析途中按再等，下次提醒保留
//	  Given 追蹤建議，對方在私訊回覆
//	  When 分析途中按再等，分析回 update
//	  Then 內容更新、訊息記為已檢查、下次提醒是按下時間加 48 小時
//
// spectra-scenario: inbox-tracking / Waiting longer during an evaluation is kept
func Test_AdviceRunner_WaitLongerDuringACounterpartCheckIsKept(t *testing.T) {
	fixture := newAdviceFixture(t)
	fixture.directChat()
	id := fixture.tracked(t, 600, "", fixture.now.Add(-2*time.Hour), fixture.now.Add(time.Hour))
	fixture.directMessage(t, counterpartID, counterpartID, 71, 1, "還在處理")
	var pressed time.Time
	fixture.script.reevaluat = func(context.Context, string, bool) (string, error) {
		fixture.now = fixture.now.Add(time.Minute)
		pressed = fixture.now
		if _, ok, err := fixture.runner.WaitLonger(t.Context(), id); err != nil || !ok {
			t.Errorf("wait %v %v", ok, err)
		}
		return `{"decision":"update","summary":"新摘要","facts":[],"questions":[],"next_step":"","reply_draft":null,"tracking":{"waiting_on":"王小明","waiting_for":"報價單","due_date":null}}`, nil
	}

	fixture.tick(t)

	batch := fixture.batch(t, id)
	tracking := domain.StoredTracking(batch.ResultJSON)
	if !strings.Contains(*batch.ResultJSON, "新摘要") || !slices.Equal(tracking.Seen, []string{domain.SeenKey(counterpartID, 71)}) ||
		!fixture.remindAt(t, id).Equal(pressed.Add(48*time.Hour)) {
		t.Fatalf("remind %s, result %s", fixture.remindAt(t, id), *batch.ResultJSON)
	}
}

// Feature: 擁有者編輯追蹤
//
//	Scenario: 只改等誰、等什麼、期限；已檢查紀錄與其他欄位保留，期限清空時移除
//	  Given 有已檢查紀錄與期限的追蹤建議
//	  When 擁有者改三個欄位，期限留空
//	  Then result 沒有 due_date、seen 與 since 不變
//
// spectra-scenario: inbox-tracking / Owner edit keeps the seen records
func Test_SaveAdviceTracking_KeepsSeenAndRemovesAnEmptyDueDate(t *testing.T) {
	fixture := newAdviceFixture(t)
	fixture.directChat()
	id := fixture.tracked(t, 600, "2026-11-30", fixture.now.Add(-2*time.Hour), fixture.now.Add(48*time.Hour))
	fixture.directMessage(t, counterpartID, counterpartID, 71, 1, "再等等")
	fixture.script.reevaluat = func(context.Context, string, bool) (string, error) { return unchangedJSON, nil }
	fixture.tick(t)
	before := domain.StoredTracking(fixture.batch(t, id).ResultJSON)

	fixture.ownerEdits(t, id, "陳經理", "設計圖", "")

	batch := fixture.batch(t, id)
	after := domain.StoredTracking(batch.ResultJSON)
	if after.WaitingOn != "陳經理" || after.WaitingFor != "設計圖" || strings.Contains(*batch.ResultJSON, "due_date") || len(before.Seen) != 1 ||
		!slices.Equal(after.Seen, before.Seen) || after.Since != before.Since || !slices.Equal(after.CounterpartIDs, before.CounterpartIDs) {
		t.Fatalf("before %+v, after %s", before, *batch.ResultJSON)
	}
}
