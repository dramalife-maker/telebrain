package repository

import (
	"errors"
	"strings"
	"testing"
	"time"

	"telebrain/domain/session"
	"telebrain/domain/todo"
)

// Feature: 已完成待辦清單
//
//	Scenario: 依完成時間新到舊排序、同時間依 id、受上限限制，並使用已完成待辦的部分索引（go-db-cleanup: Todo time and value formats are constrained）
//	  Given 五筆已完成的待辦（其中兩筆完成時間相同），一筆未完成
//	  When 列出已完成清單（上限 3）與（上限 50）
//	  Then 上限 3 時回最新的三筆，同時間的 id 大者在前；上限 50 回五筆；查詢計畫用 idx_todos_completed 而不另外排序
func Test_TodoRepository_ListDoneWithCompletedAt_OrdersLimitsAndUsesTheIndex(t *testing.T) {
	ctx, db, todos, _ := newTodoFixture(t)
	finish := func(title string, hours int) int64 {
		id, err := todos.Create(ctx, todo.Draft{Title: title, At: testNow})
		if err != nil {
			t.Fatal(err)
		}
		done := todo.StatusDone
		patchTodo(ctx, t, todos, id, todo.Patch{Status: &done, Completed: todo.CompletedNow, At: testNow.Add(time.Duration(hours) * time.Hour)})
		return id
	}
	oldest := finish("oldest", 1)
	middle := finish("middle", 5)
	tieFirst := finish("tie first", 9)
	tieSecond := finish("tie second", 9)
	newest := finish("newest", 20)
	if _, err := todos.Create(ctx, todo.Draft{Title: "open", At: testNow}); err != nil {
		t.Fatal(err)
	}

	limited, limitedErr := todos.ListDoneWithCompletedAt(ctx, 3)
	all, allErr := todos.ListDoneWithCompletedAt(ctx, 50)
	var steps []struct {
		ID, Parent, NotUsed int
		Detail              string
	}
	planErr := db.WithContext(ctx).Raw("EXPLAIN QUERY PLAN "+completedSelect, 50).Scan(&steps).Error

	ids := func(list []todo.Todo) []int64 {
		var out []int64
		for _, item := range list {
			out = append(out, item.ID)
		}
		return out
	}
	if limitedErr != nil || allErr != nil || !equalIDs(ids(limited), []int64{newest, tieSecond, tieFirst}) || !equalIDs(ids(all), []int64{newest, tieSecond, tieFirst, middle, oldest}) {
		t.Fatalf("limited %v (%v), all %v (%v)", ids(limited), limitedErr, ids(all), allErr)
	}
	var plan []string
	for _, step := range steps {
		plan = append(plan, step.Detail)
	}
	joined := strings.Join(plan, " | ")
	if planErr != nil || !strings.Contains(joined, "idx_todos_completed") || strings.Contains(joined, "TEMP B-TREE") {
		t.Fatalf("plan %q (%v)", joined, planErr)
	}
}

