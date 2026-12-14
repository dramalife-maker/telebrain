package inbox_test

import (
	"errors"
	"fmt"
	"testing"
	"time"

	inboxcommand "telebrain/application/inbox/command"
	inboxquery "telebrain/application/inbox/query"
	domain "telebrain/domain/inbox"
)

func (fixture *adviceFixture) resume(t *testing.T, todoID int64) error {
	t.Helper()
	clock := func() time.Time { return fixture.now }
	return inboxcommand.NewResumeAdviceSync(fixture.repository, fixture.store, clock).Handle(t.Context(), todoID)
}

func (fixture *adviceFixture) syncState(t *testing.T, todoID int64) domain.AdviceSyncState {
	t.Helper()
	state, err := inboxquery.NewTodoAdviceSync(fixture.repository).State(t.Context(), todoID)
	if err != nil {
		t.Fatal(err)
	}
	return state
}

func (fixture *adviceFixture) exec(t *testing.T, statement string, values ...any) {
	t.Helper()
	if err := fixture.db.Exec(statement, values...).Error; err != nil {
		t.Fatal(err)
	}
}

// Feature: 擁有者改過內文就停止更新，可手動恢復
//
//	Scenario: 改過的待辦不動（advice-todo-sync: Owner edits stop the sync until resumed）
//	  Given 跟隨中的待辦
//	  When 擁有者改內文後建議更新
//	  Then 內文是擁有者的，狀態 stopped
//	  When 恢復自動更新
//	  Then 內文是建議最新內容，狀態 syncing，下一次更新照樣改寫
//
// spectra-scenario: advice-todo-sync / Edited todo is kept
// spectra-scenario: advice-todo-sync / Resume restores sync
func Test_ResumeAdviceSync_AfterAnOwnerEdit(t *testing.T) {
	fixture, adviceID, todoID := followFixture(t)
	if state := fixture.syncState(t, todoID); state != domain.AdviceSyncing {
		t.Fatalf("state before the edit %q", state)
	}
	fixture.exec(t, `UPDATE todos SET content = '我自己寫的' WHERE id = ?`, todoID)
	fixture.updateAdvice(t, adviceID, changedJSON)
	if content := fixture.todo(t, todoID).Content; content != "我自己寫的" || fixture.syncState(t, todoID) != domain.AdviceSyncStopped {
		t.Fatalf("content %q, state %q", content, fixture.syncState(t, todoID))
	}

	if err := fixture.resume(t, todoID); err != nil {
		t.Fatal(err)
	}

	content, recorded, origin := fixture.linkOf(t, todoID)
	want := stampLine + "摘要\n對方請確認範圍\n\n下一步\n週五前回覆\n\n待釐清\n- 範圍是什麼？\n\n---\n原始訊息\n" + origin
	if content != want || recorded == nil || *recorded != content || fixture.syncState(t, todoID) != domain.AdviceSyncing {
		t.Fatalf("content %q\nrecorded %v", content, recorded)
	}
	fixture.answer(t, adviceID, `{"0":"30 份"}`)
	if content := fixture.todo(t, todoID).Content; content == want {
		t.Fatal("the resumed todo does not follow the advice")
	}
}

