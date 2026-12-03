package servercmd

import (
	"fmt"
	"path/filepath"

	settingscommand "telebrain/application/settings/command"
	"telebrain/domain/chat"
	settingsdomain "telebrain/domain/settings"
	"telebrain/environment"
	"telebrain/services/conversation"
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

// provideConversation is the conversation the supervisor starts, with the turns of its brain recorded.
func provideConversation(service *conversation.Service, turns *onboardingservice.TurnLog, topics *chat.TopicRecord) supervisor.Conversation {
	return service.RecordTopics(topics).RecordTurns(turns)
}

// provideSaveConfig saves settings; a first start also forgets the brain turns recorded before it.
func provideSaveConfig(repository settingsdomain.Repository, runtime settingscommand.Runtime, turns *onboardingservice.TurnLog) *settingscommand.SaveConfig {
	return settingscommand.NewSaveConfig(repository, runtime).OnFirstSave(turns.Reset)
}
