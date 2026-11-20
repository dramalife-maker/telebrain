// Package repository implements the domain repositories on GORM.
package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"telebrain/database/models"
	settingsdomain "telebrain/domain/settings"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	inboxKindDM    = "dm"
	inboxKindGroup = "group"
)

// SettingsRepository stores the settings in app_settings, chat_allowed, inbox_whitelist and agents.
type SettingsRepository struct {
	db *gorm.DB
}

var _ settingsdomain.Repository = (*SettingsRepository)(nil)

// NewSettingsRepository creates the repository on db.
func NewSettingsRepository(db *gorm.DB) *SettingsRepository {
	return &SettingsRepository{db: db}
}

// Load assembles the stored settings and classifies them as empty, loaded or invalid.
func (repository *SettingsRepository) Load(ctx context.Context) (settingsdomain.LoadResult, error) {
	session := repository.db.WithContext(ctx)

	// 1. 讀 app_settings；沒有資料列代表尚未設定
	var row models.AppSetting
	if err := session.Where("id = ?", 1).Take(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return settingsdomain.LoadResult{State: settingsdomain.LoadStateEmpty}, nil
		}
		return settingsdomain.LoadResult{}, fmt.Errorf("load app_settings: %w", err)
	}

	// 2. 讀其餘三張表
	var chats []models.ChatAllowed
	if err := session.Find(&chats).Error; err != nil {
		return settingsdomain.LoadResult{}, fmt.Errorf("load chat_allowed: %w", err)
	}
	var agents []models.Agent
	if err := session.Find(&agents).Error; err != nil {
		return settingsdomain.LoadResult{}, fmt.Errorf("load agents: %w", err)
	}
	var whitelist []models.InboxWhitelist
	if err := session.Order("chat_id").Find(&whitelist).Error; err != nil {
		return settingsdomain.LoadResult{}, fmt.Errorf("load inbox_whitelist: %w", err)
	}

	// 3. 組成 Config 並檢查結構
	config := assembleConfig(row, chats, agents, whitelist)
	if err := config.IsComplete(); err != nil {
		return settingsdomain.LoadResult{State: settingsdomain.LoadStateInvalid, Reason: err.Error()}, nil
	}
	return settingsdomain.LoadResult{State: settingsdomain.LoadStateLoaded, Config: config}, nil
}

// Save overwrites the four settings tables in one transaction.
func (repository *SettingsRepository) Save(ctx context.Context, config settingsdomain.Config) error {
	row, err := buildAppSetting(config)
	if err != nil {
		return err
	}
	chats, err := buildChatAllowed(config)
	if err != nil {
		return err
	}
	agents, err := buildAgents(config)
	if err != nil {
		return err
	}

	return repository.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.OnConflict{UpdateAll: true}).Create(&row).Error; err != nil {
			return fmt.Errorf("write app_settings: %w", err)
		}
		if err := tx.Where("1 = 1").Delete(&models.ChatAllowed{}).Error; err != nil {
			return fmt.Errorf("clear chat_allowed: %w", err)
		}
		if len(chats) > 0 {
			if err := tx.Create(&chats).Error; err != nil {
				return fmt.Errorf("write chat_allowed: %w", err)
			}
		}
		if err := tx.Where("1 = 1").Delete(&models.InboxWhitelist{}).Error; err != nil {
			return fmt.Errorf("clear inbox_whitelist: %w", err)
		}
		whitelist := buildWhitelist(config)
		if len(whitelist) > 0 {
			if err := tx.Create(&whitelist).Error; err != nil {
				return fmt.Errorf("write inbox_whitelist: %w", err)
			}
		}
		if err := tx.Where("1 = 1").Delete(&models.Agent{}).Error; err != nil {
			return fmt.Errorf("clear agents: %w", err)
		}
		if len(agents) > 0 {
			if err := tx.Create(&agents).Error; err != nil {
				return fmt.Errorf("write agents: %w", err)
			}
		}
		return nil
	})
}