// Feature: 擁有者改過內文就停止更新，可手動恢復
//
//	Scenario: 上線前的待辦可以納入（advice-todo-sync: Owner edits stop the sync until resumed）
//	  Given 沒有紀錄、來源也沒有原文的舊待辦（收件匣候選來源或建議來源）
//	  When 恢復自動更新
//	  Then 內文由訊息紀錄重組原文、來源記下原文，狀態 syncing
//
// spectra-scenario: advice-todo-sync / Old todo can be brought in
func Test_ResumeAdviceSync_OldTodo_Table(t *testing.T) {
	tests := []struct {
		name string
		// reevaluated gives the todo the source of one a re-evaluation created
		reevaluated bool
	}{
		{name: "from a candidate"},
		{name: "from a re-evaluation", reevaluated: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			fixture, adviceID, todoID := followFixture(t)
			_, _, origin := fixture.linkOf(t, todoID)
			if test.reevaluated {
				fixture.exec(t, `UPDATE todos SET source_type = 'inbox_advice', source = json_object('advice_id', ?), content = '舊內文' WHERE id = ?`, adviceID, todoID)
			} else {
				fixture.exec(t, `UPDATE todos SET source = json_remove(source, '$.origin'), content = '舊內文' WHERE id = ?`, todoID)
			}
			fixture.exec(t, `UPDATE inbox_advice_todos SET auto_content = NULL, auto_synced_at = NULL WHERE todo_id = ?`, todoID)
			if state := fixture.syncState(t, todoID); state != domain.AdviceSyncNone {
				t.Fatalf("state %q", state)
			}

			if err := fixture.resume(t, todoID); err != nil {
				t.Fatal(err)
			}

			content, recorded, kept := fixture.linkOf(t, todoID)
			if origin == "" || kept != origin || content != stampLine+fullAdviceContent+origin || recorded == nil || *recorded != content {
				t.Fatalf("content %q\nrecorded %v\norigin %q, want %q", content, recorded, kept, origin)
			}
			if state := fixture.syncState(t, todoID); state != domain.AdviceSyncing {
				t.Fatalf("state after resume %q", state)
			}
		})
	}
}

// Feature: 擁有者改過內文就停止更新，可手動恢復
//
//	Scenario: 不能恢復的待辦維持原狀（advice-todo-sync: Owner edits stop the sync until resumed）
//	  Given 已完成、已取消、原始訊息已不在、建議沒有結果、或沒連到建議的待辦
//	  When 恢復自動更新
//	  Then 回對應的錯誤，內文不變
func Test_ResumeAdviceSync_Refused_Table(t *testing.T) {
	tests := []struct {
		name    string
		arrange string
		want    error
	}{
		{"done", `UPDATE todos SET status = 'done' WHERE id = %d`, domain.ErrTodoClosed},
		{"cancelled", `UPDATE todos SET status = 'cancelled' WHERE id = %d`, domain.ErrTodoClosed},
		{"source message gone", `UPDATE todos SET source = json_set(json_remove(source, '$.origin'), '$.message_id', 999999) WHERE id = %d`, domain.ErrOriginMissing},
		{"no readable result", `UPDATE inbox_advice_batches SET result_json = '[]' WHERE id IN (SELECT advice_id FROM inbox_advice_todos WHERE todo_id = %d)`, domain.ErrAdviceUnreadable},
		{"no advice", `DELETE FROM inbox_advice_todos WHERE todo_id = %d`, domain.ErrTodoWithoutAdvice},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			fixture, _, todoID := followFixture(t)
			fixture.exec(t, fmt.Sprintf(test.arrange, todoID))
			before := fixture.todo(t, todoID).Content

			err := fixture.resume(t, todoID)

			if !errors.Is(err, test.want) || fixture.todo(t, todoID).Content != before {
				t.Fatalf("err = %v, want %v", err, test.want)
			}
		})
	}
}

// Feature: 擁有者改過內文就停止更新，可手動恢復
//
//	Scenario: 讀取之後才結束的待辦不寫（advice-todo-sync: Owner edits stop the sync until resumed）
//	  Given 已完成的待辦
//	  When 寫入端直接收到恢復
//	  Then 回已結束，內文不變
func Test_ResumeSync_RefusesAClosedTodo(t *testing.T) {
	fixture, _, todoID := followFixture(t)
	fixture.exec(t, `UPDATE todos SET status = 'done' WHERE id = ?`, todoID)
	before := fixture.todo(t, todoID).Content

	err := fixture.repository.ResumeSync(t.Context(), todoID, "原文", fixture.now)

	if !errors.Is(err, domain.ErrTodoClosed) || fixture.todo(t, todoID).Content != before {
		t.Fatalf("err = %v", err)
	}
}
