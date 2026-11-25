package migrate

import (
	"context"
	"io"
	"testing"

	"telebrain/cmd/rdbms/migrate/files"

	"gorm.io/gorm"
)

const schedulerTimezoneVersion = 1795585952

func upSchedulerTimezone(ctx context.Context, db *gorm.DB) error {
	return db.WithContext(ctx).Transaction(func(tx *gorm.DB) error { return (&files.Migrate1795585952{}).Up(tx) })
}

func settingsSnapshot(ctx context.Context, t *testing.T, db *gorm.DB) []string {
	t.Helper()
	return scanTexts(ctx, t, db, `SELECT mcp_port || '|' || scheduler_poll_interval_seconds || '|' || scheduler_max_lateness_minutes || '|' || heartbeat_interval_minutes || '|' || brain_agent FROM app_settings`)
}

// Feature: 時區欄位移除
//
//	Scenario: 舊庫的 app_settings.scheduler_timezone 被移除，其他設定值不變，foreign_key_check 無輸出，重跑為 no-op（remove-scheduler-timezone: Time zone is fixed to Taiwan time）
//	  Given 升到時區遷移之前的資料庫，app_settings 有 scheduler_timezone 欄位，其他設定為非預設值
//	  When 執行時區遷移，再執行一次
//	  Then 欄位消失；port、輪詢間隔、延遲上限、心跳間隔、大腦 agent 都與之前相同；foreign_key_check 無輸出；第二次執行沒有錯誤且結果相同
func Test_Migrate_SchedulerTimezone_DropsOnlyTheColumn(t *testing.T) {
	ctx, db := migratedBefore(t, schedulerTimezoneVersion)
	execAll(ctx, t, db,
		`ALTER TABLE app_settings ADD COLUMN scheduler_timezone TEXT NOT NULL DEFAULT 'Asia/Taipei'`,
		`INSERT INTO app_settings (id, mcp_port, scheduler_poll_interval_seconds, scheduler_max_lateness_minutes, heartbeat_interval_minutes, brain_agent, scheduler_timezone) VALUES (1, 9100, 77, 12, 5, 'cursor', 'UTC')`)
	hadColumn := listColumns(ctx, t, db, "app_settings")["scheduler_timezone"]
	before := settingsSnapshot(ctx, t, db)

	err := upSchedulerTimezone(ctx, db)
	first := settingsSnapshot(ctx, t, db)
	secondErr := upSchedulerTimezone(ctx, db)
	second := settingsSnapshot(ctx, t, db)

	violations := scanTexts(ctx, t, db, `SELECT "table" FROM pragma_foreign_key_check`)
	if !hadColumn || err != nil || secondErr != nil {
		t.Fatalf("had column %v, up %v, second up %v", hadColumn, err, secondErr)
	}
	if listColumns(ctx, t, db, "app_settings")["scheduler_timezone"] {
		t.Fatal("scheduler_timezone is still there")
	}
	if len(before) != 1 || len(first) != 1 || before[0] != first[0] || second[0] != first[0] || len(violations) != 0 {
		t.Fatalf("before %v, first %v, second %v, violations %v", before, first, second, violations)
	}
}

// Feature: 時區欄位移除
//
//	Scenario: 由新的 schema.sql 建的新庫沒有該欄位，所有遷移照常執行且重跑沒有錯誤（remove-scheduler-timezone: Time zone is fixed to Taiwan time）
//	  Given 空的資料庫
//	  When 只建立初始 schema；另一個空庫執行所有遷移兩次
//	  Then 初始 schema 的 app_settings 就沒有 scheduler_timezone；完整遷移後 app_settings 沒有 scheduler_timezone，仍有 scheduler_poll_interval_seconds；兩次都沒有錯誤
func Test_Migrate_SchedulerTimezone_NewDatabaseHasNoColumn(t *testing.T) {
	initialCtx, initial := migratedBefore(t, 1795181509)
	initialColumns := listColumns(initialCtx, t, initial, "app_settings")
	ctx, db := openTemporaryDatabase(t)

	firstErr := Run(ctx, db, io.Discard)
	secondErr := Run(ctx, db, io.Discard)

	columns := listColumns(ctx, t, db, "app_settings")
	if initialColumns["scheduler_timezone"] || !initialColumns["scheduler_poll_interval_seconds"] {
		t.Fatalf("the initial schema has scheduler_timezone=%v", initialColumns["scheduler_timezone"])
	}
	if firstErr != nil || secondErr != nil || columns["scheduler_timezone"] || !columns["scheduler_poll_interval_seconds"] {
		t.Fatalf("runs %v %v, columns timezone=%v poll=%v", firstErr, secondErr, columns["scheduler_timezone"], columns["scheduler_poll_interval_seconds"])
	}
}