func assembleConfig(row models.AppSetting, chats []models.ChatAllowed, agents []models.Agent, whitelist []models.InboxWhitelist) settingsdomain.Config {
	var digestTimes []string
	_ = json.Unmarshal([]byte(row.InboxDigestTimesJSON), &digestTimes)

	config := settingsdomain.Config{
		Chat: settingsdomain.ChatConfig{
			Platform:     "telegram",
			Token:        row.ChatToken,
			Allowed:      map[int64]settingsdomain.ChatAccess{},
			GroupID:      row.ChatGroupID,
			AdminID:      row.ChatAdminID,
			HomeThreadID: row.ChatHomeThreadID,
		},
		MCP: settingsdomain.MCPConfig{Host: row.MCPHost, Port: uint16(row.MCPPort), Token: row.MCPToken},
		Brain: settingsdomain.BrainConfig{
			Agent:                     row.BrainAgent,
			Model:                     row.BrainModel,
			Effort:                    row.BrainEffort,
			Briefing:                  keepNonBlank(row.BrainBriefing),
			OperatorSalutation:        trimToNil(row.OperatorSalutation),
			SessionResetAfterHours:    uint64(row.BrainSessionResetAfterHours),
			DocDownloadRetentionHours: uint64(row.BrainDocDownloadRetentionHours),
		},
		Scheduler: settingsdomain.SchedulerConfig{
			PollIntervalSeconds: uint64(row.SchedulerPollIntervalSeconds),
			MaxLatenessMinutes:  uint64(row.SchedulerMaxLatenessMinutes),
			Timezone:            row.SchedulerTimezone,
		},
		Inbox: settingsdomain.InboxConfig{
			DigestTimes:            settingsdomain.NormalizeDigestTimes(digestTimes),
			RawRetentionDays:       nonNegative(row.InboxRawRetentionDays),
			SummaryRetentionDays:   nonNegative(row.InboxSummaryRetentionDays),
			ProcessedRetentionDays: nonNegative(row.InboxProcessedRetentionDays),
			DMWhitelist:            []settingsdomain.InboxWhitelistEntry{},
			GroupWhitelist:         []settingsdomain.InboxWhitelistEntry{},
			UserClientConfigured:   row.InboxUserClientConfigured != 0,
			UserClientAPIID:        positiveInt32(row.InboxUserClientAPIID),
			UserClientAPIHash:      row.InboxUserClientAPIHash,
			TodoDestination:        parseTodoDestination(row.InboxTodoDestination),
			TodoMCPName:            row.InboxTodoMCPName,
			TodoMCPURL:             row.InboxTodoMCPURL,
			TodoMCPToken:           row.InboxTodoMCPToken,
			TodoInstruction:        row.InboxTodoInstruction,
			AdviceEnabled:          row.InboxAdviceEnabled != 0,
		},
		Heartbeat: settingsdomain.HeartbeatConfig{
			Enabled:         row.HeartbeatEnabled != 0,
			IntervalMinutes: uint64(nonNegative(row.HeartbeatIntervalMinutes)),
			ActiveHours:     trimToNil(row.HeartbeatActiveHours),
		},
		Agents: map[string]settingsdomain.AgentConfig{},
	}
	for _, chat := range chats {
		config.Chat.Allowed[chat.ChatID] = assembleChatAccess(chat)
	}
	for _, entry := range whitelist {
		converted := settingsdomain.InboxWhitelistEntry{ChatID: entry.ChatID, Label: trimToNil(entry.Label)}
		if entry.Kind == inboxKindGroup {
			config.Inbox.GroupWhitelist = append(config.Inbox.GroupWhitelist, converted)
		} else {
			config.Inbox.DMWhitelist = append(config.Inbox.DMWhitelist, converted)
		}
	}
	for _, agent := range agents {
		config.Agents[agent.Name] = assembleAgent(agent)
	}
	return config
}

