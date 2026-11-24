package files

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"pkg/rdbms"
)

func openRebuildDatabase(t *testing.T) (context.Context, *gorm.DB) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	db, err := rdbms.Open(ctx, filepath.Join(t.TempDir(), "rebuild.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rdbms.Close(db) })
	return ctx, db
}

func execRebuild(ctx context.Context, t *testing.T, db *gorm.DB, statements ...string) {
	t.Helper()
	for _, statement := range statements {
		if err := db.WithContext(ctx).Exec(statement).Error; err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}
}

func scanStrings(ctx context.Context, t *testing.T, db *gorm.DB, query string) []string {
	t.Helper()
	var values []string
	if err := db.WithContext(ctx).Raw(query).Scan(&values).Error; err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	return values
}

const itemsRebuild = `CREATE TABLE items (
	id      INTEGER PRIMARY KEY AUTOINCREMENT,
	label   TEXT    NOT NULL,
	owner   INTEGER REFERENCES owners(id) ON DELETE SET NULL,
	chat_id INTEGER NOT NULL,
	flag    INTEGER NOT NULL CHECK (flag IN (0, 1))
)`

func itemsPlan() tableRebuild {
	return tableRebuild{
		table:   "items",
		create:  itemsRebuild,
		columns: []string{"id", "label", "owner", "chat_id", "flag"},
		selects: []string{"id", "upper(label)", "CASE WHEN owner IN (SELECT id FROM owners) THEN owner END", "CAST(chat_id AS INTEGER)", "flag"},
		after:   []string{"CREATE INDEX idx_items_label ON items (label)"},
	}
}

func seedLegacyItems(ctx context.Context, t *testing.T, db *gorm.DB) {
	t.Helper()
	execRebuild(ctx, t, db,
		`CREATE TABLE owners (id INTEGER PRIMARY KEY, name TEXT)`,
		`INSERT INTO owners (id, name) VALUES (1, 'a')`,
		`CREATE TABLE items (id INTEGER PRIMARY KEY, label TEXT NOT NULL, owner INTEGER, chat_id TEXT NOT NULL, flag INTEGER NOT NULL)`,
		`CREATE INDEX idx_items_label ON items (label)`,
		`INSERT INTO items (id, label, owner, chat_id, flag) VALUES (1, 'x', 1, '1001', 1), (2, 'y', 99, '-2002', 0)`,
	)
}

// Feature: 改名舊表重建
//
//	Scenario: 在交易內重建資料表，資料經轉換保留、孤兒外鍵清成 NULL、新約束生效、索引重建（go-schedules: Schedule tables are rebuilt safely）
//	  Given 舊的 items 表（TEXT 的 chat_id、一列指向不存在的 owner、沒有 CHECK）
//	  When 在交易內以重建計畫重建
//	  Then 兩列都保留且標籤轉大寫、chat_id 成為整數、孤兒 owner 變 NULL；沒有 items_legacy 殘留；索引存在；新的 CHECK 拒絕 flag=2；foreign_key_check 無輸出
func Test_RebuildTable_KeepsDataAndAppliesNewSchema(t *testing.T) {
	ctx, db := openRebuildDatabase(t)
	seedLegacyItems(ctx, t, db)

	err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error { return rebuildTable(tx, itemsPlan()) })

	rows := scanStrings(ctx, t, db, `SELECT id || ':' || label || ':' || ifnull(owner, 'null') || ':' || typeof(chat_id) || chat_id FROM items ORDER BY id`)
	legacy := scanStrings(ctx, t, db, `SELECT name FROM sqlite_master WHERE name LIKE '%legacy%'`)
	indexes := scanStrings(ctx, t, db, `SELECT name FROM sqlite_master WHERE type = 'index' AND name = 'idx_items_label'`)
	violations := scanStrings(ctx, t, db, `SELECT "table" FROM pragma_foreign_key_check`)
	checkErr := db.WithContext(ctx).Exec(`INSERT INTO items (label, chat_id, flag) VALUES ('z', 1, 2)`).Error
	if err != nil || len(rows) != 2 || rows[0] != "1:X:1:integer1001" || rows[1] != "2:Y:null:integer-2002" {
		t.Fatalf("err %v, rows %q", err, rows)
	}
	if len(legacy) != 0 || len(indexes) != 1 || len(violations) != 0 || checkErr == nil {
		t.Fatalf("legacy %v, indexes %v, violations %v, check error %v", legacy, indexes, violations, checkErr)
	}
}

