// Package settings holds the runtime configuration model and its pure rules.
package settings

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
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
	case ProfileClaudeCode, ProfileCursor, ProfileAgy, ProfileCodex:
		*profile = ProfileName(name)
		return nil
	}
	return newUnknownVariantError(name, string(ProfileClaudeCode), string(ProfileCursor), string(ProfileAgy), string(ProfileCodex))
}

// Config is the full runtime configuration; its JSON form is the settings API contract.
type Config struct {
	Chat      ChatConfig      `json:"chat"`
	MCP       MCPConfig       `json:"mcp"`
	Brain     BrainConfig     `json:"brain"`
	Scheduler SchedulerConfig `json:"scheduler"`
	Inbox     InboxConfig     `json:"inbox"`
	Heartbeat HeartbeatConfig `json:"heartbeat"`
	Features  FeaturesConfig  `json:"features"`
	MiniApp   MiniAppConfig   `json:"miniapp"`
	// MCPGateway is the listener for outside AI agents.
	MCPGateway MCPGatewayConfig       `json:"mcp_gateway"`
	Providers  []ProviderConfig       `json:"providers"`
	Agents     map[string]AgentConfig `json:"agents"`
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
	// Kind is empty in a request that does not carry it; stored entries have one of the two kinds.
	Kind ChatKind `json:"kind,omitempty"`
	// MemoryTags are the tags of the memories a coworker group may read; a trusted chat has none.
	MemoryTags []string `json:"memory_tags,omitempty"`
}

// ChatKind is how the bot treats an allowed chat.
type ChatKind string

// The kinds of an allowed chat: a trusted chat talks to the brain; a coworker group only gets answers from the memories
// of its tags.
const (
	ChatTrusted  ChatKind = "trusted"
	ChatCoworker ChatKind = "coworker"
)

// Limits of the memory tags of a coworker group, the length in characters.
const (
	MaxCoworkerTags     = 10
	MaxCoworkerTagChars = 30
)

// IsCoworker reports whether the chat is a coworker group.
func (access ChatAccess) IsCoworker() bool { return access.Kind == ChatCoworker }

// Normalized is the entry as it is stored: a missing kind is trusted, a coworker group requires a mention and has its tags
// trimmed without repeats, and a trusted chat has no tags.
func (access ChatAccess) Normalized() ChatAccess {
	if access.Kind == "" {
		access.Kind = ChatTrusted
	}
	if !access.IsCoworker() {
		access.MemoryTags = nil
		return access
	}
	access.RequireMention = true
	var tags []string
	for _, tag := range access.MemoryTags {
		if tag = strings.TrimSpace(tag); tag != "" && !slices.Contains(tags, tag) {
			tags = append(tags, tag)
		}
	}
	access.MemoryTags = tags
	return access
}

// MCPConfig describes the local HTTP listener.
type MCPConfig struct {
	Host  string `json:"host"`
	Port  uint16 `json:"port"`
	Token string `json:"token"`
}

// BrainConfig describes the main conversation agent.
type BrainConfig struct {
	Agent              string  `json:"agent"`
	Model              *string `json:"model"`
	Effort             *string `json:"effort"`
	Briefing           *string `json:"briefing"`
	OperatorSalutation *string `json:"operator_salutation"`
	// DisplayName is what the operator calls the assistant in the console and in the messages telebrain sends; an agent is
	// told it only in the introduction of a coworker session.
	DisplayName               string `json:"display_name"`
	SessionResetAfterHours    uint64 `json:"session_reset_after_hours"`
	DocDownloadRetentionHours uint64 `json:"doc_download_retention_hours"`
}

// DefaultAssistantName is the display name of the assistant when none is set; MaxAssistantNameChars the longest one.
const (
	DefaultAssistantName  = "助理"
	MaxAssistantNameChars = 20
)

