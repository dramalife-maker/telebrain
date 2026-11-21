package migrate

import (
	"context"
	"errors"
	"io"
	"os"
	"slices"
	"strconv"
	"testing"

	"pkg/rdbms"

	"gorm.io/gorm"
)

func databasePath(ctx context.Context, t *testing.T, db *gorm.DB) string {
	t.Helper()
	var paths []string
	if err := db.WithContext(ctx).Raw("SELECT file FROM pragma_database_list WHERE name = 'main'").Scan(&paths).Error; err != nil || len(paths) != 1 {
		t.Fatalf("database path: %v %v", paths, err)
	}
	return paths[0]
}

// readBackupRows reads the names of legacy_data from the backup file at path.
func readBackupRows(ctx context.Context, t *testing.T, path string) []string {
	t.Helper()
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("backup file: %v", err)
	}
	backup, err := rdbms.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rdbms.Close(backup) }()
	return scanTexts(ctx, t, backup, `SELECT name FROM legacy_data ORDER BY rowid`)
}

// backupProbe is a migrator that reports whether the backup file existed when it ran, and what the backup held.
type backupProbe struct {
	path    string
	existed *bool
	rows    *int
}

func (probe backupProbe) GetDescription() string { return "probe" }

func (probe backupProbe) Up(db *gorm.DB) error {
	if _, err := os.Stat(probe.path); err == nil {
		*probe.existed = true
	}
	return db.Exec("INSERT INTO legacy_data (name) VALUES ('after')").Error
}

// Feature: 遷移前備份
//
//	Scenario: 有待套用的版本時，先在套用前以 VACUUM INTO 寫出 <db>.bak-<最新待套用版本>，備份內容是套用前的資料（go-db-cleanup: Database is backed up before migrations）
//	  Given 已有資料表與一列資料的資料庫，兩個待套用版本（10、20）
//	  When 執行
//	  Then 第一個版本執行時備份檔已存在；備份檔名帶最新待套用的版本 20；備份裡只有套用前的那一列
func Test_Run_BacksUpTheDatabaseBeforeApplying(t *testing.T) {
	ctx, db := openTemporaryDatabase(t)
	execAll(ctx, t, db, `CREATE TABLE legacy_data (name TEXT)`, `INSERT INTO legacy_data (name) VALUES ('before')`)
	backup := databasePath(ctx, t, db) + ".bak-20"
	existed := false
	list := []Version{{ID: 10, Func: backupProbe{path: backup, existed: &existed}}, {ID: 20, Func: backupProbe{path: backup, existed: new(bool)}, DependsOn: []int64{10}}}

	err := runVersions(ctx, db, io.Discard, list)

	inBackup := readBackupRows(ctx, t, backup)
	if err != nil || !existed || !slices.Equal(inBackup, []string{"before"}) {
		t.Fatalf("err %v, backup existed before the first version %v, backup rows %v", err, existed, inBackup)
	}
}

// Feature: 遷移前備份
//
//	Scenario: 沒有待套用的版本、或資料庫是全新的，都不產生備份（go-db-cleanup: Database is backed up before migrations）
//	  Given 已全部套用的資料庫；另一個全新的空資料庫
//	  When 各執行一次
//	  Then 沒有產生任何 .bak 檔
func Test_Run_WithoutPendingVersions_OrOnAFreshDatabase_DoesNotBackUp(t *testing.T) {
	ctx, db := openTemporaryDatabase(t)
	var calls []string
	list := []Version{newVersion(10, "first", &calls, nil)}
	execAll(ctx, t, db, `CREATE TABLE legacy_data (name TEXT)`)
	if err := runVersions(ctx, db, io.Discard, list); err != nil {
		t.Fatal(err)
	}
	applied := databasePath(ctx, t, db) + ".bak-10"
	if err := os.Remove(applied); err != nil {
		t.Fatalf("the first run left no backup: %v", err)
	}
	freshCtx, fresh := openTemporaryDatabase(t)

	again := runVersions(ctx, db, io.Discard, list)
	freshErr := runVersions(freshCtx, fresh, io.Discard, list)

	_, appliedErr := os.Stat(applied)
	_, freshStat := os.Stat(databasePath(freshCtx, t, fresh) + ".bak-10")
	if again != nil || freshErr != nil || !os.IsNotExist(appliedErr) || !os.IsNotExist(freshStat) {
		t.Fatalf("again %v, fresh %v, applied backup %v, fresh backup %v", again, freshErr, appliedErr, freshStat)
	}
}

// Feature: 遷移前備份
//
//	Scenario: 備份寫不出來時不套用任何版本，也不留下紀錄（go-db-cleanup: Database is backed up before migrations）
//	  Given 備份路徑被一個非空的資料夾佔住
//	  When 執行
//	  Then 回傳錯誤、版本沒有執行、schema_migrations 沒有紀錄
func Test_Run_WhenTheBackupFails_AppliesNothing(t *testing.T) {
	ctx, db := openTemporaryDatabase(t)
	execAll(ctx, t, db, `CREATE TABLE legacy_data (name TEXT)`)
	blocker := databasePath(ctx, t, db) + ".bak-10"
	if err := os.MkdirAll(blocker, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(blocker+string(os.PathSeparator)+"keep", []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	var calls []string

	err := runVersions(ctx, db, io.Discard, []Version{newVersion(10, "first", &calls, nil)})

	if err == nil || len(calls) != 0 || len(listRecords(t, db)) != 0 {
		t.Fatalf("err %v, calls %v, records %+v", err, calls, listRecords(t, db))
	}
}

// Feature: 遷移前備份
//
//	Scenario: 失敗的版本重跑時重新備份（舊的備份被取代）（go-db-cleanup: Database is backed up before migrations）
//	  Given 第一次執行因版本失敗而回滾，留下備份
//	  When 資料庫多了一列後再執行（版本這次成功）
//	  Then 備份是第二次執行前的內容（含新增的那一列）
func Test_Run_AfterAFailedVersion_ReplacesTheBackup(t *testing.T) {
	ctx, db := openTemporaryDatabase(t)
	execAll(ctx, t, db, `CREATE TABLE legacy_data (name TEXT)`, `INSERT INTO legacy_data (name) VALUES ('first')`)
	var calls []string
	failing := []Version{newVersion(10, "step", &calls, errors.New("boom"))}
	if err := runVersions(ctx, db, io.Discard, failing); err == nil {
		t.Fatal("the failing version did not fail")
	}
	execAll(ctx, t, db, `INSERT INTO legacy_data (name) VALUES ('second')`)

	err := runVersions(ctx, db, io.Discard, []Version{newVersion(10, "step", &calls, nil)})

	rows := readBackupRows(ctx, t, databasePath(ctx, t, db)+".bak-10")
	if err != nil || !slices.Equal(rows, []string{"first", "second"}) {
		t.Fatalf("err %v, backup rows %v (calls %s)", err, rows, strconv.Itoa(len(calls)))
	}
}
