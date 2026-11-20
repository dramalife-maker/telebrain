// Package settings holds the runtime configuration model and its pure rules.
package settings

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
)

//go:embed default_briefing.txt
var defaultBrainBriefing string

// DefaultBrainBriefing returns the built-in brain briefing template.
func DefaultBrainBriefing() string { return defaultBrainBriefing }

// ProfileName selects the agent CLI profile.
type ProfileName string

// Supported agent profiles.
const (
	ProfileClaudeCode ProfileName = "claude-code"
	ProfileCursor     ProfileName = "cursor"
	ProfileKiro       ProfileName = "kiro"
	ProfileCodex      ProfileName = "codex"
	ProfileAgy        ProfileName = "agy"
)

// UnmarshalJSON rejects unknown profile names.
func (profile *ProfileName) UnmarshalJSON(data []byte) error {
	var name string
	if err := json.Unmarshal(data, &name); err != nil {
		return err
	}
	switch ProfileName(name) {
	case ProfileClaudeCode, ProfileCursor, ProfileKiro, ProfileCodex, ProfileAgy:
		*profile = ProfileName(name)
		return nil
	}
	return newUnknownVariantError(name, string(ProfileClaudeCode), string(ProfileCursor), string(ProfileKiro), string(ProfileCodex), string(ProfileAgy))
}

// TodoDestination selects where confirmed inbox todos are written.
type TodoDestination string

// Supported todo destinations.
const (
	TodoDestinationMyTodo   TodoDestination = "mytodo"
	TodoDestinationMCPAgent TodoDestination = "mcp_agent"
)

// UnmarshalJSON rejects unknown destinations.
func (destination *TodoDestination) UnmarshalJSON(data []byte) error {
	var name string
	if err := json.Unmarshal(data, &name); err != nil {
		return err
	}
	switch TodoDestination(name) {
	case TodoDestinationMyTodo, TodoDestinationMCPAgent:
		*destination = TodoDestination(name)
		return nil
	}
	return newUnknownVariantError(name, string(TodoDestinationMyTodo), string(TodoDestinationMCPAgent))
}

// Config is the full runtime configuration; its JSON form is the settings API contract.
type Config struct {
	Chat      ChatConfig             `json:"chat"`
	MCP       MCPConfig              `json:"mcp"`
	Brain     BrainConfig            `json:"brain"`
	Scheduler SchedulerConfig        `json:"scheduler"`
	Inbox     InboxConfig            `json:"inbox"`
	Heartbeat HeartbeatConfig        `json:"heartbeat"`
	Agents    map[string]AgentConfig `json:"agents"`
}

// ChatConfig describes the Telegram bot and who may talk to it.
type ChatConfig struct {
	Platform     string               `json:"platform"`
	Token        string               `json:"token"`
	Allowed      map[int64]ChatAccess `json:"allowed"`
	GroupID      int64                `json:"group_id"`
	AdminID      int64                `json:"admin_id"`
	HomeThreadID *int64               `json:"home_thread_id"`
}

// ChatAccess is the allowlist entry of one chat. A nil ThreadIDs allows every
// topic; a nil element inside it allows the General topic.
type ChatAccess struct {
	UserIDs        []int64  `json:"user_ids"`
	RequireMention bool     `json:"require_mention"`
	ThreadIDs      []*int64 `json:"thread_ids"`
	Label          *string  `json:"label,omitempty"`
}

// MCPConfig describes the local HTTP listener.
type MCPConfig struct {
	Host  string `json:"host"`
	Port  uint16 `json:"port"`
	Token string `json:"token"`
}

// BrainConfig describes the main conversation agent.
type BrainConfig struct {
	Agent                     string  `json:"agent"`
	Model                     *string `json:"model"`
	Effort                    *string `json:"effort"`
	Briefing                  *string `json:"briefing"`
	OperatorSalutation        *string `json:"operator_salutation"`
	SessionResetAfterHours    uint64  `json:"session_reset_after_hours"`
	DocDownloadRetentionHours uint64  `json:"doc_download_retention_hours"`
}

// SchedulerConfig describes the schedule runner.
type SchedulerConfig struct {
	PollIntervalSeconds uint64 `json:"poll_interval_seconds"`
	MaxLatenessMinutes  uint64 `json:"max_lateness_minutes"`
	Timezone            string `json:"timezone"`
}

// InboxWhitelistEntry is one watched chat with an optional display label.
type InboxWhitelistEntry struct {
	ChatID int64   `json:"chat_id"`
	Label  *string `json:"label,omitempty"`
}

// InboxConfig describes the inbox secretary.
type InboxConfig struct {
	DigestTimes            []string              `json:"digest_times"`
	RawRetentionDays       uint32                `json:"raw_retention_days"`
	SummaryRetentionDays   uint32                `json:"summary_retention_days"`
	ProcessedRetentionDays uint32                `json:"processed_retention_days"`
	DMWhitelist            []InboxWhitelistEntry `json:"dm_whitelist"`
	GroupWhitelist         []InboxWhitelistEntry `json:"group_whitelist"`
	UserClientConfigured   bool                  `json:"user_client_configured"`
	UserClientAPIID        *int32                `json:"user_client_api_id"`
	UserClientAPIHash      string                `json:"user_client_api_hash"`
	TodoDestination        TodoDestination       `json:"todo_destination"`
	TodoMCPName            string                `json:"todo_mcp_name"`
	TodoMCPURL             string                `json:"todo_mcp_url"`
	TodoMCPToken           string                `json:"todo_mcp_token"`
	TodoInstruction        string                `json:"todo_instruction"`
	AdviceEnabled          bool                  `json:"advice_enabled"`
}