// AssistantName is the display name of the assistant without surrounding blanks, DefaultAssistantName when blank.
func (brain BrainConfig) AssistantName() string {
	if name := strings.TrimSpace(brain.DisplayName); name != "" {
		return name
	}
	return DefaultAssistantName
}

// SchedulerConfig describes the schedule runner.
type SchedulerConfig struct {
	PollIntervalSeconds uint64 `json:"poll_interval_seconds"`
	MaxLatenessMinutes  uint64 `json:"max_lateness_minutes"`
}

// InboxWhitelistEntry is one watched chat with an optional display label.
type InboxWhitelistEntry struct {
	ChatID int64   `json:"chat_id"`
	Label  *string `json:"label,omitempty"`
	// AllowAutoAsk lets the assistant ask in this chat while features.advice_auto_ask is on.
	AllowAutoAsk bool `json:"allow_auto_ask,omitempty"`
	// AutoAskSet is true when the JSON that was decoded carried allow_auto_ask; a save that omits it keeps the stored value.
	AutoAskSet bool `json:"-"`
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
	AdviceEnabled          bool                  `json:"advice_enabled"`
	// ShowTab shows the inbox tab in the top bar of the console; the inbox works either way.
	ShowTab bool `json:"show_tab"`
	// OwnerAliases are the names others call the owner, as NormalizeOwnerAliases leaves them.
	OwnerAliases []string `json:"owner_aliases"`
	// AnalysisAgent is the agent of the background inbox turns (digest classification, advice analysis and
	// re-evaluation, habit learning); blank is the brain agent.
	AnalysisAgent string `json:"analysis_agent"`
}

// AnalysisAgentName is the agent the background inbox turns run on: inbox.analysis_agent, else brain.agent.
func (config Config) AnalysisAgentName() string {
	if name := strings.TrimSpace(config.Inbox.AnalysisAgent); name != "" {
		return name
	}
	return config.Brain.Agent
}

// Limits of the owner aliases, the lengths in characters.
const (
	MaxOwnerAliases    = 10
	MinOwnerAliasChars = 2
	MaxOwnerAliasChars = 20
)

// NormalizeOwnerAliases trims the entries and drops the empty ones and those that repeat an earlier one in any letter
// case; the result is never nil.
func NormalizeOwnerAliases(aliases []string) []string {
	cleaned := []string{}
	for _, entry := range aliases {
		trimmed := strings.TrimSpace(entry)
		if trimmed != "" && !slices.ContainsFunc(cleaned, func(kept string) bool { return strings.EqualFold(kept, trimmed) }) {
			cleaned = append(cleaned, trimmed)
		}
	}
	return cleaned
}

// HeartbeatConfig describes the periodic wake-up of the brain.
type HeartbeatConfig struct {
	Enabled         bool    `json:"enabled"`
	IntervalMinutes uint64  `json:"interval_minutes"`
	ActiveHours     *string `json:"active_hours,omitempty"`
	// CheckDue, CheckInbox and CheckStuck switch on the checks the system runs itself on every tick: todos due soon or
	// overdue, Advice left unhandled, and doing todos left untouched.
	CheckDue   bool `json:"check_due"`
	CheckInbox bool `json:"check_inbox"`
	CheckStuck bool `json:"check_stuck"`
	// CheckBriefing switches on the daily briefing: once a day, from 08:00 Taiwan time, the agent picks what needs the
	// owner today and lists the schedules of the day.
	CheckBriefing bool `json:"check_briefing"`
}

// DefaultHeartbeatActiveHours are the active hours of a new installation.
const DefaultHeartbeatActiveHours = "08:00-21:00"

// FeaturesConfig holds the switches of the experimental features; every one is off by default.
type FeaturesConfig struct {
	// TodoSync makes the external todo sync available.
	TodoSync bool `json:"todo_sync"`
	// AdviceAutoAsk lets the assistant ask one short question from the owner's account in the chats that allow it.
	AdviceAutoAsk bool `json:"advice_auto_ask"`
	// HabitLearning proposes habits from the owner's daily decisions and applies the confirmed ones to the advice.
	HabitLearning bool `json:"habit_learning"`
	// CoworkerBot answers the mentions of the coworker groups.
	CoworkerBot bool `json:"coworker_bot"`
}

