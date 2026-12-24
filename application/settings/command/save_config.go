// Package command writes the settings.
package command

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"reflect"
	"slices"
	"strings"

	"telebrain/application/settings/dto"
	"telebrain/domain/entityref"
	settingsdomain "telebrain/domain/settings"
)

const generatedTokenBytes = 16

// Runtime is what saving needs to know about the running process.
type Runtime interface {
	// BoundPort is the port the process already listens on, or nil.
	BoundPort() *uint16
	// IsPortAvailable reports whether 127.0.0.1:port can be bound.
	IsPortAvailable(port uint16) bool
	// MarkPendingApply records that saved settings are not applied yet.
	MarkPendingApply()
}

// SaveConfig validates and stores new settings.
type SaveConfig struct {
	repository settingsdomain.Repository
	runtime    Runtime
	// onFirstSave, when set, runs after a first-start save is stored.
	onFirstSave func()
	// onFolderChanged, when set, runs after a save that changed the account folder of providers, with their ids.
	onFolderChanged func(ctx context.Context, providerIDs map[int64]bool)
	// studiosOf, when set, lists the ids of the studios that run on each AI Provider; a provider they use cannot be removed.
	studiosOf func(ctx context.Context) (map[int64][]int64, error)
}

// NewSaveConfig creates the command.
func NewSaveConfig(repository settingsdomain.Repository, runtime Runtime) *SaveConfig {
	return &SaveConfig{repository: repository, runtime: runtime}
}

// OnFirstSave sets what runs after a first-start save is stored and returns the command.
func (command *SaveConfig) OnFirstSave(hook func()) *SaveConfig {
	command.onFirstSave = hook
	return command
}

// OnAccountFolderChanged sets what runs after a save changed the account folder of providers and returns the command.
func (command *SaveConfig) OnAccountFolderChanged(hook func(ctx context.Context, providerIDs map[int64]bool)) *SaveConfig {
	command.onFolderChanged = hook
	return command
}

// RefuseRemovingProvidersOfStudios sets how a save finds the studios of each AI Provider (provider id to studio ids) and
// returns the command; a save that removes a provider a studio runs on is refused, naming the studios.
func (command *SaveConfig) RefuseRemovingProvidersOfStudios(studiosOf func(ctx context.Context) (map[int64][]int64, error)) *SaveConfig {
	command.studiosOf = studiosOf
	return command
}

// pendingSave is a merged and validated configuration that is not stored yet.
type pendingSave struct {
	config settingsdomain.Config
	// isFirst is true when no readable settings were stored.
	isFirst bool
	// stored is what was stored before; the zero Config when isFirst.
	stored settingsdomain.Config
}

// Handle merges the request with the stored settings, validates and saves it.
// A validation failure is returned as *dto.ValidationError.
func (command *SaveConfig) Handle(ctx context.Context, input dto.SaveConfigInput) error {
	pending, err := command.prepare(ctx, input)
	if err != nil {
		return err
	}
	return command.commit(ctx, pending)
}

// prepare merges the request with the stored settings and validates the result; it writes nothing.
func (command *SaveConfig) prepare(ctx context.Context, input dto.SaveConfigInput) (pendingSave, error) {
	config := input.Config

	// 1. 載入原設定，保留遮罩的秘密與請求沒帶的欄位
	stored, err := command.repository.Load(ctx)
	if err != nil {
		return pendingSave{}, fmt.Errorf("load stored settings: %w", err)
	}
	if stored.State == settingsdomain.LoadStateLoaded {
		original := stored.Config
		config.KeepMaskedSecrets(original)
		if !input.HasHeartbeat {
			config.Heartbeat = original.Heartbeat
		}
		if !input.HasAdviceEnabled {
			config.Inbox.AdviceEnabled = original.Inbox.AdviceEnabled
		}
		if !input.HasShowTab {
			config.Inbox.ShowTab = original.Inbox.ShowTab
		}
		if !input.HasOwnerAliases {
			config.Inbox.OwnerAliases = original.Inbox.OwnerAliases
		}
		if !input.HasAnalysisAgent {
			config.Inbox.AnalysisAgent = original.Inbox.AnalysisAgent
		}
		if !input.HasTodoSync {
			config.Features.TodoSync = original.Features.TodoSync
		}
		if !input.HasAdviceAutoAsk {
			config.Features.AdviceAutoAsk = original.Features.AdviceAutoAsk
		}
		if !input.HasHabitLearning {
			config.Features.HabitLearning = original.Features.HabitLearning
		}
		if !input.HasCoworkerBot {
			config.Features.CoworkerBot = original.Features.CoworkerBot
		}
		if !input.HasMiniApp {
			config.MiniApp = original.MiniApp
		}
		if !input.HasMCPGateway {
			config.MCPGateway = original.MCPGateway
		}
		if !input.HasDisplayName {
			config.Brain.DisplayName = original.Brain.DisplayName
		}
		config.MCP.Token = original.MCP.Token
		// 沒帶類型的聊天沿用儲存的類型與標籤
		for chatID, access := range config.Chat.Allowed {
			if before, isStored := original.Chat.Allowed[chatID]; isStored && access.Kind == "" {
				access.Kind, access.MemoryTags = before.Kind, before.MemoryTags
				config.Chat.Allowed[chatID] = access
			}
		}
		config.FollowRenamedBrain(original.Agents)
	} else {
		if config.Chat.Token == settingsdomain.SecretMask {
			return pendingSave{}, &dto.ValidationError{Fields: []settingsdomain.FieldError{{
				Field:   "chat.token",
				Message: "原設定無法讀取，遮罩的 token 無從保留；請填入完整 token",
			}}}
		}
		if config.MCP.Token == settingsdomain.SecretMask {
			token, err := generateToken()
			if err != nil {
				return pendingSave{}, err
			}
			config.MCP.Token = token
		}
	}

	// 2. 首次啟動時 MCP port 綁不到就改用範圍內第一個可用的
	if stored.State != settingsdomain.LoadStateLoaded && config.MCP.Port != 0 && !command.runtime.IsPortAvailable(config.MCP.Port) {
		port, found := settingsdomain.FirstFreePort(func(port uint16) bool {
			return !config.IsOtherListenerPort(port) && command.runtime.IsPortAvailable(port)
		})
		if !found {
			return pendingSave{}, &dto.ValidationError{Fields: []settingsdomain.FieldError{{Field: "mcp.port", Message: settingsdomain.NoFreePortMessage()}}}
		}
		config.MCP.Port = port
	}

	// 3. 驗證
	for chatID, access := range config.Chat.Allowed {
		if access.Kind != "" {
			config.Chat.Allowed[chatID] = access.Normalized()
		}
	}
	config.NormalizeAgentHomes()
	if fieldErrors := config.ValidateForSave(settingsdomain.SaveOptions{
		IsPortAvailable: command.runtime.IsPortAvailable,
		BoundPort:       command.runtime.BoundPort(),
		StoredAgents:    stored.Config.Agents,
	}); len(fieldErrors) > 0 {
		return pendingSave{}, &dto.ValidationError{Fields: fieldErrors}
	}
	if err := command.checkRemovedProviders(ctx, stored, config); err != nil {
		return pendingSave{}, err
	}
	return pendingSave{config: config, isFirst: stored.State != settingsdomain.LoadStateLoaded, stored: stored.Config}, nil
}

