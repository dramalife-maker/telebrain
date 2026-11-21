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

type modelRow struct {
	Profile string
	ModelID string
	Label   string
	Source  string
	Enabled int64
}

func listModels(ctx context.Context, t *testing.T, db *gorm.DB) []modelRow {
	t.Helper()
	var rows []modelRow
	if err := db.WithContext(ctx).Raw("SELECT profile, model_id, label, source, enabled FROM agent_models ORDER BY profile, source, model_id").Scan(&rows).Error; err != nil {
		t.Fatalf("list agent_models: %v", err)
	}
	return rows
}

func execAll(ctx context.Context, t *testing.T, db *gorm.DB, statements ...string) {
	t.Helper()
	for _, statement := range statements {
		if err := db.WithContext(ctx).Exec(statement).Error; err != nil {
			t.Fatalf("exec %q: %v", statement, err)
		}
	}
}

func hasTable(ctx context.Context, t *testing.T, db *gorm.DB, table string) bool {
	t.Helper()
	var count int64
	if err := db.WithContext(ctx).Raw("SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?", table).Scan(&count).Error; err != nil {
		t.Fatal(err)
	}
	return count > 0
}

// Feature: 預設資料
//
//	Scenario: 預設模型只寫入一次（go-runtime-skeleton: Data migrations and seed parity）
//	  Given 空資料庫
//	  When 連續 Migrate 兩次
//	  Then agent_models 含 Rust 版的 13 筆 claude-code seed，沒有重複，且全部啟用
func Test_Migrate_SeedsModelsOnce_EmptyDatabase(t *testing.T) {
	ctx, db := openTemporaryDatabase(t)

	for run := 0; run < 2; run++ {
		if err := Run(ctx, db, io.Discard); err != nil {
			t.Fatalf("Migrate run %d: %v", run, err)
		}
	}

	rows := listModels(ctx, t, db)
	if len(rows) != 13 {
		t.Fatalf("agent_models has %d rows, want 13: %+v", len(rows), rows)
	}
	wantFirst := modelRow{Profile: "claude-code", ModelID: "claude-fable-5", Label: "Claude Fable 5", Source: "seed", Enabled: 1}
	if rows[0] != wantFirst {
		t.Fatalf("first row = %+v, want %+v", rows[0], wantFirst)
	}
	for _, row := range rows {
		if row.Profile != "claude-code" || row.Source != "seed" || row.Enabled != 1 {
			t.Fatalf("unexpected row %+v", row)
		}
	}
}

// Feature: 預設資料
//
//	Scenario: 再次執行預設模型 seeder 不覆寫使用者的選擇
//	  Given 已 Run 的資料庫，使用者停用 opus，並有一筆 source 為 cli 的模型與一筆過時的 seed
//	  When 再次執行 agent_models 的 seeder
//	  Then opus 仍為停用、cli 模型保留、過時的 seed 被移除，總數不變
func Test_Seeder_KeepsUserChoices_ReseedingModels(t *testing.T) {
	ctx, db := openTemporaryDatabase(t)
	if err := Run(ctx, db, io.Discard); err != nil {
		t.Fatal(err)
	}
	execAll(ctx, t, db,
		`UPDATE agent_models SET enabled = 0 WHERE model_id = 'opus'`,
		`INSERT INTO agent_models (profile, model_id, label, source) VALUES ('codex', 'gpt-x', 'GPT X', 'cli')`,
		`INSERT INTO agent_models (profile, model_id, label, source) VALUES ('claude-code', 'retired-model', 'Retired', 'seed')`,
	)

	if err := (&files.Seeder1795181514{}).Up(db.WithContext(ctx)); err != nil {
		t.Fatalf("seeder: %v", err)
	}

	rows := listModels(ctx, t, db)
	var opus, cli *modelRow
	for index := range rows {
		switch rows[index].ModelID {
		case "opus":
			opus = &rows[index]
		case "gpt-x":
			cli = &rows[index]
		case "retired-model":
			t.Fatal("retired seed row was kept")
		}
	}
	if opus == nil || opus.Enabled != 0 || cli == nil || cli.Source != "cli" || len(rows) != 14 {
		t.Fatalf("rows = %+v", rows)
	}
}

