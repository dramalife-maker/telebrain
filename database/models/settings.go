// Package models holds the GORM models of the SQLite schema.
package models

// Setting is one row of app_settings: a key of the settings registry (domain/settings) with its JSON value. State flags
// have keys that start with state.
type Setting struct {
	Key       string `gorm:"primaryKey"` // 設定 API 的路徑名（小寫），狀態旗標以 state. 開頭
	Value     string // JSON 文字
	UpdatedAt Time   // 最後一次改值的時間
}

// TableName returns the table name.
func (Setting) TableName() string { return "app_settings" }

// ChatAllowed is one allowlisted chat.
type ChatAllowed struct {
	ChatID         int64           `gorm:"primaryKey"`
	UserIDs        JSON[[]int64]   `gorm:"column:user_ids_json"` // 允許的 user id
	RequireMention bool            // 群組是否需要提及才回應
	ThreadIDs      *JSON[[]*int64] `gorm:"column:thread_ids_json"` // 允許的 topic id（空值代表 General）；NULL 為不限
	Label          *string         // 顯示用名稱
	Kind           string          // trusted 或 coworker（同事群組）
	MemoryTags     *JSON[[]string] `gorm:"column:memory_tags_json"` // 同事群組可讀的記憶標籤；NULL 為沒有
}

// TableName returns the table name.
func (ChatAllowed) TableName() string { return "chat_allowed" }

// InboxWhitelist is one watched inbox chat; Kind is "dm" or "group".
type InboxWhitelist struct {
	ChatID       int64 `gorm:"primaryKey"`
	Kind         string
	Label        *string
	AllowAutoAsk bool // 允許自動詢問
}

// TableName returns the table name.
func (InboxWhitelist) TableName() string { return "inbox_whitelist" }

// Provider is one AI Provider: how a tool is launched.
type Provider struct {
	ID      int64                   `gorm:"primaryKey"`
	Kind    string                  // claude-code、cursor、agy、codex
	Name    string                  // 顯示名稱（唯一）
	Command string                  // 指令；空白為 kind 預設
	Args    *JSON[[]string]         `gorm:"column:args_json"` // 啟動參數；NULL 為 kind 預設
	Env     JSON[map[string]string] `gorm:"column:env_json"`  // 附加的環境變數；值是秘密
	// ConfigDir 是 claude-code 的帳號資料夾（CLAUDE_CONFIG_DIR）；空白是這台電腦預設的登入
	ConfigDir string
}

// TableName returns the table name.
func (Provider) TableName() string { return "providers" }

// Agent is one configured agent. Sessions, schedules, followups, advice records and brain.agent refer to it by Name.
type Agent struct {
	ID         int64  `gorm:"primaryKey"` // 建立後不變、刪除後不重用
	Name       string // 唯一
	HomeDir    string // 自訂的家（絕對路徑）；空白是資料庫旁的 agents\<id>
	ProviderID int64
	Model      *string // 模型
	Effort     *string // effort 檔位
	GoodAt     string  // 擅長什麼
	Enabled    bool    // 是否啟用
}

// TableName returns the table name.
func (Agent) TableName() string { return "agents" }

// AgentProject is one project an agent may access.
type AgentProject struct {
	AgentID   int64 `gorm:"primaryKey"`
	ProjectID int64 `gorm:"primaryKey"`
}

// TableName returns the table name.
func (AgentProject) TableName() string { return "agent_projects" }
