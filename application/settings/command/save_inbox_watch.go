package command

import (
	"context"
	"errors"
	"fmt"

	"telebrain/application/settings/dto"
	settingsdomain "telebrain/domain/settings"
)

// ErrNoStoredSettings is saving a part of the settings before complete settings are stored.
var ErrNoStoredSettings = errors.New("no stored settings to update")

// InboxWatch is what the inbox setup step decides.
type InboxWatch struct {
	DMs    []settingsdomain.InboxWhitelistEntry
	Groups []settingsdomain.InboxWhitelistEntry
	// AdviceEnabled turns the proactive advice on.
	AdviceEnabled bool
}

// SaveInboxWatch stores the inbox whitelists and the proactive advice switch and nothing else. The receive and the
// inbox tasks read them on every use, so no apply is pending afterwards.
type SaveInboxWatch struct {
	repository settingsdomain.Repository
}

// NewSaveInboxWatch creates the command.
func NewSaveInboxWatch(repository settingsdomain.Repository) *SaveInboxWatch {
	return &SaveInboxWatch{repository: repository}
}

// Handle replaces the whitelists and the switch. An entry without a chat id or listed twice is *dto.ValidationError;
// settings that are not complete are ErrNoStoredSettings.
func (command *SaveInboxWatch) Handle(ctx context.Context, watch InboxWatch) error {
	stored, err := command.repository.Load(ctx)
	if err != nil {
		return fmt.Errorf("load stored settings: %w", err)
	}
	if stored.State != settingsdomain.LoadStateLoaded {
		return ErrNoStoredSettings
	}
	fields := append(checkWhitelist("inbox.dm_whitelist", watch.DMs), checkWhitelist("inbox.group_whitelist", watch.Groups)...)
	if len(fields) > 0 {
		return &dto.ValidationError{Fields: fields}
	}
	config := stored.Config
	watch.DMs, watch.Groups = keepAutoAsk(watch.DMs, config.Inbox.DMWhitelist), keepAutoAsk(watch.Groups, config.Inbox.GroupWhitelist)
	config.Inbox.DMWhitelist, config.Inbox.GroupWhitelist, config.Inbox.AdviceEnabled = watch.DMs, watch.Groups, watch.AdviceEnabled
	if err := command.repository.Save(ctx, config); err != nil {
		return fmt.Errorf("save settings: %w", err)
	}
	return nil
}

// checkWhitelist reports the first entry of a whitelist that has no chat id or is listed twice.
func checkWhitelist(field string, entries []settingsdomain.InboxWhitelistEntry) []settingsdomain.FieldError {
	seen := map[int64]bool{}
	for _, entry := range entries {
		if entry.ChatID == 0 || seen[entry.ChatID] {
			return []settingsdomain.FieldError{{Field: field, Message: fmt.Sprintf("聊天 %d 的 ID 無效或重複", entry.ChatID)}}
		}
		seen[entry.ChatID] = true
	}
	return nil
}

// keepAutoAsk keeps the automatic asking permission of the chats that are still watched unless the request carries it.
func keepAutoAsk(entries, stored []settingsdomain.InboxWhitelistEntry) []settingsdomain.InboxWhitelistEntry {
	allowed := map[int64]bool{}
	for _, entry := range stored {
		allowed[entry.ChatID] = entry.AllowAutoAsk
	}
	kept := make([]settingsdomain.InboxWhitelistEntry, 0, len(entries))
	for _, entry := range entries {
		if !entry.AutoAskSet {
			entry.AllowAutoAsk = allowed[entry.ChatID]
		}
		entry.AutoAskSet = false
		kept = append(kept, entry)
	}
	return kept
}