func assembleChatAccess(chat models.ChatAllowed) settingsdomain.ChatAccess {
	var userIDs []int64
	_ = json.Unmarshal([]byte(chat.UserIDsJSON), &userIDs)
	var threadIDs []*int64
	if chat.ThreadIDsJSON != nil {
		_ = json.Unmarshal([]byte(*chat.ThreadIDsJSON), &threadIDs)
	}
	return settingsdomain.ChatAccess{
		UserIDs:        userIDs,
		RequireMention: chat.RequireMention != 0,
		ThreadIDs:      threadIDs,
		Label:          trimToNil(chat.Label),
	}
}

func assembleAgent(agent models.Agent) settingsdomain.AgentConfig {
	var args []string
	if agent.ArgsJSON != nil {
		_ = json.Unmarshal([]byte(*agent.ArgsJSON), &args)
	}
	return settingsdomain.AgentConfig{
		Command: agent.Command,
		Args:    args,
		Model:   agent.Model,
		Effort:  agent.Effort,
		GoodAt:  agent.GoodAt,
		Enabled: agent.Enabled != 0,
		Profile: parseProfile(agent.Profile),
	}
}

func buildAppSetting(config settingsdomain.Config) (models.AppSetting, error) {
	digestTimes, err := json.Marshal(settingsdomain.NormalizeDigestTimes(config.Inbox.DigestTimes))
	if err != nil {
		return models.AppSetting{}, fmt.Errorf("encode digest times: %w", err)
	}
	var apiID *int64
	if config.Inbox.UserClientAPIID != nil {
		value := int64(*config.Inbox.UserClientAPIID)
		apiID = &value
	}
	return models.AppSetting{
		ID:                             1,
		ChatToken:                      config.Chat.Token,
		ChatGroupID:                    config.Chat.GroupID,
		ChatAdminID:                    config.Chat.AdminID,
		ChatHomeThreadID:               config.Chat.HomeThreadID,
		MCPHost:                        config.MCP.Host,
		MCPPort:                        int64(config.MCP.Port),
		MCPToken:                       config.MCP.Token,
		BrainAgent:                     config.Brain.Agent,
		BrainModel:                     config.Brain.Model,
		BrainEffort:                    config.Brain.Effort,
		BrainBriefing:                  trimToNil(config.Brain.Briefing),
		OperatorSalutation:             trimToNil(config.Brain.OperatorSalutation),
		BrainSessionResetAfterHours:    int64(config.Brain.SessionResetAfterHours),
		BrainDocDownloadRetentionHours: int64(config.Brain.DocDownloadRetentionHours),
		SchedulerPollIntervalSeconds:   int64(config.Scheduler.PollIntervalSeconds),
		SchedulerMaxLatenessMinutes:    int64(config.Scheduler.MaxLatenessMinutes),
		SchedulerTimezone:              config.Scheduler.Timezone,
		InboxDigestTimesJSON:           string(digestTimes),
		InboxRawRetentionDays:          int64(config.Inbox.RawRetentionDays),
		InboxSummaryRetentionDays:      int64(config.Inbox.SummaryRetentionDays),
		InboxProcessedRetentionDays:    int64(config.Inbox.ProcessedRetentionDays),
		HeartbeatEnabled:               boolToInt(config.Heartbeat.Enabled),
		HeartbeatIntervalMinutes:       int64(config.Heartbeat.IntervalMinutes),
		HeartbeatActiveHours:           trimToNil(config.Heartbeat.ActiveHours),
		InboxUserClientConfigured:      boolToInt(config.Inbox.UserClientConfigured),
		InboxUserClientAPIID:           apiID,
		InboxUserClientAPIHash:         config.Inbox.UserClientAPIHash,
		InboxTodoDestination:           string(config.Inbox.TodoDestination),
		InboxTodoMCPName:               config.Inbox.TodoMCPName,
		InboxTodoMCPURL:                config.Inbox.TodoMCPURL,
		InboxTodoMCPToken:              config.Inbox.TodoMCPToken,
		InboxTodoInstruction:           config.Inbox.TodoInstruction,
		InboxAdviceEnabled:             boolToInt(config.Inbox.AdviceEnabled),
	}, nil
}

