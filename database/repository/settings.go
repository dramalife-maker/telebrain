// Package repository implements the domain repositories on GORM.
package repository

import (
	"context"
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

// Load assembles the stored settings and classifies them as empty, loaded or invalid; the four tables are read in
// one transaction so a concurrent Save is seen entirely or not at all.
func (repository *SettingsRepository) Load(ctx context.Context) (settingsdomain.LoadResult, error) {
	var result settingsdomain.LoadResult
	err := repository.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		loaded, err := loadSettings(tx)
		result = loaded
		return err
	})
	if err != nil {
		return settingsdomain.LoadResult{}, err
	}
	return result, nil
}

func loadSettings(session *gorm.DB) (settingsdomain.LoadResult, error) {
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
	row, chats, agents := buildAppSetting(config), buildChatAllowed(config), buildAgents(config)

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
		return saveAgents(tx, agents)
	})
}

func assembleConfig(row models.AppSetting, chats []models.ChatAllowed, agents []models.Agent, whitelist []models.InboxWhitelist) settingsdomain.Config {
	config := settingsdomain.Config{
		Chat: settingsdomain.ChatConfig{
			Platform:     "telegram",
			Token:        row.Chat.Token,
			Allowed:      map[int64]settingsdomain.ChatAccess{},
			GroupID:      row.Chat.GroupID,
			AdminID:      row.Chat.AdminID,
			HomeThreadID: row.Chat.HomeThreadID,
		},
		MCP: settingsdomain.MCPConfig{Host: row.MCP.Host, Port: uint16(row.MCP.Port), Token: row.MCP.Token},
		Brain: settingsdomain.BrainConfig{
			Agent:                     row.Brain.Agent,
			Model:                     row.Brain.Model,
			Effort:                    row.Brain.Effort,
			Briefing:                  keepNonBlank(row.Brain.Briefing),
			OperatorSalutation:        trimToNil(row.OperatorSalutation),
			SessionResetAfterHours:    uint64(row.Brain.SessionResetAfterHours),
			DocDownloadRetentionHours: uint64(row.Brain.DocDownloadRetentionHours),
		},
		Scheduler: settingsdomain.SchedulerConfig{
			PollIntervalSeconds: uint64(row.Scheduler.PollIntervalSeconds),
			MaxLatenessMinutes:  uint64(row.Scheduler.MaxLatenessMinutes),
			Timezone:            row.Scheduler.Timezone,
		},
		Inbox: settingsdomain.InboxConfig{
			DigestTimes:            settingsdomain.NormalizeDigestTimes(row.Inbox.DigestTimes.Data),
			RawRetentionDays:       nonNegative(row.Inbox.RawRetentionDays),
			SummaryRetentionDays:   nonNegative(row.Inbox.SummaryRetentionDays),
			ProcessedRetentionDays: nonNegative(row.Inbox.ProcessedRetentionDays),
			DMWhitelist:            []settingsdomain.InboxWhitelistEntry{},
			GroupWhitelist:         []settingsdomain.InboxWhitelistEntry{},
			UserClientConfigured:   row.Inbox.UserClientConfigured,
			UserClientAPIID:        positiveInt32(row.Inbox.UserClientAPIID),
			UserClientAPIHash:      row.Inbox.UserClientAPIHash,
			TodoDestination:        parseTodoDestination(row.Inbox.TodoDestination),
			TodoMCPName:            row.Inbox.TodoMCPName,
			TodoMCPURL:             row.Inbox.TodoMCPURL,
			TodoMCPToken:           row.Inbox.TodoMCPToken,
			TodoInstruction:        row.Inbox.TodoInstruction,
			AdviceEnabled:          row.Inbox.AdviceEnabled,
		},
		Heartbeat: settingsdomain.HeartbeatConfig{
			Enabled:         row.Heartbeat.Enabled,
			IntervalMinutes: uint64(nonNegative(row.Heartbeat.IntervalMinutes)),
			ActiveHours:     trimToNil(row.Heartbeat.ActiveHours),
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
	var threadIDs []*int64
	if chat.ThreadIDs != nil {
		threadIDs = chat.ThreadIDs.Data
	}
	return settingsdomain.ChatAccess{
		UserIDs:        chat.UserIDs.Data,
		RequireMention: chat.RequireMention,
		ThreadIDs:      threadIDs,
		Label:          trimToNil(chat.Label),
	}
}

func assembleAgent(agent models.Agent) settingsdomain.AgentConfig {
	var args []string
	if agent.Args != nil {
		args = agent.Args.Data
	}
	return settingsdomain.AgentConfig{
		Command: agent.Command,
		Args:    args,
		Model:   agent.Model,
		Effort:  agent.Effort,
		GoodAt:  agent.GoodAt,
		Enabled: agent.Enabled,
		Profile: parseProfile(agent.Profile),
	}
}

func buildAppSetting(config settingsdomain.Config) models.AppSetting {
	var apiID *int64
	if config.Inbox.UserClientAPIID != nil {
		value := int64(*config.Inbox.UserClientAPIID)
		apiID = &value
	}
	return models.AppSetting{
		ID: 1,
		Chat: models.ChatSetting{
			Token: config.Chat.Token, GroupID: config.Chat.GroupID, AdminID: config.Chat.AdminID, HomeThreadID: config.Chat.HomeThreadID,
		},
		MCP: models.MCPSetting{Host: config.MCP.Host, Port: int64(config.MCP.Port), Token: config.MCP.Token},
		Brain: models.BrainSetting{
			Agent: config.Brain.Agent, Model: config.Brain.Model, Effort: config.Brain.Effort,
			Briefing:                  trimToNil(config.Brain.Briefing),
			SessionResetAfterHours:    int64(config.Brain.SessionResetAfterHours),
			DocDownloadRetentionHours: int64(config.Brain.DocDownloadRetentionHours),
		},
		OperatorSalutation: trimToNil(config.Brain.OperatorSalutation),
		Scheduler: models.SchedulerSetting{
			PollIntervalSeconds: int64(config.Scheduler.PollIntervalSeconds),
			MaxLatenessMinutes:  int64(config.Scheduler.MaxLatenessMinutes),
			Timezone:            config.Scheduler.Timezone,
		},
		Inbox: models.InboxSetting{
			DigestTimes:            models.JSON[[]string]{Data: settingsdomain.NormalizeDigestTimes(config.Inbox.DigestTimes)},
			RawRetentionDays:       int64(config.Inbox.RawRetentionDays),
			SummaryRetentionDays:   int64(config.Inbox.SummaryRetentionDays),
			ProcessedRetentionDays: int64(config.Inbox.ProcessedRetentionDays),
			UserClientConfigured:   config.Inbox.UserClientConfigured,
			UserClientAPIID:        apiID,
			UserClientAPIHash:      config.Inbox.UserClientAPIHash,
			TodoDestination:        string(config.Inbox.TodoDestination),
			TodoMCPName:            config.Inbox.TodoMCPName,
			TodoMCPURL:             config.Inbox.TodoMCPURL,
			TodoMCPToken:           config.Inbox.TodoMCPToken,
			TodoInstruction:        config.Inbox.TodoInstruction,
			AdviceEnabled:          config.Inbox.AdviceEnabled,
		},
		Heartbeat: models.HeartbeatSetting{
			Enabled:         config.Heartbeat.Enabled,
			IntervalMinutes: int64(config.Heartbeat.IntervalMinutes),
			ActiveHours:     trimToNil(config.Heartbeat.ActiveHours),
		},
	}
}

func buildChatAllowed(config settingsdomain.Config) []models.ChatAllowed {
	chats := make([]models.ChatAllowed, 0, len(config.Chat.Allowed))
	for chatID, access := range config.Chat.Allowed {
		var threadIDs *models.JSON[[]*int64]
		if access.ThreadIDs != nil {
			threadIDs = &models.JSON[[]*int64]{Data: access.ThreadIDs}
		}
		chats = append(chats, models.ChatAllowed{
			ChatID:         chatID,
			UserIDs:        models.JSON[[]int64]{Data: access.UserIDs},
			RequireMention: access.RequireMention,
			ThreadIDs:      threadIDs,
			Label:          trimToNil(access.Label),
		})
	}
	return chats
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

func buildAgents(config settingsdomain.Config) []models.Agent {
	agents := make([]models.Agent, 0, len(config.Agents))
	for name, agent := range config.Agents {
		materialized := agent.MaterializeProfileDefaults()
		var args *models.JSON[[]string]
		if materialized.Args != nil {
			args = &models.JSON[[]string]{Data: materialized.Args}
		}
		agents = append(agents, models.Agent{
			Name:    name,
			Profile: string(materialized.Profile),
			Command: materialized.Command,
			Args:    args,
			Model:   materialized.Model,
			Effort:  materialized.Effort,
			GoodAt:  materialized.GoodAt,
			Enabled: materialized.Enabled,
		})
	}
	return agents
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

// saveAgents upserts the given agents by name and deletes the stored agents that are not among them, so an agent
// present before and after a save keeps its row and the sessions that reference it.
func saveAgents(tx *gorm.DB, agents []models.Agent) error {
	if len(agents) > 0 {
		if err := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "name"}}, UpdateAll: true}).Create(&agents).Error; err != nil {
			return fmt.Errorf("write agents: %w", err)
		}
	}
	names := make([]string, 0, len(agents))
	for _, agent := range agents {
		names = append(names, agent.Name)
	}
	removed := tx.Where("1 = 1")
	if len(names) > 0 {
		removed = tx.Where("name NOT IN ?", names)
	}
	if err := removed.Delete(&models.Agent{}).Error; err != nil {
		return fmt.Errorf("remove agents: %w", err)
	}
	return nil
}
