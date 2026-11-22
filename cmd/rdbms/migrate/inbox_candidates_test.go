package migrate

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"telebrain/cmd/rdbms/migrate/files"

	"gorm.io/gorm"
)

const inboxCandidatesVersion = 1795328502

func upInboxCandidates(ctx context.Context, db *gorm.DB) error {
	return db.WithContext(ctx).Transaction(func(tx *gorm.DB) error { return (&files.Migrate1795328502{}).Up(tx) })
}

// rustCandidateRows are candidates as the Rust implementation wrote them: UTC text without an offset, RFC 3339 dates,
// a text longer than 500 characters, a captured row without a todo reference and an empty-string thread key.
func rustCandidateRows(t *testing.T) (context.Context, *gorm.DB) {
	t.Helper()
	ctx, db := migratedBefore(t, inboxCandidatesVersion)
	long := strings.Repeat("字", 600)
	execAll(ctx, t, db,
		`INSERT INTO inbox_candidates (id, chat_id, thread_key, message_id, label, chat_title, thread_title, message_date, text, status, todo_ref, created_at, updated_at) VALUES
			(1, -100777, '', 10, '[工作群] 同事: 安排', '工作群', NULL, '2026-11-22T03:00:00+08:00', '請安排簡報', 'pending', NULL, '2026-11-22 01:00:00', '2026-11-22 01:00:00'),
			(2, -100777, '42', 11, '[工作群] 同事: 合約', '  ', '議題', '2026-11-21T20:00:00Z', '`+long+`', 'captured', NULL, '2026-11-20 10:30:00', '2026-11-21 12:00:00'),
			(3, 111, '', 12, '[小美] 小美: 午餐', NULL, NULL, NULL, '午餐？', 'captured', ' #42 ', '2026-11-19 00:00:00', 'garbled'),
			(4, 111, '', 13, '[小美] 小美: 略過', NULL, NULL, '2026-11-22 03:00:00', 'x', 'dismissed', 'stale-ref', '2026-11-18 00:00:00', '2026-11-18 01:00:00')`,
	)
	return ctx, db
}

func candidateSnapshot(ctx context.Context, t *testing.T, db *gorm.DB) []string {
	t.Helper()
	return scanTexts(ctx, t, db, `SELECT id || '|' || chat_id || '|' || thread_key || '|' || message_id || '|' || ifnull(chat_title, 'null') || '|' || ifnull(thread_title, 'null') || '|' ||
		ifnull(message_date, 'null') || '|' || length(text) || '|' || status || '|' || ifnull(todo_ref, 'null') || '|' || ifnull(claimed_at, 'null') || '|' || created_at || '|' ||
		CASE WHEN id = 3 THEN 'now' ELSE updated_at END FROM inbox_candidates ORDER BY id`)
}

// Feature: 收件匣候選資料表
//
//	Scenario: Rust 寫的候選列轉成 Go 的資料表：時間轉 +08:00、text 截成 500 字、captured 無 todo_ref 保留、空白標題變 NULL、非 captured 的 todo_ref 清掉，重跑結果不變，foreign_key_check 無輸出（go-inbox-candidates: Candidate tables are migrated from Rust data）
//	  Given 四筆 Rust 格式候選（UTC 無時區、RFC3339 帶 +08:00 與 Z、超長 text、captured 無 todo_ref、updated_at 壞掉）
//	  When 執行 M-A，再執行一次
//	  Then 時間欄位為 +08:00（RFC3339 的 Z 與 +08:00 都換算成同一時刻）；第 2 筆 text 為 500 字；第 3 筆 todo_ref 去空白、updated_at 壞掉者改為遷移當下（以 now 表示）；第 4 筆 dismissed 的 todo_ref 清成 NULL；claimed_at 全為 NULL；重跑結果相同
func Test_Migrate_InboxCandidates_ConvertsRustRows(t *testing.T) {
	ctx, db := rustCandidateRows(t)

	err := upInboxCandidates(ctx, db)
	first := candidateSnapshot(ctx, t, db)
	secondErr := upInboxCandidates(ctx, db)
	second := candidateSnapshot(ctx, t, db)

	want := []string{
		"1|-100777||10|工作群|null|2026-11-22 03:00:00+08:00|5|pending|null|null|2026-11-22 09:00:00+08:00|2026-11-22 09:00:00+08:00",
		"2|-100777|42|11|null|議題|2026-11-22 04:00:00+08:00|500|captured|null|null|2026-11-20 18:30:00+08:00|2026-11-21 20:00:00+08:00",
		"3|111||12|null|null|null|3|captured|#42|null|2026-11-19 08:00:00+08:00|now",
		"4|111||13|null|null|2026-11-22 11:00:00+08:00|1|dismissed|null|null|2026-11-18 08:00:00+08:00|2026-11-18 09:00:00+08:00",
	}
	violations := scanTexts(ctx, t, db, `SELECT "table" FROM pragma_foreign_key_check`)
	digestRows := scanTexts(ctx, t, db, `SELECT CAST(COUNT(*) AS TEXT) FROM inbox_digest_state`)
	if err != nil || secondErr != nil || !reflect.DeepEqual(first, want) || !reflect.DeepEqual(second, want) || len(violations) != 0 || digestRows[0] != "0" {
		t.Fatalf("errors %v %v, violations %v, digest rows %v\nfirst  %q\nsecond %q\nwant   %q", err, secondErr, violations, digestRows, first, second, want)
	}
}

