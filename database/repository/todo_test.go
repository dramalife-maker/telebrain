package repository

import (
	"context"
	"errors"
	"io"
	"path/filepath"
	"testing"
	"time"

	"telebrain/cmd/rdbms/migrate"
	"telebrain/domain/todo"

	"pkg/rdbms"

	"gorm.io/gorm"
)

func newTodoFixture(t *testing.T) (context.Context, *gorm.DB, *TodoRepository, *TodoTypeRepository) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	db, err := rdbms.Open(ctx, filepath.Join(t.TempDir(), "todo.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rdbms.Close(db) })
	if err := migrate.Run(ctx, db, io.Discard); err != nil {
		t.Fatal(err)
	}
	return ctx, db, NewTodoRepository(db), NewTodoTypeRepository(db)
}

func stringPointer(value string) *string { return &value }

// patchTodo writes patch to the todo through Update, whatever the stored todo is.
func patchTodo(ctx context.Context, t *testing.T, todos *TodoRepository, id int64, patch todo.Patch) {
	t.Helper()
	if _, err := todos.Update(ctx, id, func(todo.Todo) (*todo.Patch, error) { return &patch, nil }); err != nil {
		t.Fatalf("update todo %d: %v", id, err)
	}
}

var testNow = time.Date(2026, 11, 20, 2, 0, 0, 0, time.UTC)

func whenOf(text string) *todo.When {
	when, err := todo.ParseWhen(text)
	if err != nil {
		panic(err)
	}
	return &when
}

func int64Pointer(value int64) *int64 { return &value }

// Feature: 待辦儲存
//
//	Scenario: 新增後讀回，含類型名稱與預設狀態（go-todos-mcp-events: Todo and todo type API parity）
//	  Given 一個類型與帶期限、來源、參數的草稿
//	  When 新增再讀取
//	  Then 讀回的欄位相同、狀態為 open、類型名稱帶出、沒有完成時間
func Test_TodoRepository_CreateThenGet_RoundtripsDraft(t *testing.T) {
	ctx, _, todos, types := newTodoFixture(t)
	typeID, err := types.Add(ctx, "工作")
	if err != nil {
		t.Fatal(err)
	}

	id, err := todos.Create(ctx, todo.Draft{
		Title: "寫報告", Content: "第三章", TypeID: &typeID, DueAt: whenOf("2026-12-01 09:00"), At: testNow,
		SourceType: stringPointer("chat"), Source: stringPointer(`{"chat_id":1}`), Params: stringPointer(`{"a":"1"}`),
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	got, err := todos.Get(ctx, id)

	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Title != "寫報告" || got.Content != "第三章" || got.Status != todo.StatusOpen || got.TypeName == nil || *got.TypeName != "工作" ||
		got.DueAt == nil || got.DueAt.String() != "2026-12-01 09:00" || got.CompletedAt != nil || got.Params == nil || *got.Params != `{"a":"1"}` {
		t.Fatalf("todo = %+v", got)
	}
	if _, err := todos.Get(ctx, 999); !errors.Is(err, todo.ErrNotFound) {
		t.Fatalf("missing todo error = %v", err)
	}
}

// Feature: 待辦儲存
//
//	Scenario: 列表排序與篩選
//	  Given 期限不同與沒有期限的 open、doing、done、cancelled 待辦
//	  When 列出 active、列出 open、列出全部
//	  Then 依期限（沒有期限排最後）再依 id 排序；active 只含 open 與 doing
func Test_TodoRepository_Lists_OrderAndFilter(t *testing.T) {
	ctx, _, todos, _ := newTodoFixture(t)
	create := func(title string, due *todo.When, status string) int64 {
		id, err := todos.Create(ctx, todo.Draft{Title: title, DueAt: due, At: testNow})
		if err != nil {
			t.Fatal(err)
		}
		if status != todo.StatusOpen {
			patchTodo(ctx, t, todos, id, todo.Patch{Status: &status, Completed: todo.CompletedNow, At: testNow})
		}
		return id
	}
	noDue := create("no due", nil, todo.StatusOpen)
	late := create("late", whenOf("2026-12-31"), todo.StatusOpen)
	early := create("early", whenOf("2026-12-01"), todo.StatusDoing)
	done := create("done", nil, todo.StatusDone)
	create("cancelled", nil, todo.StatusCancelled)

	active, _ := todos.ListActive(ctx, 50)
	open, _ := todos.ListByStatus(ctx, todo.StatusOpen, 50)
	all, _ := todos.ListByStatus(ctx, "", 50)
	completed, _ := todos.ListDoneWithCompletedAt(ctx, 50)

	ids := func(list []todo.Todo) []int64 {
		var out []int64
		for _, item := range list {
			out = append(out, item.ID)
		}
		return out
	}
	wantActive := []int64{early, late, noDue}
	if got := ids(active); len(got) != 3 || got[0] != wantActive[0] || got[1] != wantActive[1] || got[2] != wantActive[2] {
		t.Fatalf("active = %v, want %v", got, wantActive)
	}
	if got := ids(open); len(got) != 2 || got[0] != late || got[1] != noDue {
		t.Fatalf("open = %v", got)
	}
	if len(all) != 5 {
		t.Fatalf("all = %v", ids(all))
	}
	if got := ids(completed); len(got) != 1 || got[0] != done {
		t.Fatalf("completed = %v", got)
	}
}

// Feature: 待辦類型儲存
//
//	Scenario: 新增排在最後、名稱唯一、更新與刪除（go-todos-mcp-events: Todo and todo type API parity）
//	  Given 兩個類型與一筆使用其一的待辦
//	  When 重複名稱新增、改名與排序、設連接器（不存在）、刪除使用中的類型
//	  Then 重複與不存在的連接器被拒絕；刪除回傳被清空的待辦數且待辦的類型被清除
func Test_TodoTypeRepository_AddUpdateDelete(t *testing.T) {
	ctx, _, todos, types := newTodoFixture(t)
	work, _ := types.Add(ctx, "工作")
	life, _ := types.Add(ctx, "生活")
	todoID, _ := todos.Create(ctx, todo.Draft{Title: "a", TypeID: &work})

	_, duplicateErr := types.Add(ctx, "工作")
	renameErr := types.Update(ctx, life, todo.TypeUpdate{Name: stringPointer("日常"), SortOrder: int64Pointer(-1)})
	missingConnectorErr := types.Update(ctx, work, todo.TypeUpdate{ConnectorID: todo.OptionalInt64{Set: true, Value: new(int64)}})
	missingTypeErr := types.Update(ctx, 999, todo.TypeUpdate{})
	instructionErr := types.SetInstruction(ctx, work, "給大腦的說明")
	listed, _ := types.List(ctx)
	cleared, deleteErr := types.Delete(ctx, work, testNow)
	got, _ := todos.Get(ctx, todoID)

	if !errors.Is(duplicateErr, todo.ErrTypeDuplicate) || renameErr != nil || !errors.Is(missingConnectorErr, todo.ErrUnknownConnector) ||
		!errors.Is(missingTypeErr, todo.ErrTypeNotFound) || instructionErr != nil || deleteErr != nil || cleared != 1 || got.TypeID != nil {
		t.Fatalf("duplicate=%v rename=%v connector=%v missing=%v instruction=%v delete=%v cleared=%d todoType=%v",
			duplicateErr, renameErr, missingConnectorErr, missingTypeErr, instructionErr, deleteErr, cleared, got.TypeID)
	}
	if len(listed) != 2 || listed[0].Name != "日常" || listed[1].Name != "工作" || listed[1].TodoCount != 1 || listed[1].AIInstruction != "給大腦的說明" {
		t.Fatalf("types = %+v", listed)
	}
	if _, err := types.Delete(ctx, 999, testNow); !errors.Is(err, todo.ErrTypeNotFound) {
		t.Fatalf("delete missing error = %v", err)
	}
}

// Feature: 待辦連接器讀取
//
//	Scenario: 讀出連接器、參數定義與預設連接器（go-todos-mcp-events: MCP todo tools parity）
//	  Given 一個含兩個參數定義的連接器，並設為沒有類型待辦的預設連接器
//	  When 讀取目錄
//	  Then 連接器名稱與參數定義帶出，預設連接器編號正確
func Test_ConnectorRepository_Catalog_ReadsConnectorsAndDefault(t *testing.T) {
	ctx, db, _, _ := newTodoFixture(t)
	statements := []string{
		`INSERT INTO todo_connectors (id, name, url, create_tool, create_args, id_path, status_map, params) VALUES (3, '外部', 'http://x', 'create', '{}', 'id', '{}', '[{"name":"assignee","label":"指派人","description":"","required":true,"default":null},{"name":"project","label":"專案","description":"d","required":false,"default":"預設"}]')`,
		`INSERT INTO todo_sync_settings (id, interval_hours, default_connector_id) VALUES (1, 3, 3)`,
	}
	for _, statement := range statements {
		if err := db.Exec(statement).Error; err != nil {
			t.Fatal(err)
		}
	}

	catalog, err := NewConnectorRepository(db).Catalog(ctx)

	if err != nil || len(catalog.Connectors) != 1 || catalog.DefaultConnectorID == nil || *catalog.DefaultConnectorID != 3 {
		t.Fatalf("catalog = %+v, %v", catalog, err)
	}
	connector := catalog.Connectors[0]
	if connector.Name != "外部" || len(connector.Params) != 2 || connector.Params[0].Label != "指派人" || !connector.Params[0].Required ||
		connector.Params[1].Default == nil || *connector.Params[1].Default != "預設" {
		t.Fatalf("connector = %+v", connector)
	}
}

// Feature: 待辦時間儲存
//
//	Scenario: 寫入帶時區的文字（go-time-model: Taiwan time only）
//	  Given 一筆只有日期、一筆帶時間的待辦
//	  When 讀取資料庫裡的原始文字
//	  Then 只有日期存 YYYY-MM-DD，帶時間存台灣時間加 +08:00，建立與更新時間也帶 +08:00
func Test_TodoRepository_StoresTimesWithOffset(t *testing.T) {
	ctx, db, todos, _ := newTodoFixture(t)
	dateOnly, _ := todos.Create(ctx, todo.Draft{Title: "date", DueAt: whenOf("2026-12-01"), At: testNow})
	withClock, _ := todos.Create(ctx, todo.Draft{Title: "clock", DueAt: whenOf("2026-12-01 09:30"), StartAt: whenOf("2026-11-30 08:00"), At: testNow})

	type stored struct{ DueAt, StartAt, CreatedAt, UpdatedAt string }
	read := func(id int64) stored {
		var row stored
		query := `SELECT COALESCE(due_at, '') AS due_at, COALESCE(start_at, '') AS start_at, created_at, updated_at FROM todos WHERE id = ?`
		if err := db.WithContext(ctx).Raw(query, id).Scan(&row).Error; err != nil {
			t.Fatal(err)
		}
		return row
	}

	if row := read(dateOnly); row.DueAt != "2026-12-01" || row.CreatedAt != "2026-11-20 10:00:00+08:00" || row.UpdatedAt != "2026-11-20 10:00:00+08:00" {
		t.Fatalf("date only row = %+v", row)
	}
	if row := read(withClock); row.DueAt != "2026-12-01 09:30:00+08:00" || row.StartAt != "2026-11-30 08:00:00+08:00" {
		t.Fatalf("row with a clock = %+v", row)
	}
}

// Feature: 待辦儲存
//
//	Scenario: 草稿指定的狀態照存，沒指定是未開始（daily-planning: Quick add todo）
//	  Given 一筆指定 doing 的草稿與一筆沒指定的
//	  When 寫入後讀回
//	  Then 分別是 doing 與 open
func Test_TodoRepository_Create_StoresTheStatus(t *testing.T) {
	ctx, _, todos, _ := newTodoFixture(t)

	doing, doingErr := todos.Create(ctx, todo.Draft{Title: "a", Status: todo.StatusDoing, At: testNow})
	plain, plainErr := todos.Create(ctx, todo.Draft{Title: "b", At: testNow})

	first, _ := todos.Get(ctx, doing)
	second, _ := todos.Get(ctx, plain)
	if doingErr != nil || plainErr != nil || first.Status != todo.StatusDoing || second.Status != todo.StatusOpen {
		t.Fatalf("statuses %q %q (%v %v)", first.Status, second.Status, doingErr, plainErr)
	}
}