// Feature: 已完成待辦清單
//
//	Scenario: done 狀態依完成時間新到舊、沒有完成時間的排最後、受上限限制；其他狀態仍依期限（go-todos-mcp-events: Todo tools expose completion time / Done list keeps the newest completions）
//	  Given 六十筆有完成時間的 done 待辦（期限由早到晚與完成時間由早到晚同向）、一筆期限最早但沒有完成時間的 done、兩筆期限不同的 open
//	  When 以 done 列出（上限 50）、上限 3，並以 open 列出
//	  Then done 回最近完成的五十筆且新到舊；上限 3 回最新三筆；沒有完成時間的 done 在上限放寬時排最後；open 仍依期限
func Test_TodoRepository_ListByStatus_DoneOrdersByCompletionTime(t *testing.T) {
	// spectra-scenario: go-todos-mcp-events / Done list keeps the newest completions
	ctx, _, todos, _ := newTodoFixture(t)
	done := todo.StatusDone
	var byCompletion []int64
	for hour := 1; hour <= 60; hour++ {
		due := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC).Add(time.Duration(hour) * 24 * time.Hour).Format("2006-01-02")
		id, err := todos.Create(ctx, todo.Draft{Title: "done", DueAt: whenOf(due), At: testNow})
		if err != nil {
			t.Fatal(err)
		}
		patchTodo(ctx, t, todos, id, todo.Patch{Status: &done, Completed: todo.CompletedNow, At: testNow.Add(time.Duration(hour) * time.Hour)})
		byCompletion = append([]int64{id}, byCompletion...)
	}
	withoutTime, err := todos.Create(ctx, todo.Draft{Title: "no completion time", DueAt: whenOf("2026-01-01"), At: testNow})
	if err != nil {
		t.Fatal(err)
	}
	patchTodo(ctx, t, todos, withoutTime, todo.Patch{Status: &done, At: testNow})
	later, err := todos.Create(ctx, todo.Draft{Title: "open later", DueAt: whenOf("2026-12-20"), At: testNow})
	if err != nil {
		t.Fatal(err)
	}
	sooner, err := todos.Create(ctx, todo.Draft{Title: "open sooner", DueAt: whenOf("2026-12-10"), At: testNow})
	if err != nil {
		t.Fatal(err)
	}

	listed, listedErr := todos.ListByStatus(ctx, todo.StatusDone, 50)
	three, threeErr := todos.ListByStatus(ctx, todo.StatusDone, 3)
	everything, everythingErr := todos.ListByStatus(ctx, todo.StatusDone, 100)
	open, openErr := todos.ListByStatus(ctx, todo.StatusOpen, 50)

	ids := func(list []todo.Todo) []int64 {
		var out []int64
		for _, item := range list {
			out = append(out, item.ID)
		}
		return out
	}
	if listedErr != nil || threeErr != nil || everythingErr != nil || openErr != nil {
		t.Fatalf("errors: %v %v %v %v", listedErr, threeErr, everythingErr, openErr)
	}
	if !equalIDs(ids(listed), byCompletion[:50]) || !equalIDs(ids(three), byCompletion[:3]) {
		t.Fatalf("listed %v, three %v, want newest completions %v", ids(listed), ids(three), byCompletion[:50])
	}
	if len(everything) != 61 || everything[60].ID != withoutTime {
		t.Fatalf("everything has %d rows, last %v; the todo without a completion time must come last", len(everything), ids(everything)[len(everything)-1])
	}
	if !equalIDs(ids(open), []int64{sooner, later}) {
		t.Fatalf("open %v, want by due time %v", ids(open), []int64{sooner, later})
	}
}

func equalIDs(left, right []int64) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index] != right[index] {
			return false
		}
	}
	return true
}

// Feature: 外鍵錯誤轉成領域錯誤
//
//	Scenario: 寫入指向不存在類型的待辦、指向不存在 connector 的類型，回領域錯誤；其他錯誤原樣保留（go-db-cleanup: Todo tables enforce referential integrity）
//	  Given 已遷移的資料庫與一筆待辦
//	  When 新增待辦指向類型 999、改寫待辦指向類型 999、直接寫入指向 connector 999 的類型並轉換錯誤、重複的類型名稱
//	  Then 前兩者是 ErrTypeNotFound；轉換後是 ErrUnknownConnector；重複名稱仍是 ErrTypeDuplicate；待辦沒有被改動
func Test_TodoRepository_ForeignKeyViolations_BecomeDomainErrors(t *testing.T) {
	ctx, db, todos, types := newTodoFixture(t)
	id, _ := todos.Create(ctx, todo.Draft{Title: "a", At: testNow})
	missing := int64(999)

	_, createErr := todos.Create(ctx, todo.Draft{Title: "b", TypeID: &missing, At: testNow})
	changed := "changed"
	_, replaceErr := todos.Update(ctx, id, func(todo.Todo) (*todo.Patch, error) {
		return &todo.Patch{Title: &changed, TypeID: todo.OptionalInt64{Set: true, Value: &missing}, At: testNow}, nil
	})
	writeErr := db.WithContext(ctx).Exec("INSERT INTO todo_types (name, connector_id) VALUES ('x', 999)").Error
	connectorErr := translateForeignKey(writeErr, todo.ErrUnknownConnector)
	_, _ = types.Add(ctx, "dup")
	_, duplicateErr := types.Add(ctx, "dup")
	untouched, _ := todos.Get(ctx, id)

	if !errors.Is(createErr, todo.ErrTypeNotFound) || !errors.Is(replaceErr, todo.ErrTypeNotFound) || !errors.Is(connectorErr, todo.ErrUnknownConnector) || !errors.Is(duplicateErr, todo.ErrTypeDuplicate) {
		t.Fatalf("create %v, replace %v, connector %v, duplicate %v", createErr, replaceErr, connectorErr, duplicateErr)
	}
	if untouched.Title != "a" {
		t.Fatalf("a refused replace changed the todo: %+v", untouched)
	}
	if other := errors.New("disk is gone"); translateForeignKey(other, todo.ErrUnknownConnector) != other {
		t.Fatal("an error that is not a foreign key violation was changed")
	}
}

