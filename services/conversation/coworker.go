package conversation

import (
	"context"
	"log/slog"
	"path/filepath"
	"strconv"

	memorycommand "telebrain/application/memory/command"
	domain "telebrain/domain/agent"
	questiondomain "telebrain/domain/coworker"
	"telebrain/domain/memory"
	settingsdomain "telebrain/domain/settings"
	coworkerservice "telebrain/services/coworker"
	"telebrain/services/telegram"
)

// coworkerDirectory holds the working directories of the coworker sessions, beside the database.
const coworkerDirectory = "coworker"

// CoworkerSetup are the collaborators of the coworker groups; without Questions their messages are dropped.
type CoworkerSetup struct {
	Questions questiondomain.Repository
	Tokens    coworkerservice.Tokens
	// Sessions forgets the records a chat had while it was trusted.
	Sessions ChatSessions
	Add      *memorycommand.AddMemory
}

// ChatSessions deletes the session records of a chat.
type ChatSessions interface {
	HandleChat(ctx context.Context, chatID string) error
}

// WithCoworkers sets the collaborators of the coworker groups and returns the service; call it before Start.
func (service *Service) WithCoworkers(setup CoworkerSetup) *Service {
	service.coworkers = setup
	return service
}

// rememberedAnswer saves an answer of the owner as a global memory and tells the main-chat sessions.
type rememberedAnswer struct {
	add      *memorycommand.AddMemory
	notifier *MemoryNotifier
}

func (saver rememberedAnswer) Save(ctx context.Context, title, content, tag string) error {
	stored, err := saver.add.Handle(ctx, memorycommand.AddInput{Content: content, Scope: memory.Scope{}, Title: title, Tag: tag})
	if err != nil {
		return err
	}
	saver.notifier.Added(ctx, stored.Content, stored.Scope)
	return nil
}

// startCoworkers makes the service of the coworker groups of config, or nil without its collaborators. A coworker group
// keeps no record of the brain, so that nothing of its time as a trusted chat can be resumed.
func (service *Service) startCoworkers(ctx context.Context, config settingsdomain.Config, client *telegram.Client, server domain.MCPServer) *coworkerservice.Service {
	setup := service.coworkers
	if setup.Questions == nil {
		return nil
	}
	for chatID, access := range config.Chat.Allowed {
		if !access.IsCoworker() || setup.Sessions == nil {
			continue
		}
		if err := setup.Sessions.HandleChat(ctx, strconv.FormatInt(chatID, 10)); err != nil {
			slog.ErrorContext(ctx, "could not forget the sessions of a coworker group", "chat_id", chatID, "error", err)
		}
	}
	server.Token = ""
	coworkers := coworkerservice.New(coworkerservice.Settings{
		Enabled: config.Features.CoworkerBot, Chat: config.Chat, Brain: config.Brain,
		Dir: filepath.Join(filepath.Dir(service.homes.DatabasePath), coworkerDirectory), Server: server,
	}, coworkerservice.Collaborators{
		Messenger: telegram.NewMessenger(client), Bot: client, Resolver: service.resolver, Tokens: setup.Tokens,
		Questions: setup.Questions, Memories: rememberedAnswer{add: setup.Add, notifier: service.notifier}, Audit: service.audit,
	})
	coworkers.Prune(ctx)
	return coworkers
}