// Feature: 收件匣候選資料表
//
//	Scenario: 前置檢查：thread_key 不是數字時列出 id 並中止，資料不變（go-inbox-candidates: Candidate tables are migrated from Rust data）
//	  Given 第 5、6 筆候選的 thread_key 為 'general' 與 '4x'
//	  When 執行 M-A
//	  Then 回傳的錯誤列出 5 與 6；inbox_candidates 沒有改動、沒有 inbox_digest_state
func Test_Migrate_InboxCandidates_StopsOnNonNumericThreadKeys(t *testing.T) {
	ctx, db := rustCandidateRows(t)
	execAll(ctx, t, db, `INSERT INTO inbox_candidates (id, chat_id, thread_key, message_id, label, text) VALUES (5, 1, 'general', 1, 'a', 'a'), (6, 1, '4x', 2, 'b', 'b')`)
	before := scanTexts(ctx, t, db, `SELECT id || '|' || thread_key || '|' || created_at FROM inbox_candidates ORDER BY id`)

	err := upInboxCandidates(ctx, db)

	after := scanTexts(ctx, t, db, `SELECT id || '|' || thread_key || '|' || created_at FROM inbox_candidates ORDER BY id`)
	if err == nil || !strings.Contains(err.Error(), "5, 6") || !reflect.DeepEqual(before, after) || hasTable(ctx, t, db, "inbox_digest_state") {
		t.Fatalf("err = %v, rows changed %v, digest table %v", err, !reflect.DeepEqual(before, after), hasTable(ctx, t, db, "inbox_digest_state"))
	}
}

// Feature: 收件匣候選資料表
//
//	Scenario: 新資料表的約束擋下不合格的列，索引存在，AUTOINCREMENT 高水位保留（go-inbox-candidates: Candidate tables are migrated from Rust data）
//	  Given 已遷移的資料表
//	  When 寫入非數字 thread_key、超過 500 字的 text、無 captured 的 todo_ref、pending 以外的 claimed_at、非 +08:00 的時間、重複來源鍵、第二列 inbox_digest_state
//	  Then 全部被拒；新增一筆正常候選的 id 接在原本最大 id 之後；兩個局部索引存在
func Test_Migrate_InboxCandidates_ConstraintsAndIndexes(t *testing.T) {
	ctx, db := rustCandidateRows(t)
	if err := upInboxCandidates(ctx, db); err != nil {
		t.Fatal(err)
	}
	bad := []string{
		`INSERT INTO inbox_candidates (chat_id, thread_key, message_id, label) VALUES (9, 'x', 1, 'l')`,
		`INSERT INTO inbox_candidates (chat_id, message_id, label, text) VALUES (9, 1, 'l', '` + strings.Repeat("a", 501) + `')`,
		`INSERT INTO inbox_candidates (chat_id, message_id, label, status, todo_ref) VALUES (9, 2, 'l', 'pending', 'ref')`,
		`INSERT INTO inbox_candidates (chat_id, message_id, label, status, claimed_at) VALUES (9, 3, 'l', 'captured', '2026-11-22 09:00:00+08:00')`,
		`INSERT INTO inbox_candidates (chat_id, message_id, label, claimed_at) VALUES (9, 4, 'l', '2026-11-22 01:00:00')`,
		`INSERT INTO inbox_candidates (chat_id, message_id, label, message_date) VALUES (9, 5, 'l', '2026-11-22T03:00:00+08:00')`,
		`INSERT INTO inbox_candidates (chat_id, thread_key, message_id, label) VALUES (-100777, '', 10, 'dup')`,
		`INSERT INTO inbox_digest_state (id, last_end) VALUES (2, NULL)`,
		`INSERT INTO inbox_digest_state (id, last_end) VALUES (1, '2026-11-22 01:00:00')`,
	}
	for _, statement := range bad {
		if err := db.WithContext(ctx).Exec(statement).Error; err == nil {
			t.Errorf("accepted %.80s", statement)
		}
	}

	execAll(ctx, t, db, `INSERT INTO inbox_candidates (chat_id, message_id, label) VALUES (9, 99, 'ok')`)

	next := scanTexts(ctx, t, db, `SELECT CAST(id AS TEXT) FROM inbox_candidates WHERE message_id = 99`)
	indexes := scanTexts(ctx, t, db, `SELECT name FROM sqlite_master WHERE type = 'index' AND tbl_name = 'inbox_candidates' AND name LIKE 'idx_%' ORDER BY name`)
	if !reflect.DeepEqual(next, []string{"5"}) || !reflect.DeepEqual(indexes, []string{"idx_inbox_candidates_pending", "idx_inbox_candidates_processed"}) {
		t.Fatalf("next id %v, indexes %v", next, indexes)
	}
}
