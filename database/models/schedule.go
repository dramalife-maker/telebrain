package models

// Schedule is one row of the schedules table.
type Schedule struct {
	ID              int64   `gorm:"primaryKey;autoIncrement"` // 主鍵
	Title           string  // 標題
	Kind            string  // static／agent
	Prompt          string  // 內容
	Cron            string  // cron 運算式或一次性的本地時間
	IsRecurring     bool    // 週期排程
	NextRun         *Time   // 下次執行
	Status          string  // active／done
	ChatID          int64   // 目標聊天
	MessageThreadID *int64  // 目標話題
	Sphere          string  // personal／work
	ProjectID       *int64  // 專案
	AgentType       *string // agent 名稱
	AgentModel      *string // model 覆寫
	PausedAt        *Time   // 暫停時間
	LastRunAt       *Time   // 最近一次執行
	LastResult      *string // ok／failed／skipped
	LastError       *string // 失敗原因
	CreatedAt       Time    // 建立時間
}

// TableName returns the table name.
func (Schedule) TableName() string { return "schedules" }
