package inbox_test

import (
	"slices"
	"strings"
	"testing"

	"telebrain/domain/event"
	domain "telebrain/domain/inbox"
	"telebrain/domain/todo"
	"telebrain/services/events"

	"pkg/rdbms"

	"gorm.io/gorm"
)

// changedJSON is suggestJSON with another next step.
const changedJSON = `{"decision":"suggest","title":"確認活動範圍","summary":"對方請確認範圍","facts":[],"questions":["範圍是什麼？"],"next_step":"週五前回覆","reply_draft":"好"}`

const stampLine = "11/22 15:00 依建議更新\n\n"

// followFixture is a delivered advice with the todo added from it.
func followFixture(t *testing.T) (*adviceFixture, int64, int64) {
	t.Helper()
	fixture, advice := closeFixture(t)
	return fixture, advice.ID, fixture.accept(t, advice.ID)
}

func (fixture *adviceFixture) updateAdvice(t *testing.T, adviceID int64, result string) {
	t.Helper()
	if updated, err := fixture.repository.CommitReevalUpdate(t.Context(), adviceID, domain.AdviceState{}, result, 600, nil, fixture.now); err != nil || !updated {
		t.Fatalf("update: %v %v", updated, err)
	}
}

func (fixture *adviceFixture) answer(t *testing.T, adviceID int64, answers string) {
	t.Helper()
	if written, err := fixture.repository.SetProposal(t.Context(), adviceID, nil, &answers, fixture.now); err != nil || !written {
		t.Fatalf("answer: %v %v", written, err)
	}
}

