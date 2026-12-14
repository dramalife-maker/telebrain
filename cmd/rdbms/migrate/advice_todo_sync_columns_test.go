package migrate

import (
	"io"
	"testing"
)

// adviceTodoSyncVersion is the migration of the sync record of the advice todo links.
const adviceTodoSyncVersion = 1797400000

// Feature: 建議待辦的同步紀錄欄位
//
//	Scenario: 前一版資料庫升級後連結多兩欄，重跑不出錯；只填一欄被拒；刪待辦或建議連結跟著刪（advice-todo-sync: Whole-advice todos record their auto-written content）
//	  Given 前一版、已有一條連結
//	  When 遷移兩次
//	  Then 舊連結兩欄是 NULL；兩欄一起填可以、只填一欄被拒；刪待辦與刪建議後連結消失
func Test_Migrate_AdviceTodoSyncColumns(t *testing.T) {
	ctx, db := openTemporaryDatabase(t)
	if err := runVersions(ctx, db, io.Discard, versionsThrough(adviceTodoSyncVersion-1)); err != nil {
		t.Fatalf("migrate to the former version: %v", err)
	}
	const at = `'2026-12-14 09:00:00+08:00'`
	execAll(ctx, t, db,
		`INSERT INTO todos (id, title, content) VALUES (1, 'a', ''), (2, 'b', '')`,
		`INSERT INTO inbox_advice_batches (id, source_chat_id, input_snapshot, home_chat_id, created_at, updated_at) VALUES (10, -1, 's', 1, `+at+`, `+at+`), (11, -1, 's', 1, `+at+`, `+at+`)`,
		`INSERT INTO inbox_advice_todos (advice_id, todo_id, created_at) VALUES (10, 1, `+at+`)`)

	err := runVersions(ctx, db, io.Discard, versionsThrough(adviceTodoSyncVersion))
	againErr := runVersions(ctx, db, io.Discard, versionsThrough(adviceTodoSyncVersion))

	if err != nil || againErr != nil {
		t.Fatalf("run %v, again %v", err, againErr)
	}
	assertRows(ctx, t, db, `SELECT (auto_content IS NULL) || (auto_synced_at IS NULL) FROM inbox_advice_todos`, "11")
	execAll(ctx, t, db,
		`INSERT INTO inbox_advice_todos (advice_id, todo_id, created_at, auto_content, auto_synced_at) VALUES (11, 2, `+at+`, 'c', `+at+`)`)
	for name, statement := range map[string]string{
		"content without a time":  `UPDATE inbox_advice_todos SET auto_content = 'x' WHERE todo_id = 1`,
		"time without content":    `UPDATE inbox_advice_todos SET auto_synced_at = ` + at + ` WHERE todo_id = 1`,
		"clearing one of the two": `UPDATE inbox_advice_todos SET auto_content = NULL WHERE todo_id = 2`,
	} {
		if db.WithContext(ctx).Exec(statement).Error == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	execAll(ctx, t, db, `DELETE FROM todos WHERE id = 1`, `DELETE FROM inbox_advice_batches WHERE id = 11`)
	assertRows(ctx, t, db, `SELECT count(*) FROM inbox_advice_todos`, "0")
	assertRows(ctx, t, db, `SELECT count(*) FROM pragma_foreign_key_check`, "0")
}
