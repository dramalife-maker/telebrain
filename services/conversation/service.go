// Package conversation connects the Telegram updates of the allowed senders to the brain.
package conversation

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	domain "telebrain/domain/agent"
	"telebrain/domain/chat"
	"telebrain/domain/relay"
	settingsdomain "telebrain/domain/settings"
	"telebrain/services/brain"
	"telebrain/services/mcp"
	"telebrain/services/telegram"
)

const (
	drainTimeout  = 60 * time.Second
	mcpHost       = "127.0.0.1"
	handleFailure = "處理這則訊息時出錯："
	commandPrefix = "/"
	closeTimeout  = 10 * time.Second
)

// Workdir is the empty directory agent sessions run in.
type Workdir string

// Service runs the brain for the saved configuration.
type Service struct {
	resolver      domain.Resolver
	sessionReader brain.SessionReader
	sessionWriter brain.SessionWriter
	replies       *relay.Relay
	workdir       Workdir
}

// NewService creates the service.
func NewService(
	resolver domain.Resolver,
	sessionReader brain.SessionReader,
	sessionWriter brain.SessionWriter,
	replies *relay.Relay,
	workdir Workdir,
) *Service {
	return &Service{resolver: resolver, sessionReader: sessionReader, sessionWriter: sessionWriter, replies: replies, workdir: workdir}
}

// Start polls the bot for updates and gives the allowed messages to a new brain. The returned stop function
// ends the polling, waits for the running turns and ends the agent sessions; polling also ends with parent.
func (service *Service) Start(parent context.Context, config settingsdomain.Config, client *telegram.Client, botUsername string) (stop func()) {
	ctx, cancel := context.WithCancel(parent)
	messenger := telegram.NewMessenger(client)
	tools := make([]string, 0)
	for _, tool := range mcp.ToolNames() {
		tools = append(tools, mcp.PermissionTitles(tool)...)
	}
	conversationBrain := brain.New(brain.Options{
		Messenger: messenger, Resolver: service.resolver,
		SessionReader: service.sessionReader, SessionWriter: service.sessionWriter, Replies: service.replies,
		Brain: config.Brain, Agents: config.Agents, GroupID: config.Chat.GroupID, HomeThreadID: config.Chat.HomeThreadID,
		Workdir: string(service.workdir),
		MCPServers: []domain.MCPServer{{
			Name: mcp.ServerName, URL: fmt.Sprintf("http://%s:%d/mcp", mcpHost, config.MCP.Port), Token: config.MCP.Token,
		}},
		Gate: brain.NewToolGate(tools),
	})

	var turns sync.WaitGroup
	dispatcher := telegram.NewDispatcher(telegram.NewAllowlist(config.Chat), botUsername, func(message chat.IncomingMessage) {
		requireMention := false
		if access, isAllowed := allowedAccess(config, message.ConversationID); isAllowed {
			requireMention = access.RequireMention
		}
		turns.Add(1)
		go func() {
			defer turns.Done()
			route(context.WithoutCancel(ctx), conversationBrain, messenger, requireMention, message)
		}()
	})
	polling := make(chan struct{})
	go func() {
		defer close(polling)
		client.Poll(ctx, dispatcher.Handle)
	}()

	return func() {
		cancel()
		<-polling
		drained := make(chan struct{})
		go func() {
			turns.Wait()
			close(drained)
		}()
		select {
		case <-drained:
		case <-time.After(drainTimeout):
			slog.Warn("running turns did not finish before shutdown")
		}
		closeCtx, cancel := context.WithTimeout(context.Background(), closeTimeout)
		defer cancel()
		conversationBrain.Close(closeCtx)
	}
}

func allowedAccess(config settingsdomain.Config, conversationID string) (settingsdomain.ChatAccess, bool) {
	for chatID, access := range config.Chat.Allowed {
		if fmt.Sprint(chatID) == conversationID {
			return access, true
		}
	}
	return settingsdomain.ChatAccess{}, false
}

// MessageHandler takes the messages the brain should answer.
type MessageHandler interface {
	Handle(ctx context.Context, message chat.IncomingMessage) error
}

// route gives a message to handler. Slash commands are ignored, as are group messages that do not mention
// the bot where a mention is required; a failure is reported in the chat of the message.
func route(ctx context.Context, handler MessageHandler, messenger chat.Messenger, requireMention bool, message chat.IncomingMessage) {
	if strings.HasPrefix(strings.TrimLeft(message.Text, " \t\r\n"), commandPrefix) {
		slog.InfoContext(ctx, "ignored a slash command", "chat_id", message.ConversationID)
		return
	}
	if message.IsGroup && !message.Mentioned && requireMention {
		slog.DebugContext(ctx, "ignored a group message without a mention", "chat_id", message.ConversationID)
		return
	}
	if err := handler.Handle(ctx, message); err != nil {
		slog.ErrorContext(ctx, "could not handle the message", "chat_id", message.ConversationID, "error", err)
		_, sendErr := messenger.Send(ctx, chat.SendRequest{
			ChatID: message.ConversationID, ThreadID: message.ThreadID, Text: handleFailure + err.Error(), Format: chat.FormatPlain,
		})
		if sendErr != nil {
			slog.WarnContext(ctx, "could not report the failure", "error", sendErr)
		}
	}
}
