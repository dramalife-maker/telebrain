package mcp

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"telebrain/application/memory/command"
	"telebrain/application/memory/query"
	"telebrain/domain/entityref"
	"telebrain/domain/memory"
)

const emptyChatIDMessage = "錯誤：chat_id 不能是空的。"

// habitRefusal answers a write that would create or change a habit: the memories tagged memory.TagHabit are written
// only by the buttons of the habit proposals and the console.
const habitRefusal = "錯誤：「習慣」記憶只能由擁有者採用提議，或在控制台的記憶頁修改。"

// Bounds of the read tools.
const (
	maxReadIDs       = 10
	maxSearchResults = 20
	maxRelated       = 3
)

// MemoryNotifier tells the live main-chat sessions about a memory that was added or updated.
type MemoryNotifier interface {
	Added(ctx context.Context, content string, scope memory.Scope)
	Updated(ctx context.Context, content string, scope memory.Scope)
}

// MemoryTools are the memory_* tools. Every method answers with the text the brain reads, errors included;
// the brain only ever reaches the memories of the chat and thread it names, plus the global ones for reading, and
// writes no habit.
type MemoryTools struct {
	addMemory    *command.AddMemory
	updateMemory *command.UpdateMemory
	removeMemory *command.RemoveMemory
	listVisible  *query.ListVisibleMemories
	listActive   *query.ListActiveMemories
	notifier     MemoryNotifier
	now          func() time.Time
}

// NewMemoryTools creates the tools; now is time.Now in production.
func NewMemoryTools(
	addMemory *command.AddMemory,
	updateMemory *command.UpdateMemory,
	removeMemory *command.RemoveMemory,
	listVisible *query.ListVisibleMemories,
	listActive *query.ListActiveMemories,
	notifier MemoryNotifier,
	now func() time.Time,
) *MemoryTools {
	return &MemoryTools{
		addMemory: addMemory, updateMemory: updateMemory, removeMemory: removeMemory,
		listVisible: listVisible, listActive: listActive, notifier: notifier, now: now,
	}
}

// MemoryAddArguments are the arguments of memory_add.
type MemoryAddArguments struct {
	Content   string     `json:"content"`
	Title     string     `json:"title"`
	Tag       string     `json:"tag"`
	ExpiresAt string     `json:"expires_at"`
	ChatID    FlexibleID `json:"chat_id"`
	ThreadID  FlexibleID `json:"thread_id"`
}

// MemoryListArguments are the arguments of memory_list.
type MemoryListArguments struct {
	ChatID   FlexibleID `json:"chat_id"`
	ThreadID FlexibleID `json:"thread_id"`
}

// MemoryGetArguments are the arguments of memory_get.
type MemoryGetArguments struct {
	IDs      []int64    `json:"ids"`
	ChatID   FlexibleID `json:"chat_id"`
	ThreadID FlexibleID `json:"thread_id"`
}

// MemorySearchArguments are the arguments of memory_search; an empty Tag does not filter.
type MemorySearchArguments struct {
	Keyword  string     `json:"keyword"`
	Tag      string     `json:"tag"`
	ChatID   FlexibleID `json:"chat_id"`
	ThreadID FlexibleID `json:"thread_id"`
}

