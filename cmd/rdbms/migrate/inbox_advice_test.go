package migrate

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"telebrain/cmd/rdbms/migrate/files"

	"gorm.io/gorm"
)

const inboxAdviceVersion = 1795352965

func upInboxAdvice(ctx context.Context, db *gorm.DB) error {
	return db.WithContext(ctx).Transaction(func(tx *gorm.DB) error { return (&files.Migrate1795352965{}).Up(tx) })
}

const adviceResult = `{"decision":"suggest","summary":"s","facts":[],"questions":["q"],"next_step":"n","reply_draft":null}`

// rustAdviceRows are the advice tables as the Rust implementation left them: UTC text without an offset, a ready batch without
// a result, a sent one without a message id, dismissed and resolved together, garbage in the optional JSON columns,
// orphan inputs and messages, and a discussion message recorded twice.
func rustAdviceRows(t *testing.T) (context.Context, *gorm.DB) {
	t.Helper()
	ctx, db := migratedBefore(t, inboxAdviceVersion)
	execWithoutForeignKeys(ctx, t, db,
		`INSERT INTO inbox_advice_batches (id, source_chat_id, source_thread_key, input_snapshot, result_json, status, next_attempt_at, home_chat_id, home_thread_id,
			sent_message_id, sent_at, dismissed_at, resolved_at, reeval_watermark, reeval_attempts, proposal_json, todo_ref, created_at, updated_at) VALUES
			(1, -100777, '',   'snap', NULL,                'pending_analysis', '1970-01-01 00:00:00', 1001, NULL, NULL, NULL, NULL, NULL, 500, 0, NULL, NULL, '2026-11-22 03:00:00', '2026-11-22 03:00:00'),
			(2, -100777, '42', 'snap', '`+adviceResult+`', 'ready',           '2026-11-22 03:10:00', 1001, 9,    NULL, NULL, NULL, NULL, 500, 0, NULL, NULL, '2026-11-22 03:05:00', '2026-11-22 03:05:00'),
			(3, -100777, '42', 'snap', NULL,                'ready',            '2026-11-22 03:10:00', 1001, 9,    NULL, NULL, NULL, NULL, 500, 0, NULL, NULL, '2026-11-22 03:06:00', '2026-11-22 03:06:00'),
			(4, -100777, '42', 'snap', '`+adviceResult+`', 'sent',            '2026-11-22 03:10:00', 1001, 9,    900,  '2026-11-22 04:00:00', '2026-11-22 05:00:00', NULL, 510, 0, NULL, ' 7 ', '2026-11-22 03:07:00', '2026-11-22 05:00:00'),
			(5, -100777, '43', 'snap', '`+adviceResult+`', 'sent',            '2026-11-22 03:10:00', 1001, 9,    901,  '2026-11-22 04:01:00', '2026-11-22 05:01:00', '2026-11-22 05:02:00', 511, 0, NULL, NULL, '2026-11-22 03:08:00', '2026-11-22 05:02:00'),
			(6, -100777, '44', 'snap', '`+adviceResult+`', 'sent',            '2026-11-22 03:10:00', 1001, 9,    NULL, NULL, NULL, NULL, 512, 0, NULL, NULL, '2026-11-22 03:09:00', '2026-11-22 03:09:00'),
			(7, 111,     '',   'snap', NULL,                'failed',           'soon',                1001, NULL, NULL, NULL, NULL, NULL, NULL, 0, NULL, NULL, '2026-11-22T03:10:00Z', 'garbled'),
			(8, 111,     '',   'snap', 'not json',          'sent',             '2026-11-22 03:10:00', 1001, NULL, 902,  '2026-11-22T04:02:00+08:00', NULL, NULL, 513, 9, 'not json', '  ', '2026-11-22 03:11:00', '2026-11-22 03:11:00')`,
		`INSERT INTO inbox_advice_inputs (batch_id, source_chat_id, source_thread_key, source_message_id, created_at) VALUES
			(1, -100777, '', 10, '2026-11-22 03:00:00'), (2, -100777, '42', 11, '2026-11-22 03:05:00'), (99, -100777, '', 12, '2026-11-22 03:00:00')`,
		`INSERT INTO inbox_advice_messages (id, advice_id, role, text, via, chat_id, thread_id, telegram_message_id, created_at) VALUES
			(3, 4, 'brain', '第一則', 'telegram', 1001, 9, 7001, '2026-11-22 04:10:00'),
			(5, 4, 'brain', '重複', 'telegram', 1001, 9, 7001, '2026-11-22 04:11:00'),
			(6, 99, 'user', '孤兒', 'console', 1001, NULL, NULL, '2026-11-22 04:12:00'),
			(8, 4, 'user', '主控台', 'console', 1001, NULL, NULL, '2026-11-22 04:13:00')`,
	)
	return ctx, db
}

