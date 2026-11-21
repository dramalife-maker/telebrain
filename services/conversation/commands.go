package conversation

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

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

// ProjectSession switches the project of a conversation and sets its system prompt; each answers with the text
// to reply.
type ProjectSession interface {
	SwitchProject(ctx context.Context, chatID string, threadID *string, name string) string
	SetSystemPrompt(ctx context.Context, chatID string, threadID *string, prompt string) string
}

// TopicSession closes the topic of a conversation and opens a topic for a task; each answers with the text to
// reply.
type TopicSession interface {
	CloseTopic(ctx context.Context, chatID string, threadID *string) string
	OpenTask(ctx context.Context, chatID, description string, agent *string) string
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
	projectChat  ProjectSession
	topicChat    TopicSession
	agentNames   []string
	changes      MemoryChanges
	addMemory    *memorycommand.AddMemory
	updateMemory *memorycommand.UpdateMemory
	removeMemory *memorycommand.RemoveMemory
	listVisible  *memoryquery.ListVisibleMemories
	projects     ProjectCommands
}

// NewCommands creates the runner.
func NewCommands(
	reloader Reloader,
	switcher Switcher,
	projectChat ProjectSession,
	topicChat TopicSession,
	agentNames []string,
	changes MemoryChanges,
	addMemory *memorycommand.AddMemory,
	updateMemory *memorycommand.UpdateMemory,
	removeMemory *memorycommand.RemoveMemory,
	listVisible *memoryquery.ListVisibleMemories,
	projects ProjectCommands,
) *Commands {
	return &Commands{
		reloader: reloader, switcher: switcher, projectChat: projectChat, topicChat: topicChat, agentNames: agentNames, changes: changes,
		addMemory: addMemory, updateMemory: updateMemory, removeMemory: removeMemory, listVisible: listVisible, projects: projects,
	}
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
	case command.KindClose:
		if parsed.IsUsage {
			return command.CloseUsage
		}
		return commands.topicChat.CloseTopic(ctx, message.ConversationID, message.ThreadID)
	case command.KindTask:
		return commands.runTask(ctx, message, parsed)
	case command.KindProjectSwitch:
		return commands.runProjectSwitch(ctx, message, parsed)
	case command.KindProjectSystem:
		return commands.runProjectSystem(ctx, parsed)
	case command.KindSystem:
		return commands.projectChat.SetSystemPrompt(ctx, message.ConversationID, message.ThreadID, parsed.Text)
	case command.KindUnsupported:
		return fmt.Sprintf("Go 版尚未支援 /%s。", parsed.Verb)
	case command.KindBadQuote:
		return command.BadQuoteReply
	default:
		return command.UnknownReply(parsed.Verb)
	}
}

// runTask opens a task topic; an agent that is not enabled, or a --agent without a name, answers the usage.
func (commands *Commands) runTask(ctx context.Context, message chat.IncomingMessage, parsed command.Command) string {
	if parsed.IsUsage || (parsed.Agent != "" && !slices.Contains(commands.agentNames, parsed.Agent)) {
		return command.TaskUsage(commands.agentNames)
	}
	var agent *string
	if parsed.Agent != "" {
		agent = &parsed.Agent
	}
	return commands.topicChat.OpenTask(ctx, message.ConversationID, parsed.Text, agent)
}

// runProjectSwitch switches to an enabled project by its stored name, or clears the binding with "none"; any other
// name answers the usage with the enabled projects.
func (commands *Commands) runProjectSwitch(ctx context.Context, message chat.IncomingMessage, parsed command.Command) string {
	projects, err := commands.projects.List.Handle(ctx)
	if err != nil {
		return "錯誤：" + err.Error()
	}
	var names []string
	for _, enabled := range projects {
		if enabled.Enabled {
			names = append(names, enabled.Name)
		}
	}
	if parsed.IsUsage {
		return command.ProjectSwitchUsage(names)
	}
	if strings.EqualFold(parsed.Project, "none") {
		return commands.projectChat.SwitchProject(ctx, message.ConversationID, message.ThreadID, "none")
	}
	for _, name := range names {
		if strings.EqualFold(name, parsed.Project) {
			return commands.projectChat.SwitchProject(ctx, message.ConversationID, message.ThreadID, name)
		}
	}
	return command.ProjectSwitchUsage(names)
}

// runProjectSystem sets or clears the default system prompt of a project; the name is echoed as typed.
func (commands *Commands) runProjectSystem(ctx context.Context, parsed command.Command) string {
	if parsed.IsUsage {
		return command.ProjectSystemUsage
	}
	if err := commands.projects.SetPrompt.Handle(ctx, parsed.Project, parsed.Text); err != nil {
		return "錯誤：" + err.Error()
	}
	if parsed.Text == "" {
		return parsed.Project + " 的 project system prompt 已清除。"
	}
	return parsed.Project + " 的 project system prompt 已設定。"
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
