package settings

import (
	"errors"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"telebrain/domain/agent"
	"telebrain/domain/mcpclient"
	"telebrain/domain/memory"
)

// FieldError is one validation failure tied to a settings field.
type FieldError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

// SaveOptions carries what ValidateForSave needs from the running process.
type SaveOptions struct {
	// IsPortAvailable reports whether 127.0.0.1:port can be bound.
	IsPortAvailable func(port uint16) bool
	// BoundPort is the port this process already listens on; saving the same port is allowed.
	BoundPort *uint16
	// StoredAgents are the agents before the save; a home that stays as stored is not checked again.
	StoredAgents map[string]AgentConfig
}

// AnalysisAgentKey is the setting of the agent of the background inbox turns.
const AnalysisAgentKey = "inbox.analysis_agent"

// ReservedTokenPrefix starts the run tokens of the short-lived agents; the MCP token of the settings must not.
const ReservedTokenPrefix = "telebrain-run-"

// checkOwnerAliases names the first alias that breaks the limits; empty when none does.
func checkOwnerAliases(aliases []string) string {
	for index, alias := range NormalizeOwnerAliases(aliases) {
		if index == MaxOwnerAliases {
			return fmt.Sprintf("稱呼最多 %d 個，「%s」起超過上限", MaxOwnerAliases, alias)
		}
		if length := utf8.RuneCountInString(alias); length < MinOwnerAliasChars || length > MaxOwnerAliasChars {
			return fmt.Sprintf("稱呼「%s」須為 %d 到 %d 個字", alias, MinOwnerAliasChars, MaxOwnerAliasChars)
		}
	}
	return ""
}

// ValidateForSave checks required fields, ranges, structure and port availability.
func (config Config) ValidateForSave(options SaveOptions) []FieldError {
	var errors []FieldError
	check := func(field string, isInvalid bool, message string) {
		if isInvalid {
			errors = append(errors, FieldError{Field: field, Message: message})
		}
	}

	if message := checkOwnerAliases(config.Inbox.OwnerAliases); message != "" {
		check(ownerAliasesKey, true, message)
	}
	check("chat.token", strings.TrimSpace(config.Chat.Token) == "", "Telegram bot token 不得為空")
	check("chat.token", config.Chat.Token == SecretMask, SecretMask+" 為遮罩保留值，不得作為 token")
	check("mcp.token", strings.TrimSpace(config.MCP.Token) == "", "MCP token 不得為空")
	check("mcp.token", strings.HasPrefix(strings.TrimSpace(config.MCP.Token), ReservedTokenPrefix), "MCP token 不得以 "+ReservedTokenPrefix+" 開頭（保留給短命 agent 的執行 token）")
	check("mcp.port", config.MCP.Port == 0, "port 不得為 0（0 表示由 OS 指派，不適用於固定服務）")
	check("mcp.token", strings.HasPrefix(strings.TrimSpace(config.MCP.Token), mcpclient.TokenPrefix), "MCP token 不得以 "+mcpclient.TokenPrefix+" 開頭（保留給外部 AI 的 token）")
	errors = append(errors, config.checkMiniApp()...)
	errors = append(errors, config.checkMCPGateway()...)
	check("scheduler.poll_interval_seconds", config.Scheduler.PollIntervalSeconds == 0, "poll_interval_seconds 不得為 0")
	check("scheduler.max_lateness_minutes", config.Scheduler.MaxLatenessMinutes == 0, "max_lateness_minutes 不得為 0")
	check("brain.session_reset_after_hours", config.Brain.SessionResetAfterHours == 0, "session_reset_after_hours 不得為 0")
	check("heartbeat.interval_minutes", config.Heartbeat.IntervalMinutes < 1, "interval_minutes 不得小於 1")
	if err := checkDisplayName(config.Brain.DisplayName); err != nil {
		check(displayNameKey, true, err.Error())
	}
	if activeHours := config.Heartbeat.normalizedActiveHours(); activeHours != "" {
		if err := validateActiveHours(activeHours); err != nil {
			check("heartbeat.active_hours", true, err.Error())
		}
	}
	if err := config.validateStructure(); err != nil {
		check("general", true, err.Error())
	}
	if name := strings.TrimSpace(config.Inbox.AnalysisAgent); name != "" {
		agent, exists := config.Agents[name]
		check(AnalysisAgentKey, !exists, fmt.Sprintf("分析用的 agent %q 在 agents 裡找不到", name))
		check(AnalysisAgentKey, exists && !agent.Enabled, fmt.Sprintf("分析用的 agent %q 已停用", name))
	}
	errors = append(errors, config.checkProviders()...)
	errors = append(errors, config.checkModelValues()...)
	errors = append(errors, config.checkAgentHomes(options.StoredAgents)...)

	isExempt := options.BoundPort != nil && *options.BoundPort == config.MCP.Port
	if !isExempt && config.MCP.Port != 0 && options.IsPortAvailable != nil && !options.IsPortAvailable(config.MCP.Port) {
		check("mcp.port", true, fmt.Sprintf("127.0.0.1:%d 目前無法綁定（可能被其他程式佔用）", config.MCP.Port))
	}
	return errors
}

