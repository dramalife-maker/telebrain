// Package repository implements the domain repositories on GORM.
package repository

import (
	"context"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"sync"

	"telebrain/database/models"
	settingsdomain "telebrain/domain/settings"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	inboxKindDM    = "dm"
	inboxKindGroup = "group"
)

// SettingsRepository stores the settings in app_settings (one row per key), chat_allowed, inbox_whitelist, providers,
// agents and agent_projects.
type SettingsRepository struct {
	db *gorm.DB
	// warned holds the keys of unknown rows that were logged, so a row nobody declares is logged once.
	warned sync.Map
}

var (
	_ settingsdomain.Repository     = (*SettingsRepository)(nil)
	_ settingsdomain.ProviderSource = (*SettingsRepository)(nil)
)

// NewSettingsRepository creates the repository on db.
func NewSettingsRepository(db *gorm.DB) *SettingsRepository {
	return &SettingsRepository{db: db}
}

// Providers implements settings.ProviderSource.
func (repository *SettingsRepository) Providers(ctx context.Context) ([]settingsdomain.ProviderConfig, error) {
	var rows []models.Provider
	if err := repository.db.WithContext(ctx).Order("id").Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("load providers: %w", err)
	}
	providers := make([]settingsdomain.ProviderConfig, 0, len(rows))
	for _, row := range rows {
		providers = append(providers, assembleProvider(row))
	}
	return providers, nil
}

// Load assembles the stored settings and classifies them as empty, loaded or invalid; the tables are read in
// one transaction so a concurrent Save is seen entirely or not at all.
func (repository *SettingsRepository) Load(ctx context.Context) (settingsdomain.LoadResult, error) {
	var result settingsdomain.LoadResult
	err := repository.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		loaded, err := repository.loadSettings(tx)
		result = loaded
		return err
	})
	if err != nil {
		return settingsdomain.LoadResult{}, err
	}
	return result, nil
}

func (repository *SettingsRepository) loadSettings(session *gorm.DB) (settingsdomain.LoadResult, error) {
	// 1. 讀 app_settings 的列；沒有任何非狀態旗標的列代表尚未設定
	rows, err := readSettingRows(session)
	if err != nil {
		return settingsdomain.LoadResult{}, err
	}
	if !hasSavedSettings(rows) {
		return settingsdomain.LoadResult{State: settingsdomain.LoadStateEmpty}, nil
	}

	// 2. 讀其餘的表
	var chats []models.ChatAllowed
	if err := session.Find(&chats).Error; err != nil {
		return settingsdomain.LoadResult{}, fmt.Errorf("load chat_allowed: %w", err)
	}
	var providers []models.Provider
	if err := session.Order("id").Find(&providers).Error; err != nil {
		return settingsdomain.LoadResult{}, fmt.Errorf("load providers: %w", err)
	}
	agents, err := loadAgents(session)
	if err != nil {
		return settingsdomain.LoadResult{}, err
	}
	var whitelist []models.InboxWhitelist
	if err := session.Order("chat_id").Find(&whitelist).Error; err != nil {
		return settingsdomain.LoadResult{}, fmt.Errorf("load inbox_whitelist: %w", err)
	}

	// 3. 組成 Config：列的值依註冊表讀入；讀不了的值回 Invalid，原因只有 key 名
	config := assembleConfig(chats, providers, whitelist)
	config.Agents = agents
	unknown, err := config.ApplyRows(rows)
	if err != nil {
		return settingsdomain.LoadResult{State: settingsdomain.LoadStateInvalid, Reason: err.Error()}, nil
	}
	for _, key := range unknown {
		if _, isLogged := repository.warned.LoadOrStore(key, true); !isLogged {
			slog.Warn("ignoring an app_settings row that no setting declares", "key", key)
		}
	}
	if err := config.IsComplete(); err != nil {
		return settingsdomain.LoadResult{State: settingsdomain.LoadStateInvalid, Reason: err.Error()}, nil
	}
	return settingsdomain.LoadResult{State: settingsdomain.LoadStateLoaded, Config: config}, nil
}

// readSettingRows is the key → JSON text of every row of app_settings.
func readSettingRows(session *gorm.DB) (map[string]string, error) {
	var stored []models.Setting
	if err := session.Select("key", "value").Find(&stored).Error; err != nil {
		return nil, fmt.Errorf("load app_settings: %w", err)
	}
	rows := make(map[string]string, len(stored))
	for _, row := range stored {
		rows[row.Key] = row.Value
	}
	return rows, nil
}