func buildChatAllowed(config settingsdomain.Config) ([]models.ChatAllowed, error) {
	chats := make([]models.ChatAllowed, 0, len(config.Chat.Allowed))
	for chatID, access := range config.Chat.Allowed {
		userIDs, err := json.Marshal(access.UserIDs)
		if err != nil {
			return nil, fmt.Errorf("encode user ids of chat %d: %w", chatID, err)
		}
		var threadIDs *string
		if access.ThreadIDs != nil {
			encoded, err := json.Marshal(access.ThreadIDs)
			if err != nil {
				return nil, fmt.Errorf("encode thread ids of chat %d: %w", chatID, err)
			}
			text := string(encoded)
			threadIDs = &text
		}
		chats = append(chats, models.ChatAllowed{
			ChatID:         chatID,
			UserIDsJSON:    string(userIDs),
			RequireMention: boolToInt(access.RequireMention),
			ThreadIDsJSON:  threadIDs,
			Label:          trimToNil(access.Label),
		})
	}
	return chats, nil
}

func buildWhitelist(config settingsdomain.Config) []models.InboxWhitelist {
	var whitelist []models.InboxWhitelist
	for _, entry := range config.Inbox.DMWhitelist {
		whitelist = append(whitelist, models.InboxWhitelist{ChatID: entry.ChatID, Kind: inboxKindDM, Label: trimToNil(entry.Label)})
	}
	for _, entry := range config.Inbox.GroupWhitelist {
		whitelist = append(whitelist, models.InboxWhitelist{ChatID: entry.ChatID, Kind: inboxKindGroup, Label: trimToNil(entry.Label)})
	}
	return whitelist
}

func buildAgents(config settingsdomain.Config) ([]models.Agent, error) {
	agents := make([]models.Agent, 0, len(config.Agents))
	for name, agent := range config.Agents {
		materialized := agent.MaterializeProfileDefaults()
		var argsJSON *string
		if materialized.Args != nil {
			encoded, err := json.Marshal(materialized.Args)
			if err != nil {
				return nil, fmt.Errorf("encode args of agent %q: %w", name, err)
			}
			text := string(encoded)
			argsJSON = &text
		}
		agents = append(agents, models.Agent{
			Name:     name,
			Profile:  string(materialized.Profile),
			Command:  materialized.Command,
			ArgsJSON: argsJSON,
			Model:    materialized.Model,
			Effort:   materialized.Effort,
			GoodAt:   materialized.GoodAt,
			Enabled:  boolToInt(materialized.Enabled),
		})
	}
	return agents, nil
}

func parseProfile(raw string) settingsdomain.ProfileName {
	switch settingsdomain.ProfileName(raw) {
	case settingsdomain.ProfileCursor, settingsdomain.ProfileKiro, settingsdomain.ProfileCodex, settingsdomain.ProfileAgy:
		return settingsdomain.ProfileName(raw)
	default:
		return settingsdomain.ProfileClaudeCode
	}
}

func parseTodoDestination(raw string) settingsdomain.TodoDestination {
	if strings.TrimSpace(raw) == string(settingsdomain.TodoDestinationMCPAgent) {
		return settingsdomain.TodoDestinationMCPAgent
	}
	return settingsdomain.TodoDestinationMyTodo
}

func boolToInt(value bool) int64 {
	if value {
		return 1
	}
	return 0
}

func nonNegative(value int64) uint32 {
	if value < 0 {
		return 0
	}
	return uint32(value)
}

func positiveInt32(value *int64) *int32 {
	if value == nil || *value <= 0 || *value > int64(^uint32(0)>>1) {
		return nil
	}
	converted := int32(*value)
	return &converted
}

// trimToNil trims the value and maps a blank value to nil.
func trimToNil(value *string) *string {
	if value == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*value)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

// keepNonBlank keeps the value as stored unless it is blank.
func keepNonBlank(value *string) *string {
	if value == nil || strings.TrimSpace(*value) == "" {
		return nil
	}
	return value
}
