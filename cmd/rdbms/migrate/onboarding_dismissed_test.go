package migrate

import (
	"io"
	"slices"
	"testing"

	"telebrain/cmd/rdbms/migrate/files"
)

// onboardingDismissedVersion is the migration that adds the dismissal of the next-steps checklist.
const onboardingDismissedVersion = 1796132200

const (
	dismissedColumn = "onboarding_checklist_dismissed"
	dismissedRow    = `SELECT mcp_port || '|' || onboarding_checklist_dismissed FROM app_settings`
	dismiss         = `UPDATE app_settings SET onboarding_checklist_dismissed = 1`
	insertSettings  = `INSERT INTO app_settings (id, mcp_port) VALUES (1, 9100)`
)

// Feature: 下一步清單的收起狀態欄位
//
//	Scenario: 新庫有欄位、預設 0，只接受 0 或 1，遷移重跑沒有錯誤（setup-wizard: Completion view and next steps checklist）
//	  Given 空的資料庫跑完所有遷移兩次
//	  When 新增設定列，再分別寫入 2 與 1
//	  Then 新列為 0；寫 2 被拒；寫 1 成功
func Test_Migrate_OnboardingDismissed_NewDatabaseDefaultsToZero(t *testing.T) {
	ctx, db := openTemporaryDatabase(t)
	firstErr := Run(ctx, db, io.Discard)
	secondErr := Run(ctx, db, io.Discard)
	if firstErr != nil || secondErr != nil {
		t.Fatalf("runs %v %v", firstErr, secondErr)
	}
	if !listColumns(ctx, t, db, "app_settings")[dismissedColumn] {
		t.Fatalf("app_settings has no %s", dismissedColumn)
	}
	execAll(ctx, t, db, insertSettings)
	fresh := readText(ctx, t, db, dismissedRow)

	invalidErr := db.WithContext(ctx).Exec(`UPDATE app_settings SET onboarding_checklist_dismissed = 2`).Error
	execAll(ctx, t, db, dismiss)

	dismissed := readText(ctx, t, db, dismissedRow)
	if !slices.Equal(fresh, []string{"9100|0"}) || invalidErr == nil || !slices.Equal(dismissed, []string{"9100|1"}) {
		t.Fatalf("fresh %v, writing 2: %v, dismissed %v", fresh, invalidErr, dismissed)
	}
}

// Feature: 下一步清單的收起狀態欄位
//
//	Scenario: 舊庫補上欄位、既有列為 0 且其他值不變；重跑不改已寫入的值（setup-wizard: Completion view and next steps checklist）
//	  Given 升到本遷移之前、app_settings 沒有這個欄位且有一列設定的資料庫
//	  When 執行遷移；把值設為 1 後再執行一次
//	  Then 第一次後該列為 0；第二次沒有錯誤且仍為 1
func Test_Migrate_OnboardingDismissed_AddsTheColumnToAnOlderDatabase(t *testing.T) {
	ctx, db := migratedBefore(t, onboardingDismissedVersion)
	// the initial schema of this version creates the column; the former one did not
	if listColumns(ctx, t, db, "app_settings")[dismissedColumn] {
		execAll(ctx, t, db, `ALTER TABLE app_settings DROP COLUMN `+dismissedColumn)
	}
	execAll(ctx, t, db, insertSettings)

	if err := Run(ctx, db, io.Discard); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if !listColumns(ctx, t, db, "app_settings")[dismissedColumn] {
		t.Fatalf("app_settings has no %s", dismissedColumn)
	}
	upgraded := readText(ctx, t, db, dismissedRow)
	execAll(ctx, t, db, dismiss)
	againErr := (&files.Migrate1796132200{}).Up(db.WithContext(ctx))

	again := readText(ctx, t, db, dismissedRow)
	if !slices.Equal(upgraded, []string{"9100|0"}) || againErr != nil || !slices.Equal(again, []string{"9100|1"}) {
		t.Fatalf("upgraded %v, second up %v, after it %v", upgraded, againErr, again)
	}
}
