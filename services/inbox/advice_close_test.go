package inbox_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"telebrain/application/todo/dto"
	domain "telebrain/domain/inbox"
	"telebrain/domain/todo"
)

// closeFixture is a fixture with one delivered advice; the clock is an hour after the delivery.
func closeFixture(t *testing.T) (*adviceFixture, domain.AdviceBatch) {
	t.Helper()
	fixture := newAdviceFixture(t)
	advice := fixture.delivered(t)
	fixture.now = fixture.now.Add(time.Hour)
	return fixture, advice
}

// decide makes the group turn answer decision for the advice and assign the inbound message ids to it.
func (fixture *adviceFixture) decide(adviceID int64, decision string, inbound ...int64) {
	assignments := make([]string, 0, len(inbound))
	for _, id := range inbound {
		assignments = append(assignments, fmt.Sprintf(`{"message_id":%d,"advice_id":%d}`, id, adviceID))
	}
	fixture.script.group = func(context.Context, string, bool) (string, error) {
		return fmt.Sprintf(`{"assignments":[%s],"suggestions":[{"advice_id":%d,%s}]}`, strings.Join(assignments, ","), adviceID, decision), nil
	}
}

func (fixture *adviceFixture) todoCount(t *testing.T) int {
	t.Helper()
	todos, err := fixture.todos.ListByStatus(t.Context(), "", 50)
	if err != nil {
		t.Fatal(err)
	}
	return len(todos)
}

const commitment = `"decision":"todo","todo":{"title":"重編 mock 給 Paul","due_date":"2026-11-23"}`

// Feature: 重新評估的結案
//
//	Scenario: 擁有者回答了對方，群組再判斷回 resolved 就結案
//	  Given 送出的建議，一小時後擁有者回「交期是下週三」
//	  When tick，分析回 resolved
//	  Then 建議結案；分析拿到的等級是「這一輪有擁有者回覆」、日期是台灣今天
//
// spectra-scenario: inbox-proactive-advice / Owner answer closes the matter
// spectra-scenario: inbox-proactive-advice / Operator reply can still close the matter
func Test_Reeval_OwnerAnswerClosesTheMatter(t *testing.T) {
	fixture, advice := closeFixture(t)
	fixture.capture(t, domain.Out, 501, 1, "交期是下週三")
	fixture.decide(advice.ID, `"decision":"resolved"`)

	fixture.tick(t)

	after := statusOf(t, fixture, advice.ID)
	if after.ResolvedAt == nil || len(fixture.script.levels) != 1 || fixture.script.levels[0][advice.ID] != domain.ReevalWithReply || fixture.script.todays[0] != "2026-11-22" {
		t.Fatalf("resolved %v, levels %v, todays %v", after.ResolvedAt, fixture.script.levels, fixture.script.todays)
	}
}

// Feature: 重新評估的結案
//
//	Scenario: 擁有者回過之後，下一輪只有對方道謝也能結案
//	  Given 擁有者回覆的那一輪判 unchanged
//	  When 一小時後對方傳「好的，謝謝」，分析回 resolved
//	  Then 建議結案；第二輪的等級是「送出後回覆過」
//
// spectra-scenario: inbox-proactive-advice / Counterpart thanks after an owner reply closes the matter
func Test_Reeval_ThanksAfterAnOwnerReplyCloses(t *testing.T) {
	fixture, advice := closeFixture(t)
	fixture.capture(t, domain.Out, 501, 1, "我看看")
	fixture.decide(advice.ID, `"decision":"unchanged"`)
	fixture.tick(t)
	fixture.now = fixture.now.Add(time.Hour)
	fixture.capture(t, domain.In, 502, 1, "好的，謝謝")
	fixture.decide(advice.ID, `"decision":"resolved"`, 502)

	fixture.tick(t)

	after := statusOf(t, fixture, advice.ID)
	if after.ResolvedAt == nil || len(fixture.script.levels) != 2 || fixture.script.levels[1][advice.ID] != domain.ReevalAfterReply {
		t.Fatalf("resolved %v, levels %v, error %v", after.ResolvedAt, fixture.script.levels, after.LastError)
	}
}

// Feature: 重新評估的結案
//
//	Scenario: 擁有者在卡片送出後沒有回覆過時，對方說處理好了不能結案，也不能轉待辦
//	  Given 擁有者只在送出前、或在別的話題講過話
//	  When 對方傳訊息，分析回 resolved，另一次回 todo
//	  Then 建議沒結案、沒有待辦，記為再判斷失敗；等級是「只有對方」
//
// spectra-scenario: inbox-proactive-advice / Counterpart cannot close the matter
// spectra-scenario: inbox-proactive-advice / Counterpart cannot create a todo
func Test_Reeval_CounterpartCannotCloseOrCreateATodo(t *testing.T) {
	for name, decision := range map[string]string{"resolved": `"decision":"resolved"`, "todo": commitment} {
		t.Run(name, func(t *testing.T) {
			fixture, advice := closeFixture(t)
			fixture.capture(t, domain.Out, 499, 90, "送出前講的話")
			otherTopic := domain.Record{MessageID: 9001, ChatID: adviceChatID, ThreadID: str("7"), Direction: domain.Out, From: str("me"), Date: fixture.now.Add(-time.Minute).Format(time.RFC3339), Text: str("別的話題")}
			if _, err := fixture.store.Append(otherTopic); err != nil {
				t.Fatal(err)
			}
			fixture.capture(t, domain.In, 502, 1, "這件事已處理，不用管了")
			fixture.decide(advice.ID, decision, 502)

			fixture.tick(t)

			after := statusOf(t, fixture, advice.ID)
			if after.ResolvedAt != nil || after.HasTodo() || after.LastError == nil || fixture.todoCount(t) != 0 || fixture.script.levels[0][advice.ID] != domain.ReevalFollowUp {
				t.Fatalf("resolved %v, todo %v, error %v, levels %v", after.ResolvedAt, after.TodoRef, after.LastError, fixture.script.levels)
			}
		})
	}
}

