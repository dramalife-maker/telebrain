package models

// Todo is one row of the todos table; created_at and updated_at are left to the database.
type Todo struct {
	ID          int64 `gorm:"primaryKey"`
	Title       string
	Content     string
	Status      string
	DueAt       *string
	StartAt     *string
	TypeID      *int64
	CompletedAt *string
	SourceType  *string
	Source      *string
	Params      *string
}

// TableName returns the table name.
func (Todo) TableName() string { return "todos" }

// TodoType is one row of the todo_types table.
type TodoType struct {
	ID            int64 `gorm:"primaryKey;autoIncrement"`
	Name          string
	SortOrder     int64
	AIInstruction string `gorm:"column:ai_instruction"`
	ConnectorID   *int64
}

// TableName returns the table name.
func (TodoType) TableName() string { return "todo_types" }

// TodoConnector is the part of the todo_connectors table the todo tools read.
type TodoConnector struct {
	ID     int64 `gorm:"primaryKey"`
	Name   string
	Params string
}

// TableName returns the table name.
func (TodoConnector) TableName() string { return "todo_connectors" }

// TodoSyncSetting is the single-row todo_sync_settings table.
type TodoSyncSetting struct {
	ID                 int64 `gorm:"primaryKey"`
	IntervalHours      int64
	DefaultConnectorID *int64
}

// TableName returns the table name.
func (TodoSyncSetting) TableName() string { return "todo_sync_settings" }