// Feature: 資料遷移
//
//	Scenario: 舊白名單搬進 inbox_whitelist（go-runtime-skeleton: Data migrations and seed parity）
//	  Given 舊 inbox_dm_whitelist 含 111、inbox_group_whitelist 含 -100，inbox_whitelist 已有 111 的標籤
//	  When Migrate 兩次
//	  Then inbox_whitelist 有 111（dm，標籤保留）與 -100（group），兩張舊表已刪除
func Test_Migrate_MovesLegacyWhitelists_DropsOldTables(t *testing.T) {
	ctx, db := openTemporaryDatabase(t)
	execAll(ctx, t, db,
		`CREATE TABLE inbox_dm_whitelist (chat_id INTEGER PRIMARY KEY)`,
		`CREATE TABLE inbox_group_whitelist (chat_id INTEGER PRIMARY KEY)`,
		`INSERT INTO inbox_dm_whitelist (chat_id) VALUES (111)`,
		`INSERT INTO inbox_group_whitelist (chat_id) VALUES (-100)`,
		`CREATE TABLE inbox_whitelist (chat_id INTEGER PRIMARY KEY, kind TEXT NOT NULL CHECK (kind IN ('dm', 'group')), label TEXT)`,
		`INSERT INTO inbox_whitelist (chat_id, kind, label) VALUES (111, 'dm', 'alice')`,
	)

	for run := 0; run < 2; run++ {
		if err := Run(ctx, db, io.Discard); err != nil {
			t.Fatalf("Migrate run %d: %v", run, err)
		}
	}

	var rows []struct {
		ChatID int64
		Kind   string
		Label  *string
	}
	if err := db.WithContext(ctx).Raw("SELECT chat_id, kind, label FROM inbox_whitelist ORDER BY chat_id").Scan(&rows).Error; err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || rows[0].ChatID != -100 || rows[0].Kind != "group" || rows[1].ChatID != 111 || rows[1].Kind != "dm" || rows[1].Label == nil || *rows[1].Label != "alice" {
		t.Fatalf("inbox_whitelist = %+v", rows)
	}
	if hasTable(ctx, t, db, "inbox_dm_whitelist") || hasTable(ctx, t, db, "inbox_group_whitelist") {
		t.Fatal("legacy whitelist tables still exist")
	}
}

// Feature: 資料遷移
//
//	Scenario: 同一 chat 同時在兩張舊表時拒絕遷移
//	  Given chat 7 同時在 inbox_dm_whitelist 與 inbox_group_whitelist
//	  When Migrate
//	  Then 回傳點名該 chat 的錯誤，舊表保留
func Test_Migrate_RejectsLegacyWhitelists_ChatInBothTables(t *testing.T) {
	ctx, db := openTemporaryDatabase(t)
	execAll(ctx, t, db,
		`CREATE TABLE inbox_dm_whitelist (chat_id INTEGER PRIMARY KEY)`,
		`CREATE TABLE inbox_group_whitelist (chat_id INTEGER PRIMARY KEY)`,
		`INSERT INTO inbox_dm_whitelist (chat_id) VALUES (7)`,
		`INSERT INTO inbox_group_whitelist (chat_id) VALUES (7)`,
	)

	err := Run(ctx, db, io.Discard)

	if err == nil || !strings.Contains(err.Error(), "7") {
		t.Fatalf("Migrate error = %v", err)
	}
	if !hasTable(ctx, t, db, "inbox_dm_whitelist") || !hasTable(ctx, t, db, "inbox_group_whitelist") {
		t.Fatal("legacy tables were dropped despite the conflict")
	}
}

