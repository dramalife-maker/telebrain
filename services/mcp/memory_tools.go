package mcp

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"telebrain/application/memory/command"
	"telebrain/application/memory/query"
	"telebrain/domain/memory"
)

const emptyChatIDMessage = "錯誤：chat_id 不能是空的。"

// MemoryNotifier tells the live main-chat sessions about a memory that was added or updated.
type MemoryNotifier interface {
	Added(ctx context.Context, content string, scope memory.Scope)
	Updated(ctx context.Context, content string, scope memory.Scope)
}

// MemoryTools are the memory_* tools. Every method answers with the text the brain reads, errors included;
// the brain only ever reaches the memories of the chat and thread it names.
type MemoryTools struct {
	addMemory    *command.AddMemory
	updateMemory *command.UpdateMemory
	removeMemory *command.RemoveMemory
	listVisible  *query.ListVisibleMemories
	notifier     MemoryNotifier
}

// NewMemoryTools creates the tools.
func NewMemoryTools(
	addMemory *command.AddMemory,
	updateMemory *command.UpdateMemory,
	removeMemory *command.RemoveMemory,
	listVisible *query.ListVisibleMemories,
	notifier MemoryNotifier,
) *MemoryTools {
	return &MemoryTools{addMemory: addMemory, updateMemory: updateMemory, removeMemory: removeMemory, listVisible: listVisible, notifier: notifier}
}

// MemoryAddArguments are the arguments of memory_add.
type MemoryAddArguments struct {
	Content  string     `json:"content"`
	ChatID   FlexibleID `json:"chat_id"`
	ThreadID FlexibleID `json:"thread_id"`
}

// MemoryListArguments are the arguments of memory_list.
type MemoryListArguments struct {
	ChatID   FlexibleID `json:"chat_id"`
	ThreadID FlexibleID `json:"thread_id"`
}

// MemoryUpdateArguments are the arguments of memory_update.
type MemoryUpdateArguments struct {
	MemoryID int64      `json:"memory_id"`
	Content  string     `json:"content"`
	ChatID   FlexibleID `json:"chat_id"`
	ThreadID FlexibleID `json:"thread_id"`
}

// MemoryRemoveArguments are the arguments of memory_remove.
type MemoryRemoveArguments struct {
	MemoryID int64      `json:"memory_id"`
	ChatID   FlexibleID `json:"chat_id"`
	ThreadID FlexibleID `json:"thread_id"`
}

// scopeOf is the scope of the calling session; ok is false when the chat id is blank.
func scopeOf(chatID, threadID FlexibleID) (memory.Scope, bool) {
	chat := strings.TrimSpace(string(chatID))
	if chat == "" {
		return memory.Scope{}, false
	}
	scope := memory.Scope{ChatID: &chat}
	if thread := string(threadID); thread != "" {
		scope.ThreadID = &thread
	}
	return scope, true
}

// Add stores a memory bound to the caller's chat and thread; the brain cannot write a global one.
func (tools *MemoryTools) Add(ctx context.Context, arguments MemoryAddArguments) string {
	scope, hasChat := scopeOf(arguments.ChatID, arguments.ThreadID)
	if !hasChat {
		return emptyChatIDMessage
	}
	stored, err := tools.addMemory.Handle(ctx, arguments.Content, scope)
	if err != nil {
		return memoryWriteMessage(err, "memory_remove")
	}
	tools.notifier.Added(ctx, stored.Content, stored.Scope)
	return fmt.Sprintf("已新增長期記憶 #%d：%s", stored.ID, stored.Content)
}

// List answers with the global memories and those of the caller's chat and thread.
func (tools *MemoryTools) List(ctx context.Context, arguments MemoryListArguments) string {
	scope, hasChat := scopeOf(arguments.ChatID, arguments.ThreadID)
	if !hasChat {
		return emptyChatIDMessage
	}
	memories, err := tools.listVisible.Handle(ctx, scope)
	if err != nil {
		return "錯誤：" + err.Error()
	}
	if len(memories) == 0 {
		return "目前沒有長期記憶。"
	}
	return memory.FormatList(memories)
}

// Update replaces the content of a memory of exactly the caller's scope.
func (tools *MemoryTools) Update(ctx context.Context, arguments MemoryUpdateArguments) string {
	scope, hasChat := scopeOf(arguments.ChatID, arguments.ThreadID)
	if !hasChat {
		return emptyChatIDMessage
	}
	updated, err := tools.updateMemory.Handle(ctx, command.UpdateInput{
		ID: arguments.MemoryID, Content: arguments.Content, Viewer: scope, Access: memory.AccessOwn,
	})
	if err != nil {
		return memoryWriteMessage(err, "memory_remove", arguments.MemoryID)
	}
	tools.notifier.Updated(ctx, updated.Content, updated.Scope)
	return fmt.Sprintf("已更新長期記憶 #%d：%s", arguments.MemoryID, updated.Content)
}

// Remove deletes a memory of exactly the caller's scope.
func (tools *MemoryTools) Remove(ctx context.Context, arguments MemoryRemoveArguments) string {
	scope, hasChat := scopeOf(arguments.ChatID, arguments.ThreadID)
	if !hasChat {
		return emptyChatIDMessage
	}
	removed, err := tools.removeMemory.Handle(ctx, arguments.MemoryID, scope, memory.AccessOwn)
	if err != nil {
		return "錯誤：" + err.Error()
	}
	if !removed {
		return notFoundMemoryMessage(arguments.MemoryID)
	}
	return fmt.Sprintf("已刪除長期記憶 #%d。", arguments.MemoryID)
}

func notFoundMemoryMessage(id int64) string { return memory.NotFoundText(id) }

// memoryWriteMessage is the error answer of a failed memory write; removeHint names the way to free room,
// and ids carries the memory id of an update.
func memoryWriteMessage(err error, removeHint string, ids ...int64) string {
	if text, isRefusal := memory.FailureText(err, removeHint); isRefusal {
		return text
	}
	if errors.Is(err, memory.ErrNotFound) && len(ids) == 1 {
		return memory.NotFoundText(ids[0])
	}
	return "錯誤：" + err.Error()
}
