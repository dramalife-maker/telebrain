package migrate

import (
	"context"
	"io"
	"slices"
	"testing"

	"gorm.io/gorm"
)

// habitTablesVersion is the migration of the habit learning tables and memories.habit_chat_id.
const habitTablesVersion = 1796580000

func habitSchema(ctx context.Context, t *testing.T, db *gorm.DB) []string {
	t.Helper()
	return scanTexts(ctx, t, db, `SELECT sql FROM sqlite_master WHERE tbl_name IN ('inbox_owner_decisions', 'inbox_habit_proposals', 'memories') AND sql IS NOT NULL ORDER BY name`)
}

// Feature: 習慣學習的資料表
//
//	Scenario: 建立兩張表、四個索引與 memories.habit_chat_id，重跑沒有變化
//	  Given 前一版、已有一筆記憶的資料庫
//	  When 遷移兩次
//	  Then 表、索引、欄位存在，第二次沒有改結構，原記憶的 habit_chat_id 為 NULL
func Test_Migrate_HabitTables_CreatesOnce(t *testing.T) {
	ctx, db := openTemporaryDatabase(t)
	if err := runVersions(ctx, db, io.Discard, versionsThrough(habitTablesVersion-1)); err != nil {
		t.Fatalf("migrate to the former version: %v", err)
	}
	execAll(ctx, t, db, `INSERT INTO memories (content, created_at, updated_at) VALUES ('舊記憶', '2026-12-01 10:00:00+08:00', '2026-12-01 10:00:00+08:00')`)

	err := runVersions(ctx, db, io.Discard, versionsThrough(habitTablesVersion))
	first := habitSchema(ctx, t, db)
	againErr := runVersions(ctx, db, io.Discard, versionsThrough(habitTablesVersion))
	second := habitSchema(ctx, t, db)

	indexes := scanTexts(ctx, t, db, `SELECT name FROM sqlite_master WHERE type = 'index' AND sql IS NOT NULL AND tbl_name IN ('inbox_owner_decisions', 'inbox_habit_proposals') ORDER BY name`)
	want := []string{"idx_habit_proposals_msg", "idx_habit_proposals_pending", "idx_habit_proposals_rejected", "idx_inbox_owner_decisions_at"}
	if err != nil || againErr != nil || !slices.Equal(first, second) || !slices.Equal(indexes, want) {
		t.Fatalf("run %v, again %v, indexes %v", err, againErr, indexes)
	}
	assertRows(ctx, t, db, `SELECT count(*) FROM memories WHERE habit_chat_id IS NULL`, "1")
}

// Feature: 習慣學習的資料表
//
//	Scenario: CHECK 與唯一鍵擋下不合格的列；刪掉建議時決定紀錄留著、advice_id 變 NULL
//	  Given 已遷移的資料庫
//	  When 寫入各種不合格與合格的列，再刪掉建議
//	  Then 不合格的全部被拒；合格的寫入
func Test_Migrate_HabitTables_Constraints(t *testing.T) {
	ctx, db := openTemporaryDatabase(t)
	if err := runVersions(ctx, db, io.Discard, versionsThrough(habitTablesVersion)); err != nil {
		t.Fatal(err)
	}
	const at = `'2026-12-08 21:00:00+08:00'`
	const decision = `INSERT INTO inbox_owner_decisions (source_chat_id, action, detail, created_at) VALUES `
	const proposal = `INSERT INTO inbox_habit_proposals (run_date, slot, text, reason, status, decided_at, message_chat_id, message_id, created_at) VALUES `
	bad := map[string]string{
		"unknown action":          decision + `(-100, 'archive', NULL, ` + at + `)`,
		"detail not json":         decision + `(-100, 'memo', 'x', ` + at + `)`,
		"decision utc time":       decision + `(-100, 'memo', NULL, '2026-12-08 13:00:00')`,
		"no source chat":          decision + `(NULL, 'memo', NULL, ` + at + `)`,
		"impossible date":         proposal + `('2026-02-30', 1, 'a', 'r', 'pending', NULL, NULL, NULL, ` + at + `)`,
		"slot 0":                  proposal + `('2026-12-08', 0, 'a', 'r', 'pending', NULL, NULL, NULL, ` + at + `)`,
		"slot 6":                  proposal + `('2026-12-08', 6, 'a', 'r', 'pending', NULL, NULL, NULL, ` + at + `)`,
		"empty text":              proposal + `('2026-12-08', 1, '', 'r', 'pending', NULL, NULL, NULL, ` + at + `)`,
		"long text":               proposal + `('2026-12-08', 1, printf('%.*c', 61, 'a'), 'r', 'pending', NULL, NULL, NULL, ` + at + `)`,
		"long reason":             proposal + `('2026-12-08', 1, 'a', printf('%.*c', 121, 'a'), 'pending', NULL, NULL, NULL, ` + at + `)`,
		"unknown status":          proposal + `('2026-12-08', 1, 'a', 'r', 'done', ` + at + `, NULL, NULL, ` + at + `)`,
		"pending with a decision": proposal + `('2026-12-08', 1, 'a', 'r', 'pending', ` + at + `, NULL, NULL, ` + at + `)`,
		"adopted without a time":  proposal + `('2026-12-08', 1, 'a', 'r', 'adopted', NULL, NULL, NULL, ` + at + `)`,
		"message without chat":    proposal + `('2026-12-08', 1, 'a', 'r', 'pending', NULL, NULL, 5, ` + at + `)`,
	}
	for name, statement := range bad {
		if db.WithContext(ctx).Exec(statement).Error == nil {
			t.Errorf("%s was accepted", name)
		}
	}

	execAll(ctx, t, db,
		`INSERT INTO inbox_advice_batches (id, source_chat_id, input_snapshot, home_chat_id) VALUES (20, -100, 's', 1)`,
		`INSERT INTO inbox_owner_decisions (advice_id, source_chat_id, action, detail, created_at) VALUES (20, -100, 'kind', '{"from":"action","to":"fyi"}', `+at+`)`,
		proposal+`('2026-12-08', 1, 'a', '', 'pending', NULL, 1, 5, `+at+`)`,
		proposal+`('2026-12-08', 2, printf('%.*c', 60, 'a'), 'r', 'rejected', `+at+`, NULL, NULL, `+at+`)`,
		proposal+`('2026-12-08', 3, 'a', 'r', 'expired', NULL, NULL, NULL, `+at+`)`,
	)
	if db.WithContext(ctx).Exec(proposal+`('2026-12-08', 1, 'b', 'r', 'pending', NULL, NULL, NULL, `+at+`)`).Error == nil {
		t.Error("a second proposal in the same slot of a day was accepted")
	}
	execAll(ctx, t, db, `DELETE FROM inbox_advice_batches WHERE id = 20`)
	assertRows(ctx, t, db, `SELECT count(*) FROM inbox_owner_decisions WHERE advice_id IS NULL`, "1")
}