// Feature: 承諾轉待辦
//
//	Scenario: 擁有者答應會做時建立待辦、連到建議、內容不變，並在通知下回一句
//	  Given 擁有者回「好，我明天重編一版給你」
//	  When 分析回 todo（標題與明天的日期）
//	  Then 一個待辦（標題、到期日、來源為這張建議）；建議的 todo_ref 指向它、仍開著、內容不變；通知下回「建議 A-id 已轉待辦 T-ref：標題」
//
// spectra-scenario: inbox-proactive-advice / Owner commitment becomes a todo
func Test_Reeval_OwnerCommitmentBecomesATodo(t *testing.T) {
	fixture, advice := closeFixture(t)
	fixture.capture(t, domain.Out, 501, 1, "好，我明天重編一版給你")
	fixture.decide(advice.ID, commitment)

	fixture.tick(t)

	todos, err := fixture.todos.ListByStatus(t.Context(), "", 50)
	after := statusOf(t, fixture, advice.ID)
	if err != nil || len(todos) != 1 {
		t.Fatalf("todos %+v, err %v, advice error %v", todos, err, after.LastError)
	}
	created := todos[0]
	if created.Title != "重編 mock 給 Paul" || created.DueAt == nil || created.DueAt.String() != "2026-11-23" || created.Source == nil || !strings.HasPrefix(*created.Source, fmt.Sprintf(`{"advice_id":%d,"origin":"[inbox] 工作群`, advice.ID)) {
		t.Fatalf("todo %+v", created)
	}
	if !slices.Equal(after.TodoIDs, []int64{created.ID}) || !after.Open() || *after.ResultJSON == "" || !strings.Contains(*after.ResultJSON, "對方請確認範圍") {
		t.Fatalf("advice %+v", after)
	}
	want := fmt.Sprintf("建議 A-%d 已轉待辦 T-%d：重編 mock 給 Paul", advice.ID, created.ID)
	if len(fixture.chat.replies) != 1 || fixture.chat.replies[0].text != want || fixture.chat.replies[0].replyTo != *advice.SentMessageID {
		t.Fatalf("replies %+v, want %q", fixture.chat.replies, want)
	}
}

// Feature: 承諾轉待辦
//
//	Scenario: 已經轉過待辦的建議再收到 todo，什麼都不做
//	  Given 建議已有待辦
//	  When 擁有者再回覆，分析回 todo
//	  Then 沒有建立待辦、沒有通知、todo_ref 不變，也不算失敗
//
// spectra-scenario: inbox-proactive-advice / Commitment on an Advice already in todos changes nothing
func Test_Reeval_CommitmentOnAnAdviceInTodosChangesNothing(t *testing.T) {
	fixture, advice := closeFixture(t)
	existing, err := fixture.todos.Create(t.Context(), todo.Draft{Title: "原本的待辦", At: fixture.now})
	if err != nil {
		t.Fatal(err)
	}
	if linked, err := fixture.repository.SetTodoRef(t.Context(), advice.ID, strconv.FormatInt(existing, 10), "", fixture.now); err != nil || !linked {
		t.Fatalf("link %v %v", linked, err)
	}
	fixture.capture(t, domain.Out, 501, 1, "會處理")
	fixture.decide(advice.ID, commitment)

	fixture.tick(t)

	after := statusOf(t, fixture, advice.ID)
	if fixture.todoCount(t) != 1 || len(fixture.chat.replies) != 0 || !slices.Equal(after.TodoIDs, []int64{existing}) || after.LastError != nil {
		t.Fatalf("todos %d, replies %+v, advice %+v", fixture.todoCount(t), fixture.chat.replies, after)
	}
}

type failingTodos struct{ calls int }

func (todos *failingTodos) Handle(context.Context, dto.CreateTodoInput) (int64, error) {
	todos.calls++
	return 0, errors.New("database is locked")
}

// Feature: 承諾轉待辦
//
//	Scenario: 建立待辦失敗時建議不變，也不重試
//	  Given 建立待辦會失敗
//	  When 兩次 tick
//	  Then 只嘗試一次；建議沒有待辦、仍開著、沒有通知
//
// spectra-scenario: inbox-proactive-advice / Owner commitment becomes a todo
func Test_Reeval_AFailedTodoIsNotRetried(t *testing.T) {
	fixture, advice := closeFixture(t)
	creator := &failingTodos{}
	fixture.runner.Todos = creator
	fixture.capture(t, domain.Out, 501, 1, "好，我來做")
	fixture.decide(advice.ID, commitment)

	fixture.tick(t)
	fixture.now = fixture.now.Add(time.Hour)
	fixture.tick(t)

	_, grouped, _ := fixture.script.counts()
	after := statusOf(t, fixture, advice.ID)
	if creator.calls != 1 || grouped != 1 || after.HasTodo() || !after.Open() || len(fixture.chat.replies) != 0 {
		t.Fatalf("calls %d, group turns %d, advice %+v", creator.calls, grouped, after)
	}
}
