package scheduling

import (
	"context"
	"log/slog"

	"telebrain/domain/schedule"
	settingsdomain "telebrain/domain/settings"
)

// HomeThreads is the schedule.ThreadResolver on the stored settings, read on every call.
type HomeThreads struct {
	repository settingsdomain.Repository
}

var _ schedule.ThreadResolver = (*HomeThreads)(nil)

// NewHomeThreads creates the resolver.
func NewHomeThreads(repository settingsdomain.Repository) *HomeThreads {
	return &HomeThreads{repository: repository}
}

// Resolve implements schedule.ThreadResolver.
func (threads *HomeThreads) Resolve(ctx context.Context, chatID int64, threadID *int64) *int64 {
	result, err := threads.repository.Load(ctx)
	if err != nil {
		slog.WarnContext(ctx, "could not read the settings for the home thread", "error", err)
		return threadID
	}
	if result.State != settingsdomain.LoadStateLoaded {
		return threadID
	}
	return schedule.ResolveThread(chatID, threadID, result.Config.Chat.GroupID, result.Config.Chat.HomeThreadID)
}