func adviceSnapshot(ctx context.Context, t *testing.T, db *gorm.DB) []string {
	t.Helper()
	return scanTexts(ctx, t, db, `SELECT id || '|' || status || '|' || ifnull(last_error, '-') || '|' || ifnull(sent_at, '-') || '|' || ifnull(dismissed_at, '-') || '|' || ifnull(resolved_at, '-') || '|' ||
		created_at || '|' || next_attempt_at || '|' || (result_json IS NOT NULL) || '|' || (proposal_json IS NOT NULL) || '|' || ifnull(todo_ref, '-') || '|' || reeval_attempts
		FROM inbox_advice_batches ORDER BY id`)
}

// Feature: 主動建議資料表
//
//	Scenario: Rust 寫的建議資料轉成 Go 的資料表：時間轉 +08:00、無法解析的時間依規則補值、沒有結果的 ready 與沒有訊息 id 的 sent 改為 expired、dismissed 與 resolved 並存時清掉 dismissed、壞 JSON 與空白 todo_ref 清掉、嘗試次數收斂；孤兒 inputs 與 messages 被丟棄、重複的討論訊息只留最小 id、AUTOINCREMENT 高水位保留；重跑結果不變，foreign_key_check 無輸出（go-inbox-advice: Advice tables are migrated from Rust data）
//	  Given 八筆 Rust 格式的建議、三筆 inputs（一筆孤兒）與四筆討論訊息（一筆孤兒、一筆重複）
//	  When 執行 M-B，再執行一次
//	  Then 批次、inputs、messages 如各欄位預期；下一則新訊息的 id 接在原本最大 id 之後；重跑相同
func Test_Migrate_InboxAdvice_ConvertsRustRows(t *testing.T) {
	ctx, db := rustAdviceRows(t)

	err := upInboxAdvice(ctx, db)
	first := adviceSnapshot(ctx, t, db)
	secondErr := upInboxAdvice(ctx, db)
	second := adviceSnapshot(ctx, t, db)

	want := []string{
		"1|pending_analysis|-|-|-|-|2026-11-22 11:00:00+08:00|1970-01-01 08:00:00+08:00|0|0|-|0",
		"2|ready|-|-|-|-|2026-11-22 11:05:00+08:00|2026-11-22 11:10:00+08:00|1|0|-|0",
		"3|expired|migrated: missing or invalid result_json|-|-|-|2026-11-22 11:06:00+08:00|2026-11-22 11:10:00+08:00|0|0|-|0",
		"4|sent|-|2026-11-22 12:00:00+08:00|2026-11-22 13:00:00+08:00|-|2026-11-22 11:07:00+08:00|2026-11-22 11:10:00+08:00|1|0|7|0",
		"5|sent|-|2026-11-22 12:01:00+08:00|-|2026-11-22 13:02:00+08:00|2026-11-22 11:08:00+08:00|2026-11-22 11:10:00+08:00|1|0|-|0",
		"6|expired|migrated: sent without message id or time|-|-|-|2026-11-22 11:09:00+08:00|2026-11-22 11:10:00+08:00|1|0|-|0",
		"7|failed|-|-|-|-|2026-11-22 11:10:00+08:00|1970-01-01 08:00:00+08:00|0|0|-|0",
		"8|sent|-|2026-11-22 04:02:00+08:00|-|-|2026-11-22 11:11:00+08:00|2026-11-22 11:10:00+08:00|0|0|-|3",
	}
	inputs := scanTexts(ctx, t, db, `SELECT batch_id || '|' || source_message_id || '|' || created_at FROM inbox_advice_inputs ORDER BY source_message_id`)
	messages := scanTexts(ctx, t, db, `SELECT id || '|' || advice_id || '|' || text || '|' || created_at FROM inbox_advice_messages ORDER BY id`)
	execAll(ctx, t, db, `INSERT INTO inbox_advice_messages (advice_id, role, text, via, chat_id) VALUES (4, 'user', '新的', 'console', 1001)`)
	nextID := scanTexts(ctx, t, db, `SELECT CAST(max(id) AS TEXT) FROM inbox_advice_messages`)
	violations := scanTexts(ctx, t, db, `SELECT "table" FROM pragma_foreign_key_check`)

	if err != nil || secondErr != nil || !reflect.DeepEqual(first, want) || !reflect.DeepEqual(second, want) {
		t.Fatalf("errors %v %v\nfirst  %q\nsecond %q\nwant   %q", err, secondErr, first, second, want)
	}
	if !reflect.DeepEqual(inputs, []string{"1|10|2026-11-22 11:00:00+08:00", "2|11|2026-11-22 11:05:00+08:00"}) {
		t.Fatalf("inputs %q", inputs)
	}
	if !reflect.DeepEqual(messages, []string{"3|4|第一則|2026-11-22 12:10:00+08:00", "8|4|主控台|2026-11-22 12:13:00+08:00"}) || !reflect.DeepEqual(nextID, []string{"9"}) || len(violations) != 0 {
		t.Fatalf("messages %q, next id %v, violations %v", messages, nextID, violations)
	}
}

