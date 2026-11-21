package migrate

import (
	"bytes"
	"errors"
	"slices"
	"strings"
	"testing"

	"gorm.io/gorm"
)

// recordingMigrator appends its name to calls when it runs and fails with err.
type recordingMigrator struct {
	name  string
	calls *[]string
	err   error
}

func (migrator recordingMigrator) GetDescription() string { return "step " + migrator.name }

func (migrator recordingMigrator) Up(*gorm.DB) error {
	*migrator.calls = append(*migrator.calls, migrator.name)
	return migrator.err
}

func newVersion(id int64, name string, calls *[]string, err error, dependsOn ...int64) Version {
	return Version{ID: id, Func: recordingMigrator{name: name, calls: calls, err: err}, DependsOn: dependsOn}
}

type recordRow struct {
	ID          int64
	Dirty       bool
	Description string
	Log         string
}

func listRecords(t *testing.T, db *gorm.DB) []recordRow {
	t.Helper()
	var rows []recordRow
	if err := db.Raw("SELECT id, dirty, description, log FROM schema_migrations ORDER BY id").Scan(&rows).Error; err != nil {
		t.Fatalf("read schema_migrations: %v", err)
	}
	return rows
}

// Feature: 版本化遷移
//
//	Scenario: 依相依順序執行並記錄，重複執行不再跑（go-runtime-skeleton: Data migrations and seed parity）
//	  Given 列在前面但相依於後者的版本
//	  When 連續 Run 兩次
//	  Then 被相依的版本先執行；schema_migrations 記錄每個版本且不是 dirty；第二次全部略過
func Test_Run_AppliesInDependencyOrder_RecordsVersions(t *testing.T) {
	ctx, db := openTemporaryDatabase(t)
	var calls []string
	list := []Version{
		newVersion(30, "third", &calls, nil, 20),
		newVersion(10, "first", &calls, nil),
		newVersion(20, "second", &calls, nil, 10),
	}
	var firstOutput, secondOutput bytes.Buffer

	if err := runVersions(ctx, db, &firstOutput, list); err != nil {
		t.Fatalf("first run: %v", err)
	}
	if err := runVersions(ctx, db, &secondOutput, list); err != nil {
		t.Fatalf("second run: %v", err)
	}

	if !slices.Equal(calls, []string{"first", "second", "third"}) {
		t.Fatalf("calls = %v", calls)
	}
	records := listRecords(t, db)
	if len(records) != 3 || records[0].ID != 10 || records[0].Description != "step first" || records[0].Dirty {
		t.Fatalf("records = %+v", records)
	}
	if !strings.Contains(firstOutput.String(), "10: 'step first' migrated") || !strings.Contains(secondOutput.String(), "10: 'step first' already migrated") {
		t.Fatalf("output:\nfirst: %s\nsecond: %s", firstOutput.String(), secondOutput.String())
	}
}

// failingThenFixed is a migration that writes a row and then fails until fixed is set.
type failingThenFixed struct{ fixed *bool }

func (failingThenFixed) GetDescription() string { return "step flaky" }

func (migrator failingThenFixed) Up(db *gorm.DB) error {
	if err := db.Exec("CREATE TABLE flaky (id INTEGER)").Error; err != nil {
		return err
	}
	if !*migrator.fixed {
		return errors.New("disk full")
	}
	return nil
}

