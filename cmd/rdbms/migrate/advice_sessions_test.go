package migrate

import (
	"context"
	"io"
	"slices"
	"testing"

	"telebrain/cmd/rdbms/migrate/files"

	"gorm.io/gorm"
)

const adviceSessionsVersion = 1796259000

func upAdviceSessions(ctx context.Context, db *gorm.DB) error {
	return db.WithContext(ctx).Transaction(func(tx *gorm.DB) error { return (&files.Migrate1796259000{}).Up(tx) })
}

const seedAdviceBatch = `INSERT INTO inbox_advice_batches (id, source_chat_id, source_thread_key, status, home_chat_id, input_snapshot, sent_at, sent_message_id, created_at, updated_at)
	VALUES (1, 10, '', 'sent', 1, 'x', '2026-12-03 09:00:00+08:00', 900, '2026-12-03 09:00:00+08:00', '2026-12-03 09:00:00+08:00')`

// Feature: 建議的大腦 session 紀錄資料表
//
//	Scenario: 全新資料庫建好表，外鍵為 ON DELETE CASCADE，重跑遷移沒有錯誤
func Test_Migrate_AdviceSessions_CreatesTheTableAndRunsAgainWithoutError(t *testing.T) {
	ctx, db := openTemporaryDatabase(t)

	err := Run(ctx, db, io.Discard)
	againErr := upAdviceSessions(ctx, db)

	keys := scanTexts(ctx, t, db, `SELECT "table" || '>' || "from" || '>' || on_delete FROM pragma_foreign_key_list('inbox_advice_sessions')`)
	if err != nil || againErr != nil || !slices.Equal(keys, []string{"inbox_advice_batches>advice_id>CASCADE"}) {
		t.Fatalf("run %v, again %v, keys %v", err, againErr, keys)
	}
}

// Feature: 建議的大腦 session 紀錄資料表
//
//	Scenario: 空白 agent 或 session id、不存在的建議、重複的建議都被拒絕
func Test_Migrate_AdviceSessions_RefusesRowsThatBreakTheConstraints(t *testing.T) {
	ctx, db := openTemporaryDatabase(t)
	if err := Run(ctx, db, io.Discard); err != nil {
		t.Fatal(err)
	}
	exec := func(statement string, arguments ...any) error {
		return db.WithContext(ctx).Exec(statement, arguments...).Error
	}
	if err := exec(seedAdviceBatch); err != nil {
		t.Fatal(err)
	}
	insert := `INSERT INTO inbox_advice_sessions (advice_id, agent, acp_session_id) VALUES (?, ?, ?)`

	refused := map[string]error{
		"blank agent":      exec(insert, 1, "  ", "s"),
		"empty session id": exec(insert, 1, "claude-code", ""),
		"unknown advice":   exec(insert, 99, "claude-code", "s"),
	}
	if err := exec(insert, 1, "claude-code", "s-1"); err != nil {
		t.Fatal(err)
	}
	refused["duplicate advice"] = exec(insert, 1, "claude-code", "s-2")

	for name, err := range refused {
		if err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

// Feature: 建議的大腦 session 紀錄資料表
//
//	Scenario: upsert 兩次只留一列且為新值，刪除批次連帶刪除紀錄
func Test_Migrate_AdviceSessions_UpsertKeepsOneRowAndDeletingTheBatchDeletesIt(t *testing.T) {
	ctx, db := migratedBefore(t, adviceSessionsVersion)
	if err := upAdviceSessions(ctx, db); err != nil {
		t.Fatal(err)
	}
	execAll(ctx, t, db, seedAdviceBatch)
	upsert := `INSERT INTO inbox_advice_sessions (advice_id, agent, acp_session_id, updated_at) VALUES (1, ?, ?, datetime('now'))
		ON CONFLICT (advice_id) DO UPDATE SET agent = excluded.agent, acp_session_id = excluded.acp_session_id, updated_at = excluded.updated_at`
	for _, values := range [][]any{{"claude-code", "s-1"}, {"codex", "s-2"}} {
		if err := db.WithContext(ctx).Exec(upsert, values...).Error; err != nil {
			t.Fatal(err)
		}
	}

	rows := scanTexts(ctx, t, db, `SELECT advice_id || '|' || agent || '|' || acp_session_id FROM inbox_advice_sessions`)
	execAll(ctx, t, db, `DELETE FROM inbox_advice_batches WHERE id = 1`)
	left := scanTexts(ctx, t, db, `SELECT advice_id FROM inbox_advice_sessions`)

	if !slices.Equal(rows, []string{"1|codex|s-2"}) || len(left) != 0 {
		t.Fatalf("rows %v, left after delete %v", rows, left)
	}
}