// checkRemovedProviders refuses a save that removes a provider a studio runs on, naming the studios by their W- number.
func (command *SaveConfig) checkRemovedProviders(ctx context.Context, stored settingsdomain.LoadResult, config settingsdomain.Config) error {
	if command.studiosOf == nil || stored.State != settingsdomain.LoadStateLoaded {
		return nil
	}
	var removed []settingsdomain.ProviderConfig
	for _, provider := range stored.Config.Providers {
		if _, kept := config.Provider(provider.ID); !kept {
			removed = append(removed, provider)
		}
	}
	if len(removed) == 0 {
		return nil
	}
	studios, err := command.studiosOf(ctx)
	if err != nil {
		return fmt.Errorf("list the studios of the providers: %w", err)
	}
	var fields []settingsdomain.FieldError
	for _, provider := range removed {
		ids := slices.Sorted(slices.Values(studios[provider.ID]))
		if len(ids) == 0 {
			continue
		}
		refs := make([]string, 0, len(ids))
		for _, id := range ids {
			refs = append(refs, entityref.Format(entityref.Studio, id))
		}
		fields = append(fields, settingsdomain.FieldError{Field: "providers", Message: fmt.Sprintf("不能刪除 AI Provider「%s」：工作室 %s 還在用它", provider.Name, strings.Join(refs, "、"))})
	}
	if len(fields) > 0 {
		return &dto.ValidationError{Fields: fields}
	}
	return nil
}

// commit stores a prepared configuration and marks it pending apply, unless it changed only what takes effect at once.
func (command *SaveConfig) commit(ctx context.Context, pending pendingSave) error {
	if err := command.repository.Save(ctx, pending.config); err != nil {
		return fmt.Errorf("save settings: %w", err)
	}
	if pending.isFirst || !command.changedLiveSettingsOnly(ctx, pending.stored) {
		command.runtime.MarkPendingApply()
	}
	if pending.isFirst && command.onFirstSave != nil {
		command.onFirstSave()
	}
	if changed := settingsdomain.ChangedConfigDirs(pending.stored.Providers, pending.config.Providers); len(changed) > 0 && !pending.isFirst && command.onFolderChanged != nil {
		command.onFolderChanged(ctx, changed)
	}
	return nil
}

// changedLiveSettingsOnly reports whether what is stored now differs from before, and only in settings the running
// process reads anew on every use or not at all: inbox.show_tab and inbox.analysis_agent. The console must treat the same
// settings as live (views/js/settings/state.js). A store that cannot be read back counts as any other change.
func (command *SaveConfig) changedLiveSettingsOnly(ctx context.Context, before settingsdomain.Config) bool {
	after, err := command.repository.Load(ctx)
	if err != nil || after.State != settingsdomain.LoadStateLoaded {
		return false
	}
	if before.Inbox.ShowTab == after.Config.Inbox.ShowTab && before.Inbox.AnalysisAgent == after.Config.Inbox.AnalysisAgent {
		return false
	}
	before.Inbox.ShowTab, before.Inbox.AnalysisAgent = after.Config.Inbox.ShowTab, after.Config.Inbox.AnalysisAgent
	return reflect.DeepEqual(before, after.Config)
}

func generateToken() (string, error) {
	buffer := make([]byte, generatedTokenBytes)
	if _, err := rand.Read(buffer); err != nil {
		return "", fmt.Errorf("generate mcp token: %w", err)
	}
	return hex.EncodeToString(buffer), nil
}