// hasSavedSettings reports whether a row other than a state flag exists: the state flags alone do not make settings.
func hasSavedSettings(rows map[string]string) bool {
	for key := range rows {
		if !strings.HasPrefix(key, settingsdomain.StatePrefix) {
			return true
		}
	}
	return false
}

// Save overwrites the settings tables in one transaction: app_settings gets only the keys whose value changed, never a
// state flag, and agents are updated in place by id.
func (repository *SettingsRepository) Save(ctx context.Context, config settingsdomain.Config) error {
	chats, providers := buildChatAllowed(config), buildProviders(config)

	return repository.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		stored, err := loadAgents(tx)
		if err != nil {
			return err
		}
		config.FollowRenamedBrain(stored)
		settingRows, err := config.SettingRows()
		if err != nil {
			return fmt.Errorf("encode the settings: %w", err)
		}
		if err := writeSettingRows(tx, settingRows); err != nil {
			return err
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
		return saveProvidersAndAgents(tx, providers, stored, config.Agents)
	})
}

// assembleConfig is the part of the settings that is no key of app_settings; ApplyRows fills in the rest.
func assembleConfig(chats []models.ChatAllowed, providers []models.Provider, whitelist []models.InboxWhitelist) settingsdomain.Config {
	config := settingsdomain.Config{
		Chat:      settingsdomain.ChatConfig{Platform: "telegram", Allowed: map[int64]settingsdomain.ChatAccess{}},
		Inbox:     settingsdomain.InboxConfig{DMWhitelist: []settingsdomain.InboxWhitelistEntry{}, GroupWhitelist: []settingsdomain.InboxWhitelistEntry{}},
		Providers: make([]settingsdomain.ProviderConfig, 0, len(providers)),
	}
	for _, provider := range providers {
		config.Providers = append(config.Providers, assembleProvider(provider))
	}
	for _, chat := range chats {
		config.Chat.Allowed[chat.ChatID] = assembleChatAccess(chat)
	}
	for _, entry := range whitelist {
		converted := settingsdomain.InboxWhitelistEntry{ChatID: entry.ChatID, Label: trimToNil(entry.Label), AllowAutoAsk: entry.AllowAutoAsk}
		if entry.Kind == inboxKindGroup {
			config.Inbox.GroupWhitelist = append(config.Inbox.GroupWhitelist, converted)
		} else {
			config.Inbox.DMWhitelist = append(config.Inbox.DMWhitelist, converted)
		}
	}
	return config
}

// loadAgents is every stored agent by name, with its id, home and accessible projects.
func loadAgents(session *gorm.DB) (map[string]settingsdomain.AgentConfig, error) {
	var agents []models.Agent
	if err := session.Find(&agents).Error; err != nil {
		return nil, fmt.Errorf("load agents: %w", err)
	}
	var accessible []models.AgentProject
	if err := session.Order("agent_id, project_id").Find(&accessible).Error; err != nil {
		return nil, fmt.Errorf("load agent_projects: %w", err)
	}
	projects := make(map[int64][]int64, len(agents))
	for _, entry := range accessible {
		projects[entry.AgentID] = append(projects[entry.AgentID], entry.ProjectID)
	}
	loaded := make(map[string]settingsdomain.AgentConfig, len(agents))
	for _, agent := range agents {
		loaded[agent.Name] = assembleAgent(agent, append([]int64{}, projects[agent.ID]...))
	}
	return loaded, nil
}

func assembleChatAccess(chat models.ChatAllowed) settingsdomain.ChatAccess {
	var threadIDs []*int64
	if chat.ThreadIDs != nil {
		threadIDs = chat.ThreadIDs.Data
	}
	var tags []string
	if chat.MemoryTags != nil {
		tags = chat.MemoryTags.Data
	}
	return settingsdomain.ChatAccess{
		UserIDs:        chat.UserIDs.Data,
		RequireMention: chat.RequireMention,
		ThreadIDs:      threadIDs,
		Label:          trimToNil(chat.Label),
		Kind:           settingsdomain.ChatKind(chat.Kind),
		MemoryTags:     tags,
	}
}

func assembleProvider(provider models.Provider) settingsdomain.ProviderConfig {
	var args []string
	if provider.Args != nil {
		args = provider.Args.Data
	}
	env := settingsdomain.EnvVars(provider.Env.Data)
	if env == nil {
		env = settingsdomain.EnvVars{}
	}
	return settingsdomain.ProviderConfig{
		ID: provider.ID, Kind: settingsdomain.ProfileName(provider.Kind), Name: provider.Name,
		Command: provider.Command, Args: args, Env: env, ConfigDir: provider.ConfigDir,
	}
}

