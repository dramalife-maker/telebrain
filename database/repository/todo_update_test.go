package repository

import (
	"context"
	"errors"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"telebrain/domain/todo"

	"pkg/rdbms"

	"gorm.io/gorm"
)

// untouchedColumns are the columns of a todo except title, status and updated_at, as one text, so two reads compare.
const untouchedColumns = `SELECT content || '|' || ifnull(type_id, '-') || '|' || ifnull(start_at, '-') || '|' || ifnull(due_at, '-') || '|' ||
	ifnull(completed_at, '-') || '|' || ifnull(params, '-') || '|' || ifnull(source_type, '-') || '|' || ifnull(source, '-') || '|' || created_at
	FROM todos WHERE id = ?`

// otherColumns are the columns of a todo except title, content, status and updated_at, as one text.
const otherColumns = `SELECT ifnull(type_id, '-') || '|' || ifnull(start_at, '-') || '|' || ifnull(due_at, '-') || '|' || ifnull(completed_at, '-') || '|' ||
	ifnull(params, '-') || '|' || ifnull(source_type, '-') || '|' || ifnull(source, '-') || '|' || created_at FROM todos WHERE id = ?`

func readColumn(ctx context.Context, t *testing.T, db *gorm.DB, query string, id int64) string {
	t.Helper()
	var text string
	if err := db.WithContext(ctx).Raw(query, id).Scan(&text).Error; err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	return text
}

