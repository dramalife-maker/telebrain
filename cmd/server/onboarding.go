package servercmd

import (
	"fmt"
	"path/filepath"
	mcpclientcommand "telebrain/application/mcpclient/command"

	memorycommand "telebrain/application/memory/command"
	sessioncommand "telebrain/application/session/command"
	settingscommand "telebrain/application/settings/command"
	"telebrain/database/repository"
	"telebrain/domain/chat"
	settingsdomain "telebrain/domain/settings"
	"telebrain/environment"
	"telebrain/services/conversation"
	"telebrain/services/mcp"
	onboardingservice "telebrain/services/onboarding"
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

// provideSaveConfig saves settings; a first start also forgets the brain turns recorded before it.
func provideSaveConfig(repository settingsdomain.Repository, runtime settingscommand.Runtime, turns *onboardingservice.TurnLog) *settingscommand.SaveConfig {
	return settingscommand.NewSaveConfig(repository, runtime).OnFirstSave(turns.Reset)
}
