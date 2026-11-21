package migrate

import (
	"context"
	"io"
	"reflect"
	"strings"
	"testing"

	"telebrain/cmd/rdbms/migrate/files"

	"gorm.io/gorm"
)

// migratedBeforeScheduleTables applies every migration except the schedule tables one, so rows can be written
// the way the Rust implementation wrote them.
func migratedBeforeScheduleTables(t *testing.T) (context.Context, *gorm.DB) {
	t.Helper()
	ctx, db := openTemporaryDatabase(t)
	if err := runVersions(ctx, db, io.Discard, versions[:len(versions)-1]); err != nil {
		t.Fatal(err)
	}
	return ctx, db
}

// execWithoutForeignKeys runs statements on one connection with foreign key enforcement off, the way rows that
// name a deleted project came to exist.
func execWithoutForeignKeys(ctx context.Context, t *testing.T, db *gorm.DB, statements ...string) {
	t.Helper()
	err := db.WithContext(ctx).Connection(func(connection *gorm.DB) error {
		if err := connection.Exec("PRAGMA foreign_keys = OFF").Error; err != nil {
			return err
		}
		defer connection.Exec("PRAGMA foreign_keys = ON")
		for _, statement := range statements {
			if err := connection.Exec(statement).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func upScheduleTables(ctx context.Context, db *gorm.DB) error {
	return db.WithContext(ctx).Transaction(func(tx *gorm.DB) error { return (&files.Migrate1795285444{}).Up(tx) })
}

func scanTexts(ctx context.Context, t *testing.T, db *gorm.DB, query string) []string {
	t.Helper()
	var values []string
	if err := db.WithContext(ctx).Raw(query).Scan(&values).Error; err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	return values
}

const rustScheduleRows = `INSERT INTO schedules (id, title, kind, prompt, cron, is_recurring, next_run, status, chat_id, message_thread_id, sphere, project_id, agent_type, agent_model, template_id, paused_at, last_run_at, last_result, last_error, created_at) VALUES
	(1, '喝水', 'static', '記得喝水', '0 9 * * *', 1, '2026-08-02 01:00:00', 'active', '1001', NULL, 'personal', 1, NULL, NULL, NULL, NULL, NULL, NULL, NULL, '2026-08-01 00:00:00'),
	(2, '晨會', 'agent', '整理待辦', '2026-08-03 09:00', 0, '2026-08-03 01:00:00', 'active', '-1002346896729', '1348', 'work', 99, 'fake', 'opus', NULL, '2026-08-01 03:00:00', '2026-08-01 02:00:00', 'failed', 'boom', '2026-08-01 12:30:00+08:00'),
	(3, '完成', 'static', 'x', '0 1 * * *', 1, NULL, 'done', '1001', '', 'personal', NULL, NULL, NULL, 5, NULL, NULL, NULL, NULL, '2026-07-01 00:00:00')`

// Feature: 排程資料表重建
//
//	Scenario: Rust 寫的排程列保留，TEXT 識別欄位變整數、UTC 時間轉成 +08:00、孤兒專案變 NULL、template_id 移除（go-schedules: Rust schedule rows survive the rebuild）
//	  Given 三筆 Rust 格式的排程（UTC 無時區、TEXT chat_id、一筆指向不存在的專案 99、一筆有 template_id）與存在的專案 1
//	  When 執行排程資料表遷移，再執行一次
//	  Then 三筆都保留；chat_id 與 message_thread_id 是整數（空字串的 thread 變 NULL）；next_run、paused_at、last_run_at 轉成 +08:00，已帶 +08:00 的 created_at 不變；孤兒專案變 NULL；沒有 template_id 欄位；第二次執行不改任何值；foreign_key_check 無輸出
func Test_Migrate_RebuildsScheduleTables_ConvertsRustRows(t *testing.T) {
	ctx, db := migratedBeforeScheduleTables(t)
	execAll(ctx, t, db, `DELETE FROM projects`, `INSERT INTO projects (id, name, path) VALUES (1, 'alpha', '/a')`)
	execWithoutForeignKeys(ctx, t, db, rustScheduleRows)
	read := func() []string {
		return scanTexts(ctx, t, db, `SELECT id || '|' || typeof(chat_id) || chat_id || '|' || ifnull(message_thread_id, 'null') || '|' || ifnull(next_run, 'null') || '|' || ifnull(paused_at, 'null') ||
			'|' || ifnull(last_run_at, 'null') || '|' || created_at || '|' || ifnull(project_id, 'null') || '|' || status FROM schedules ORDER BY id`)
	}

	err := upScheduleTables(ctx, db)
	first := read()
	secondErr := upScheduleTables(ctx, db)
	second := read()

	want := []string{
		"1|integer1001|null|2026-08-02 09:00:00+08:00|null|null|2026-08-01 08:00:00+08:00|1|active",
		"2|integer-1002346896729|1348|2026-08-03 09:00:00+08:00|2026-08-01 11:00:00+08:00|2026-08-01 10:00:00+08:00|2026-08-01 12:30:00+08:00|null|active",
		"3|integer1001|null|null|null|null|2026-07-01 08:00:00+08:00|null|done",
	}
	columns := scanTexts(ctx, t, db, `SELECT name FROM pragma_table_info('schedules')`)
	violations := scanTexts(ctx, t, db, `SELECT "table" FROM pragma_foreign_key_check`)
	if err != nil || secondErr != nil || !reflect.DeepEqual(first, want) || !reflect.DeepEqual(second, want) {
		t.Fatalf("errors %v %v\nfirst  %q\nsecond %q\nwant   %q", err, secondErr, first, second, want)
	}
	for _, column := range columns {
		if column == "template_id" {
			t.Fatalf("template_id still exists: %v", columns)
		}
	}
	if len(violations) != 0 {
		t.Fatalf("violations = %v", violations)
	}
}

// Feature: 排程資料表重建
//
//	Scenario: 重建後的表用 AUTOINCREMENT 與 CHECK 鎖住格式（go-schedules: Schedule tables are rebuilt safely）
//	  Given 已重建的 schedules，最大 id 3
//	  When 新增一筆合法排程，再分別新增壞的 kind、壞的 sphere、壞的 is_recurring、沒有 +08:00 的 next_run、壞的 last_result
//	  Then 合法的得到 id 4；其餘都被 CHECK 拒絕
func Test_Migrate_RebuiltSchedules_RejectInvalidValues(t *testing.T) {
	ctx, db := migratedBeforeScheduleTables(t)
	execAll(ctx, t, db, `DELETE FROM projects`, `INSERT INTO projects (id, name, path) VALUES (1, 'alpha', '/a')`)
	execWithoutForeignKeys(ctx, t, db, rustScheduleRows)
	if err := upScheduleTables(ctx, db); err != nil {
		t.Fatal(err)
	}
	insert := func(overrides string) error {
		return db.WithContext(ctx).Exec(`INSERT INTO schedules (title, kind, prompt, cron, is_recurring, sphere, chat_id` + overrides).Error
	}
	valid := `) VALUES ('t', 'static', 'p', '0 9 * * *', 1, 'personal', 1001)`

	validErr := insert(valid)
	ids := scanTexts(ctx, t, db, `SELECT CAST(max(id) AS TEXT) FROM schedules`)
	rejected := map[string]error{
		"kind":         db.WithContext(ctx).Exec(`INSERT INTO schedules (title, kind, prompt, cron, is_recurring, sphere, chat_id) VALUES ('t', 'weird', 'p', 'c', 1, 'personal', 1)`).Error,
		"sphere":       db.WithContext(ctx).Exec(`INSERT INTO schedules (title, kind, prompt, cron, is_recurring, sphere, chat_id) VALUES ('t', 'static', 'p', 'c', 1, 'family', 1)`).Error,
		"is_recurring": db.WithContext(ctx).Exec(`INSERT INTO schedules (title, kind, prompt, cron, is_recurring, sphere, chat_id) VALUES ('t', 'static', 'p', 'c', 2, 'personal', 1)`).Error,
		"next_run":     db.WithContext(ctx).Exec(`INSERT INTO schedules (title, kind, prompt, cron, is_recurring, sphere, chat_id, next_run) VALUES ('t', 'static', 'p', 'c', 1, 'personal', 1, '2026-08-02 01:00:00')`).Error,
		"last_result":  db.WithContext(ctx).Exec(`INSERT INTO schedules (title, kind, prompt, cron, is_recurring, sphere, chat_id, last_result) VALUES ('t', 'static', 'p', 'c', 1, 'personal', 1, 'maybe')`).Error,
	}

	if validErr != nil || len(ids) != 1 || ids[0] != "4" {
		t.Fatalf("valid insert %v, max id %v", validErr, ids)
	}
	for column, err := range rejected {
		if err == nil || !strings.Contains(err.Error(), "CHECK") {
			t.Errorf("%s was not rejected by a CHECK: %v", column, err)
		}
	}
}

// Feature: 排程資料表重建
//
//	Scenario: followups 與 doc_downloads 同樣轉成整數識別、+08:00 與 CHECK，資料保留（go-schedules: Schedule tables are rebuilt safely）
//	  Given Rust 格式的 followups（TEXT chat_id、UTC next_run）與 doc_downloads（TEXT chat_id 與 thread_id、UTC downloaded_at）
//	  When 執行排程資料表遷移
//	  Then 兩張表的列都保留，識別欄位是整數、時間是 +08:00；壞的狀態與布林值被 CHECK 拒絕；下一筆 id 接在最大 id 之後
func Test_Migrate_RebuildsFollowupsAndDocDownloads(t *testing.T) {
	ctx, db := migratedBeforeScheduleTables(t)
	execAll(ctx, t, db,
		`INSERT INTO followups (id, title, prompt, chat_id, message_thread_id, agent_type, next_run, status, created_at) VALUES (7, 'f', 'p', '1001', '55', 'fake', '2026-08-02 01:00:00', 'active', '2026-08-01 00:00:00')`,
		`INSERT INTO doc_downloads (id, chat_id, thread_id, message_id, file_name, absolute_path, tg_file_id, downloaded_at, deleted, deleted_at) VALUES
			(4, '-1002', '5', '900', 'a.pdf', '/tmp/a.pdf', 'tg1', '2026-08-01 00:00:00', 1, '2026-08-02 00:00:00'),
			(5, '1001', NULL, '901', 'b.pdf', '/tmp/b.pdf', 'tg2', '2026-08-01 16:00:00', 0, NULL)`,
	)

	err := upScheduleTables(ctx, db)

	followups := scanTexts(ctx, t, db, `SELECT id || '|' || typeof(chat_id) || chat_id || '|' || message_thread_id || '|' || next_run || '|' || created_at FROM followups`)
	downloads := scanTexts(ctx, t, db, `SELECT id || '|' || typeof(chat_id) || chat_id || '|' || ifnull(thread_id, 'null') || '|' || downloaded_at || '|' || ifnull(deleted_at, 'null') || '|' || deleted FROM doc_downloads ORDER BY id`)
	badStatus := db.WithContext(ctx).Exec(`INSERT INTO followups (title, prompt, chat_id, agent_type, next_run, status) VALUES ('f', 'p', 1, 'fake', '2026-08-02 09:00:00+08:00', 'weird')`).Error
	badDeleted := db.WithContext(ctx).Exec(`INSERT INTO doc_downloads (chat_id, message_id, file_name, absolute_path, tg_file_id, deleted) VALUES (1, '1', 'f', '/f', 't', 2)`).Error
	execAll(ctx, t, db, `INSERT INTO doc_downloads (chat_id, message_id, file_name, absolute_path, tg_file_id) VALUES (1, '2', 'g', '/g', 't2')`)
	next := scanTexts(ctx, t, db, `SELECT CAST(max(id) AS TEXT) FROM doc_downloads`)

	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(followups, []string{"7|integer1001|55|2026-08-02 09:00:00+08:00|2026-08-01 08:00:00+08:00"}) {
		t.Fatalf("followups = %q", followups)
	}
	if !reflect.DeepEqual(downloads, []string{"4|integer-1002|5|2026-08-01 08:00:00+08:00|2026-08-02 08:00:00+08:00|1", "5|integer1001|null|2026-08-02 00:00:00+08:00|null|0"}) {
		t.Fatalf("downloads = %q", downloads)
	}
	if badStatus == nil || badDeleted == nil || len(next) != 1 || next[0] != "6" {
		t.Fatalf("bad status %v, bad deleted %v, next id %v", badStatus, badDeleted, next)
	}
}

// Feature: 排程資料表重建
//
//	Scenario: chat_id 不是整數的舊列讓遷移失敗，三張表都原封不動（go-schedules: Schedule tables are rebuilt safely）
//	  Given schedules 有一筆 chat_id 是「abc」的列
//	  When 在交易內執行排程資料表遷移
//	  Then 回傳指出該表與 id 的錯誤；schedules 仍是舊結構（TEXT chat_id）、列數不變
func Test_Migrate_ScheduleTables_RejectsANonNumericChatID(t *testing.T) {
	ctx, db := migratedBeforeScheduleTables(t)
	execAll(ctx, t, db, `INSERT INTO schedules (id, title, kind, prompt, cron, is_recurring, chat_id, sphere) VALUES (9, 't', 'static', 'p', 'c', 1, 'abc', 'personal')`)

	err := upScheduleTables(ctx, db)

	types := scanTexts(ctx, t, db, `SELECT type FROM pragma_table_info('schedules') WHERE name = 'chat_id'`)
	count := scanTexts(ctx, t, db, `SELECT CAST(count(*) AS TEXT) FROM schedules`)
	if err == nil || !strings.Contains(err.Error(), "schedules") || !strings.Contains(err.Error(), "9") || len(types) != 1 || types[0] != "TEXT" || count[0] != "1" {
		t.Fatalf("err %v, types %v, count %v", err, types, count)
	}
}