// Feature: 版本化遷移
//
//	Scenario: 失敗的版本整個回滾、不留紀錄，修好後重跑成功（go-db-hardening: Failed migrations can be retried）
//	  Given 第二個版本會先建表再失敗
//	  When Run 一次後修好再 Run
//	  Then 第一次回傳含版本與原因的錯誤，後續版本不執行；第一個版本有紀錄、失敗的版本沒有紀錄也沒留下資料表；第二次成功套用失敗的版本與後續版本
func Test_Run_FailureRollsBack_LeavesNoRecord_RetrySucceeds(t *testing.T) {
	ctx, db := openTemporaryDatabase(t)
	var calls []string
	fixed := false
	list := []Version{
		newVersion(1, "ok", &calls, nil),
		{ID: 2, Func: failingThenFixed{fixed: &fixed}, DependsOn: []int64{1}},
		newVersion(3, "after", &calls, nil, 2),
	}

	firstErr := runVersions(ctx, db, &bytes.Buffer{}, list)
	recordsAfterFailure := listRecords(t, db)
	tableAfterFailure := hasTable(ctx, t, db, "flaky")
	fixed = true
	secondErr := runVersions(ctx, db, &bytes.Buffer{}, list)

	if firstErr == nil || !strings.Contains(firstErr.Error(), "disk full") || !strings.Contains(firstErr.Error(), "2:") {
		t.Fatalf("first error = %v", firstErr)
	}
	if len(recordsAfterFailure) != 1 || recordsAfterFailure[0].ID != 1 || tableAfterFailure {
		t.Fatalf("after the failure: records %+v, flaky table %v", recordsAfterFailure, tableAfterFailure)
	}
	records := listRecords(t, db)
	if secondErr != nil || len(records) != 3 || records[1].ID != 2 || records[1].Dirty || !hasTable(ctx, t, db, "flaky") {
		t.Fatalf("second run: %v, records %+v", secondErr, records)
	}
	if !slices.Equal(calls, []string{"ok", "after"}) {
		t.Fatalf("calls = %v", calls)
	}
}

// Feature: 版本化遷移
//
//	Scenario: 舊版留下的 dirty 紀錄仍要人工處理（go-db-hardening: Failed migrations can be retried）
//	  Given schema_migrations 已有版本 2 的 dirty 紀錄
//	  When Run
//	  Then 回傳要求人工處理的錯誤（含紀錄的原因），且不執行該版本與後續版本
func Test_Run_ExistingDirtyRecord_NeedsManualFix(t *testing.T) {
	ctx, db := openTemporaryDatabase(t)
	var calls []string
	list := []Version{newVersion(1, "ok", &calls, nil), newVersion(2, "broken", &calls, nil, 1), newVersion(3, "after", &calls, nil, 2)}
	if err := runVersions(ctx, db, &bytes.Buffer{}, list[:1]); err != nil {
		t.Fatal(err)
	}
	if err := db.WithContext(ctx).Exec("INSERT INTO schema_migrations (id, dirty, description, log) VALUES (2, 1, 'step broken', 'half done')").Error; err != nil {
		t.Fatal(err)
	}
	calls = nil

	err := runVersions(ctx, db, &bytes.Buffer{}, list)

	if err == nil || !strings.Contains(err.Error(), "manually") || !strings.Contains(err.Error(), "half done") || len(calls) != 0 {
		t.Fatalf("err = %v, calls = %v", err, calls)
	}
}

// Feature: 版本化遷移
//
//	Scenario: 相依的版本不存在
//	  Given 版本相依於清單中沒有的版本
//	  When Run
//	  Then 回傳列出無法解析相依的版本，且不執行它
func Test_Run_ReturnsError_UnresolvedDependency(t *testing.T) {
	ctx, db := openTemporaryDatabase(t)
	var calls []string

	err := runVersions(ctx, db, &bytes.Buffer{}, []Version{newVersion(5, "orphan", &calls, nil, 99)})

	if err == nil || !strings.Contains(err.Error(), "5") || len(calls) != 0 {
		t.Fatalf("err = %v calls = %v", err, calls)
	}
}

// Feature: 版本化遷移
//
//	Scenario: 正式版本清單可完整套用（go-runtime-skeleton: Data migrations and seed parity）
//	  Given 空資料庫
//	  When 以正式版本清單 Run
//	  Then 每個版本都有非 dirty 的紀錄
func Test_Run_AppliesEveryRegisteredVersion(t *testing.T) {
	ctx, db := openTemporaryDatabase(t)

	if err := Run(ctx, db, &bytes.Buffer{}); err != nil {
		t.Fatalf("Run: %v", err)
	}

	records := listRecords(t, db)
	if len(records) != len(versions) {
		t.Fatalf("%d records for %d versions", len(records), len(versions))
	}
	for _, record := range records {
		if record.Dirty || record.Description == "" {
			t.Fatalf("record %+v", record)
		}
	}
}
