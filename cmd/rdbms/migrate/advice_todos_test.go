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
//	Scenario: 由 todo_ref 回填：數字（可帶前導 #）且待辦存在的連起來，其餘（文字、不存在、空）不連；重跑沒有變化；沒有外鍵錯誤
//	  Given 前一版、七張建議的 todo_ref 分別是 '1'、'#2'、'abc'、'#99'、'#'、'3x'、NULL，待辦 1、2、3 存在
//	  When 遷移兩次
//	  Then 只有建議十連待辦 1、建議十一連待辦 2（有沒有 # 都回填），todo_ref 原樣不動；第二次沒有改結構也沒有多一列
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
			(11, -1, 's', 1, '#2', `+at+`, `+at+`),
			(12, -1, 's', 1, 'abc', `+at+`, `+at+`),
			(13, -1, 's', 1, '#99', `+at+`, `+at+`),
			(14, -1, 's', 1, '#', `+at+`, `+at+`),
			(15, -1, 's', 1, '3x', `+at+`, `+at+`),
			(16, -1, 's', 1, NULL, `+at+`, `+at+`)`)

	err := runVersions(ctx, db, io.Discard, versionsThrough(adviceTodosVersion))
	first := adviceTodosSchema(ctx, t, db)
	againErr := runVersions(ctx, db, io.Discard, versionsThrough(adviceTodosVersion))

	if err != nil || againErr != nil || !slices.Equal(first, adviceTodosSchema(ctx, t, db)) {
		t.Fatalf("run %v, again %v", err, againErr)
	}
	assertRows(ctx, t, db, `SELECT advice_id || ':' || todo_id || ':' || created_at FROM inbox_advice_todos ORDER BY advice_id`, "10:1:"+"2026-12-08 21:00:00+08:00", "11:2:"+"2026-12-08 21:00:00+08:00")
	assertRows(ctx, t, db, `SELECT group_concat(ifnull(todo_ref, '-'), ',') FROM (SELECT todo_ref FROM inbox_advice_batches ORDER BY id)`, "1,#2,abc,#99,#,3x,-")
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

// adviceTodosCatchUpVersion is the migration that links the advice the first backfill skipped.
const adviceTodosCatchUpVersion = 1796700001

// Feature: 建議與待辦的一對多連結
//
//	Scenario: 已跑過舊回填（只認純數字）的資料庫，再遷移會補上 todo_ref 帶 # 的連結；已有的不重複，重跑沒有變化
//	  Given 已遷移到 1796700000，建議十（'1'）已連待辦 1，建議十一（'#2'）與十二（'#3'）依舊回填的結果沒有連結
//	  When 遷移到 1796700001，再遷移一次
//	  Then 三張建議各連自己的待辦，沒有重複列，todo_ref 改成連著的待辦編號；待辦已完成的建議不因此結案
func Test_Migrate_AdviceTodos_CatchesUpHashReferences(t *testing.T) {
	ctx, db := openTemporaryDatabase(t)
	if err := runVersions(ctx, db, io.Discard, versionsThrough(adviceTodosVersion-1)); err != nil {
		t.Fatal(err)
	}
	const at = `'2026-12-08 21:00:00+08:00'`
	execAll(ctx, t, db,
		`INSERT INTO todos (id, title, content, status) VALUES (1, 'a', '', 'open'), (2, 'b', '', 'open'), (3, 'c', '', 'done')`,
		`INSERT INTO inbox_advice_batches (id, source_chat_id, input_snapshot, home_chat_id, todo_ref, created_at, updated_at) VALUES
			(10, -1, 's', 1, '1', `+at+`, `+at+`),
			(11, -1, 's', 1, '#2', `+at+`, `+at+`),
			(12, -1, 's', 1, '#3', `+at+`, `+at+`)`)
	if err := runVersions(ctx, db, io.Discard, versionsThrough(adviceTodosVersion)); err != nil {
		t.Fatal(err)
	}
	execAll(ctx, t, db, `DELETE FROM inbox_advice_todos WHERE advice_id IN (11, 12)`)
	assertRows(ctx, t, db, `SELECT advice_id FROM inbox_advice_todos`, "10")

	err := runVersions(ctx, db, io.Discard, versionsThrough(adviceTodosCatchUpVersion))
	againErr := runVersions(ctx, db, io.Discard, versionsThrough(adviceTodosCatchUpVersion))

	if err != nil || againErr != nil {
		t.Fatalf("run %v, again %v", err, againErr)
	}
	assertRows(ctx, t, db, `SELECT advice_id || ':' || todo_id FROM inbox_advice_todos ORDER BY advice_id`, "10:1", "11:2", "12:3")
	assertRows(ctx, t, db, `SELECT group_concat(todo_ref, ',') FROM (SELECT todo_ref FROM inbox_advice_batches ORDER BY id)`, "1,2,3")
	assertRows(ctx, t, db, `SELECT count(*) FROM inbox_advice_batches WHERE resolved_at IS NOT NULL OR resolved_by IS NOT NULL`, "0")
	assertRows(ctx, t, db, `SELECT count(*) FROM pragma_foreign_key_check`, "0")
}
