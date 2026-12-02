package migrate

import (
	"context"
	"io"
	"slices"
	"testing"

	"telebrain/cmd/rdbms/migrate/files"

	"gorm.io/gorm"
)

// onboardingDismissedVersion is the migration that added the dismissal of the next-steps checklist to the wide table.
const onboardingDismissedVersion = 1796132200

const (
	dismissedColumn = "onboarding_checklist_dismissed"
	dismissedRow    = `SELECT mcp_port || '|' || onboarding_checklist_dismissed FROM app_settings`
	dismiss         = `UPDATE app_settings SET onboarding_checklist_dismissed = 1`
)

func upOnboardingDismissed(ctx context.Context, db *gorm.DB) error {
	return db.WithContext(ctx).Transaction(func(tx *gorm.DB) error { return (&files.Migrate1796132200{}).Up(tx) })
}

// Feature: 下一步清單的收起狀態欄位
//
//	Scenario: 舊的寬表補上欄位、既有列為 0、只接受 0 或 1，重跑不改已寫入的值（settings-sqlite-store: Migration converts the wide app_settings row to key-value rows）
//	  Given 沒有這個欄位、有一列設定的寬表
//	  When 執行這個遷移；寫入 2 與 1；再執行一次
//	  Then 補上後該列為 0；寫 2 被拒；寫 1 成功；第二次沒有錯誤且仍為 1
func Test_Migrate_OnboardingDismissed_AddsTheColumnToTheWideTable(t *testing.T) {
	ctx, db := migratedBefore(t, onboardingDismissedVersion)
	useLegacyAppSettings(ctx, t, db, dismissedColumn)
	legacyRow(ctx, t, db, `mcp_port`, `9100`)

	err := upOnboardingDismissed(ctx, db)

	upgraded := readText(ctx, t, db, dismissedRow)
	invalidErr := db.WithContext(ctx).Exec(`UPDATE app_settings SET onboarding_checklist_dismissed = 2`).Error
	execAll(ctx, t, db, dismiss)
	againErr := upOnboardingDismissed(ctx, db)

	again := readText(ctx, t, db, dismissedRow)
	if err != nil || againErr != nil || invalidErr == nil || !slices.Equal(upgraded, []string{"9100|0"}) || !slices.Equal(again, []string{"9100|1"}) {
		t.Fatalf("up %v, upgraded %v, writing 2: %v, second up %v, after it %v", err, upgraded, invalidErr, againErr, again)
	}
}

// Feature: 下一步清單的收起狀態欄位
//
//	Scenario: app_settings 已經是 key-value 時，這個遷移不加欄位
//	  Given 執行過所有遷移的新庫
//	  When 再執行這個遷移
//	  Then 沒有錯誤，app_settings 仍只有 key、value、updated_at
func Test_Migrate_OnboardingDismissed_LeavesTheKeyValueTableAlone(t *testing.T) {
	ctx, db := openTemporaryDatabase(t)
	if err := Run(ctx, db, io.Discard); err != nil {
		t.Fatal(err)
	}

	err := upOnboardingDismissed(ctx, db)

	if columns := listColumns(ctx, t, db, "app_settings"); err != nil || len(columns) != 3 || columns[dismissedColumn] {
		t.Fatalf("err %v, columns %v", err, columns)
	}
}