// MiniAppEnableMessage is the refusal of enabling the Mini App before its public URL and the Telegram bot are set.
const MiniAppEnableMessage = "啟用手機 Mini App 需要先設定對外網址與 Telegram bot"

// minMiniAppPort is the lowest port the Mini App listener may use.
const minMiniAppPort = 1024

// checkMiniApp checks the miniapp block: the port, the public URL and, while enabled, what the listener needs.
func (config Config) checkMiniApp() []FieldError {
	var fieldErrors []FieldError
	miniApp := config.MiniApp
	if miniApp.Port < minMiniAppPort {
		fieldErrors = append(fieldErrors, FieldError{Field: "miniapp.port", Message: fmt.Sprintf("port 必須在 %d 到 65535 之間", minMiniAppPort)})
	} else if miniApp.Port == config.MCP.Port {
		fieldErrors = append(fieldErrors, FieldError{Field: "miniapp.port", Message: "port 不得與 mcp.port 相同"})
	}
	if err := checkPublicURL(miniApp.PublicURL); err != nil {
		fieldErrors = append(fieldErrors, FieldError{Field: "miniapp.public_url", Message: err.Error()})
	}
	isBotSet := strings.TrimSpace(config.Chat.Token) != "" && config.Chat.AdminID != 0
	if miniApp.Enabled && (strings.TrimSpace(miniApp.PublicURL) == "" || !isBotSet) {
		fieldErrors = append(fieldErrors, FieldError{Field: "miniapp.enabled", Message: MiniAppEnableMessage})
	}
	return fieldErrors
}

// checkMCPGateway checks the mcp_gateway block: the port, the form of each host and, while enabled, that there is one.
func (config Config) checkMCPGateway() []FieldError {
	var fieldErrors []FieldError
	refuse := func(field, message string) {
		fieldErrors = append(fieldErrors, FieldError{Field: field, Message: message})
	}
	gateway := config.MCPGateway
	switch {
	case gateway.Port < minMiniAppPort:
		refuse("mcp_gateway.port", fmt.Sprintf("port 必須在 %d 到 65535 之間", minMiniAppPort))
	case gateway.Port == config.MCP.Port:
		refuse("mcp_gateway.port", "port 不得與 mcp.port 相同")
	case gateway.Port == config.MiniApp.Port:
		refuse("mcp_gateway.port", "port 不得與 miniapp.port 相同")
	}
	hosts := NormalizeAllowedHosts(gateway.AllowedHosts)
	if index := slices.IndexFunc(hosts, func(host string) bool { return strings.ContainsAny(host, "/@?# \t") }); index >= 0 {
		refuse(allowedHostsKey, fmt.Sprintf("「%s」不是主機名稱：只填主機，可帶 :port", hosts[index]))
	} else if gateway.Enabled && len(hosts) == 0 {
		refuse(allowedHostsKey, "啟用外部 MCP 入口需要至少一個對外主機名稱")
	}
	return fieldErrors
}

