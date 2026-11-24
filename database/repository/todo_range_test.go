package repository

import (
	"testing"

	"telebrain/domain/todo"
)

// Feature: 待辦儲存
//
//	Scenario: 依期限日列出區間內已完成的待辦：含首尾日、帶時間與不帶時間的期限都算、只列 done、沒有期限的不列，依期限時間再依編號排序（go-console-apis: Console API parity）
//	  Given done 待辦：期限 11-19、11-20 09:00、11-20（無時間）、11-22 23:30、11-23；另有 open 期限 11-21、cancelled 期限 11-21、沒有期限的 done
//	  When 列出 2026-11-20 到 2026-11-22
//	  Then 只有 11-20（無時間）、11-20 09:00、11-22 23:30 三筆，依期限文字（無時間的排在同日帶時間之前）與編號排序
func Test_TodoRepository_ListDoneDueBetween(t *testing.T) {
	ctx, _, todos, _ := newTodoFixture(t)
	create := func(title, due, status string) int64 {
		var when *todo.When
		if due != "" {
			when = whenOf(due)
		}
		id, err := todos.Create(ctx, todo.Draft{Title: title, DueAt: when, At: testNow})
		if err != nil {
			t.Fatal(err)
		}
		if status != todo.StatusOpen {
			if err := todos.Replace(ctx, id, todo.Replacement{Title: title, DueAt: when, Status: status, CompletedMode: todo.CompletedNow, At: testNow}); err != nil {
				t.Fatal(err)
			}
		}
		return id
	}
	create("before", "2026-11-19", todo.StatusDone)
	morning := create("morning", "2026-11-20 09:00", todo.StatusDone)
	allDay := create("all day", "2026-11-20", todo.StatusDone)
	night := create("night", "2026-11-22 23:30", todo.StatusDone)
	create("after", "2026-11-23", todo.StatusDone)
	create("open", "2026-11-21", todo.StatusOpen)
	create("cancelled", "2026-11-21", todo.StatusCancelled)
	create("no due", "", todo.StatusDone)

	got, err := todos.ListDoneDueBetween(ctx, "2026-11-20", "2026-11-22")

	var ids []int64
	for _, item := range got {
		ids = append(ids, item.ID)
	}
	if err != nil || len(ids) != 3 || ids[0] != allDay || ids[1] != morning || ids[2] != night {
		t.Fatalf("ids %v, err %v; want %v", ids, err, []int64{allDay, morning, night})
	}
}
