// Package models holds the GORM models of the SQLite schema shared with the Rust implementation.
package models

// AppSetting is the single-row runtime settings table.
type AppSetting struct {
	ID                             int64 `gorm:"primaryKey"`
	ChatToken                      string
	ChatGroupID                    int64
	ChatAdminID                    int64
	ChatHomeThreadID               *int64
	MCPHost                        string `gorm:"column:mcp_host"`
	MCPPort                        int64  `gorm:"column:mcp_port"`
	MCPToken                       string `gorm:"column:mcp_token"`
	BrainAgent                     string
	BrainModel                     *string
	BrainEffort                    *string
	BrainBriefing                  *string
	OperatorSalutation             *string
	BrainSessionResetAfterHours    int64
	BrainDocDownloadRetentionHours int64
	SchedulerPollIntervalSeconds   int64
	SchedulerMaxLatenessMinutes    int64
	SchedulerTimezone              string
	InboxDigestTimesJSON           string `gorm:"column:inbox_digest_times_json"`
	InboxRawRetentionDays          int64
	InboxSummaryRetentionDays      int64
	InboxProcessedRetentionDays    int64
	HeartbeatEnabled               int64
	HeartbeatIntervalMinutes       int64
	HeartbeatActiveHours           *string
	InboxUserClientConfigured      int64
	InboxUserClientAPIID           *int64 `gorm:"column:inbox_user_client_api_id"`
	InboxUserClientAPIHash         string `gorm:"column:inbox_user_client_api_hash"`
	InboxTodoDestination           string
	InboxTodoMCPName               string `gorm:"column:inbox_todo_mcp_name"`
	InboxTodoMCPURL                string `gorm:"column:inbox_todo_mcp_url"`
	InboxTodoMCPToken              string `gorm:"column:inbox_todo_mcp_token"`
	InboxTodoInstruction           string
	InboxAdviceEnabled             int64
}

// TableName returns the table name.
func (AppSetting) TableName() string { return "app_settings" }

// ChatAllowed is one allowlisted chat.
type ChatAllowed struct {
	ChatID         int64  `gorm:"primaryKey"`
	UserIDsJSON    string `gorm:"column:user_ids_json"`
	RequireMention int64
	ThreadIDsJSON  *string `gorm:"column:thread_ids_json"`
	Label          *string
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

// Agent is one configured agent CLI.
type Agent struct {
	Name     string `gorm:"primaryKey"`
	Profile  string
	Command  string
	ArgsJSON *string `gorm:"column:args_json"`
	Model    *string
	Effort   *string
	GoodAt   string
	Enabled  int64
}

// TableName returns the table name.
func (Agent) TableName() string { return "agents" }