// Feature: 資料遷移
//
//	Scenario: 舊 todos 約束放寬到 doing（go-runtime-skeleton: Data migrations and seed parity）
//	  Given todos 的 CHECK 只允許 open、done、cancelled，且有兩筆待辦
//	  When Migrate 兩次
//	  Then 可寫入 doing，兩筆原資料保留（時間改成 +08:00，done 的補上完成時間），新欄位可用
func Test_Migrate_RelaxesTodosConstraint_PreservesRows(t *testing.T) {
	ctx, db := openTemporaryDatabase(t)
	execAll(ctx, t, db,
		`CREATE TABLE todos (id INTEGER PRIMARY KEY, content TEXT NOT NULL, status TEXT NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'done', 'cancelled')), due_at TEXT, created_at TEXT NOT NULL DEFAULT (datetime('now')), updated_at TEXT NOT NULL DEFAULT (datetime('now')))`,
		`INSERT INTO todos (id, content, status, due_at, created_at, updated_at) VALUES (1, 'milk', 'open', '2026-12-01', '2026-11-01 10:00:00', '2026-11-01 10:00:00')`,
		`INSERT INTO todos (id, content, status, due_at, created_at, updated_at) VALUES (2, 'report', 'done', NULL, '2026-11-02 09:00:00', '2026-11-03 09:30:00')`,
	)

	for run := 0; run < 2; run++ {
		if err := Run(ctx, db, io.Discard); err != nil {
			t.Fatalf("Migrate run %d: %v", run, err)
		}
	}

	execAll(ctx, t, db, `INSERT INTO todos (id, content, status) VALUES (3, 'now', 'doing')`)
	var rows []struct {
		ID          int64
		Content     string
		Status      string
		DueAt       *string
		CreatedAt   string
		CompletedAt *string
		Title       string
	}
	if err := db.WithContext(ctx).Raw("SELECT id, content, status, due_at, created_at, completed_at, title FROM todos WHERE id IN (1, 2) ORDER BY id").Scan(&rows).Error; err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || rows[0].Content != "milk" || rows[0].Status != "open" || rows[0].DueAt == nil || *rows[0].DueAt != "2026-12-01" || rows[0].CreatedAt != "2026-11-01 18:00:00+08:00" {
		t.Fatalf("todo 1 = %+v", rows)
	}
	if rows[1].Content != "report" || rows[1].Status != "done" || rows[1].CompletedAt == nil || *rows[1].CompletedAt != "2026-11-03 17:30:00+08:00" || rows[1].Title != "" {
		t.Fatalf("todo 2 = %+v", rows[1])
	}
}

// Feature: 資料遷移
//
//	Scenario: 已允許 doing 的 todos 不重建
//	  Given 已 Migrate 的資料庫，todos 有一筆含自訂欄位的資料
//	  When 再次 Migrate
//	  Then todos 的建表語句不變、資料保留
func Test_Migrate_SkipsTodosRebuild_DoingAlreadyAllowed(t *testing.T) {
	ctx, db := openTemporaryDatabase(t)
	if err := Run(ctx, db, io.Discard); err != nil {
		t.Fatal(err)
	}
	execAll(ctx, t, db, `INSERT INTO todos (id, title, content, status, params) VALUES (1, 'kept', 'body', 'doing', '{"a":"b"}')`)
	var before string
	if err := db.WithContext(ctx).Raw("SELECT sql FROM sqlite_master WHERE name = 'todos'").Scan(&before).Error; err != nil {
		t.Fatal(err)
	}

	if err := Run(ctx, db, io.Discard); err != nil {
		t.Fatalf("Migrate: %v", err)
	}

	var after, params string
	if err := db.WithContext(ctx).Raw("SELECT sql FROM sqlite_master WHERE name = 'todos'").Scan(&after).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.WithContext(ctx).Raw("SELECT params FROM todos WHERE id = 1").Scan(&params).Error; err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before, after) || params != `{"a":"b"}` {
		t.Fatalf("todos was rebuilt or lost data:\nbefore=%s\nafter=%s\nparams=%s", before, after, params)
	}
}

