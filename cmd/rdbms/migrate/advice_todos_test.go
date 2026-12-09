package migrate

import (
	"context"
	"io"
	"slices"
	"testing"

	"gorm.io/gorm"
)

// adviceTodosVersion is the migration of the links between advice and todos.
const adviceTodosVersion = 1796700000

func adviceTodosSchema(ctx context.Context, t *testing.T, db *gorm.DB) []string {
	t.Helper()
	return scanTexts(ctx, t, db, `SELECT sql FROM sqlite_master WHERE tbl_name = 'inbox_advice_todos' AND sql IS NOT NULL ORDER BY name`)
}

// Feature: 建議與待辦的一對多連結
//
//	Scenario: 由 todo_ref 回填：數字且待辦存在的連起來，其餘（文字、不存在、空）不連；重跑沒有變化；沒有外鍵錯誤
//	  Given 前一版、五張建議的 todo_ref 分別是 '1'、'2'、'#3'、'99'、NULL，待辦 1、2、3 存在
//	  When 遷移兩次
//	  Then 只有建議一連待辦 1、建議二連待辦 2，todo_ref 原樣不動；第二次沒有改結構也沒有多一列
func Test_Migrate_AdviceTodos_Backfills(t *testing.T) {
	ctx, db := openTemporaryDatabase(t)
	if err := runVersions(ctx, db, io.Discard, versionsThrough(adviceTodosVersion-1)); err != nil {
		t.Fatalf("migrate to the former version: %v", err)
	}
	const at = `'2026-12-08 21:00:00+08:00'`
	execAll(ctx, t, db,
		`INSERT INTO todos (id, title, content) VALUES (1, 'a', ''), (2, 'b', ''), (3, 'c', '')`,
		`INSERT INTO inbox_advice_batches (id, source_chat_id, input_snapshot, home_chat_id, todo_ref, created_at, updated_at) VALUES
			(10, -1, 's', 1, '1', `+at+`, `+at+`),
			(11, -1, 's', 1, '2', `+at+`, `+at+`),
			(12, -1, 's', 1, '#3', `+at+`, `+at+`),
			(13, -1, 's', 1, '99', `+at+`, `+at+`),
			(14, -1, 's', 1, NULL, `+at+`, `+at+`)`)

	err := runVersions(ctx, db, io.Discard, versionsThrough(adviceTodosVersion))
	first := adviceTodosSchema(ctx, t, db)
	againErr := runVersions(ctx, db, io.Discard, versionsThrough(adviceTodosVersion))

	if err != nil || againErr != nil || !slices.Equal(first, adviceTodosSchema(ctx, t, db)) {
		t.Fatalf("run %v, again %v", err, againErr)
	}
	assertRows(ctx, t, db, `SELECT advice_id || ':' || todo_id || ':' || created_at FROM inbox_advice_todos ORDER BY advice_id`, "10:1:"+"2026-12-08 21:00:00+08:00", "11:2:"+"2026-12-08 21:00:00+08:00")
	assertRows(ctx, t, db, `SELECT group_concat(ifnull(todo_ref, '-'), ',') FROM (SELECT todo_ref FROM inbox_advice_batches ORDER BY id)`, "1,2,#3,99,-")
	assertRows(ctx, t, db, `SELECT count(*) FROM pragma_foreign_key_check`, "0")
}

// Feature: 建議與待辦的一對多連結
//
//	Scenario: 一個待辦只能連一張建議、一張建議可連多個待辦，兩邊刪掉連結跟著刪
//	  Given 已遷移的資料庫、兩張建議與兩個待辦
//	  When 同一個待辦連兩張建議、一張建議連兩個待辦、再刪待辦與建議
//	  Then 前者被拒、後者可以；連結隨待辦或建議刪除而消失；連到不存在的待辦被拒
//
// spectra-scenario: inbox-proactive-advice / Two todos for one Advice
func Test_Migrate_AdviceTodos_Constraints(t *testing.T) {
	ctx, db := openTemporaryDatabase(t)
	if err := runVersions(ctx, db, io.Discard, versionsThrough(adviceTodosVersion)); err != nil {
		t.Fatal(err)
	}
	const at = `'2026-12-08 21:00:00+08:00'`
	execAll(ctx, t, db,
		`INSERT INTO todos (id, title, content) VALUES (1, 'a', ''), (2, 'b', '')`,
		`INSERT INTO inbox_advice_batches (id, source_chat_id, input_snapshot, home_chat_id, created_at, updated_at) VALUES
			(10, -1, 's', 1, `+at+`, `+at+`), (11, -1, 's', 1, `+at+`, `+at+`)`,
		`INSERT INTO inbox_advice_todos (advice_id, todo_id, created_at) VALUES (10, 1, `+at+`), (10, 2, `+at+`)`)

	twoAdvices := db.WithContext(ctx).Exec(`INSERT INTO inbox_advice_todos (advice_id, todo_id, created_at) VALUES (11, 1, ` + at + `)`).Error
	unknownTodo := db.WithContext(ctx).Exec(`INSERT INTO inbox_advice_todos (advice_id, todo_id, created_at) VALUES (11, 99, ` + at + `)`).Error
	execAll(ctx, t, db, `DELETE FROM todos WHERE id = 1`)
	afterTodo := scanTexts(ctx, t, db, `SELECT todo_id FROM inbox_advice_todos ORDER BY todo_id`)
	execAll(ctx, t, db, `DELETE FROM inbox_advice_batches WHERE id = 10`)

	if twoAdvices == nil || unknownTodo == nil || !slices.Equal(afterTodo, []string{"2"}) {
		t.Fatalf("two advices %v, unknown todo %v, after the todo went %v", twoAdvices, unknownTodo, afterTodo)
	}
	assertRows(ctx, t, db, `SELECT count(*) FROM inbox_advice_todos`, "0")
}
