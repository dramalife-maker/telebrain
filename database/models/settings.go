// Package models holds the GORM models of the SQLite schema shared with the Rust implementation.
package models

// AppSetting is the single-row runtime settings table.
type AppSetting struct {
	ID                 int64            `gorm:"primaryKey"`                     // 主鍵（單列設定）
	Chat               ChatSetting      `gorm:"embedded;embeddedPrefix:chat_"`  // 聊天（Telegram bot）
	MCP                MCPSetting       `gorm:"embedded;embeddedPrefix:mcp_"`   // 本機 MCP HTTP 服務
	Brain              BrainSetting     `gorm:"embedded;embeddedPrefix:brain_"` // 大腦
	OperatorSalutation *string          // 對操作者的稱呼
	Scheduler          SchedulerSetting `gorm:"embedded;embeddedPrefix:scheduler_"` // 排程
	Inbox              InboxSetting     `gorm:"embedded;embeddedPrefix:inbox_"`     // 收件匣
	Heartbeat          HeartbeatSetting `gorm:"embedded;embeddedPrefix:heartbeat_"` // 心跳
}

// TableName returns the table name.
func (AppSetting) TableName() string { return "app_settings" }

// ChatSetting holds the chat_* columns of app_settings.
type ChatSetting struct {
	Token        string // Telegram bot token
	GroupID      int64  // 家用 chat id
	AdminID      int64  // 可下 slash 指令的管理員 user id
	HomeThreadID *int64 // 家用 chat 的主場 topic id
}

// MCPSetting holds the mcp_* columns of app_settings.
type MCPSetting struct {
	Host  string // MCP HTTP 監聽主機
	Port  int64  // MCP HTTP 監聽埠
	Token string // MCP 存取 token
}

// BrainSetting holds the brain_* columns of app_settings.
type BrainSetting struct {
	Agent                     string  // 大腦使用的 agent 名稱
	Model                     *string // 大腦模型
	Effort                    *string // 大腦 effort 檔位
	Briefing                  *string // 大腦 briefing 文案
	SessionResetAfterHours    int64   // 大腦 session 閒置多久後重置（小時）
	DocDownloadRetentionHours int64   // 大腦下載文件保留時數
}

// SchedulerSetting holds the scheduler_* columns of app_settings.
type SchedulerSetting struct {
	PollIntervalSeconds int64 // 排程輪詢間隔（秒）
	MaxLatenessMinutes  int64 // 排程最大可延遲分鐘數
}

// InboxSetting holds the inbox_* columns of app_settings.
type InboxSetting struct {
	DigestTimes            JSON[[]string] `gorm:"column:digest_times_json"` // 摘要推播時點（HH:MM）
	RawRetentionDays       int64          // 原始訊息保留天數
	SummaryRetentionDays   int64          // 摘要保留天數
	ProcessedRetentionDays int64          // 已處理訊息保留天數
	UserClientConfigured   bool           // user client 是否已設定
	UserClientAPIID        *int64         `gorm:"column:user_client_api_id"`   // Telegram user client API id
	UserClientAPIHash      string         `gorm:"column:user_client_api_hash"` // Telegram user client API hash
	AdviceEnabled          bool           // 是否啟用建議
}

// HeartbeatSetting holds the heartbeat_* columns of app_settings.
type HeartbeatSetting struct {
	Enabled         bool    // 是否啟用心跳
	IntervalMinutes int64   // 心跳間隔（分鐘）
	ActiveHours     *string // 作用時段（HH:MM-HH:MM，空為全天）
}

// ChatAllowed is one allowlisted chat.
type ChatAllowed struct {
	ChatID         int64           `gorm:"primaryKey"`
	UserIDs        JSON[[]int64]   `gorm:"column:user_ids_json"` // 允許的 user id
	RequireMention bool            // 群組是否需要提及才回應
	ThreadIDs      *JSON[[]*int64] `gorm:"column:thread_ids_json"` // 允許的 topic id（空值代表 General）；NULL 為不限
	Label          *string         // 顯示用名稱
}

// TableName returns the table name.
func (ChatAllowed) TableName() string { return "chat_allowed" }

// InboxWhitelist is one watched inbox chat; Kind is "dm" or "group".
type InboxWhitelist struct {
	ChatID int64 `gorm:"primaryKey"`
	Kind   string
	Label  *string
}

// TableName returns the table name.
func (InboxWhitelist) TableName() string { return "inbox_whitelist" }

// Provider is one AI Provider: how a tool is launched.
type Provider struct {
	ID      int64                   `gorm:"primaryKey"`
	Kind    string                  // claude-code、cursor、agy、kiro、codex
	Name    string                  // 顯示名稱（唯一）
	Command string                  // 指令；空白為 kind 預設
	Args    *JSON[[]string]         `gorm:"column:args_json"` // 啟動參數；NULL 為 kind 預設
	Env     JSON[map[string]string] `gorm:"column:env_json"`  // 附加的環境變數；值是秘密
}

// TableName returns the table name.
func (Provider) TableName() string { return "providers" }

// Agent is one configured agent.
type Agent struct {
	Name       string `gorm:"primaryKey"`
	ProviderID int64
	Model      *string // 模型
	Effort     *string // effort 檔位
	GoodAt     string  // 擅長什麼
	Enabled    bool    // 是否啟用
}

// TableName returns the table name.
func (Agent) TableName() string { return "agents" }