// Feature: 資料遷移
//
//	Scenario: 舊的不帶時區時間文字改寫成台灣時間加 +08:00（go-time-model: Taiwan time only）
//	  Given todos、memories、sessions 各有一筆不帶時區的 UTC 文字，todos 的 due_at/start_at 有日期、本地分鐘與本地秒三種寫法
//	  When 直接執行兩次時間遷移
//	  Then UTC 文字轉成台灣時間加 +08:00；due_at/start_at 的本地時間補上 +08:00，只有日期的不變；已帶 +08:00 的不變；NULL 保持 NULL
func Test_Migrate_RewritesTimesWithOffset_LegacyText(t *testing.T) {
	ctx, db := openTemporaryDatabase(t)
	if err := Run(ctx, db, io.Discard); err != nil {
		t.Fatal(err)
	}
	execAll(ctx, t, db,
		`INSERT INTO todos (id, title, content, status, due_at, start_at, completed_at, created_at, updated_at) VALUES
			(1, 'a', '', 'done', '2026-12-01', '2026-12-01 09:30', '2026-11-21 02:44:00', '2026-11-20 16:00:00', '2026-11-21 02:44:00'),
			(2, 'b', '', 'open', '2026-12-02 14:15:30', NULL, NULL, '2026-11-21 10:44:00+08:00', '2026-11-21 10:44:00+08:00')`,
		`INSERT INTO memories (content, created_at, updated_at) VALUES ('m', '2026-11-21 02:44:00', '2026-11-21 02:44:00')`,
		`INSERT INTO sessions (chat_id, acp_session_id, agent, updated_at) VALUES ('1', 'a', 'x', '2026-11-21 02:44:00')`,
	)

	for run := 0; run < 2; run++ {
		if err := (&files.Migrate1795181515{}).Up(db.WithContext(ctx)); err != nil {
			t.Fatalf("time migration run %d: %v", run, err)
		}
	}

	var first, second struct{ DueAt, StartAt, CompletedAt, CreatedAt, UpdatedAt *string }
	if err := db.WithContext(ctx).Raw("SELECT due_at, start_at, completed_at, created_at, updated_at FROM todos WHERE id = 1").Scan(&first).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.WithContext(ctx).Raw("SELECT due_at, start_at, completed_at, created_at, updated_at FROM todos WHERE id = 2").Scan(&second).Error; err != nil {
		t.Fatal(err)
	}
	var memoryStamp, sessionStamp string
	if err := db.WithContext(ctx).Raw("SELECT created_at FROM memories").Scan(&memoryStamp).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.WithContext(ctx).Raw("SELECT updated_at FROM sessions").Scan(&sessionStamp).Error; err != nil {
		t.Fatal(err)
	}

	got := []string{
		*first.DueAt, *first.StartAt, *first.CompletedAt, *first.CreatedAt, *first.UpdatedAt,
		*second.DueAt, *second.CreatedAt, *second.UpdatedAt, memoryStamp, sessionStamp,
	}
	want := []string{
		"2026-12-01", "2026-12-01 09:30:00+08:00", "2026-11-21 10:44:00+08:00", "2026-11-21 00:00:00+08:00", "2026-11-21 10:44:00+08:00",
		"2026-12-02 14:15:30+08:00", "2026-11-21 10:44:00+08:00", "2026-11-21 10:44:00+08:00", "2026-11-21 10:44:00+08:00", "2026-11-21 10:44:00+08:00",
	}
	if !reflect.DeepEqual(got, want) || second.StartAt != nil || second.CompletedAt != nil {
		t.Fatalf("got %v\nwant %v\nsecond = %+v", got, want, second)
	}
}