// AgentConfig is one agent: a name for work, the provider it runs on and how it uses it.
type AgentConfig struct {
	ProviderID int64   `json:"provider_id"`
	Model      *string `json:"model"`
	Effort     *string `json:"effort"`
	GoodAt     string  `json:"good_at"`
	Enabled    bool    `json:"enabled"`
	// ID is the stored id. nil: not carried, the agent is matched by name; 0: a new agent.
	ID *int64 `json:"id,omitempty"`
	// HomeDir is the configured home folder, blank for the default one; nil keeps the stored value.
	HomeDir *string `json:"home_dir,omitempty"`
	// Projects are the ids of the accessible projects; nil keeps the stored ones.
	Projects *[]int64 `json:"projects,omitempty"`
}

// MiniAppConfig describes the Telegram Mini App listener: a second HTTP server on 127.0.0.1:Port that a tunnel
// publishes at PublicURL.
type MiniAppConfig struct {
	Enabled   bool   `json:"enabled"`
	Port      uint16 `json:"port"`
	PublicURL string `json:"public_url"`
}

// MCPGatewayConfig describes the listener for outside AI agents: a HTTP server on 127.0.0.1:Port that a tunnel
// publishes under one of AllowedHosts.
type MCPGatewayConfig struct {
	Enabled bool   `json:"enabled"`
	Port    uint16 `json:"port"`
	// AllowedHosts are the values a request may carry in its Host header, lower case, each with an optional port.
	AllowedHosts []string `json:"allowed_hosts"`
}

// DefaultMCPGatewayPort is the port of the external MCP gateway until the operator changes it.
const DefaultMCPGatewayPort uint16 = 8768

func newDefaultMCPGateway() MCPGatewayConfig {
	return MCPGatewayConfig{Port: DefaultMCPGatewayPort, AllowedHosts: []string{}}
}

// IsOtherListenerPort reports whether a listener besides the main one is set to port.
func (config Config) IsOtherListenerPort(port uint16) bool {
	return port == config.MiniApp.Port || port == config.MCPGateway.Port
}

// NormalizeAllowedHosts is the hosts trimmed and lower cased, without blanks and repeats, in their order.
func NormalizeAllowedHosts(hosts []string) []string {
	cleaned := []string{}
	for _, host := range hosts {
		if host = strings.ToLower(strings.TrimSpace(host)); host != "" && !slices.Contains(cleaned, host) {
			cleaned = append(cleaned, host)
		}
	}
	return cleaned
}

// DefaultMiniAppPort is the port of the Mini App listener until the operator changes it.
const DefaultMiniAppPort uint16 = 8767

var defaultDigestTimes = []string{"12:30", "20:00"}

// NewFirstRunConfig returns the template shown before any settings exist.
func NewFirstRunConfig() Config {
	return Config{
		Chat:       newDefaultChat(),
		MCP:        newDefaultMCP(),
		Brain:      newDefaultBrain(),
		Scheduler:  newDefaultScheduler(),
		Inbox:      newDefaultInbox(),
		Heartbeat:  newFirstRunHeartbeat(),
		MiniApp:    newDefaultMiniApp(),
		MCPGateway: newDefaultMCPGateway(),
		Providers:  DefaultProviders(),
		Agents: map[string]AgentConfig{
			"claude-code": {ProviderID: 1, Enabled: true},
		},
	}
}

func newDefaultChat() ChatConfig {
	return ChatConfig{Platform: "telegram", Allowed: map[int64]ChatAccess{}}
}

func newDefaultMCP() MCPConfig { return MCPConfig{Host: "127.0.0.1", Port: 8765} }

