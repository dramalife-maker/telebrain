package servercmd

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	mcpclientcommand "telebrain/application/mcpclient/command"

	memorycommand "telebrain/application/memory/command"
	sessioncommand "telebrain/application/session/command"
	settingscommand "telebrain/application/settings/command"
	"telebrain/database/repository"
	"telebrain/domain/chat"
	settingsdomain "telebrain/domain/settings"
	studiodomain "telebrain/domain/studio"
	"telebrain/environment"
	"telebrain/services/conversation"
	"telebrain/services/mcp"
	onboardingservice "telebrain/services/onboarding"
	studioservice "telebrain/services/studio"
	"telebrain/services/supervisor"
)

// provideTurnLog records the brain turns; the record of the first reply is a file beside the database.
func provideTurnLog(options environment.Options) (*onboardingservice.TurnLog, error) {
	database, err := filepath.Abs(options.DBPath)
	if err != nil {
		return nil, fmt.Errorf("resolve %s: %w", options.DBPath, err)
	}
	return onboardingservice.NewTurnLog(database + onboardingservice.ReplyMarkerSuffix), nil
}

// provideTopicRecord creates the process-wide record of the topics seen in the home group.
func provideTopicRecord() *chat.TopicRecord { return chat.NewTopicRecord(nil) }

// provideConversation is the conversation the supervisor starts, with the turns of its brain recorded and the coworker
// groups served.
func provideConversation(service *conversation.Service, turns *onboardingservice.TurnLog, topics *chat.TopicRecord, coworkers conversation.CoworkerSetup, externalAIs *mcpclientcommand.ManageClients, studios conversation.StudioSetup) supervisor.Conversation {
	return service.RecordTopics(topics).RecordTurns(turns).WithCoworkers(coworkers).WithExternalLockdown(externalAIs).WithStudios(studios)
}

// provideCoworkerSetup gives the coworker groups their store, MCP tokens and the two memory and session commands.
func provideCoworkerSetup(questions *repository.CoworkerQuestionRepository, runs *mcp.RunRegistry, sessions *sessioncommand.DeleteSession, add *memorycommand.AddMemory) conversation.CoworkerSetup {
	return conversation.CoworkerSetup{Questions: questions, Tokens: runs, Sessions: sessions, Add: add}
}

// provideSaveConfig saves settings; a first start also forgets the brain turns recorded before it, and a save that
// changes the account folder of providers ends the conversations and studio PMs that run on them in the background.
func provideSaveConfig(repository settingsdomain.Repository, runtime settingscommand.Runtime, turns *onboardingservice.TurnLog, conversations *conversation.Service, studios *studioservice.Service, studioRepository studiodomain.Repository) *settingscommand.SaveConfig {
	return settingscommand.NewSaveConfig(repository, runtime).OnFirstSave(turns.Reset).RefuseRemovingProvidersOfStudios(studiosOfProviders(studioRepository)).OnAccountFolderChanged(func(ctx context.Context, providerIDs map[int64]bool) {
		ctx = context.WithoutCancel(ctx)
		go func() {
			conversations.EndProviderSessions(ctx, providerIDs)
			if _, err := studios.RestartPMsOfProviders(ctx, providerIDs); err != nil && !errors.Is(err, studioservice.ErrNotRunning) {
				slog.WarnContext(ctx, "could not restart the studio PMs after an account folder changed", "error", err)
			}
		}()
	})
}

// studiosOfProviders lists the ids of the studios by the AI Provider they run on; a studio without one is left out.
func studiosOfProviders(repository studiodomain.Repository) func(ctx context.Context) (map[int64][]int64, error) {
	return func(ctx context.Context) (map[int64][]int64, error) {
		studios, err := repository.Studios(ctx)
		if err != nil {
			return nil, err
		}
		byProvider := map[int64][]int64{}
		for _, config := range studios {
			if config.ProviderID != nil {
				byProvider[*config.ProviderID] = append(byProvider[*config.ProviderID], config.ID)
			}
		}
		return byProvider, nil
	}
}
