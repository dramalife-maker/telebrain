package models

// TodoConnectorRecord is one row of the todo_connectors table with every column.
type TodoConnectorRecord struct {
	ID         int64   `gorm:"primaryKey;autoIncrement"` // 主鍵
	Name       string  `gorm:"column:name"`              // 連接器名稱（唯一）
	Enabled    bool    `gorm:"column:enabled"`           // 是否啟用
	URL        string  `gorm:"column:url"`               // 外部 MCP 網址
	Token      string  `gorm:"column:token"`             // 外部 MCP token（明文，API 不回傳）
	CreateTool string  `gorm:"column:create_tool"`       // 新增工具名稱
	CreateArgs string  `gorm:"column:create_args"`       // 新增參數範本 JSON
	IDPath     string  `gorm:"column:id_path"`           // 外部編號路徑
	UpdateTool *string `gorm:"column:update_tool"`       // 更新工具名稱
	UpdateArgs *string `gorm:"column:update_args"`       // 更新參數範本 JSON
	StatusMap  string  `gorm:"column:status_map"`        // 狀態對應 JSON
	Params     string  `gorm:"column:params"`            // 參數定義 JSON 陣列
}

// TableName returns the table name.
func (TodoConnectorRecord) TableName() string { return "todo_connectors" }

// TodoSyncLink is one row of the todo_sync_links table.
type TodoSyncLink struct {
	TodoID      int64   `gorm:"column:todo_id;primaryKey"`      // 待辦
	ConnectorID int64   `gorm:"column:connector_id;primaryKey"` // 連接器
	ExternalID  *string `gorm:"column:external_id"`             // 外部編號
	ArgsHash    string  `gorm:"column:args_hash"`               // 最近一次成功推送的參數雜湊
	LastPushAt  *Time   `gorm:"column:last_push_at"`            // 最近一次推送時間
	Active      bool    `gorm:"column:active"`                  // 目前使用的連結
	LastError   *string `gorm:"column:last_error"`              // 最近一次錯誤
}

// TableName returns the table name.
func (TodoSyncLink) TableName() string { return "todo_sync_links" }

// TodoSyncRun is one row of the todo_sync_runs table.
type TodoSyncRun struct {
	ConnectorID int64   `gorm:"column:connector_id;primaryKey"` // 連接器
	StartedAt   *Time   `gorm:"column:started_at"`              // 開始時間
	EndedAt     *Time   `gorm:"column:ended_at"`                // 結束時間
	Successes   int64   `gorm:"column:successes"`               // 成功筆數
	Failures    int64   `gorm:"column:failures"`                // 失敗筆數
	LastError   *string `gorm:"column:last_error"`              // 最近一次錯誤
}

// TableName returns the table name.
func (TodoSyncRun) TableName() string { return "todo_sync_runs" }
