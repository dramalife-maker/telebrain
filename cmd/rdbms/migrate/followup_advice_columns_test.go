package migrate

import (
	"io"
	"testing"
)

// followupAdviceVersion is the migration that adds followups.advice_id.
const followupAdviceVersion = 1796900000

// Feature: followup 的來源建議
//
//	Scenario: followups 加可為空的 advice_id，舊列為 NULL，重跑沒有變化，建議刪除後變回 NULL（async-mcp-followup: Followups created in an advice discussion report back to that discussion）
//	  Given 前一版資料庫有一筆建議與一筆 followup
//	  When 遷移兩次，把 followup 連到建議後刪除建議
//	  Then 舊列的 advice_id 為 NULL；欄位只有一個；刪除建議後 advice_id 為 NULL、followup 仍在
//
// spectra-scenario: async-mcp-followup / Advice deleted before completion
func Test_Migrate_FollowupAdviceColumn_FollowsTheAdvice(t *testing.T) {
	ctx, db := openTemporaryDatabase(t)
	if err := runVersions(ctx, db, io.Discard, versionsThrough(followupAdviceVersion-1)); err != nil {
		t.Fatalf("migrate to the former version: %v", err)
	}
	execAll(ctx, t, db,
		`INSERT INTO inbox_advice_batches (id, source_chat_id, input_snapshot, home_chat_id) VALUES (1, -100, 's', 1)`,
		`INSERT INTO followups (id, title, prompt, chat_id, agent_type, next_run, interval_seconds, status) VALUES (1, 't', 'p', 1, 'a', '2026-12-10 10:00:00+08:00', 300, 'active')`,
	)

	err := runVersions(ctx, db, io.Discard, versionsThrough(followupAdviceVersion))
	againErr := runVersions(ctx, db, io.Discard, versionsThrough(followupAdviceVersion))

	if err != nil || againErr != nil {
		t.Fatalf("run %v, again %v", err, againErr)
	}
	assertRows(ctx, t, db, `SELECT count(*) FROM pragma_table_info('followups') WHERE name = 'advice_id'`, "1")
	assertRows(ctx, t, db, `SELECT count(*) FROM followups WHERE advice_id IS NULL`, "1")
	if db.WithContext(ctx).Exec(`UPDATE followups SET advice_id = 99`).Error == nil {
		t.Error("an advice that does not exist was accepted")
	}
	execAll(ctx, t, db, `UPDATE followups SET advice_id = 1`, `DELETE FROM inbox_advice_batches WHERE id = 1`)
	assertRows(ctx, t, db, `SELECT count(*) FROM followups WHERE id = 1 AND advice_id IS NULL`, "1")
}