func assembleAgent(agent models.Agent, projects []int64) settingsdomain.AgentConfig {
	return settingsdomain.AgentConfig{
		ID:         &agent.ID,
		HomeDir:    &agent.HomeDir,
		Projects:   &projects,
		ProviderID: agent.ProviderID,
		Model:      agent.Model,
		Effort:     agent.Effort,
		GoodAt:     agent.GoodAt,
		Enabled:    agent.Enabled,
	}
}
func buildChatAllowed(config settingsdomain.Config) []models.ChatAllowed {
	chats := make([]models.ChatAllowed, 0, len(config.Chat.Allowed))
	for chatID, access := range config.Chat.Allowed {
		access = access.Normalized()
		var tags *models.JSON[[]string]
		if len(access.MemoryTags) > 0 {
			tags = &models.JSON[[]string]{Data: access.MemoryTags}
		}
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
			Kind:           string(access.Kind),
			MemoryTags:     tags,
		})
	}
	return chats
}

func buildWhitelist(config settingsdomain.Config) []models.InboxWhitelist {
	var whitelist []models.InboxWhitelist
	for _, entry := range config.Inbox.DMWhitelist {
		whitelist = append(whitelist, models.InboxWhitelist{ChatID: entry.ChatID, Kind: inboxKindDM, Label: trimToNil(entry.Label), AllowAutoAsk: entry.AllowAutoAsk})
	}
	for _, entry := range config.Inbox.GroupWhitelist {
		whitelist = append(whitelist, models.InboxWhitelist{ChatID: entry.ChatID, Kind: inboxKindGroup, Label: trimToNil(entry.Label), AllowAutoAsk: entry.AllowAutoAsk})
	}
	return whitelist
}

func buildProviders(config settingsdomain.Config) []models.Provider {
	providers := make([]models.Provider, 0, len(config.Providers))
	for _, provider := range config.Providers {
		var args *models.JSON[[]string]
		if provider.Args != nil {
			args = &models.JSON[[]string]{Data: provider.Args}
		}
		env := map[string]string(provider.Env)
		if env == nil {
			env = map[string]string{}
		}
		providers = append(providers, models.Provider{
			ID: provider.ID, Kind: string(provider.Kind), Name: strings.TrimSpace(provider.Name),
			Command: strings.TrimSpace(provider.Command), Args: args, Env: models.JSON[map[string]string]{Data: env},
			ConfigDir: strings.TrimSpace(provider.ConfigDir),
		})
	}
	return providers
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

// saveProvidersAndAgents upserts the providers by id, updates the agents in place by id and deletes the stored rows that
// are not among them, so a row present before and after a save is kept, with what references it. The order keeps the
// foreign keys true at every step: agents that go, providers, agents that stay, providers that go.
func saveProvidersAndAgents(tx *gorm.DB, providers []models.Provider, stored, agents map[string]settingsdomain.AgentConfig) error {
	matched := settingsdomain.MatchAgents(stored, agents)
	if err := deleteRemovedAgents(tx, stored, matched); err != nil {
		return err
	}
	ids := make([]int64, 0, len(providers))
	for _, provider := range providers {
		ids = append(ids, provider.ID)
	}
	if err := releaseNames(tx, providers); err != nil {
		return err
	}
	if len(providers) > 0 {
		if err := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "id"}}, UpdateAll: true}).Create(&providers).Error; err != nil {
			return fmt.Errorf("write providers: %w", err)
		}
	}
	if err := writeAgents(tx, stored, matched, agents); err != nil {
		return err
	}
	if err := deleteOthers(tx, &models.Provider{}, "id", ids); err != nil {
		return fmt.Errorf("remove providers: %w", err)
	}
	return nil
}

// deleteRemovedAgents deletes the stored agents that no saved agent is.
func deleteRemovedAgents(tx *gorm.DB, stored map[string]settingsdomain.AgentConfig, matched map[string]string) error {
	kept := make([]int64, 0, len(matched))
	for _, storedName := range matched {
		kept = append(kept, *stored[storedName].ID)
	}
	if err := deleteOthers(tx, &models.Agent{}, "id", kept); err != nil {
		return fmt.Errorf("remove agents: %w", err)
	}
	return nil
}

