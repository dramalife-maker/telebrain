package conversation

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"

	memorycommand "telebrain/application/memory/command"
	memoryquery "telebrain/application/memory/query"
	"telebrain/domain/chat"
	"telebrain/domain/command"
	"telebrain/domain/entityref"
	"telebrain/domain/hometopic"
	"telebrain/domain/memory"
	"telebrain/domain/project"
	settingsdomain "telebrain/domain/settings"
)

const (
	rememberRemoveHint = "/remember remove"
	// writableResetHint follows a /project writable reply: an assistant that remembers the old permission needs /reset.
	// %s is its display name.
	writableResetHint = "\n若%s還記得舊權限，打 /reset 清脈絡。"
)

// Reloader reloads the agent session of a conversation and answers with the text to reply.
type Reloader interface {
	Reload(ctx context.Context, chatID string, threadID *string) string
}

// Switcher replaces the agent of a conversation and answers with the text to reply.
type Switcher interface {
	SwitchAgent(ctx context.Context, chatID string, threadID *string, name string) string
}

// PromptSession sets the system prompt of a conversation and answers with the text to reply.
type PromptSession interface {
	SetSystemPrompt(ctx context.Context, chatID string, threadID *string, prompt string) string
}

// TopicSession closes the topic of a conversation and answers with the text to reply.
type TopicSession interface {
	CloseTopic(ctx context.Context, chatID string, threadID *string) string
}

// MemoryChanges is told about the memories the /remember command adds and updates.
type MemoryChanges interface {
	Added(ctx context.Context, content string, scope memory.Scope)
	Updated(ctx context.Context, content string, scope memory.Scope)
}

// ExternalLockdown pauses every active outside AI client and returns how many it paused.
type ExternalLockdown interface {
	Lockdown(ctx context.Context) (int64, error)
}

// Commands runs the slash commands of the admin and returns the text to reply with.
type Commands struct {
	reloader     Reloader
	switcher     Switcher
	promptChat   PromptSession
	topicChat    TopicSession
	agentNames   []string
	changes      MemoryChanges
	addMemory    *memorycommand.AddMemory
	updateMemory *memorycommand.UpdateMemory
	removeMemory *memorycommand.RemoveMemory
	listVisible  *memoryquery.ListVisibleMemories
	projects     ProjectCommands
	// assistantName is what the replies call the assistant.
	assistantName string
	// lockdown is what /lockdown pauses; nil answers that it failed.
	lockdown ExternalLockdown
}

// NewCommands creates the runner.
func NewCommands(
	reloader Reloader,
	switcher Switcher,
	promptChat PromptSession,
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
		reloader: reloader, switcher: switcher, promptChat: promptChat, topicChat: topicChat, agentNames: agentNames, changes: changes,
		addMemory: addMemory, updateMemory: updateMemory, removeMemory: removeMemory, listVisible: listVisible, projects: projects,
	}
}

// Run parses the message text as a slash command and runs it for the conversation the message came from.
func (commands *Commands) resetHint() string {
	brainConfig := settingsdomain.BrainConfig{DisplayName: commands.assistantName}
	return fmt.Sprintf(writableResetHint, brainConfig.AssistantName())
}

// WithAssistantName sets the display name the replies call the assistant by and returns commands.
func (commands *Commands) WithAssistantName(name string) *Commands {
	commands.assistantName = name
	return commands
}

// WithLockdown sets what /lockdown pauses and returns commands.
func (commands *Commands) WithLockdown(lockdown ExternalLockdown) *Commands {
	commands.lockdown = lockdown
	return commands
}

// pauseExternalAIs runs /lockdown.
func (commands *Commands) pauseExternalAIs(ctx context.Context) string {
	paused, err := int64(0), errors.New("這個 bot 沒有接上外部 AI 管理")
	if commands.lockdown != nil {
		paused, err = commands.lockdown.Lockdown(ctx)
	}
	if err != nil {
		slog.ErrorContext(ctx, "external ai lockdown failed", "error", err)
		return "緊急暫停失敗：" + err.Error() + "。請到電腦上的設定頁手動暫停。"
	}
	slog.WarnContext(ctx, "external ai lockdown", "paused", paused)
	if paused == 0 {
		return "目前沒有使用中的外部 AI。"
	}
	return fmt.Sprintf("已暫停 %d 個外部 AI，它們的鑰匙立刻失效。要恢復請到電腦上的設定頁「外部 AI 連線」。", paused)
}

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
		if message.HomeTopic != "" && message.HomeTopic != hometopic.Main {
			return command.CloseHomeRejected
		}
		return commands.topicChat.CloseTopic(ctx, message.ConversationID, message.ThreadID)
	case command.KindSystem:
		return commands.promptChat.SetSystemPrompt(ctx, message.ConversationID, message.ThreadID, parsed.Text)
	case command.KindProjectList, command.KindProjectAdd, command.KindProjectWritable, command.KindProjectRemove, command.KindProjectUnknown:
		return commands.runProjectManagement(ctx, parsed)
	case command.KindBadQuote:
		return command.BadQuoteReply
	case command.KindLockdown:
		if parsed.IsUsage {
			return command.LockdownUsage
		}
		return commands.pauseExternalAIs(ctx)
	default:
		return command.UnknownReply(parsed.Verb)
	}
}