// Feature: 刪除待辦類型
//
//	Scenario: 刪除類型時明確把用到它的待辦清成沒有類型並更新 updated_at（go-db-cleanup: Todo tables enforce referential integrity）
//	  Given 一個類型與兩筆用到它的待辦，建立時間在刪除之前
//	  When 以較晚的時間刪除類型
//	  Then 回傳清掉 2 筆；兩筆的 type_id 為空、updated_at 是刪除時間
func Test_TodoTypeRepository_Delete_StampsTheClearedTodos(t *testing.T) {
	ctx, db, todos, types := newTodoFixture(t)
	work, _ := types.Add(ctx, "工作")
	first, _ := todos.Create(ctx, todo.Draft{Title: "a", TypeID: &work, At: testNow})
	second, _ := todos.Create(ctx, todo.Draft{Title: "b", TypeID: &work, At: testNow})
	deletedAt := testNow.Add(3 * time.Hour)

	cleared, err := types.Delete(ctx, work, deletedAt)

	var rows []struct {
		TypeID    *int64
		UpdatedAt string
	}
	readErr := db.WithContext(ctx).Raw("SELECT type_id, updated_at FROM todos WHERE id IN (?, ?) ORDER BY id", first, second).Scan(&rows).Error
	if err != nil || readErr != nil || cleared != 2 || len(rows) != 2 {
		t.Fatalf("cleared %d, err %v %v, rows %+v", cleared, err, readErr, rows)
	}
	for _, row := range rows {
		if row.TypeID != nil || row.UpdatedAt != "2026-11-20 13:00:00+08:00" {
			t.Fatalf("row %+v", row)
		}
	}
}

// Feature: 工作階段清單排序
//
//	Scenario: 依 updated_at 文字直接排序，新的在前（go-db-cleanup: Todo time and value formats are constrained）
//	  Given 三個聊天的 session，更新時間不同
//	  When 列出
//	  Then 依更新時間新到舊
func Test_SessionRepository_List_OrdersByUpdatedAt(t *testing.T) {
	ctx, db, _, _ := newTodoFixture(t)
	repository := NewSessionRepository(db)
	if err := db.WithContext(ctx).Exec("INSERT INTO agents (name, provider_id) VALUES ('fake', 1)").Error; err != nil {
		t.Fatal(err)
	}
	agent := "fake"
	for index, at := range []time.Time{testNow.Add(2 * time.Hour), testNow.Add(10 * time.Hour), testNow} {
		record := session.Record{ChatID: string(rune('1'+index)) + "00", AgentSessionID: "s", Agent: &agent}
		if err := repository.Upsert(ctx, record, at); err != nil {
			t.Fatal(err)
		}
	}

	listed, err := repository.List(ctx)

	if err != nil || len(listed) != 3 || listed[0].ChatID != "200" || listed[1].ChatID != "100" || listed[2].ChatID != "300" {
		t.Fatalf("listed %+v, %v", listed, err)
	}
}