// Feature: 改名舊表重建
//
//	Scenario: AUTOINCREMENT 的高水位保留，刪過的最大 id 不會被重用（go-schedules: Schedule tables are rebuilt safely）
//	  Given 舊的 AUTOINCREMENT 表曾寫到 id 10，之後刪掉 id 4 以上的列，剩 id 1 到 3
//	  When 重建
//	  Then 新表下一筆自動編號是 11
func Test_RebuildTable_KeepsTheAutoincrementHighWaterMark(t *testing.T) {
	ctx, db := openRebuildDatabase(t)
	execRebuild(ctx, t, db,
		`CREATE TABLE items (id INTEGER PRIMARY KEY AUTOINCREMENT, label TEXT NOT NULL, owner INTEGER, chat_id TEXT NOT NULL, flag INTEGER NOT NULL)`,
		`INSERT INTO items (id, label, chat_id, flag) VALUES (1, 'a', '1', 0), (2, 'b', '1', 0), (3, 'c', '1', 0), (10, 'j', '1', 0)`,
		`DELETE FROM items WHERE id > 3`,
		`CREATE TABLE owners (id INTEGER PRIMARY KEY)`,
	)

	err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error { return rebuildTable(tx, itemsPlan()) })
	execRebuild(ctx, t, db, `INSERT INTO items (label, chat_id, flag) VALUES ('next', 1, 0)`)

	next := scanStrings(ctx, t, db, `SELECT CAST(max(id) AS TEXT) FROM items`)
	if err != nil || len(next) != 1 || next[0] != "11" {
		t.Fatalf("err %v, next id %v", err, next)
	}
}

// Feature: 改名舊表重建
//
//	Scenario: 被其他表外鍵參照的表不重建（go-schedules: Schedule tables are rebuilt safely）
//	  Given 另一張表的外鍵指向 items
//	  When 重建 items
//	  Then 回傳錯誤並指出參照它的表；舊表與資料原封不動，沒有 items_legacy
func Test_RebuildTable_RefusesAReferencedTable(t *testing.T) {
	ctx, db := openRebuildDatabase(t)
	seedLegacyItems(ctx, t, db)
	execRebuild(ctx, t, db, `CREATE TABLE notes (id INTEGER PRIMARY KEY, item_id INTEGER REFERENCES items(id))`)

	err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error { return rebuildTable(tx, itemsPlan()) })

	count := scanStrings(ctx, t, db, `SELECT CAST(count(*) AS TEXT) FROM items`)
	legacy := scanStrings(ctx, t, db, `SELECT name FROM sqlite_master WHERE name LIKE '%legacy%'`)
	if err == nil || !strings.Contains(err.Error(), "notes") || len(count) != 1 || count[0] != "2" || len(legacy) != 0 {
		t.Fatalf("err %v, count %v, legacy %v", err, count, legacy)
	}
}

// Feature: 改名舊表重建
//
//	Scenario: 重建後 foreign_key_check 有違規時整批回滾（go-schedules: Schedule tables are rebuilt safely）
//	  Given 新表的外鍵是延後檢查的，而搬資料時沒有清掉孤兒（owner 99 不存在）
//	  When 在交易內重建
//	  Then 回傳 foreign_key_check 違規的錯誤；交易回滾後舊表與兩列資料原封不動，沒有 items_legacy
func Test_RebuildTable_RollsBackOnAForeignKeyViolation(t *testing.T) {
	ctx, db := openRebuildDatabase(t)
	seedLegacyItems(ctx, t, db)
	plan := itemsPlan()
	plan.create = strings.Replace(itemsRebuild, "ON DELETE SET NULL", "ON DELETE SET NULL DEFERRABLE INITIALLY DEFERRED", 1)
	plan.selects = []string{"id", "label", "owner", "chat_id", "flag"}

	err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error { return rebuildTable(tx, plan) })

	columns := scanStrings(ctx, t, db, `SELECT name FROM pragma_table_info('items') WHERE name = 'chat_id'`)
	types := scanStrings(ctx, t, db, `SELECT type FROM pragma_table_info('items') WHERE name = 'chat_id'`)
	count := scanStrings(ctx, t, db, `SELECT CAST(count(*) AS TEXT) FROM items`)
	legacy := scanStrings(ctx, t, db, `SELECT name FROM sqlite_master WHERE name LIKE '%legacy%'`)
	if err == nil || !strings.Contains(err.Error(), "foreign key") {
		t.Fatalf("err = %v", err)
	}
	if len(columns) != 1 || len(types) != 1 || types[0] != "TEXT" || len(count) != 1 || count[0] != "2" || len(legacy) != 0 {
		t.Fatalf("columns %v, types %v, count %v, legacy %v", columns, types, count, legacy)
	}
}