func (fixture *adviceFixture) todo(t *testing.T, id int64) todo.Todo {
	t.Helper()
	stored, err := fixture.todos.Get(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	return stored
}

func (fixture *adviceFixture) updatedAt(t *testing.T, id int64) string {
	t.Helper()
	var at string
	if err := fixture.db.Raw(`SELECT updated_at FROM todos WHERE id = ?`, id).Scan(&at).Error; err != nil {
		t.Fatal(err)
	}
	return at
}

// Feature: 建議變動時更新待辦內文
//
//	Scenario: 重新評估、群組重新評估、採用提議、回答問題都改寫跟隨中的待辦（advice-todo-sync: Advice changes update the todo content）
//	  Given 「加入待辦」做出、沒改過的待辦
//	  When 建議經各寫入點變動
//	  Then 內文是新建議的內容加時間戳行與原始訊息，紀錄等於內文，標題與期限不變
//
// spectra-scenario: advice-todo-sync / Answered question appears in the todo
// spectra-scenario: advice-todo-sync / Existing due date is kept
func Test_AdviceChanges_RewriteTheFollowingTodo_Table(t *testing.T) {
	const next = "摘要\n對方請確認範圍\n\n下一步\n週五前回覆\n\n待釐清\n- 範圍是什麼？\n\n---\n原始訊息\n"
	const answered = "摘要\n對方請確認範圍\n\n下一步\n回覆釐清\n\n待釐清\n- 範圍是什麼？ → 30 份\n\n---\n原始訊息\n"
	tests := []struct {
		name, want string
		change     func(t *testing.T, fixture *adviceFixture, adviceID int64)
	}{
		{"re-evaluation", next, func(t *testing.T, fixture *adviceFixture, adviceID int64) {
			fixture.updateAdvice(t, adviceID, changedJSON)
		}},
		{"group re-evaluation", next, func(t *testing.T, fixture *adviceFixture, adviceID int64) {
			commit := domain.GroupCommit{MemberIDs: []int64{adviceID}, Watermark: 600, Updates: []domain.GroupMemberUpdate{{AdviceID: adviceID, ResultJSON: changedJSON}}}
			if _, written, err := fixture.repository.CommitGroupReeval(t.Context(), commit, fixture.now); err != nil || !written {
				t.Fatalf("group: %v %v", written, err)
			}
		}},
		{"adopted proposal", next, func(t *testing.T, fixture *adviceFixture, adviceID int64) {
			proposal := `{"next_step":"週五前回覆"}`
			if written, err := fixture.repository.SetProposal(t.Context(), adviceID, &proposal, nil, fixture.now); err != nil || !written {
				t.Fatalf("propose: %v %v", written, err)
			}
			if adopted, err := fixture.repository.AdoptDraft(t.Context(), adviceID, changedJSON, false, nil, fixture.now); err != nil || !adopted {
				t.Fatalf("adopt: %v %v", adopted, err)
			}
		}},
		{"answered question", answered, func(t *testing.T, fixture *adviceFixture, adviceID int64) {
			fixture.answer(t, adviceID, `{"0":"30 份"}`)
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			fixture, adviceID, todoID := followFixture(t)
			if err := fixture.db.Exec(`UPDATE todos SET due_at = '2026-12-20' WHERE id = ?`, todoID).Error; err != nil {
				t.Fatal(err)
			}
			before := fixture.todo(t, todoID)

			test.change(t, fixture, adviceID)

			content, recorded, origin := fixture.linkOf(t, todoID)
			after := fixture.todo(t, todoID)
			if content != stampLine+test.want+origin || recorded == nil || *recorded != content {
				t.Fatalf("content %q\nrecorded %v", content, recorded)
			}
			if after.Title != before.Title || after.DueAt == nil || after.DueAt.String() != "2026-12-20" {
				t.Fatalf("title %q, due %v", after.Title, after.DueAt)
			}
		})
	}
}

// Feature: 建議變動時更新待辦內文
//
//	Scenario: 第二次更新只留一行時間戳；摘要、下一步、問題沒變就不寫（advice-todo-sync: Advice changes update the todo content）
//	  Given 跟隨中的待辦
//	  When 建議以相同的內容更新、再回答兩次
//	  Then 相同的更新不改內文與更新時間；之後的內文只有一行時間戳
//
// spectra-scenario: advice-todo-sync / No change means no write
func Test_AdviceChanges_WriteOnlyWhatChanged(t *testing.T) {
	fixture, adviceID, todoID := followFixture(t)
	content, updatedAt := fixture.todo(t, todoID).Content, fixture.updatedAt(t, todoID)
	fixture.now = fixture.now.Add(48 * 60 * 60 * 1e9)

	fixture.updateAdvice(t, adviceID, suggestJSON)

	if got := fixture.todo(t, todoID).Content; got != content || fixture.updatedAt(t, todoID) != updatedAt {
		t.Fatalf("an unchanged advice wrote %q at %s", got, fixture.updatedAt(t, todoID))
	}
	fixture.answer(t, adviceID, `{"0":"30 份"}`)
	fixture.answer(t, adviceID, `{"0":"40 份"}`)
	got := fixture.todo(t, todoID).Content
	if strings.Count(got, "依建議更新") != 1 || !strings.Contains(got, "→ 40 份") || strings.Contains(got, "30 份") {
		t.Fatalf("content %q", got)
	}
}

// Feature: 建議變動時更新待辦內文
//
//	Scenario: 完成或取消的、擁有者改過的、沒有紀錄的待辦不動（advice-todo-sync: Owner edits stop the sync until resumed）
//	  Given 三種待辦
//	  When 建議更新
//	  Then 內文不變
//
// spectra-scenario: advice-todo-sync / Closed todo is not touched
func Test_AdviceChanges_LeaveOtherTodosAlone_Table(t *testing.T) {
	for name, statement := range map[string]string{
		"done":      `UPDATE todos SET status = 'done' WHERE id = ?`,
		"cancelled": `UPDATE todos SET status = 'cancelled' WHERE id = ?`,
		"edited":    `UPDATE todos SET content = '我自己的筆記' WHERE id = ?`,
		"no record": `UPDATE inbox_advice_todos SET auto_content = NULL, auto_synced_at = NULL WHERE todo_id = ?`,
	} {
		t.Run(name, func(t *testing.T) {
			fixture, adviceID, todoID := followFixture(t)
			if err := fixture.db.Exec(statement, todoID).Error; err != nil {
				t.Fatal(err)
			}
			content, recorded, _ := fixture.linkOf(t, todoID)

			fixture.answer(t, adviceID, `{"0":"30 份"}`)

			after, recordedAfter, _ := fixture.linkOf(t, todoID)
			if after != content || (recorded == nil) != (recordedAfter == nil) || (recorded != nil && *recorded != *recordedAfter) {
				t.Fatalf("content %q, recorded %v", after, recordedAfter)
			}
		})
	}
}

// Feature: 建議變動時更新待辦內文
//
//	Scenario: 讀到待辦之後、寫入之前內文被改，寫入不蓋掉（advice-todo-sync: Owner edits stop the sync until resumed）
//	  Given 跟隨中的待辦
//	  When 同步讀出待辦、接著讀建議內容時注入一次擁有者的編輯
//	  Then 內文是擁有者的，紀錄不變
func Test_AdviceChanges_DoNotOverwriteAnEditMadeAfterTheRead(t *testing.T) {
	fixture, adviceID, todoID := followFixture(t)
	_, recorded, _ := fixture.linkOf(t, todoID)
	injected := false
	err := fixture.db.Callback().Row().After("gorm:row").Register("test:owner-edit", func(db *gorm.DB) {
		if !injected && strings.HasPrefix(db.Statement.SQL.String(), "SELECT result_json, answers_json") {
			injected = true
			if err := db.Session(&gorm.Session{NewDB: true}).Exec(`UPDATE todos SET content = '我剛改的' WHERE id = ?`, todoID).Error; err != nil {
				t.Error(err)
			}
		}
	})
	if err != nil {
		t.Fatal(err)
	}

	fixture.answer(t, adviceID, `{"0":"30 份"}`)

	content, after, _ := fixture.linkOf(t, todoID)
	if !injected || content != "我剛改的" || after == nil || *after != *recorded {
		t.Fatalf("injected %v, content %q, recorded %v", injected, content, after)
	}
}

// Feature: 建議變動時更新待辦內文
//
//	Scenario: 改寫待辦會通知控制台（advice-todo-sync: Advice changes update the todo content）
//	  Given 一張跟隨建議的待辦與寫入觀察者
//	  When 重新評估改寫它
//	  Then 發布的主題含 todos
//
// spectra-scenario: advice-todo-sync / Answered question appears in the todo
func Test_AdviceChanges_PublishTheTodoTopic(t *testing.T) {
	fixture, adviceID, _ := followFixture(t)
	published := &publishedTopics{}
	if err := rdbms.Observe(fixture.db, events.PublishTableChanges(published)); err != nil {
		t.Fatal(err)
	}

	fixture.updateAdvice(t, adviceID, changedJSON)

	if !slices.Contains(published.topics, event.TopicTodos) {
		t.Fatalf("published %v", published.topics)
	}
}

type publishedTopics struct{ topics []event.Topic }

func (published *publishedTopics) Publish(topic event.Topic) {
	published.topics = append(published.topics, topic)
}
