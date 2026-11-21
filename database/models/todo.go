package models

// Todo is one row of the todos table.
type Todo struct {
	ID          int64   `gorm:"primaryKey"` // 主鍵
	Title       string  // 標題
	Content     string  // 內文
	Status      string  // 狀態（open / doing / done / cancelled）
	DueAt       *When   // 期限（台灣時間）
	StartAt     *When   // 開始時間（台灣時間）
	TypeID      *int64  // 所屬待辦類型 id
	CompletedAt *Time   // 完成時間
	SourceType  *string // 來源類型
	Source      *string // 來源內容（JSON 或文字）
	Params      *string // 連接器參數 JSON
	CreatedAt   Time    // 建立時間
	UpdatedAt   Time    // 更新時間
}

// TableName returns the table name.
func (Todo) TableName() string { return "todos" }

// TodoType is one row of the todo_types table.
type TodoType struct {
	ID            int64  `gorm:"primaryKey;autoIncrement"` // 主鍵
	Name          string // 類型名稱
	SortOrder     int64  // 顯示排序
	AIInstruction string `gorm:"column:ai_instruction"` // 給大腦的說明
	ConnectorID   *int64 // 綁定的連接器 id
}

// TableName returns the table name.
func (TodoType) TableName() string { return "todo_types" }

// TodoConnector is the part of the todo_connectors table the todo tools read.
type TodoConnector struct {
	ID     int64  `gorm:"primaryKey"` // 主鍵
	Name   string // 連接器名稱
	Params string // 參數定義 JSON
}

// TableName returns the table name.
func (TodoConnector) TableName() string { return "todo_connectors" }

// TodoSyncSetting is the single-row todo_sync_settings table.
type TodoSyncSetting struct {
	ID                 int64  `gorm:"primaryKey"` // 主鍵（單列設定）
	IntervalHours      int64  // 同步間隔（小時）
	DefaultConnectorID *int64 // 預設連接器 id
}

// TableName returns the table name.
func (TodoSyncSetting) TableName() string { return "todo_sync_settings" }
