package migrate

import (
	"context"
	"io"
	"slices"
	"testing"

	"gorm.io/gorm"
)

// adviceResolvedByVersion is the migration that records what resolved an advice.
const adviceResolvedByVersion = 1796450000

func resolvedByRows(ctx context.Context, t *testing.T, db *gorm.DB) []string {
	t.Helper()
	return scanTexts(ctx, t, db, `SELECT id || '|' || ifnull(resolved_at, '-') || '|' || ifnull(resolved_by, '-') || '|' || updated_at FROM inbox_advice_batches ORDER BY id`)
}

// Feature: 建議的解決來源
//
//	Scenario: 加 resolved_by 欄位，已解決的列回填 reeval，其他值被拒，重跑沒有變化（inbox-http-api: Advice delivery and dismissal times）
//	  Given 前一版資料庫有一筆開啟中與一筆已解決的建議
//	  When 遷移兩次，再寫入不認得的解決來源
//	  Then 已解決的是 reeval、開啟中的是空值、updated_at 不變；第二次沒有改任何列；不認得的值被拒
func Test_Migrate_AdviceResolvedBy_AddsTheColumnAndBackfillsOnce(t *testing.T) {
	ctx, db := openTemporaryDatabase(t)
	if err := runVersions(ctx, db, io.Discard, versionsThrough(adviceResolvedByVersion-1)); err != nil {
		t.Fatalf("migrate to the former version: %v", err)
	}
	execAll(ctx, t, db,
		`INSERT INTO inbox_advice_batches (id, source_chat_id, source_thread_key, status, home_chat_id, input_snapshot, sent_at, sent_message_id, resolved_at, created_at, updated_at) VALUES
			(1, 10, '', 'sent', 1, 'x', '2026-12-03 09:00:00+08:00', 900, NULL, '2026-12-03 09:00:00+08:00', '2026-12-03 09:00:00+08:00'),
			(2, 10, '', 'sent', 1, 'x', '2026-12-03 09:00:00+08:00', 901, '2026-12-04 09:00:00+08:00', '2026-12-03 09:00:00+08:00', '2026-12-04 09:00:00+08:00')`)
	want := []string{"1|-|-|2026-12-03 09:00:00+08:00", "2|2026-12-04 09:00:00+08:00|reeval|2026-12-04 09:00:00+08:00"}

	err := runVersions(ctx, db, io.Discard, versionsThrough(adviceResolvedByVersion))
	first := resolvedByRows(ctx, t, db)
	againErr := runVersions(ctx, db, io.Discard, versionsThrough(adviceResolvedByVersion))
	second := resolvedByRows(ctx, t, db)
	refused := db.WithContext(ctx).Exec(`UPDATE inbox_advice_batches SET resolved_by = 'someone' WHERE id = 1`).Error

	if err != nil || againErr != nil || !slices.Equal(first, want) || !slices.Equal(second, want) || refused == nil {
		t.Fatalf("run %v, again %v, rows %v then %v, refused %v", err, againErr, first, second, refused)
	}
}