func newDefaultBrain() BrainConfig {
	return BrainConfig{Agent: "claude-code", DisplayName: DefaultAssistantName, SessionResetAfterHours: 6, DocDownloadRetentionHours: 168}
}

func newDefaultScheduler() SchedulerConfig {
	return SchedulerConfig{PollIntervalSeconds: 30, MaxLatenessMinutes: 30}
}

func newDefaultInbox() InboxConfig {
	return InboxConfig{
		DigestTimes:            append([]string(nil), defaultDigestTimes...),
		OwnerAliases:           []string{},
		RawRetentionDays:       30,
		SummaryRetentionDays:   60,
		ProcessedRetentionDays: 7,
		DMWhitelist:            []InboxWhitelistEntry{},
		GroupWhitelist:         []InboxWhitelistEntry{},
		ShowTab:                true,
	}
}

// newDefaultHeartbeat is what a field absent from stored or submitted settings takes: off, except the daily briefing.
func newDefaultHeartbeat() HeartbeatConfig {
	return HeartbeatConfig{IntervalMinutes: 30, CheckBriefing: true}
}

// newFirstRunHeartbeat is the heartbeat of a new installation: on, in the daytime, with the due and inbox checks and the
// daily briefing on.
func newFirstRunHeartbeat() HeartbeatConfig {
	hours := DefaultHeartbeatActiveHours
	return HeartbeatConfig{Enabled: true, IntervalMinutes: 30, ActiveHours: &hours, CheckDue: true, CheckInbox: true, CheckBriefing: true}
}

func newDefaultMiniApp() MiniAppConfig { return MiniAppConfig{Port: DefaultMiniAppPort} }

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
		Scheduler: newDefaultScheduler(), Inbox: newDefaultInbox(), Heartbeat: newDefaultHeartbeat(), MiniApp: newDefaultMiniApp(), MCPGateway: newDefaultMCPGateway(),
	}
	if err := decodeStrict(data, &decoded); err != nil {
		return err
	}
	if err := requireFields(data, "chat", "mcp", "brain", "providers", "agents"); err != nil {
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
func (gateway *MCPGatewayConfig) UnmarshalJSON(data []byte) error {
	type plain MCPGatewayConfig
	decoded := plain(newDefaultMCPGateway())
	if err := decodeStrict(data, &decoded); err != nil {
		return err
	}
	*gateway = MCPGatewayConfig(decoded)
	return nil
}

// UnmarshalJSON decodes strictly, taking defaults for omitted fields.
func (miniApp *MiniAppConfig) UnmarshalJSON(data []byte) error {
	type plain MiniAppConfig
	decoded := plain(newDefaultMiniApp())
	if err := decodeStrict(data, &decoded); err != nil {
		return err
	}
	*miniApp = MiniAppConfig(decoded)
	return nil
}

// UnmarshalJSON decodes strictly, taking defaults for omitted fields.
func (agent *AgentConfig) UnmarshalJSON(data []byte) error {
	type plain AgentConfig
	decoded := plain{Enabled: true}
	if err := decodeStrict(data, &decoded); err != nil {
		return err
	}
	if err := requireFields(data, "provider_id"); err != nil {
		return err
	}
	*agent = AgentConfig(decoded)
	return nil
}

// UnmarshalJSON decodes strictly; omitted environment variables are an empty set.
func (provider *ProviderConfig) UnmarshalJSON(data []byte) error {
	type plain ProviderConfig
	var decoded plain
	if err := decodeStrict(data, &decoded); err != nil {
		return err
	}
	if err := requireFields(data, "id", "kind", "name"); err != nil {
		return err
	}
	if decoded.Env == nil {
		decoded.Env = EnvVars{}
	}
	*provider = ProviderConfig(decoded)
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
	var fields map[string]json.RawMessage
	_ = json.Unmarshal(data, &fields)
	_, carried := fields["allow_auto_ask"]
	*entry = InboxWhitelistEntry(decoded)
	entry.AutoAskSet = carried
	return nil
}