// checkPublicURL accepts a blank text or an https URL with a host and without credentials, query or fragment.
func checkPublicURL(text string) error {
	if strings.TrimSpace(text) == "" {
		return nil
	}
	parsed, err := url.Parse(text)
	if err != nil || parsed.Scheme != "https" || parsed.Hostname() == "" {
		return errors.New("對外網址必須是 https:// 開頭的網址")
	}
	if parsed.User != nil || parsed.RawQuery != "" || parsed.ForceQuery || parsed.Fragment != "" || strings.Contains(text, "#") {
		return errors.New("對外網址不得帶帳密、查詢字串或片段")
	}
	return nil
}

// checkModelValues refuses a model or effort of the brain or of an agent that must not reach a command line. Only a
// save is checked: stored settings stay usable.
func (config Config) checkModelValues() []FieldError {
	var errors []FieldError
	check := func(field string, value *string) {
		if value != nil && !agent.ValidModelValue(*value) {
			errors = append(errors, FieldError{Field: field, Message: field + " " + agent.ModelValueRule})
		}
	}
	check("brain.model", config.Brain.Model)
	check("brain.effort", config.Brain.Effort)
	for _, name := range slices.Sorted(maps.Keys(config.Agents)) {
		check("agents."+name+".model", config.Agents[name].Model)
		check("agents."+name+".effort", config.Agents[name].Effort)
	}
	return errors
}

// IsComplete reports whether the stored settings can start the full runtime.
func (config Config) IsComplete() error {
	return config.validateStructure()
}

func (config Config) validateStructure() error {
	if err := config.Chat.validate(); err != nil {
		return err
	}
	agent, hasAgent := config.Agents[config.Brain.Agent]
	if !hasAgent {
		names := make([]string, 0, len(config.Agents))
		for name := range config.Agents {
			names = append(names, name)
		}
		slices.Sort(names)
		return fmt.Errorf("brain.agent = %q 在 agents 裡找不到；可用的有 %q", config.Brain.Agent, names)
	}
	if !agent.Enabled {
		return fmt.Errorf("brain.agent = %q 被設成 enabled: false", config.Brain.Agent)
	}
	if config.Heartbeat.IntervalMinutes < 1 {
		return fmt.Errorf("heartbeat.interval_minutes 不得小於 1")
	}
	if activeHours := config.Heartbeat.normalizedActiveHours(); activeHours != "" {
		if err := validateActiveHours(activeHours); err != nil {
			return fmt.Errorf("heartbeat.active_hours：%w", err)
		}
	}
	return nil
}

func (chat ChatConfig) validate() error {
	if len(chat.Allowed) == 0 {
		return fmt.Errorf("chat.allowed 不得為空")
	}
	for _, access := range chat.Allowed {
		if err := access.validate(); err != nil {
			return err
		}
	}
	if _, isAllowed := chat.Allowed[chat.GroupID]; !isAllowed {
		return fmt.Errorf("chat.group_id = %d 沒有出現在 chat.allowed 裡；group_id 也要有自己的白名單設定", chat.GroupID)
	}
	if chat.Allowed[chat.GroupID].IsCoworker() {
		return fmt.Errorf("主場群組（chat.group_id = %d）不得設為同事群組", chat.GroupID)
	}
	isAdminKnown := false
	for _, access := range chat.Allowed {
		if slices.Contains(access.UserIDs, chat.AdminID) {
			isAdminKnown = true
		}
	}
	if !isAdminKnown {
		return fmt.Errorf("chat.admin_id = %d 沒有出現在任何 chat.allowed.*.user_ids 裡", chat.AdminID)
	}
	if chat.HomeThreadID != nil && *chat.HomeThreadID == 1 {
		return fmt.Errorf("chat.home_thread_id 不得為字面 1；General（主話題）請省略或寫 null")
	}
	return nil
}

