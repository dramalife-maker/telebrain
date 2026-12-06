package migrate

import (
	"context"
	"io"
	"reflect"
	"slices"
	"strings"
	"testing"

	"gorm.io/gorm"
)

// adviceOutboundVersion is the migration that creates the inbox_advice_outbound table.
const adviceOutboundVersion = 1796520000

const outboundHead = `INSERT INTO inbox_advice_outbound (advice_id, origin, origin_kind, text, chat_id, status, created_at`

func outboundSchema(ctx context.Context, t *testing.T, db *gorm.DB) []string {
	t.Helper()
	return scanTexts(ctx, t, db, `SELECT sql FROM sqlite_master WHERE tbl_name = 'inbox_advice_outbound' AND sql IS NOT NULL ORDER BY name`)
}

// Feature: 建議代發紀錄表
//
//	Scenario: 建立表與四個索引，重跑沒有變化
//	  Given 前一版的資料庫
//	  When 遷移兩次
//	  Then 表與四個索引存在，第二次沒有改結構
//
// spectra-scenario: advice-send / Reply draft is sent as a reply
func Test_Migrate_AdviceOutbound_CreatesTableAndIndexesOnce(t *testing.T) {
	ctx, db := openTemporaryDatabase(t)
	if err := runVersions(ctx, db, io.Discard, versionsThrough(adviceOutboundVersion-1)); err != nil {
		t.Fatalf("migrate to the former version: %v", err)
	}

	err := runVersions(ctx, db, io.Discard, versionsThrough(adviceOutboundVersion))
	first := outboundSchema(ctx, t, db)
	againErr := runVersions(ctx, db, io.Discard, versionsThrough(adviceOutboundVersion))
	second := outboundSchema(ctx, t, db)

	indexes := scanTexts(ctx, t, db, `SELECT name FROM sqlite_master WHERE type = 'index' AND sql IS NOT NULL AND tbl_name = 'inbox_advice_outbound' ORDER BY name`)
	wantIndexes := []string{"idx_inbox_advice_outbound_advice", "idx_inbox_advice_outbound_chat", "idx_inbox_advice_outbound_idem", "idx_inbox_advice_outbound_rate"}
	if err != nil || againErr != nil || !slices.Equal(first, second) || len(first) != 5 || !reflect.DeepEqual(indexes, wantIndexes) {
		t.Fatalf("run %v, again %v, indexes %v, schema %d statements", err, againErr, indexes, len(first))
	}
}