// Feature: 主動建議資料表
//
//	Scenario: 前置檢查：批次或 inputs 的 thread key 不是數字、兩筆 sent 認領同一則主場訊息時列出 id 並中止，資料與舊結構不變（go-inbox-advice: Advice tables are migrated from Rust data）
//	  Given 批次 9 的 thread key 為 general；另一份資料有兩筆 sent 同一則主場訊息；另一份 inputs 的 thread key 為 4x
//	  When 執行 M-B
//	  Then 各回傳列出對應 id 的錯誤；批次表沒有被重建（仍是舊結構）
func Test_Migrate_InboxAdvice_StopsOnRowsItCannotRepair(t *testing.T) {
	cases := []struct {
		name    string
		extra   string
		wantIDs string
	}{
		{name: "thread key of a batch", extra: `INSERT INTO inbox_advice_batches (id, source_chat_id, source_thread_key, input_snapshot, home_chat_id) VALUES (9, 1, 'general', 's', 1)`, wantIDs: "9"},
		{name: "thread key of an input", extra: `INSERT INTO inbox_advice_inputs (batch_id, source_chat_id, source_thread_key, source_message_id) VALUES (1, 1, '4x', 1)`, wantIDs: "inbox_advice_inputs.source_thread_key is not a number in row"},
		{name: "one home message claimed twice", extra: `INSERT INTO inbox_advice_batches (id, source_chat_id, source_thread_key, input_snapshot, status, home_chat_id, home_thread_id, sent_message_id, sent_at) VALUES (9, 1, '', 's', 'sent', 1001, 9, 900, '2026-11-22 04:00:00')`, wantIDs: "4, 9"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			ctx, db := rustAdviceRows(t)
			execAll(ctx, t, db, testCase.extra)
			before := scanTexts(ctx, t, db, `SELECT id || '|' || status || '|' || created_at FROM inbox_advice_batches ORDER BY id`)

			err := upInboxAdvice(ctx, db)

			after := scanTexts(ctx, t, db, `SELECT id || '|' || status || '|' || created_at FROM inbox_advice_batches ORDER BY id`)
			migrated := scanTexts(ctx, t, db, `SELECT name FROM sqlite_master WHERE name = 'ux_inbox_advice_delivery'`)
			if err == nil || !strings.Contains(err.Error(), testCase.wantIDs) || !reflect.DeepEqual(before, after) || len(migrated) != 0 {
				t.Fatalf("err = %v, rows unchanged %v, migrated %v", err, reflect.DeepEqual(before, after), migrated)
			}
		})
	}
}

// Feature: 主動建議資料表
//
//	Scenario: 新資料表的約束擋下不合格的列，索引存在（go-inbox-advice: Advice tables are migrated from Rust data）
//	  Given 已遷移的資料表
//	  When 寫入 ready 沒有結果、sent 沒有訊息 id、dismissed 與 resolved 並存、非 +08:00 時間、重複的 sent 主場訊息、重複的討論訊息、非法狀態
//	  Then 全部被拒；四個局部／唯一索引與討論索引存在
func Test_Migrate_InboxAdvice_ConstraintsAndIndexes(t *testing.T) {
	ctx, db := rustAdviceRows(t)
	if err := upInboxAdvice(ctx, db); err != nil {
		t.Fatal(err)
	}
	const head = `INSERT INTO inbox_advice_batches (source_chat_id, input_snapshot, home_chat_id, status`
	bad := []string{
		head + `) VALUES (1, 's', 1, 'ready')`,
		head + `, sent_at) VALUES (1, 's', 1, 'sent', '2026-11-22 12:00:00+08:00')`,
		head + `, dismissed_at, resolved_at) VALUES (1, 's', 1, 'sent', '2026-11-22 12:00:00+08:00', '2026-11-22 12:00:00+08:00')`,
		head + `, created_at) VALUES (1, 's', 1, 'ignored', '2026-11-22 04:00:00')`,
		head + `, sent_message_id, sent_at, home_thread_id) VALUES (1, 's', 1001, 'sent', 900, '2026-11-22 12:00:00+08:00', 9)`,
		head + `) VALUES (1, 's', 1, 'weird')`,
		`INSERT INTO inbox_advice_messages (advice_id, role, text, via, chat_id, telegram_message_id) VALUES (4, 'user', 'x', 'telegram', 1001, 7001)`,
		`INSERT INTO inbox_advice_inputs (batch_id, source_chat_id, source_thread_key, source_message_id) VALUES (1, 1, 'abc', 1)`,
	}
	for _, statement := range bad {
		if err := db.WithContext(ctx).Exec(statement).Error; err == nil {
			t.Errorf("accepted %.90s", statement)
		}
	}

	indexes := scanTexts(ctx, t, db, `SELECT name FROM sqlite_master WHERE type = 'index' AND sql IS NOT NULL AND name LIKE '%inbox_advice%' ORDER BY name`)
	want := []string{"idx_inbox_advice_due", "idx_inbox_advice_inputs_batch", "idx_inbox_advice_messages_thread", "idx_inbox_advice_open", "ux_inbox_advice_delivery", "ux_inbox_advice_messages_tg"}
	if !reflect.DeepEqual(indexes, want) {
		t.Fatalf("indexes %v", indexes)
	}
}