func (access ChatAccess) validate() error {
	if len(access.UserIDs) == 0 {
		return fmt.Errorf("user_ids 不得為空清單")
	}
	if access.Kind != "" && access.Kind != ChatTrusted && access.Kind != ChatCoworker {
		return fmt.Errorf("kind 只能是 trusted 或 coworker")
	}
	if access.IsCoworker() {
		if len(access.MemoryTags) > MaxCoworkerTags {
			return fmt.Errorf("memory_tags 最多 %d 個", MaxCoworkerTags)
		}
		for _, tag := range access.MemoryTags {
			if length := utf8.RuneCountInString(tag); length < 1 || length > MaxCoworkerTagChars {
				return fmt.Errorf("memory_tags 的「%s」須為 1 到 %d 個字", tag, MaxCoworkerTagChars)
			}
			if tag == memory.TagHabit {
				return fmt.Errorf("memory_tags 不得含「%s」", memory.TagHabit)
			}
		}
	}
	if access.ThreadIDs != nil {
		if len(access.ThreadIDs) == 0 {
			return fmt.Errorf("thread_ids 不得為空清單；省略該欄表示不限制 topic")
		}
		for _, threadID := range access.ThreadIDs {
			if threadID != nil && *threadID == 1 {
				return fmt.Errorf("thread_ids 不得含字面 1；允許 General（主話題）請寫 null")
			}
		}
	}
	return nil
}

func (heartbeat HeartbeatConfig) normalizedActiveHours() string {
	if heartbeat.ActiveHours == nil {
		return ""
	}
	return strings.TrimSpace(*heartbeat.ActiveHours)
}

// ActiveHours is a window of the day, [Start, End) in minutes after midnight; Start after End means the window
// crosses midnight.
type ActiveHours struct {
	Start, End int
}

// ParseActiveHours reads HH:MM-HH:MM with different start and end.
func ParseActiveHours(value string) (ActiveHours, error) {
	startText, endText, hasSeparator := strings.Cut(value, "-")
	if !hasSeparator {
		return ActiveHours{}, fmt.Errorf("%q 不是 HH:MM-HH:MM 格式", value)
	}
	start, startErr := time.Parse("15:04", strings.TrimSpace(startText))
	end, endErr := time.Parse("15:04", strings.TrimSpace(endText))
	if startErr != nil || endErr != nil {
		return ActiveHours{}, fmt.Errorf("%q 不是 HH:MM-HH:MM 格式", value)
	}
	if start.Equal(end) {
		return ActiveHours{}, fmt.Errorf("%q 的起訖時間不得相同", value)
	}
	return ActiveHours{Start: start.Hour()*60 + start.Minute(), End: end.Hour()*60 + end.Minute()}, nil
}

// Contains reports whether the clock reading of moment, in its own zone, is inside the window.
func (hours ActiveHours) Contains(moment time.Time) bool {
	at := moment.Hour()*60 + moment.Minute()
	if hours.Start < hours.End {
		return hours.Start <= at && at < hours.End
	}
	return at >= hours.Start || at < hours.End
}

// ActiveWindow is the active hours of the heartbeat; false when none are set or they cannot be read.
func (heartbeat HeartbeatConfig) ActiveWindow() (ActiveHours, bool) {
	value := heartbeat.normalizedActiveHours()
	if value == "" {
		return ActiveHours{}, false
	}
	hours, err := ParseActiveHours(value)
	return hours, err == nil
}

// validateActiveHours accepts HH:MM-HH:MM with different start and end.
func validateActiveHours(value string) error {
	_, err := ParseActiveHours(value)
	return err
}