// writeAgents renames, updates and inserts the saved agents, in name order, and writes the projects they carry.
func writeAgents(tx *gorm.DB, stored map[string]settingsdomain.AgentConfig, matched map[string]string, agents map[string]settingsdomain.AgentConfig) error {
	if err := renameAgents(tx, stored, matched); err != nil {
		return err
	}
	for _, name := range slices.Sorted(maps.Keys(agents)) {
		agent := agents[name]
		var home *string
		if agent.HomeDir != nil {
			trimmed := strings.TrimSpace(*agent.HomeDir)
			home = &trimmed
		}
		var id int64
		if storedName, isStored := matched[name]; isStored {
			id = *stored[storedName].ID
			columns := map[string]any{"provider_id": agent.ProviderID, "model": agent.Model, "effort": agent.Effort, "good_at": agent.GoodAt, "enabled": agent.Enabled}
			if home != nil {
				columns["home_dir"] = *home
			}
			if err := tx.Model(&models.Agent{}).Where("id = ?", id).Updates(columns).Error; err != nil {
				return fmt.Errorf("update agent %q: %w", name, err)
			}
		} else {
			row := models.Agent{Name: name, ProviderID: agent.ProviderID, Model: agent.Model, Effort: agent.Effort, GoodAt: agent.GoodAt, Enabled: agent.Enabled}
			if home != nil {
				row.HomeDir = *home
			}
			if err := tx.Create(&row).Error; err != nil {
				return fmt.Errorf("add agent %q: %w", name, err)
			}
			id = row.ID
		}
		if err := writeAgentProjects(tx, id, agent.Projects); err != nil {
			return err
		}
	}
	return nil
}

// agentNameColumns are the text references to an agent name without a foreign key; sessions.agent follows agents.name.
var agentNameColumns = [][2]string{{"agents", "name"}, {"schedules", "agent_type"}, {"followups", "agent_type"}, {"inbox_advice_sessions", "agent"}}

// renameAgents moves every renamed agent and its references to the new name through a placeholder, so names can be
// exchanged between agents.
func renameAgents(tx *gorm.DB, stored map[string]settingsdomain.AgentConfig, matched map[string]string) error {
	type rename struct{ former, placeholder, next string }
	var renames []rename
	for name, storedName := range matched {
		if name != storedName {
			renames = append(renames, rename{former: storedName, placeholder: fmt.Sprintf("~renaming~%d", *stored[storedName].ID), next: name})
		}
	}
	move := func(from, to string) error {
		for _, column := range agentNameColumns {
			if err := tx.Table(column[0]).Where(column[1]+" = ?", from).UpdateColumn(column[1], to).Error; err != nil {
				return fmt.Errorf("rename agent in %s: %w", column[0], err)
			}
		}
		return nil
	}
	for _, entry := range renames {
		if err := move(entry.former, entry.placeholder); err != nil {
			return err
		}
	}
	for _, entry := range renames {
		if err := move(entry.placeholder, entry.next); err != nil {
			return err
		}
	}
	return nil
}

// writeAgentProjects replaces the accessible projects of the agent; nil keeps them. An id of no project is left out.
func writeAgentProjects(tx *gorm.DB, agentID int64, projects *[]int64) error {
	if projects == nil {
		return nil
	}
	if err := tx.Where("agent_id = ?", agentID).Delete(&models.AgentProject{}).Error; err != nil {
		return fmt.Errorf("clear agent_projects: %w", err)
	}
	if len(*projects) == 0 {
		return nil
	}
	if err := tx.Exec("INSERT INTO agent_projects (agent_id, project_id) SELECT ?, id FROM projects WHERE id IN ?", agentID, *projects).Error; err != nil {
		return fmt.Errorf("write agent_projects: %w", err)
	}
	return nil
}

// releaseNames gives a random placeholder name to every stored provider that gives up its name in this save, by being
// renamed or removed. Names are unique at every row written, so this must run before providers are written, in the
// same transaction; the renamed rows are then written or deleted.
func releaseNames(tx *gorm.DB, providers []models.Provider) error {
	next := make(map[int64]string, len(providers))
	for _, provider := range providers {
		next[provider.ID] = provider.Name
	}
	var stored []models.Provider
	if err := tx.Select("id", "name").Find(&stored).Error; err != nil {
		return fmt.Errorf("read provider names: %w", err)
	}
	var released []int64
	for _, provider := range stored {
		if next[provider.ID] != provider.Name {
			released = append(released, provider.ID)
		}
	}
	if len(released) == 0 {
		return nil
	}
	if err := tx.Model(&models.Provider{}).Where("id IN ?", released).Update("name", gorm.Expr("hex(randomblob(16))")).Error; err != nil {
		return fmt.Errorf("release provider names: %w", err)
	}
	return nil
}

// deleteOthers deletes the rows of model whose key is not among keep.
func deleteOthers[Key string | int64](tx *gorm.DB, model any, key string, keep []Key) error {
	others := tx.Where("1 = 1")
	if len(keep) > 0 {
		others = tx.Where(key+" NOT IN ?", keep)
	}
	return others.Delete(model).Error
}