// seedFullTodo stores a todo with a value in every optional column.
func seedFullTodo(ctx context.Context, t *testing.T, todos *TodoRepository, types *TodoTypeRepository) int64 {
	t.Helper()
	typeID, err := types.Add(ctx, "工作")
	if err != nil {
		t.Fatal(err)
	}
	id, err := todos.Create(ctx, todo.Draft{
		Title: "原標題", Content: "原內文", TypeID: &typeID, StartAt: whenOf("2026-11-30"), DueAt: whenOf("2026-12-01 09:00"),
		SourceType: stringPointer("chat"), Source: stringPointer(`{"chat_id":1}`), Params: stringPointer(`{"a":"1"}`), At: testNow,
	})
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// Feature: 待辦儲存的部分更新
//
//	Scenario: 只寫 Patch 帶的欄位與 updated_at（daily-planning: Todo updates write only the fields they change）
//	  Given 每個欄位都有值的待辦
//	  When 以只帶標題的 Patch 更新
//	  Then 標題與 updated_at 變了，其他欄位的儲存值一字不差
func Test_TodoRepository_Update_WritesOnlyThePatchedColumns(t *testing.T) {
	ctx, db, todos, types := newTodoFixture(t)
	id := seedFullTodo(ctx, t, todos, types)
	before := readColumn(ctx, t, db, untouchedColumns, id)
	updatedBefore := readColumn(ctx, t, db, "SELECT updated_at FROM todos WHERE id = ?", id)
	title := "新標題"

	wrote, err := todos.Update(ctx, id, func(todo.Todo) (*todo.Patch, error) {
		return &todo.Patch{Title: &title, At: testNow.Add(time.Hour)}, nil
	})

	got, _ := todos.Get(ctx, id)
	if err != nil || !wrote || got.Title != "新標題" || got.Status != todo.StatusOpen {
		t.Fatalf("wrote %v, err %v, todo %+v", wrote, err, got)
	}
	if after := readColumn(ctx, t, db, untouchedColumns, id); after != before {
		t.Fatalf("other columns changed:\n%s\n%s", before, after)
	}
	if updatedAfter := readColumn(ctx, t, db, "SELECT updated_at FROM todos WHERE id = ?", id); updatedAfter == updatedBefore {
		t.Fatalf("updated_at stayed %s", updatedAfter)
	}
}

// Feature: 待辦儲存的部分更新
//
//	Scenario: 兩個同時開始的更新輪流執行，各自只寫自己的欄位，兩個結果都保留（daily-planning: Concurrent title edit and status change）
//	  Given 標題 A、狀態 open 的待辦；更新甲在讀完之後、寫入之前暫停
//	  When 更新乙（改成 done）在甲暫停時開始，再放行甲（改標題為 B）
//	  Then 甲暫停期間乙沒有讀到待辦也沒有完成；放行後兩者都成功，標題是 B 且狀態是 done
//
// spectra-scenario: daily-planning / Concurrent title edit and status change
func Test_TodoRepository_Update_SerializesConcurrentUpdates(t *testing.T) {
	ctx, _, todos, _ := newTodoFixture(t)
	id, _ := todos.Create(ctx, todo.Draft{Title: "A", At: testNow})
	paused, release := make(chan struct{}), make(chan struct{})
	firstDone, secondDone := make(chan error, 1), make(chan error, 1)
	var secondRead atomic.Bool

	go func() {
		_, err := todos.Update(ctx, id, func(todo.Todo) (*todo.Patch, error) {
			close(paused)
			<-release
			title := "B"
			return &todo.Patch{Title: &title, At: testNow}, nil
		})
		firstDone <- err
	}()
	select {
	case <-paused:
	case <-time.After(5 * time.Second):
		t.Fatal("the first update never read the todo")
	}
	go func() {
		_, err := todos.Update(ctx, id, func(todo.Todo) (*todo.Patch, error) {
			secondRead.Store(true)
			done := todo.StatusDone
			return &todo.Patch{Status: &done, Completed: todo.CompletedNow, At: testNow}, nil
		})
		secondDone <- err
	}()
	select {
	case err := <-secondDone:
		t.Fatalf("the second update finished while the first held the write lock: %v", err)
	case <-time.After(300 * time.Millisecond):
	}
	readWhilePaused := secondRead.Load()
	close(release)

	var firstErr, secondErr error
	for _, wait := range []struct {
		done <-chan error
		err  *error
	}{{firstDone, &firstErr}, {secondDone, &secondErr}} {
		select {
		case *wait.err = <-wait.done:
		case <-time.After(10 * time.Second):
			t.Fatal("an update never finished")
		}
	}
	got, _ := todos.Get(ctx, id)

	if readWhilePaused || firstErr != nil || secondErr != nil || got.Title != "B" || got.Status != todo.StatusDone || got.CompletedAt == nil {
		t.Fatalf("second read while paused %v, errors %v %v, todo %+v", readWhilePaused, firstErr, secondErr, got)
	}
}

// Feature: 待辦儲存的部分更新
//
//	Scenario: 標題裡的 SQL 字元原樣存回，其他欄位不變（daily-planning: Request text cannot change the SQL）
//	  Given 每個欄位都有值的待辦
//	  When 標題與內文帶引號、註解符號與分號，其中標題是 x', status = 'done' --
//	  Then 標題與內文原樣存回，狀態與其他欄位沒有被改動，待辦資料表仍在
//
// spectra-scenario: daily-planning / Request text cannot change the SQL
func Test_TodoRepository_Update_StoresSQLCharactersAsText(t *testing.T) {
	ctx, db, todos, types := newTodoFixture(t)
	id := seedFullTodo(ctx, t, todos, types)
	before := readColumn(ctx, t, db, otherColumns, id)
	title, content := "x', status = 'done' --", "'; DROP TABLE todos; --"

	_, err := todos.Update(ctx, id, func(todo.Todo) (*todo.Patch, error) {
		return &todo.Patch{Title: &title, Content: &content, At: testNow}, nil
	})

	got, getErr := todos.Get(ctx, id)
	if err != nil || getErr != nil || got.Title != title || got.Content != content || got.Status != todo.StatusOpen || got.CompletedAt != nil {
		t.Fatalf("err %v, get %v, todo %+v", err, getErr, got)
	}
	if after := readColumn(ctx, t, db, otherColumns, id); after != before {
		t.Fatalf("other columns changed:\n%s\n%s", before, after)
	}
}

// Feature: 待辦儲存的部分更新
//
//	Scenario: 欄位的設定、清除與完成時間三種處理（daily-planning: Todo updates write only the fields they change）
//	  Given 每個欄位都有值的待辦
//	  When 清除開始與類型、改期限與內文、換參數、設成 done（Now），再以 Keep 改標題，再以 Clear 改回 open
//	  Then 各欄位依 Patch 寫入；Keep 時完成時間不變，Clear 時清空
func Test_TodoRepository_Update_AppliesEachFieldAndCompletedMode(t *testing.T) {
	ctx, _, todos, types := newTodoFixture(t)
	id := seedFullTodo(ctx, t, todos, types)
	content, done := "", todo.StatusDone

	patchTodo(ctx, t, todos, id, todo.Patch{
		Content: &content, Status: &done, Completed: todo.CompletedNow, At: testNow,
		StartAt: todo.OptionalWhen{Set: true}, DueAt: todo.OptionalWhen{Set: true, Value: whenOf("2026-12-24")},
		TypeID: todo.OptionalInt64{Set: true}, Params: todo.OptionalString{Set: true, Value: stringPointer(`{"b":"2"}`)},
	})
	first, _ := todos.Get(ctx, id)
	title := "新標題"
	patchTodo(ctx, t, todos, id, todo.Patch{Title: &title, Completed: todo.CompletedKeep, At: testNow.Add(time.Hour)})
	kept, _ := todos.Get(ctx, id)
	open := todo.StatusOpen
	patchTodo(ctx, t, todos, id, todo.Patch{Status: &open, Completed: todo.CompletedClear, Params: todo.OptionalString{Set: true}, At: testNow.Add(2 * time.Hour)})
	reopened, _ := todos.Get(ctx, id)

	if first.Content != "" || first.StartAt != nil || first.DueAt == nil || first.DueAt.String() != "2026-12-24" || first.TypeID != nil ||
		first.Params == nil || *first.Params != `{"b":"2"}` || first.Status != todo.StatusDone || first.CompletedAt == nil {
		t.Fatalf("first = %+v", first)
	}
	if kept.Title != "新標題" || kept.CompletedAt == nil || !kept.CompletedAt.Equal(*first.CompletedAt) {
		t.Fatalf("kept = %+v, completed was %v", kept, first.CompletedAt)
	}
	if reopened.Status != todo.StatusOpen || reopened.CompletedAt != nil || reopened.Params != nil || reopened.Title != "新標題" {
		t.Fatalf("reopened = %+v", reopened)
	}
}

// Feature: 待辦儲存的部分更新
//
//	Scenario: 沒有 Patch、待辦不存在、change 回錯誤、類型不存在，都不寫入（daily-planning: Todo updates write only the fields they change）
//	  Given 每個欄位都有值的待辦，記下寫入的資料表
//	  When change 回 nil、更新不存在的 id、change 回錯誤、Patch 指向不存在的類型並帶新標題
//	  Then 依序是 (false, nil)、ErrNotFound 且 change 沒被呼叫、原錯誤、ErrTypeNotFound；待辦與 updated_at 沒變，也沒有寫入事件
func Test_TodoRepository_Update_WritesNothingWhenItDoesNotApply(t *testing.T) {
	ctx, db, todos, types := newTodoFixture(t)
	id := seedFullTodo(ctx, t, todos, types)
	updatedBefore := readColumn(ctx, t, db, "SELECT updated_at FROM todos WHERE id = ?", id)
	var written []string
	if err := rdbms.Observe(db, func(tables []string) { written = append(written, tables...) }); err != nil {
		t.Fatal(err)
	}
	boom, missingType, title := errors.New("rejected"), int64(999), "不該存"
	var calledForMissing bool

	nothing, nothingErr := todos.Update(ctx, id, func(todo.Todo) (*todo.Patch, error) { return nil, nil })
	_, missingErr := todos.Update(ctx, 404, func(todo.Todo) (*todo.Patch, error) { calledForMissing = true; return nil, nil })
	_, changeErr := todos.Update(ctx, id, func(todo.Todo) (*todo.Patch, error) { return nil, boom })
	_, typeErr := todos.Update(ctx, id, func(todo.Todo) (*todo.Patch, error) {
		return &todo.Patch{Title: &title, TypeID: todo.OptionalInt64{Set: true, Value: &missingType}, At: testNow.Add(time.Hour)}, nil
	})

	got, _ := todos.Get(ctx, id)
	if nothing || nothingErr != nil || !errors.Is(missingErr, todo.ErrNotFound) || calledForMissing || !errors.Is(changeErr, boom) || !errors.Is(typeErr, todo.ErrTypeNotFound) {
		t.Fatalf("nothing %v/%v, missing %v (called %v), change %v, type %v", nothing, nothingErr, missingErr, calledForMissing, changeErr, typeErr)
	}
	if got.Title != "原標題" || readColumn(ctx, t, db, "SELECT updated_at FROM todos WHERE id = ?", id) != updatedBefore || len(written) != 0 {
		t.Fatalf("todo %+v, writes %v", got, written)
	}
}

// Feature: 待辦儲存的部分更新
//
//	Scenario: 部分更新提交後仍發出 todos 的寫入事件（daily-planning: Todo updates write only the fields they change）
//	  Given 待辦與一個記錄寫入資料表的觀察者
//	  When 以只帶狀態的 Patch 更新
//	  Then 觀察者收到 todos，且只有一次提交
func Test_TodoRepository_Update_ReportsTheTodosTableOnce(t *testing.T) {
	ctx, db, todos, _ := newTodoFixture(t)
	id, _ := todos.Create(ctx, todo.Draft{Title: "a", At: testNow})
	var reports [][]string
	if err := rdbms.Observe(db, func(tables []string) { reports = append(reports, slices.Clone(tables)) }); err != nil {
		t.Fatal(err)
	}
	doing := todo.StatusDoing

	patchTodo(ctx, t, todos, id, todo.Patch{Status: &doing, At: testNow})

	if len(reports) != 1 || !slices.Equal(reports[0], []string{"todos"}) {
		t.Fatalf("reports = %v", reports)
	}
}