// runProjectManagement runs /project list, add, writable and remove; a failed write answers 「錯誤：…」.
func (commands *Commands) runProjectManagement(ctx context.Context, parsed command.Command) string {
	switch parsed.Kind {
	case command.KindProjectList:
		listed, err := commands.projects.List.Handle(ctx)
		if err != nil {
			return "錯誤：" + err.Error()
		}
		return project.Listing(listed)
	case command.KindProjectAdd:
		return commands.addProject(ctx, parsed)
	case command.KindProjectWritable:
		if parsed.IsUsage {
			return command.ProjectWritableUsage
		}
		if err := commands.projects.SetWritable.Handle(ctx, parsed.Project, parsed.Writable); err != nil {
			return "錯誤：" + err.Error()
		}
		if parsed.Writable {
			return parsed.Project + " 現在可寫——agent 在這個專案裡可以改檔並執行任意指令。" + commands.resetHint()
		}
		return parsed.Project + " 現在唯讀。" + commands.resetHint()
	case command.KindProjectRemove:
		if parsed.IsUsage {
			return command.ProjectRemoveUsage
		}
		if err := commands.projects.Remove.Handle(ctx, parsed.Project); err != nil {
			return "錯誤：" + err.Error()
		}
		return "已移除 " + parsed.Project + "。相關的排程下次觸發時會自動停用。"
	default:
		return fmt.Sprintf("不認得的動作 %q。\n\n%s", parsed.Text, command.Usage())
	}
}

// addProject registers an enabled project with no description; it is read-only unless --writable was given.
func (commands *Commands) addProject(ctx context.Context, parsed command.Command) string {
	if parsed.IsUsage {
		return command.ProjectAddUsage
	}
	draft := project.Draft{Name: parsed.Project, Path: parsed.Path, Writable: parsed.Writable, Enabled: true}
	if _, err := commands.projects.Create.Handle(ctx, draft); err != nil {
		return "錯誤：" + err.Error()
	}
	// the stored path is the resolved one
	stored, err := commands.projects.List.Handle(ctx)
	if err != nil {
		return "錯誤：" + err.Error()
	}
	path := parsed.Path
	for _, listed := range stored {
		if strings.EqualFold(listed.Name, strings.TrimSpace(parsed.Project)) {
			path = listed.Path
		}
	}
	mode := "  唯讀：agent 只能讀跟分析。要放開用 `project writable`。"
	if parsed.Writable {
		mode = "  可寫：agent 可以改檔也可以跑任意指令。"
	}
	return fmt.Sprintf("已註冊 %s → %s\n%s", strings.TrimSpace(parsed.Project), path, mode)
}

func (commands *Commands) runRemember(ctx context.Context, message chat.IncomingMessage, remember command.Remember) string {
	if remember.Problem != "" {
		return "錯誤：" + remember.Problem
	}
	viewer := memory.Scope{ChatID: &message.ConversationID, ThreadID: message.ThreadID}
	switch remember.Action {
	case command.ActionAdd:
		scope := viewer
		if remember.IsGlobal {
			scope = memory.Scope{}
		}
		stored, err := commands.addMemory.Handle(ctx, memorycommand.AddInput{Content: remember.Content, Scope: scope})
		if err != nil {
			return rememberFailure(err)
		}
		commands.changes.Added(ctx, stored.Content, stored.Scope)
		return fmt.Sprintf("已新增長期記憶 %s：%s", entityref.Format(entityref.Memory, stored.ID), stored.Content)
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
			ID: remember.ID, Changes: memory.Changes{Content: &remember.Content}, Viewer: viewer, Access: memory.AccessVisible,
		})
		if err != nil {
			if errors.Is(err, memory.ErrNotFound) {
				return memory.NotFoundText(remember.ID)
			}
			return rememberFailure(err)
		}
		commands.changes.Updated(ctx, updated.Content, updated.Scope)
		return fmt.Sprintf("已更新長期記憶 %s：%s", entityref.Format(entityref.Memory, remember.ID), updated.Content)
	default:
		removed, err := commands.removeMemory.Handle(ctx, remember.ID, viewer, memory.AccessVisible)
		if err != nil {
			return "錯誤：" + err.Error()
		}
		if !removed {
			return memory.NotFoundText(remember.ID)
		}
		return fmt.Sprintf("已刪除長期記憶 %s。", entityref.Format(entityref.Memory, remember.ID))
	}
}

func rememberFailure(err error) string {
	if text, isRefusal := memory.FailureText(err, rememberRemoveHint); isRefusal {
		return text
	}
	return "錯誤：" + err.Error()
}
