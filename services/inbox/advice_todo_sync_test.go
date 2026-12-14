package inbox_test

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"
	"time"

	inboxcommand "telebrain/application/inbox/command"
	todocommand "telebrain/application/todo/command"
	todofake "telebrain/application/todo/unit_test/fake"
	"telebrain/database/repository"
	domain "telebrain/domain/inbox"
	"telebrain/domain/todo"
	"telebrain/services/inbox"
)

// linkOf is the sync record of the todo: its stored content, the recorded one (nil without a record) and the origin kept
// with its source.
func (fixture *adviceFixture) linkOf(t *testing.T, todoID int64) (content string, recorded *string, origin string) {
	t.Helper()
	var rows []struct {
		Content     string
		AutoContent *string
		Source      *string
	}
	err := fixture.db.Raw(`SELECT t.content, l.auto_content, t.source FROM inbox_advice_todos l JOIN todos t ON t.id = l.todo_id WHERE l.todo_id = ?`, todoID).Scan(&rows).Error
	if err != nil || len(rows) != 1 {
		t.Fatalf("link of todo %d: %d rows, err %v", todoID, len(rows), err)
	}
	var source struct{ Origin string }
	if rows[0].Source != nil {
		if err := json.Unmarshal([]byte(*rows[0].Source), &source); err != nil {
			t.Fatal(err)
		}
	}
	return rows[0].Content, rows[0].AutoContent, source.Origin
}

// accept adds the advice to the todos with the production sink and returns the id of the todo.
func (fixture *adviceFixture) accept(t *testing.T, adviceID int64) int64 {
	t.Helper()
	candidates := repository.NewInboxCandidateRepository(fixture.db)
	clock := func() time.Time { return fixture.now }
	sink := inbox.NewMytodoSink(todocommand.NewCreateTodo(fixture.todos, &todofake.Publisher{}, clock), fixture.todos)
	add := inboxcommand.NewAddCandidate(candidates, fixture.store, sink, clock)
	result, err := inboxcommand.NewAcceptAdvice(fixture.repository, candidates, fixture.store, add, clock).Handle(t.Context(), adviceID)
	if err != nil || result.Outcome != inboxcommand.AdviceAdded {
		t.Fatalf("accept: %+v %v", result, err)
	}
	id, err := strconv.ParseInt(result.Ref, 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

const fullAdviceContent = "摘要\n對方請確認範圍\n\n下一步\n回覆釐清\n\n待釐清\n- 範圍是什麼？\n\n---\n原始訊息\n"

// Feature: 建議轉成的待辦記下自動寫入的內容
//
//	Scenario: 重新評估開的待辦有完整內文、紀錄與原文（advice-todo-sync: Whole-advice todos record their auto-written content）
//	  Given 送出的建議，一小時後擁有者承諾
//	  When 重新評估回 todo
//	  Then 待辦內文是摘要、下一步、待釐清與原始訊息；紀錄等於內文；source 帶原文
//
// spectra-scenario: advice-todo-sync / Re-evaluation todo gets full content
func Test_Reeval_TodoGetsTheContentOfItsAdvice(t *testing.T) {
	fixture, advice := closeFixture(t)
	fixture.capture(t, domain.Out, 501, 1, "好，我明天重編一版給你")
	fixture.decide(advice.ID, commitment)

	fixture.tick(t)

	ids := statusOf(t, fixture, advice.ID).TodoIDs
	if len(ids) != 1 {
		t.Fatalf("todos %v", ids)
	}
	content, recorded, origin := fixture.linkOf(t, ids[0])
	if !strings.HasPrefix(origin, "[inbox] 工作群") || !strings.HasSuffix(origin, "@alice 請確認活動名單範圍") || content != fullAdviceContent+origin || recorded == nil || *recorded != content {
		t.Fatalf("content %q\nrecorded %v\norigin %q", content, recorded, origin)
	}
}

// Feature: 建議轉成的待辦記下自動寫入的內容
//
//	Scenario: 「加入待辦」的待辦有同樣的內文與紀錄（advice-todo-sync: Whole-advice todos record their auto-written content）
//	  Given 送出的建議
//	  When 加入待辦
//	  Then 內文、紀錄、原文同上
func Test_AcceptAdvice_RecordsTheContentOfTheTodo(t *testing.T) {
	fixture, advice := closeFixture(t)

	id := fixture.accept(t, advice.ID)

	content, recorded, origin := fixture.linkOf(t, id)
	if origin == "" || content != fullAdviceContent+origin || recorded == nil || *recorded != content {
		t.Fatalf("content %q\nrecorded %v\norigin %q", content, recorded, origin)
	}
}

// Feature: 建議轉成的待辦記下自動寫入的內容
//
//	Scenario: 討論裡拆出的子任務沒有紀錄（advice-todo-sync: Whole-advice todos record their auto-written content）
//	  Given 送出的建議
//	  When 以自己的內文新增一件連到它的待辦
//	  Then 有連結、沒有紀錄
//
// spectra-scenario: advice-todo-sync / Subtask has no record
func Test_AdviceSubtask_HasNoRecord(t *testing.T) {
	fixture, advice := closeFixture(t)

	id, err := fixture.todos.Create(t.Context(), todo.Draft{Title: "子任務", Content: "自己的內文", AdviceID: &advice.ID, At: fixture.now})
	if err != nil {
		t.Fatal(err)
	}

	if _, recorded, _ := fixture.linkOf(t, id); recorded != nil {
		t.Fatalf("recorded %q", *recorded)
	}
}
