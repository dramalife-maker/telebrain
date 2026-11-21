package conversation

import (
	"context"
	"errors"
	"fmt"
	"slices"

	memorycommand "telebrain/application/memory/command"
	memoryquery "telebrain/application/memory/query"
	"telebrain/domain/chat"
	"telebrain/domain/command"
	"telebrain/domain/memory"
)

const rememberRemoveHint = "/remember remove"

// Reloader reloads the agent session of a conversation and answers with the text to reply.
type Reloader interface {
	Reload(ctx context.Context, chatID string, threadID *string) string
}

// Switcher replaces the agent of a conversation and answers with the text to reply.
type Switcher interface {
	SwitchAgent(ctx context.Context, chatID string, threadID *string, name string) string
}

// MemoryChanges is told about the memories the /remember command adds and updates.
type MemoryChanges interface {
	Added(ctx context.Context, content string, scope memory.Scope)
	Updated(ctx context.Context, content string, scope memory.Scope)
}

// Commands runs the slash commands of the admin and returns the text to reply with.
type Commands struct {
	reloader     Reloader
	switcher     Switcher
	agentNames   []string
	changes      MemoryChanges
	addMemory    *memorycommand.AddMemory
	updateMemory *memorycommand.UpdateMemory
	removeMemory *memorycommand.RemoveMemory
	listVisible  *memoryquery.ListVisibleMemories
}

// NewCommands creates the runner.
func NewCommands(
	reloader Reloader,
	switcher Switcher,
	agentNames []string,
	changes MemoryChanges,
	addMemory *memorycommand.AddMemory,
	updateMemory *memorycommand.UpdateMemory,
	removeMemory *memorycommand.RemoveMemory,
	listVisible *memoryquery.ListVisibleMemories,
) *Commands {
	return &Commands{reloader: reloader, switcher: switcher, agentNames: agentNames, changes: changes, addMemory: addMemory, updateMemory: updateMemory, removeMemory: removeMemory, listVisible: listVisible}
}

// Run parses the message text as a slash command and runs it for the conversation the message came from.
func (commands *Commands) Run(ctx context.Context, message chat.IncomingMessage) string {
	parsed := command.Parse(message.Text)
	switch parsed.Kind {
	case command.KindHelp:
		return command.Usage()
	case command.KindReset:
		if parsed.IsUsage {
			return command.ResetUsage
		}
		return commands.reloader.Reload(ctx, message.ConversationID, message.ThreadID)
	case command.KindRemember:
		if parsed.IsUsage {
			return command.RememberUsage
		}
		return commands.runRemember(ctx, message, parsed.Remember)
	case command.KindAgent:
		if parsed.IsUsage || !slices.Contains(commands.agentNames, parsed.Agent) {
			return command.AgentUsage(commands.agentNames)
		}
		return commands.switcher.SwitchAgent(ctx, message.ConversationID, message.ThreadID, parsed.Agent)
	case command.KindUnsupported:
		return fmt.Sprintf("Go 版尚未支援 /%s。", parsed.Verb)
	case command.KindBadQuote:
		return command.BadQuoteReply
	default:
		return command.UnknownReply(parsed.Verb)
	}
}

func (commands *Commands) runRemember(ctx context.Context, message chat.IncomingMessage, remember command.Remember) string {
	viewer := memory.Scope{ChatID: &message.ConversationID, ThreadID: message.ThreadID}
	switch remember.Action {
	case command.ActionAdd:
		scope := viewer
		if remember.IsGlobal {
			scope = memory.Scope{}
		}
		stored, err := commands.addMemory.Handle(ctx, remember.Content, scope)
		if err != nil {
			return rememberFailure(err)
		}
		commands.changes.Added(ctx, stored.Content, stored.Scope)
		return fmt.Sprintf("已新增長期記憶 #%d：%s", stored.ID, stored.Content)
	case command.ActionList:
		memories, err := commands.listVisible.Handle(ctx, viewer)
		if err != nil {
			return "錯誤：" + err.Error()
		}
		if len(memories) == 0 {
			return "目前沒有長期記憶。"
		}
		return memory.FormatList(memories)
	case command.ActionUpdate:
		updated, err := commands.updateMemory.Handle(ctx, memorycommand.UpdateInput{
			ID: remember.ID, Content: remember.Content, Viewer: viewer, Access: memory.AccessVisible,
		})
		if err != nil {
			if errors.Is(err, memory.ErrNotFound) {
				return memory.NotFoundText(remember.ID)
			}
			return rememberFailure(err)
		}
		commands.changes.Updated(ctx, updated.Content, updated.Scope)
		return fmt.Sprintf("已更新長期記憶 #%d：%s", remember.ID, updated.Content)
	default:
		removed, err := commands.removeMemory.Handle(ctx, remember.ID, viewer, memory.AccessVisible)
		if err != nil {
			return "錯誤：" + err.Error()
		}
		if !removed {
			return memory.NotFoundText(remember.ID)
		}
		return fmt.Sprintf("已刪除長期記憶 #%d。", remember.ID)
	}
}

func rememberFailure(err error) string {
	if text, isRefusal := memory.FailureText(err, rememberRemoveHint); isRefusal {
		return text
	}
	return "錯誤：" + err.Error()
}
