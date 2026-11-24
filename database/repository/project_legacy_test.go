package repository

import (
	"testing"

	"telebrain/cmd/rdbms/migrate/files"
)

// Feature: 專案儲存
//
//	Scenario: 沿用 Rust 寫入的舊專案列（created_at 無時區）在時間遷移後可以列出與讀取（go-db-hardening: Migrated time columns are readable）
//	  Given 資料庫已遷移，專案表有一列 created_at 為「2026-08-01 03:00:00」的 Rust 舊列
//	  When 列出專案，再執行專案時間遷移後列出與依 id 讀取
//	  Then 遷移前讀取失敗（無法解析無時區的時間）；遷移後列出與讀取成功，名稱與路徑不變
func Test_ProjectRepository_ReadsLegacyRowsAfterTimeMigration(t *testing.T) {
	ctx, repository := newProjectFixture(t)
	if err := repository.db.WithContext(ctx).Exec(`INSERT INTO projects (id, name, path, created_at) VALUES (7, 'legacy', '/old', '2026-08-01 03:00:00')`).Error; err != nil {
		t.Fatal(err)
	}

	_, beforeErr := repository.List(ctx)
	migrateErr := (&files.Migrate1795273605{}).Up(repository.db.WithContext(ctx))
	listed, afterErr := repository.List(ctx)
	found, getErr := repository.Get(ctx, 7)

	if beforeErr == nil {
		t.Fatal("a row without an offset was read before the migration")
	}
	if migrateErr != nil || afterErr != nil || getErr != nil || len(listed) != 1 || listed[0].Name != "legacy" || found == nil || found.Path != "/old" {
		t.Fatalf("migrate %v, list %+v %v, get %+v %v", migrateErr, listed, afterErr, found, getErr)
	}
}
