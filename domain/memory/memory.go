// Package memory holds the explicit long-term memories the user and the brain keep.
package memory

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"telebrain/domain/entityref"
)

// Limits of the memory store.
const (
	MaxChars = 1200
	// MaxCount is how many memories one scope may hold.
	MaxCount = 100
)

// Errors of a memory write.
var (
	ErrEmpty    = errors.New("memory content is empty")
	ErrTooLong  = errors.New("memory content too long")
	ErrAtLimit  = errors.New("memory scope is full")
	ErrNotFound = errors.New("memory not found")
	// ErrHabit refuses a write of a habit by a way that may not change habits.
	ErrHabit = errors.New("habits are not written this way")
)

// Scope is where a memory applies: nothing is global, a chat with a nil ThreadID is the chat without topics,
// and a chat with a thread is that topic.
type Scope struct {
	ChatID   *string
	ThreadID *string
}

// Normalize drops the thread of a global scope.
func (scope Scope) Normalize() Scope {
	if scope.ChatID == nil {
		return Scope{}
	}
	return scope
}

// IsGlobal reports whether the scope has no chat.
func (scope Scope) IsGlobal() bool { return scope.ChatID == nil }

// Equal reports whether two scopes name the same chat and thread.
func (scope Scope) Equal(other Scope) bool {
	return equalText(scope.ChatID, other.ChatID) && equalText(scope.ThreadID, other.ThreadID)
}

func equalText(left, right *string) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}
	return *left == *right
}

// Memory is a stored memory.
type Memory struct {
	ID      int64
	Content string
	Scope   Scope
	// Title, Tag and ExpiresAt are empty when absent. ExpiresAt is the last day, in Taiwan, the memory holds.
	Title, Tag, ExpiresAt string
	// SourceAdviceID is the inbox advice the memory came from; nil is none. The advice may no longer exist.
	SourceAdviceID *int64
	// HabitChatID is the inbox source chat a habit applies to; nil is every chat. Only a memory tagged TagHabit has one.
	HabitChatID *int64
}

// TagHabit is the tag of a memory that is an adopted habit of the owner.
const TagHabit = "習慣"

// IsGlobal reports whether the memory applies everywhere.
func (memory Memory) IsGlobal() bool { return memory.Scope.IsGlobal() }

// VisibleTo reports whether a viewer in scope sees the memory: global memories and the viewer's own scope.
func (memory Memory) VisibleTo(viewer Scope) bool {
	return memory.IsGlobal() || memory.Scope.Equal(viewer.Normalize())
}

// OwnedBy reports whether the memory is scoped to exactly the viewer's scope; a global memory is nobody's.
func (memory Memory) OwnedBy(viewer Scope) bool {
	return !memory.IsGlobal() && memory.Scope.Equal(viewer.Normalize())
}

// Access is how widely a caller may change memories.
type Access int

// Access levels.
const (
	// AccessOwn lets a caller change only the memories of exactly its own scope; the brain works this way.
	AccessOwn Access = iota
	// AccessVisible lets a caller change every memory it can see, global ones included; slash commands work this way.
	AccessVisible
	// AccessAny lets a caller change every memory; the console works this way.
	AccessAny
)

// Allows reports whether a caller with this access, viewing from viewer, may change the memory.
func (access Access) Allows(memory Memory, viewer Scope) bool {
	switch access {
	case AccessAny:
		return true
	case AccessVisible:
		return memory.VisibleTo(viewer)
	default:
		return memory.OwnedBy(viewer)
	}
}

// CleanContent trims content and checks it is present and at most MaxChars characters.
func CleanContent(content string) (string, error) {
	trimmed := strings.TrimSpace(content)
	if trimmed == "" {
		return "", ErrEmpty
	}
	if utf8.RuneCountInString(trimmed) > MaxChars {
		return "", ErrTooLong
	}
	return trimmed, nil
}

// Repository stores memories.
type Repository interface {
	// Insert stores a memory created at the given time and returns its id; the ID of stored is ignored.
	Insert(ctx context.Context, stored Memory, at time.Time) (int64, error)
	// Count returns how many memories hold exactly scope.
	Count(ctx context.Context, scope Scope) (int64, error)
	// Get returns the memory, or ErrNotFound.
	Get(ctx context.Context, id int64) (Memory, error)
	// UpdateFields makes the cleaned changes to a memory and stamps the update time, or returns ErrNotFound.
	UpdateFields(ctx context.Context, id int64, changes Changes, at time.Time) error
	// Delete removes a memory and reports whether it existed.
	Delete(ctx context.Context, id int64) (bool, error)
	// ListVisible returns the global memories and those of exactly scope, ordered by id.
	ListVisible(ctx context.Context, scope Scope) ([]Memory, error)
	// ListActive is ListVisible without the memories whose expiry day is before today (DayLayout).
	ListActive(ctx context.Context, scope Scope, today string) ([]Memory, error)
	// ListAll returns every memory ordered by id.
	ListAll(ctx context.Context) ([]Memory, error)
	// Tags returns the distinct tags in lexical order.
	Tags(ctx context.Context) ([]string, error)
}

// FormatList writes one line per memory: "#id: content", with "[全域]" before the content of a global one.
func FormatList(memories []Memory) string {
	lines := make([]string, 0, len(memories))
	for _, stored := range memories {
		if stored.IsGlobal() {
			lines = append(lines, fmt.Sprintf("%s: [全域] %s", entityref.Format(entityref.Memory, stored.ID), stored.Content))
		} else {
			lines = append(lines, fmt.Sprintf("%s: %s", entityref.Format(entityref.Memory, stored.ID), stored.Content))
		}
	}
	return strings.Join(lines, "\n")
}

// FailureText is the "錯誤：…" text of a memory write that was refused; removeHint names the way to free room
// in a full scope. ok is false for any other error.
func FailureText(err error, removeHint string) (text string, ok bool) {
	switch {
	case errors.Is(err, ErrEmpty):
		return "錯誤：記憶內容不能是空的。", true
	case errors.Is(err, ErrTooLong):
		return fmt.Sprintf("錯誤：單筆記憶最多 %d 字。", MaxChars), true
	case errors.Is(err, ErrAtLimit):
		return fmt.Sprintf("錯誤：長期記憶已達上限 %d 筆，請先 %s。", MaxCount, removeHint), true
	case errors.Is(err, ErrTitleTooLong):
		return fmt.Sprintf("錯誤：標題最多 %d 字。", MaxTitleChars), true
	case errors.Is(err, ErrTagTooLong):
		return fmt.Sprintf("錯誤：標籤最多 %d 字。", MaxTagChars), true
	case errors.Is(err, ErrExpiryFormat):
		return "錯誤：有效期格式錯誤，請用 YYYY-MM-DD。", true
	case errors.Is(err, ErrNoChanges):
		return "錯誤：至少要給一個要更新的欄位。", true
	default:
		return "", false
	}
}

// NotFoundText is the error text for a memory id that is missing or not the caller's to change.
func NotFoundText(id int64) string {
	return fmt.Sprintf("錯誤：找不到長期記憶 %s。", entityref.Format(entityref.Memory, id))
}
