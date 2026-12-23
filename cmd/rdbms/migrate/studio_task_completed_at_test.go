package migrate

import (
	"io"
	"strings"
	"testing"

	"telebrain/cmd/rdbms/migrate/files"
)

// studioTaskCompletedVersion is the migration of the time the owner marks a studio task complete.
const studioTaskCompletedVersion = 1798600000

// Feature: 工作室任務由擁有者標完成的欄位
//
//	Scenario: 前一版的已完成任務升級後算已標完成；其他狀態沒有完成時間；重跑沒有變化；只有已完成的任務能有完成時間
//	  Given 前一版的資料庫，有一件已完成、一件失敗、一件進行中的任務
//	  When 遷移兩次，再寫入各種列
//	  Then 已完成的任務 completed_at 等於 ended_at，其他是 NULL；第二次沒有改結構；不是 done 或格式不對的完成時間被拒
//
// spectra-scenario: studios / Owner decides when a task is complete
func Test_Migrate_StudioTaskCompletedAt(t *testing.T) {
	ctx, db := openTemporaryDatabase(t)
	if err := runVersions(ctx, db, io.Discard, versionsThrough(studioTaskCompletedVersion-1)); err != nil {
		t.Fatalf("migrate to the former version: %v", err)
	}
	at := "'2026-12-22 10:00:00+08:00'"
	ended := "'2026-12-22 11:00:00+08:00'"
	execAll(ctx, t, db,
		`INSERT INTO studios (name, created_at, updated_at) VALUES ('整理', `+at+`, `+at+`)`,
		`INSERT INTO studio_tasks (studio_id, title, task_text, status, created_at, started_at, ended_at) VALUES (1, '甲', '甲', 'done', `+at+`, `+at+`, `+ended+`)`,
		`INSERT INTO studio_tasks (studio_id, title, task_text, status, created_at, started_at, ended_at) VALUES (1, '乙', '乙', 'failed', `+at+`, `+at+`, `+ended+`)`,
		`INSERT INTO studio_tasks (studio_id, title, task_text, status, created_at, started_at) VALUES (1, '丙', '丙', 'running', `+at+`, `+at+`)`,
	)

	err := runVersions(ctx, db, io.Discard, versionsThrough(studioTaskCompletedVersion))
	schema := func() string {
		return strings.Join(scanTexts(ctx, t, db, `SELECT sql FROM sqlite_master WHERE tbl_name LIKE 'studio%' AND sql IS NOT NULL ORDER BY name`), "\n")
	}
	first := schema()
	againErr := runVersions(ctx, db, io.Discard, versionsThrough(studioTaskCompletedVersion))
	itselfErr := (&files.Migrate1798600000{}).Up(db.WithContext(ctx))

	if err != nil || againErr != nil || itselfErr != nil || first != schema() {
		t.Fatalf("run %v, again %v, itself %v, schema changed %v", err, againErr, itselfErr, first != schema())
	}
	assertRows(ctx, t, db, `SELECT group_concat(title || ':' || coalesce(completed_at, '-'), '|') FROM (SELECT title, completed_at FROM studio_tasks ORDER BY id)`,
		"甲:2026-12-22 11:00:00+08:00|乙:-|丙:-")
	assertRows(ctx, t, db, `SELECT count(*) FROM pragma_foreign_key_check`, "0")

	execAll(ctx, t, db,
		`INSERT INTO studio_tasks (studio_id, title, task_text, status, created_at, started_at, ended_at) VALUES (1, '丁', '丁', 'done', `+at+`, `+at+`, `+ended+`)`,
		`UPDATE studio_tasks SET completed_at = `+ended+` WHERE title = '丁'`,
	)
	for name, refused := range map[string]string{
		"completed running task": `UPDATE studio_tasks SET completed_at = ` + ended + ` WHERE title = '丙'`,
		"completed failed task":  `UPDATE studio_tasks SET completed_at = ` + ended + ` WHERE title = '乙'`,
		"completion time in UTC": `UPDATE studio_tasks SET completed_at = '2026-12-22T03:00:00Z' WHERE title = '甲'`,
	} {
		if err := db.WithContext(ctx).Exec(refused).Error; err == nil {
			t.Errorf("accepted %s", name)
		}
	}
}
