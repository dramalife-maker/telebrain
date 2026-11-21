package models

// Project is one row of the projects table.
type Project struct {
	ID           int64   `gorm:"primaryKey;autoIncrement"` // 主鍵
	Name         string  // 專案名稱（唯一）
	Path         string  // 工作目錄（絕對路徑）
	Aliases      string  // 別名 JSON 陣列
	Writable     bool    // 可寫
	Description  string  // 說明
	Enabled      bool    // 啟用
	SystemPrompt *string // 專案預設 system prompt
	CreatedAt    Time    // 建立時間
}

// TableName returns the table name.
func (Project) TableName() string { return "projects" }