// HeartbeatConfig describes the periodic wake-up of the brain.
type HeartbeatConfig struct {
	Enabled         bool    `json:"enabled"`
	IntervalMinutes uint64  `json:"interval_minutes"`
	ActiveHours     *string `json:"active_hours,omitempty"`
}

// AgentConfig describes one agent CLI. A nil Args means the profile default.
type AgentConfig struct {
	Command string      `json:"command"`
	Args    []string    `json:"args"`
	Model   *string     `json:"model"`
	Effort  *string     `json:"effort"`
	GoodAt  string      `json:"good_at"`
	Enabled bool        `json:"enabled"`
	Profile ProfileName `json:"profile"`
}

var defaultDigestTimes = []string{"12:30", "20:00"}

// NewFirstRunConfig returns the template shown before any settings exist.
func NewFirstRunConfig() Config {
	return Config{
		Chat:      newDefaultChat(),
		MCP:       newDefaultMCP(),
		Brain:     newDefaultBrain(),
		Scheduler: newDefaultScheduler(),
		Inbox:     newDefaultInbox(),
		Heartbeat: newDefaultHeartbeat(),
		Agents: map[string]AgentConfig{
			"claude-code": {Command: "claude-agent-acp", Enabled: true, Profile: ProfileClaudeCode},
		},
	}
}

func newDefaultChat() ChatConfig {
	return ChatConfig{Platform: "telegram", Allowed: map[int64]ChatAccess{}}
}

func newDefaultMCP() MCPConfig { return MCPConfig{Host: "127.0.0.1", Port: 8765} }

func newDefaultBrain() BrainConfig {
	return BrainConfig{Agent: "claude-code", SessionResetAfterHours: 6, DocDownloadRetentionHours: 168}
}

func newDefaultScheduler() SchedulerConfig {
	return SchedulerConfig{PollIntervalSeconds: 30, MaxLatenessMinutes: 30, Timezone: "Asia/Taipei"}
}

func newDefaultInbox() InboxConfig {
	return InboxConfig{
		DigestTimes:            append([]string(nil), defaultDigestTimes...),
		RawRetentionDays:       30,
		SummaryRetentionDays:   60,
		ProcessedRetentionDays: 7,
		DMWhitelist:            []InboxWhitelistEntry{},
		GroupWhitelist:         []InboxWhitelistEntry{},
		TodoDestination:        TodoDestinationMyTodo,
	}
}

func newDefaultHeartbeat() HeartbeatConfig { return HeartbeatConfig{IntervalMinutes: 30} }

// NormalizeDigestTimes trims entries and falls back to the defaults when none remain.
func NormalizeDigestTimes(times []string) []string {
	var cleaned []string
	for _, entry := range times {
		if trimmed := strings.TrimSpace(entry); trimmed != "" {
			cleaned = append(cleaned, trimmed)
		}
	}
	if len(cleaned) == 0 {
		return append([]string(nil), defaultDigestTimes...)
	}
	return cleaned
}

// formatExpected lists names the way the Rust implementation's JSON errors do.
func formatExpected(names []string) string {
	quoted := make([]string, len(names))
	for index, name := range names {
		quoted[index] = "`" + name + "`"
	}
	switch len(quoted) {
	case 1:
		return quoted[0]
	case 2:
		return quoted[0] + " or " + quoted[1]
	default:
		return "one of " + strings.Join(quoted, ", ")
	}
}

func newUnknownVariantError(value string, variants ...string) error {
	return fmt.Errorf("unknown variant `%s`, expected %s", value, formatExpected(variants))
}

// jsonFieldNames returns the JSON field names of the struct target points to, in declaration order.
func jsonFieldNames(target any) []string {
	structType := reflect.TypeOf(target).Elem()
	names := make([]string, 0, structType.NumField())
	for index := 0; index < structType.NumField(); index++ {
		if name, _, _ := strings.Cut(structType.Field(index).Tag.Get("json"), ","); name != "" && name != "-" {
			names = append(names, name)
		}
	}
	return names
}

