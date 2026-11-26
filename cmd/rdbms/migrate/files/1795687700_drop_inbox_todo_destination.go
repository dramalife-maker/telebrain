package files

import (
	"gorm.io/gorm"
)

// Migrate1795687700 of the inbox todo destination settings, which no longer exist: inbox todos are always local
type Migrate1795687700 struct {
}

// removedDestinationColumns are the app_settings columns of the todo destination, the external MCP server and its token.
var removedDestinationColumns = []string{
	"inbox_todo_destination", "inbox_todo_mcp_name", "inbox_todo_mcp_url", "inbox_todo_mcp_token", "inbox_todo_instruction",
}

// TableName of Migrate
func (*Migrate1795687700) TableName() string { return "app_settings" }

// GetDescription of Migrate
func (*Migrate1795687700) GetDescription() string {
	return "app_settings 移除收件匣待辦目的地的五個欄位（待辦一律寫入本地 mytodo）"
}

// Up of Migrate
func (*Migrate1795687700) Up(db *gorm.DB) error {
	for _, column := range removedDestinationColumns {
		if err := dropColumnIfExists(db, "app_settings", column); err != nil {
			return err
		}
	}
	return nil
}
