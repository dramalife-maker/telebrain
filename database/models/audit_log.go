package models

// AuditLog is one row of the audit_log table.
type AuditLog struct {
	ID        int64  `gorm:"primaryKey;autoIncrement"` // 主鍵
	Content   string // 稽核內容
	CreatedAt Time   // 建立時間（台灣時間）
}

// TableName returns the table name.
func (AuditLog) TableName() string { return "audit_log" }