// rejectUnknownField fails with "unknown field `x`, expected ..." for the first object key, in input order, that target does not declare.
func rejectUnknownField(data []byte, target any) error {
	known := map[string]bool{}
	names := jsonFieldNames(target)
	for _, name := range names {
		known[name] = true
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	if _, err := decoder.Token(); err != nil {
		return err
	}
	for decoder.More() {
		keyToken, err := decoder.Token()
		if err != nil {
			return err
		}
		key, _ := keyToken.(string)
		if !known[key] {
			return fmt.Errorf("unknown field `%s`, expected %s", key, formatExpected(names))
		}
		var skipped json.RawMessage
		if err := decoder.Decode(&skipped); err != nil {
			return err
		}
	}
	return nil
}

// decodeStrict decodes data into target rejecting unknown fields.
func decodeStrict(data []byte, target any) error {
	if err := rejectUnknownField(data, target); err != nil {
		return err
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	return decoder.Decode(target)
}

// requireFields fails with "missing field `name`" for the first name, in the given order, absent from the JSON object.
func requireFields(data []byte, names ...string) error {
	var present map[string]json.RawMessage
	if err := json.Unmarshal(data, &present); err != nil {
		return err
	}
	for _, name := range names {
		if _, isPresent := present[name]; !isPresent {
			return fmt.Errorf("missing field `%s`", name)
		}
	}
	return nil
}

// UnmarshalJSON decodes strictly, taking defaults for omitted fields.
func (config *Config) UnmarshalJSON(data []byte) error {
	type plain Config
	decoded := plain{
		Chat: newDefaultChat(), MCP: newDefaultMCP(), Brain: newDefaultBrain(),
		Scheduler: newDefaultScheduler(), Inbox: newDefaultInbox(), Heartbeat: newDefaultHeartbeat(),
	}
	if err := decodeStrict(data, &decoded); err != nil {
		return err
	}
	if err := requireFields(data, "chat", "mcp", "brain", "agents"); err != nil {
		return err
	}
	*config = Config(decoded)
	return nil
}

// UnmarshalJSON decodes strictly, taking defaults for omitted fields.
func (chat *ChatConfig) UnmarshalJSON(data []byte) error {
	type plain ChatConfig
	decoded := plain(newDefaultChat())
	if err := decodeStrict(data, &decoded); err != nil {
		return err
	}
	if err := requireFields(data, "token", "allowed", "group_id", "admin_id"); err != nil {
		return err
	}
	*chat = ChatConfig(decoded)
	return nil
}

// UnmarshalJSON decodes strictly, taking defaults for omitted fields.
func (mcp *MCPConfig) UnmarshalJSON(data []byte) error {
	type plain MCPConfig
	decoded := plain(newDefaultMCP())
	if err := decodeStrict(data, &decoded); err != nil {
		return err
	}
	if err := requireFields(data, "token"); err != nil {
		return err
	}
	*mcp = MCPConfig(decoded)
	return nil
}

// UnmarshalJSON decodes strictly, taking defaults for omitted fields.
func (brain *BrainConfig) UnmarshalJSON(data []byte) error {
	type plain BrainConfig
	decoded := plain(newDefaultBrain())
	if err := decodeStrict(data, &decoded); err != nil {
		return err
	}
	*brain = BrainConfig(decoded)
	return nil
}

// UnmarshalJSON decodes strictly, taking defaults for omitted fields.
func (scheduler *SchedulerConfig) UnmarshalJSON(data []byte) error {
	type plain SchedulerConfig
	decoded := plain(newDefaultScheduler())
	if err := decodeStrict(data, &decoded); err != nil {
		return err
	}
	*scheduler = SchedulerConfig(decoded)
	return nil
}

// UnmarshalJSON decodes strictly, taking defaults for omitted fields.
func (inbox *InboxConfig) UnmarshalJSON(data []byte) error {
	type plain InboxConfig
	decoded := plain(newDefaultInbox())
	if err := decodeStrict(data, &decoded); err != nil {
		return err
	}
	*inbox = InboxConfig(decoded)
	return nil
}

// UnmarshalJSON decodes strictly, taking defaults for omitted fields.
func (heartbeat *HeartbeatConfig) UnmarshalJSON(data []byte) error {
	type plain HeartbeatConfig
	decoded := plain(newDefaultHeartbeat())
	if err := decodeStrict(data, &decoded); err != nil {
		return err
	}
	*heartbeat = HeartbeatConfig(decoded)
	return nil
}

// UnmarshalJSON decodes strictly, taking defaults for omitted fields.
func (agent *AgentConfig) UnmarshalJSON(data []byte) error {
	type plain AgentConfig
	decoded := plain{Enabled: true, Profile: ProfileClaudeCode}
	if err := decodeStrict(data, &decoded); err != nil {
		return err
	}
	*agent = AgentConfig(decoded)
	return nil
}

// UnmarshalJSON decodes strictly.
func (access *ChatAccess) UnmarshalJSON(data []byte) error {
	type plain ChatAccess
	var decoded plain
	if err := decodeStrict(data, &decoded); err != nil {
		return err
	}
	if err := requireFields(data, "user_ids"); err != nil {
		return err
	}
	*access = ChatAccess(decoded)
	return nil
}

// UnmarshalJSON decodes strictly.
func (entry *InboxWhitelistEntry) UnmarshalJSON(data []byte) error {
	type plain InboxWhitelistEntry
	var decoded plain
	if err := decodeStrict(data, &decoded); err != nil {
		return err
	}
	if err := requireFields(data, "chat_id"); err != nil {
		return err
	}
	*entry = InboxWhitelistEntry(decoded)
	return nil
}
