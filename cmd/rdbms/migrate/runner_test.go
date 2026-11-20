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

// Feature: 版本化遷移
//
//	Scenario: 失敗的版本留下 dirty 紀錄並中止，之後需人工處理
//	  Given 第二個版本會失敗
//	  When Run 兩次
//	  Then 第一次回傳含版本與原因的錯誤，後續版本不執行，紀錄為 dirty 並帶錯誤文字；第二次直接要求人工處理且不重跑
func Test_Run_StopsOnFailure_KeepsDirtyRecord(t *testing.T) {
	ctx, db := openTemporaryDatabase(t)
	var calls []string
	list := []Version{
		newVersion(1, "ok", &calls, nil),
		newVersion(2, "broken", &calls, errors.New("disk full"), 1),
		newVersion(3, "after", &calls, nil, 2),
	}

	firstErr := runVersions(ctx, db, &bytes.Buffer{}, list)
	callsAfterFirst := slices.Clone(calls)
	secondErr := runVersions(ctx, db, &bytes.Buffer{}, list)

	if firstErr == nil || !strings.Contains(firstErr.Error(), "disk full") || !strings.Contains(firstErr.Error(), "2:") {
		t.Fatalf("first error = %v", firstErr)
	}
	if !slices.Equal(callsAfterFirst, []string{"ok", "broken"}) || !slices.Equal(calls, callsAfterFirst) {
		t.Fatalf("calls = %v (after first run %v)", calls, callsAfterFirst)
	}
	records := listRecords(t, db)
	if len(records) != 2 || !records[1].Dirty || records[1].Log != "disk full" || records[0].Dirty {
		t.Fatalf("records = %+v", records)
	}
	if secondErr == nil || !strings.Contains(secondErr.Error(), "manually") {
		t.Fatalf("second error = %v", secondErr)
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
