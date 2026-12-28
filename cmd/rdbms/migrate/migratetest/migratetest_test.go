package migratetest_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"telebrain/cmd/rdbms/migrate"
	"telebrain/cmd/rdbms/migrate/migratetest"
)

// Feature: 測試用的資料庫
//
//	Scenario: 每個測試拿到的都是套用過所有 migration 的獨立資料庫檔
//	  Given 同一次執行裡開的兩個資料庫，與只寫出檔案、還沒打開的第三個
//	  When 在第一個寫入一列，再對第二個跑一次真正的 migration
//	  Then 第二個讀不到那一列，也沒有任何 migration 要套用；第三個只有資料庫檔本身，沒有 WAL 附屬檔
func Test_Open_GivesSeparateMigratedDatabases(t *testing.T) {
	first := migratetest.Open(t.Context(), t, filepath.Join(t.TempDir(), "first.db"))
	second := migratetest.Open(t.Context(), t, filepath.Join(t.TempDir(), "second.db"))
	unopened := t.TempDir()
	migratetest.Write(t, filepath.Join(unopened, "third.db"))

	if err := first.Exec("INSERT INTO projects (name, path) VALUES ('alpha', '/a')").Error; err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := migrate.Run(t.Context(), second, &out); err != nil {
		t.Fatal(err)
	}

	var inFirst, inSecond int64
	if err := first.Raw("SELECT count(*) FROM projects").Scan(&inFirst).Error; err != nil {
		t.Fatal(err)
	}
	if err := second.Raw("SELECT count(*) FROM projects").Scan(&inSecond).Error; err != nil {
		t.Fatal(err)
	}
	if inFirst != 1 || inSecond != 0 {
		t.Errorf("projects in the two databases: %d and %d, want 1 and 0", inFirst, inSecond)
	}
	for line := range strings.Lines(out.String()) {
		if !strings.HasSuffix(line, " already migrated\n") {
			t.Errorf("applied to a migrated database: %s", line)
		}
	}
	files, err := os.ReadDir(unopened)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 {
		t.Errorf("files beside the database: %v", files)
	}
}
