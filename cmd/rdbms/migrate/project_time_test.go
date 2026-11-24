package migrate

import (
	"io"
	"reflect"
	"testing"

	"telebrain/cmd/rdbms/migrate/files"
)

// Feature: 資料遷移
//
//	Scenario: Rust 寫的 projects.created_at（UTC、無時區）轉成台灣時間加 +08:00，已轉過的與重跑都不變（go-db-hardening: Migrated time columns are readable）
//	  Given 專案列的 created_at 為「2026-08-01 03:00:00」、已帶 +08:00 的「2026-11-21 10:44:00+08:00」、跨日的「2026-08-01 20:30:15」
//	  When 直接執行專案時間遷移兩次
//	  Then 依序變成「2026-08-01 11:00:00+08:00」、不變、「2026-08-02 04:30:15+08:00」；第二次不再改變任何一列
func Test_Migrate_RewritesProjectCreatedAt_LegacyUTC(t *testing.T) {
	ctx, db := openTemporaryDatabase(t)
	if err := Run(ctx, db, io.Discard); err != nil {
		t.Fatal(err)
	}
	execAll(ctx, t, db,
		`DELETE FROM projects`,
		`INSERT INTO projects (id, name, path, created_at) VALUES
			(1, 'legacy', '/a', '2026-08-01 03:00:00'),
			(2, 'migrated', '/b', '2026-11-21 10:44:00+08:00'),
			(3, 'late', '/c', '2026-08-01 20:30:15')`,
	)
	read := func() []string {
		var stamps []string
		if err := db.WithContext(ctx).Raw("SELECT created_at FROM projects ORDER BY id").Scan(&stamps).Error; err != nil {
			t.Fatal(err)
		}
		return stamps
	}
	want := []string{"2026-08-01 11:00:00+08:00", "2026-11-21 10:44:00+08:00", "2026-08-02 04:30:15+08:00"}

	if err := (&files.Migrate1795273605{}).Up(db.WithContext(ctx)); err != nil {
		t.Fatal(err)
	}
	first := read()
	if err := (&files.Migrate1795273605{}).Up(db.WithContext(ctx)); err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(first, want) || !reflect.DeepEqual(read(), want) {
		t.Fatalf("first %v, second %v, want %v", first, read(), want)
	}
}
