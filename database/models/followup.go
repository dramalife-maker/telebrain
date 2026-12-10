package models

// Followup is one row of the followups table.
type Followup struct {
	ID              int64   `gorm:"primaryKey;autoIncrement"` // 主鍵
	Title           string  // 標題
	Prompt          string  // 查詢指引
	ChatID          int64   // 目標聊天
	MessageThreadID *int64  // 目標話題
	AgentType       string  // agent 名稱
	AgentModel      *string // model 覆寫
	NextRun         Time    // 下次檢查
	IntervalSeconds int64   // 檢查間隔
	AttemptCount    int64   // 已檢查次數
	Status          string  // active／done／abandoned
	ResultSummary   *string // 最終結果
	BrainNotified   bool    // 結果已交給 brain
	AdviceID        *int64  // 來源建議
	CreatedAt       Time    // 建立時間
}

// TableName returns the table name.
func (Followup) TableName() string { return "followups" }
