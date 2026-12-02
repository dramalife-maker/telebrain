package migrate

import (
	"context"
	"io"
	"testing"

	"telebrain/cmd/rdbms/migrate/files"

	"gorm.io/gorm"
)

const inboxTodoDestinationVersion = 1795687700

var destinationColumns = []string{"inbox_todo_destination", "inbox_todo_mcp_name", "inbox_todo_mcp_url", "inbox_todo_mcp_token", "inbox_todo_instruction"}

func upInboxTodoDestination(ctx context.Context, db *gorm.DB) error {
	return db.WithContext(ctx).Transaction(func(tx *gorm.DB) error { return (&files.Migrate1795687700{}).Up(tx) })
}

// Feature: 收件匣待辦目的地欄位移除
//
//	Scenario: 舊庫 app_settings 的五個目的地欄位被移除，其他設定值不變，沒有 CHECK／索引／觸發器／檢視引用它們，foreign_key_check 無輸出，重跑為 no-op（remove-inbox-todo-destination: Confirmed inbox items are always written to mytodo）
//	  Given 升到目的地遷移之前的資料庫，app_settings 有五個目的地欄位（值為 mcp_agent、名稱、網址、token、指示），其他設定為非預設值
//	  When 執行目的地遷移，再執行一次
//	  Then 五個欄位消失；port、輪詢間隔、延遲上限、心跳間隔、大腦 agent、白名單相關設定都與之前相同；schema 裡除了 app_settings 的資料表定義之外沒有物件提到這些欄位；foreign_key_check 無輸出；第二次執行沒有錯誤且結果相同
func Test_Migrate_InboxTodoDestination_DropsOnlyTheFiveColumns(t *testing.T) {
	ctx, db := migratedBefore(t, inboxTodoDestinationVersion)
	useLegacyAppSettings(ctx, t, db)
	for _, column := range destinationColumns {
		execAll(ctx, t, db, `ALTER TABLE app_settings ADD COLUMN `+column+` TEXT NOT NULL DEFAULT ''`)
	}
	execAll(ctx, t, db, `INSERT INTO app_settings (id, mcp_port, scheduler_poll_interval_seconds, scheduler_max_lateness_minutes, heartbeat_interval_minutes, brain_agent,
		inbox_todo_destination, inbox_todo_mcp_name, inbox_todo_mcp_url, inbox_todo_mcp_token, inbox_todo_instruction)
		VALUES (1, 9100, 77, 12, 5, 'cursor', 'mcp_agent', 'notion', 'http://127.0.0.1:9/mcp', 'secret', '寫進收件匣')`)
	before := settingsSnapshot(ctx, t, db)
	columnsBefore := listColumns(ctx, t, db, "app_settings")
	referencing := scanTexts(ctx, t, db, `SELECT name FROM sqlite_master WHERE name != 'app_settings' AND sql LIKE '%inbox_todo_%'`)

	err := upInboxTodoDestination(ctx, db)
	first := settingsSnapshot(ctx, t, db)
	secondErr := upInboxTodoDestination(ctx, db)
	second := settingsSnapshot(ctx, t, db)

	violations := scanTexts(ctx, t, db, `SELECT "table" FROM pragma_foreign_key_check`)
	if err != nil || secondErr != nil {
		t.Fatalf("up %v, second up %v", err, secondErr)
	}
	columnsAfter := listColumns(ctx, t, db, "app_settings")
	for _, column := range destinationColumns {
		if !columnsBefore[column] || columnsAfter[column] {
			t.Fatalf("%s: before %v, after %v", column, columnsBefore[column], columnsAfter[column])
		}
	}
	if len(referencing) != 0 {
		t.Fatalf("objects that reference the destination columns: %v", referencing)
	}
	if len(before) != 1 || len(first) != 1 || before[0] != first[0] || second[0] != first[0] || len(violations) != 0 {
		t.Fatalf("before %v, first %v, second %v, violations %v", before, first, second, violations)
	}
}

// Feature: 收件匣待辦目的地欄位移除
//
//	Scenario: 由新的 schema.sql 建的新庫沒有這五個欄位，所有遷移照常執行且重跑沒有錯誤（remove-inbox-todo-destination: Confirmed inbox items are always written to mytodo）
//	  Given 空的資料庫
//	  When 只建立初始 schema；另一個空庫執行所有遷移兩次
//	  Then 初始 schema 的 app_settings 與完整遷移後的 app_settings 都沒有這五個欄位；兩次都沒有錯誤
func Test_Migrate_InboxTodoDestination_NewDatabaseHasNoColumns(t *testing.T) {
	initialCtx, initial := migratedBefore(t, 1795181509)
	initialColumns := listColumns(initialCtx, t, initial, "app_settings")
	ctx, db := openTemporaryDatabase(t)

	firstErr := Run(ctx, db, io.Discard)
	secondErr := Run(ctx, db, io.Discard)

	columns := listColumns(ctx, t, db, "app_settings")
	if firstErr != nil || secondErr != nil {
		t.Fatalf("runs %v %v", firstErr, secondErr)
	}
	for _, column := range destinationColumns {
		if initialColumns[column] || columns[column] {
			t.Fatalf("%s: initial schema %v, after all migrations %v", column, initialColumns[column], columns[column])
		}
	}
	if !columns["key"] || len(columns) != 3 {
		t.Fatalf("app_settings is not the key-value table: %v", columns)
	}
}
