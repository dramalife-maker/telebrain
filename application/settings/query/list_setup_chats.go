package query

import (
	"context"
	"fmt"
	"strings"

	runtimedomain "telebrain/domain/runtime"
	settingsdomain "telebrain/domain/settings"
	"telebrain/entity"
)

// ListSetupChats lists the chats a bot token has seen, for the first-run setup.
type ListSetupChats struct {
	repository settingsdomain.Repository
	runtime    runtimedomain.StatusProvider
	detector   settingsdomain.ChatDetector
}

// NewListSetupChats creates the query.
func NewListSetupChats(repository settingsdomain.Repository, runtime runtimedomain.StatusProvider, detector settingsdomain.ChatDetector) *ListSetupChats {
	return &ListSetupChats{repository: repository, runtime: runtime, detector: detector}
}

// Handle detects the chats of token; settings.SecretMask stands for the stored token. While the runtime is running
// it returns settings.ErrDetectWhileRunning without calling Telegram; for the other errors see
// settings.ErrBotTokenFormat and settings.ChatDetector.
func (query *ListSetupChats) Handle(ctx context.Context, token string) (settingsdomain.ChatDetection, error) {
	if query.runtime.Snapshot().Mode == entity.ModeRunning {
		return settingsdomain.ChatDetection{}, settingsdomain.ErrDetectWhileRunning
	}
	token = strings.TrimSpace(token)
	if token == settingsdomain.SecretMask {
		stored, err := query.repository.Load(ctx)
		if err != nil {
			return settingsdomain.ChatDetection{}, fmt.Errorf("load stored token: %w", err)
		}
		token = ""
		if stored.State == settingsdomain.LoadStateLoaded {
			token = stored.Config.Chat.Token
		}
	}
	if !settingsdomain.ValidBotToken(token) {
		return settingsdomain.ChatDetection{}, settingsdomain.ErrBotTokenFormat
	}
	return query.detector.DetectChats(ctx, token)
}