// MemoryUpdateArguments are the arguments of memory_update; a nil field was omitted.
type MemoryUpdateArguments struct {
	MemoryID  int64      `json:"memory_id"`
	Content   *string    `json:"content"`
	Title     *string    `json:"title"`
	Tag       *string    `json:"tag"`
	ExpiresAt *string    `json:"expires_at"`
	ChatID    FlexibleID `json:"chat_id"`
	ThreadID  FlexibleID `json:"thread_id"`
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

// namesHabit reports whether a tag, once cleaned, is the one of a habit.
func namesHabit(tag string) bool {
	cleaned, err := memory.Changes{Tag: &tag}.Clean()
	return err == nil && *cleaned.Tag == memory.TagHabit
}

// habitWriteRefusal is the answer to a change of the memory of id when the caller sees it as a habit, or cannot be told
// whether it is one; empty lets the change go on.
func (tools *MemoryTools) habitWriteRefusal(ctx context.Context, scope memory.Scope, id int64) string {
	visible, err := tools.listVisible.Handle(ctx, scope)
	if err != nil {
		return "錯誤：" + err.Error()
	}
	if slices.ContainsFunc(visible, func(one memory.Memory) bool { return one.ID == id && one.Tag == memory.TagHabit }) {
		return habitRefusal
	}
	return ""
}

// Add stores a memory bound to the caller's chat and thread, the brain cannot write a global one, and names the
// memories that resemble it.
func (tools *MemoryTools) Add(ctx context.Context, arguments MemoryAddArguments) string {
	scope, hasChat := scopeOf(arguments.ChatID, arguments.ThreadID)
	if !hasChat {
		return emptyChatIDMessage
	}
	if namesHabit(arguments.Tag) {
		return habitRefusal
	}
	stored, err := tools.addMemory.Handle(ctx, command.AddInput{
		Content: arguments.Content, Scope: scope, Title: arguments.Title, Tag: arguments.Tag, ExpiresAt: arguments.ExpiresAt,
	})
	if err != nil {
		return memoryWriteMessage(err, "memory_remove")
	}
	tools.notifier.Added(ctx, stored.Content, stored.Scope)
	return fmt.Sprintf("已新增長期記憶 %s。", entityref.Format(entityref.Memory, stored.ID)) + tools.similarNote(ctx, stored)
}

// similarNote is the line naming the visible memories, expired ones included, that resemble added; empty when none
// does. A failed read is logged, as the add has succeeded.
func (tools *MemoryTools) similarNote(ctx context.Context, added memory.Memory) string {
	visible, err := tools.listVisible.Handle(ctx, added.Scope)
	if err != nil {
		slog.WarnContext(ctx, "could not look for similar memories", "memory_id", added.ID, "error", err)
		return ""
	}
	similar := memory.Similar(added, visible, maxRelated)
	if len(similar) == 0 {
		return ""
	}
	today := memory.Today(tools.now())
	names := make([]string, 0, len(similar))
	for _, one := range similar {
		name := memoryLine(one)
		if one.Expired(today) {
			name += "（已過期）"
		}
		names = append(names, name)
	}
	return "\n相似：" + strings.Join(names, "、") + "；同一件事請用 memory_update 更新舊的那筆並刪除重複"
}

// memoryLine is the one-line name of a memory: id, global mark, tag and display title.
func memoryLine(stored memory.Memory) string {
	line := fmt.Sprintf("%s ", entityref.Format(entityref.Memory, stored.ID))
	if stored.IsGlobal() {
		line += "[全域] "
	}
	if stored.Tag != "" {
		line += "[" + stored.Tag + "] "
	}
	return line + stored.DisplayTitle()
}

func memoryLines(memories []memory.Memory) string {
	lines := make([]string, 0, len(memories))
	for _, stored := range memories {
		lines = append(lines, memoryLine(stored))
	}
	return strings.Join(lines, "\n")
}

// List names the unexpired global memories and those of the caller's chat and thread.
func (tools *MemoryTools) List(ctx context.Context, arguments MemoryListArguments) string {
	scope, hasChat := scopeOf(arguments.ChatID, arguments.ThreadID)
	if !hasChat {
		return emptyChatIDMessage
	}
	memories, err := tools.listActive.Handle(ctx, scope)
	if err != nil {
		return "錯誤：" + err.Error()
	}
	if len(memories) == 0 {
		return "目前沒有長期記憶。"
	}
	return memoryLines(memories)
}

// Get answers with the full memories of the ids the caller sees, expired ones included, each followed by the
// unexpired memories related to it.
func (tools *MemoryTools) Get(ctx context.Context, arguments MemoryGetArguments) string {
	scope, hasChat := scopeOf(arguments.ChatID, arguments.ThreadID)
	switch {
	case !hasChat:
		return emptyChatIDMessage
	case len(arguments.IDs) == 0:
		return "錯誤：ids 不能是空的。"
	case len(arguments.IDs) > maxReadIDs:
		return fmt.Sprintf("錯誤：一次最多讀 %d 筆。", maxReadIDs)
	}
	visible, err := tools.listVisible.Handle(ctx, scope)
	if err != nil {
		return "錯誤：" + err.Error()
	}
	today := memory.Today(tools.now())
	active := slices.DeleteFunc(slices.Clone(visible), func(one memory.Memory) bool { return one.Expired(today) })
	blocks := make([]string, 0, len(arguments.IDs))
	for _, id := range arguments.IDs {
		index := slices.IndexFunc(visible, func(one memory.Memory) bool { return one.ID == id })
		if index < 0 {
			blocks = append(blocks, memory.NotFoundText(id))
			continue
		}
		blocks = append(blocks, memoryBlock(visible[index], active, today))
	}
	return strings.Join(blocks, "\n\n")
}

func memoryBlock(stored memory.Memory, active []memory.Memory, today string) string {
	expiry := cmp.Or(stored.ExpiresAt, "永久")
	if stored.Expired(today) {
		expiry += "（已過期）"
	}
	block := memoryLine(stored) + "\n有效期：" + expiry + "\n" + stored.Content
	related := memory.Similar(stored, active, maxRelated)
	if len(related) == 0 {
		return block
	}
	names := make([]string, 0, len(related))
	for _, one := range related {
		names = append(names, fmt.Sprintf("%s %s", entityref.Format(entityref.Memory, one.ID), one.DisplayTitle()))
	}
	return block + "\n相關：" + strings.Join(names, "、")
}

// Search names the unexpired memories the caller sees whose title or content holds the keyword, newest first.
func (tools *MemoryTools) Search(ctx context.Context, arguments MemorySearchArguments) string {
	scope, hasChat := scopeOf(arguments.ChatID, arguments.ThreadID)
	if !hasChat {
		return emptyChatIDMessage
	}
	keyword, tag := strings.TrimSpace(arguments.Keyword), strings.TrimSpace(arguments.Tag)
	if keyword == "" {
		return "錯誤：keyword 不能是空的。"
	}
	memories, err := tools.listActive.Handle(ctx, scope)
	if err != nil {
		return "錯誤：" + err.Error()
	}
	var found []memory.Memory
	for _, stored := range slices.Backward(memories) {
		if len(found) < maxSearchResults && stored.Contains(keyword) && (tag == "" || stored.Tag == tag) {
			found = append(found, stored)
		}
	}
	if len(found) == 0 {
		return "沒有符合的記憶"
	}
	return memoryLines(found)
}

// Update changes the given fields of a memory of exactly the caller's scope.
func (tools *MemoryTools) Update(ctx context.Context, arguments MemoryUpdateArguments) string {
	scope, hasChat := scopeOf(arguments.ChatID, arguments.ThreadID)
	if !hasChat {
		return emptyChatIDMessage
	}
	if arguments.Tag != nil && namesHabit(*arguments.Tag) {
		return habitRefusal
	}
	if refusal := tools.habitWriteRefusal(ctx, scope, arguments.MemoryID); refusal != "" {
		return refusal
	}
	updated, err := tools.updateMemory.Handle(ctx, command.UpdateInput{
		ID: arguments.MemoryID, Viewer: scope, Access: memory.AccessOwn,
		Changes: memory.Changes{Content: arguments.Content, Title: arguments.Title, Tag: arguments.Tag, ExpiresAt: arguments.ExpiresAt},
	})
	if err != nil {
		return memoryWriteMessage(err, "memory_remove", arguments.MemoryID)
	}
	tools.notifier.Updated(ctx, updated.Content, updated.Scope)
	return fmt.Sprintf("已更新長期記憶 %s：%s", entityref.Format(entityref.Memory, arguments.MemoryID), updated.Content)
}

// Remove deletes a memory of exactly the caller's scope.
func (tools *MemoryTools) Remove(ctx context.Context, arguments MemoryRemoveArguments) string {
	scope, hasChat := scopeOf(arguments.ChatID, arguments.ThreadID)
	if !hasChat {
		return emptyChatIDMessage
	}
	if refusal := tools.habitWriteRefusal(ctx, scope, arguments.MemoryID); refusal != "" {
		return refusal
	}
	removed, err := tools.removeMemory.Handle(ctx, arguments.MemoryID, scope, memory.AccessOwn)
	if err != nil {
		return "錯誤：" + err.Error()
	}
	if !removed {
		return notFoundMemoryMessage(arguments.MemoryID)
	}
	return fmt.Sprintf("已刪除長期記憶 %s。", entityref.Format(entityref.Memory, arguments.MemoryID))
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