// Feature: 建議代發紀錄表
//
//	Scenario: CHECK 擋下非法的 origin、origin_kind、status、空或超長的內容、非 +08:00 的時間與沒有訊息 id 的 sent；idempotency key 唯一但可為空
//	  Given 已遷移的資料庫與一筆建議
//	  When 寫入各種不合格與合格的列
//	  Then 不合格的全部被拒；合格的可寫入；兩筆沒有 key 的列並存、同 key 的第二筆被拒
func Test_Migrate_AdviceOutbound_Constraints(t *testing.T) {
	ctx, db := openTemporaryDatabase(t)
	if err := runVersions(ctx, db, io.Discard, versionsThrough(adviceOutboundVersion)); err != nil {
		t.Fatal(err)
	}
	execAll(ctx, t, db, `INSERT INTO inbox_advice_batches (id, source_chat_id, input_snapshot, home_chat_id) VALUES (1, 1, 's', 1)`)
	const at = `'2026-12-06 23:00:00+08:00'`
	const tail = `) VALUES (1, 'manual', 'draft', 'hi', 5, `
	bad := map[string]string{
		"origin":                outboundHead + `) VALUES (1, 'robot', 'draft', 'hi', 5, 'sent', ` + at + `)`,
		"origin kind":           outboundHead + `) VALUES (1, 'manual', 'other', 'hi', 5, 'failed', ` + at + `)`,
		"status":                outboundHead + tail + `'queued', ` + at + `)`,
		"empty text":            outboundHead + `) VALUES (1, 'manual', 'draft', '', 5, 'failed', ` + at + `)`,
		"text over 4096":        outboundHead + `) VALUES (1, 'manual', 'draft', '` + strings.Repeat("字", 4097) + `', 5, 'failed', ` + at + `)`,
		"utc time":              outboundHead + tail + `'failed', '2026-12-06 15:00:00')`,
		"time with z":           outboundHead + tail + `'failed', '2026-12-06T15:00:00Z')`,
		"sent without id":       outboundHead + tail + `'sent', ` + at + `)`,
		"missing time":          `INSERT INTO inbox_advice_outbound (advice_id, origin, origin_kind, text, chat_id, status) VALUES (1, 'manual', 'draft', 'hi', 5, 'failed')`,
		"advice that is absent": outboundHead + `) VALUES (999, 'manual', 'draft', 'hi', 5, 'failed', ` + at + `)`,
	}
	for name, statement := range bad {
		if db.WithContext(ctx).Exec(statement).Error == nil {
			t.Errorf("%s was accepted", name)
		}
	}

	execAll(ctx, t, db,
		outboundHead+`, telegram_message_id) VALUES (1, 'manual', 'draft', 'hi', 5, 'sent', `+at+`, 77)`,
		outboundHead+`) VALUES (1, 'auto', 'question', 'q', 5, 'rejected', `+at+`)`,
		outboundHead+`) VALUES (1, 'manual', 'question', 'x', 5, 'pending', `+at+`)`,
		outboundHead+`, idempotency_key) VALUES (1, 'manual', 'draft', 'a', 5, 'pending', `+at+`, 'k1')`,
		outboundHead+`) VALUES (1, 'manual', 'draft', '`+strings.Repeat("字", 4096)+`', 5, 'failed', `+at+`)`,
	)
	if db.WithContext(ctx).Exec(outboundHead+`, idempotency_key) VALUES (1, 'manual', 'draft', 'b', 5, 'pending', `+at+`, 'k1')`).Error == nil {
		t.Error("a repeated idempotency key was accepted")
	}
	assertRows(ctx, t, db, `SELECT CAST(count(*) AS TEXT) FROM inbox_advice_outbound`, "5")
}

// Feature: 建議代發紀錄表
//
//	Scenario: 建議被刪除後發送紀錄保留，advice_id 變 NULL
//	  Given 一筆建議與兩筆它的發送紀錄
//	  When 刪除建議
//	  Then 兩筆紀錄仍在且 advice_id 為 NULL，foreign_key_check 無輸出
func Test_Migrate_AdviceOutbound_KeepsRowsWhenAdviceIsDeleted(t *testing.T) {
	ctx, db := openTemporaryDatabase(t)
	if err := runVersions(ctx, db, io.Discard, versionsThrough(adviceOutboundVersion)); err != nil {
		t.Fatal(err)
	}
	const at = `'2026-12-06 23:00:00+08:00'`
	execAll(ctx, t, db,
		`INSERT INTO inbox_advice_batches (id, source_chat_id, input_snapshot, home_chat_id) VALUES (1, 1, 's', 1)`,
		outboundHead+`, telegram_message_id) VALUES (1, 'manual', 'draft', 'one', 5, 'sent', `+at+`, 70)`,
		outboundHead+`) VALUES (1, 'manual', 'question', 'two', 5, 'failed', `+at+`)`,
	)

	execAll(ctx, t, db, `DELETE FROM inbox_advice_batches WHERE id = 1`)

	assertRows(ctx, t, db, `SELECT text || '|' || ifnull(advice_id, 'null') FROM inbox_advice_outbound ORDER BY id`, "one|null", "two|null")
	if violations := scanTexts(ctx, t, db, `SELECT "table" FROM pragma_foreign_key_check`); len(violations) != 0 {
		t.Fatalf("violations %v", violations)
	}
}
