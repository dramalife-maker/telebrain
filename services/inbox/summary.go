package inbox

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	domain "telebrain/domain/inbox"
)

// noThreadDirectory is the summary directory of a chat without topics.
const noThreadDirectory = "_"

// SummaryInput is what one thread summary of a digest period is written from.
type SummaryInput struct {
	ChatID      int64
	ChatTitle   string
	ThreadID    *string
	ThreadTitle string
	PeriodStart string
	PeriodEnd   string
	Timezone    string
	GeneratedAt string
	PeriodID    string
	// Overview is the body of the period summary.
	Overview     string
	PendingLines []string
	OtherLines   []string
}

// SummaryPath is <root>/summaries/<chat_id>/<thread, or _>/<period_id>.md.
func SummaryPath(root Root, chatID int64, threadID *string, periodID string) string {
	thread := noThreadDirectory
	if threadID != nil {
		thread = *threadID
	}
	return filepath.Join(string(root), "summaries", strconv.FormatInt(chatID, 10), thread, periodID+".md")
}

func bulletList(lines []string) string {
	if len(lines) == 0 {
		return "（無）"
	}
	bullets := make([]string, 0, len(lines))
	for _, line := range lines {
		bullets = append(bullets, "- "+line)
	}
	return strings.Join(bullets, "\n")
}

// RenderSummary is the Markdown of a thread summary.
func RenderSummary(input SummaryInput) string {
	thread := "null"
	if input.ThreadID != nil {
		thread = *input.ThreadID
	}
	return fmt.Sprintf("# Inbox summary\n\n- chat_id: %d\n- chat_title: %s\n- thread_id: %s\n- thread_title: %s\n- period_start: %s\n- period_end: %s\n- timezone: %s\n- generated_at: %s\n\n"+
		"## 時段摘要\n\n%s\n\n## 待確認請求\n\n%s\n\n## 其他動態\n\n%s\n",
		input.ChatID, input.ChatTitle, thread, input.ThreadTitle, input.PeriodStart, input.PeriodEnd, input.Timezone, input.GeneratedAt,
		input.Overview, bulletList(input.PendingLines), bulletList(input.OtherLines))
}

// WriteSummary writes the summary of a thread and period, replacing the one of the same period.
func WriteSummary(root Root, input SummaryInput) error {
	path := SummaryPath(root, input.ChatID, input.ThreadID, input.PeriodID)
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return fmt.Errorf("create summary directory: %w", err)
	}
	if err := os.WriteFile(path, []byte(RenderSummary(input)), 0o600); err != nil {
		return fmt.Errorf("write summary %s: %w", path, err)
	}
	return nil
}

// ReadSummary reads a summary; the error says it is missing.
func ReadSummary(root Root, chatID int64, threadID *string, periodID string) (string, error) {
	path := SummaryPath(root, chatID, threadID, periodID)
	content, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("找不到 summary：%s", path)
	}
	return string(content), nil
}

// Summaries reads the summaries under an inbox root.
type Summaries struct{ root Root }

// NewSummaries creates the reader.
func NewSummaries(root Root) *Summaries { return &Summaries{root: root} }

// Read returns the Markdown of a summary.
func (summaries *Summaries) Read(chatID int64, threadID *string, periodID string) (string, error) {
	return ReadSummary(summaries.root, chatID, threadID, periodID)
}

// List returns at most limit of the stored summaries the filter keeps, the newest period first, then by chat and
// thread, and how many the filter keeps in all. A file whose path is not chat/thread/period.md is left out.
func (summaries *Summaries) List(filter domain.SummaryFilter, limit int) ([]domain.SummaryEntry, int, error) {
	var entries []domain.SummaryEntry
	base := filepath.Join(string(summaries.root), "summaries")
	err := filepath.WalkDir(base, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			if errors.Is(walkErr, fs.ErrNotExist) {
				return nil
			}
			return walkErr
		}
		if entry.IsDir() || filepath.Ext(path) != ".md" {
			return nil
		}
		relative, err := filepath.Rel(base, path)
		if err != nil {
			return err
		}
		parts := strings.Split(filepath.ToSlash(relative), "/")
		if len(parts) != 3 {
			return nil
		}
		chat, err := strconv.ParseInt(parts[0], 10, 64)
		if err != nil || filter.ChatID != nil && chat != *filter.ChatID {
			return nil
		}
		found := domain.SummaryEntry{ChatID: chat, PeriodID: strings.TrimSuffix(parts[2], ".md")}
		if parts[1] != noThreadDirectory {
			thread := parts[1]
			found.ThreadID = &thread
		}
		entries = append(entries, found)
		return nil
	})
	if err != nil {
		return nil, 0, fmt.Errorf("list summaries: %w", err)
	}
	if filter.HasTitle() {
		summaries.readTitles(entries)
		entries = keepTitledChats(entries, filter)
	}
	entries = slices.DeleteFunc(entries, func(entry domain.SummaryEntry) bool { return !filter.MatchesPeriod(entry.PeriodID) })
	slices.SortFunc(entries, func(left, right domain.SummaryEntry) int {
		if byPeriod := cmp.Compare(right.PeriodID, left.PeriodID); byPeriod != 0 {
			return byPeriod
		}
		if byChat := cmp.Compare(left.ChatID, right.ChatID); byChat != 0 {
			return byChat
		}
		return cmp.Compare(threadText(left.ThreadID), threadText(right.ThreadID))
	})
	total := len(entries)
	entries = entries[:min(total, max(limit, 0))]
	if !filter.HasTitle() {
		summaries.readTitles(entries)
	}
	return entries, total, nil
}

// readTitles fills the chat and thread titles of the entries from their files; an unreadable file leaves them empty.
func (summaries *Summaries) readTitles(entries []domain.SummaryEntry) {
	for index := range entries {
		body, err := ReadSummary(summaries.root, entries[index].ChatID, entries[index].ThreadID, entries[index].PeriodID)
		if err != nil {
			continue
		}
		entries[index].ChatTitle, entries[index].ThreadTitle = metadataOf(body, "chat_title"), metadataOf(body, "thread_title")
	}
}

// keepTitledChats keeps the entries of the chats whose chat title, in any of their entries, the filter matches.
func keepTitledChats(entries []domain.SummaryEntry, filter domain.SummaryFilter) []domain.SummaryEntry {
	titles := map[int64][]string{}
	for _, entry := range entries {
		titles[entry.ChatID] = append(titles[entry.ChatID], entry.ChatTitle)
	}
	matched := map[int64]bool{}
	for chat, chatTitles := range titles {
		matched[chat] = filter.MatchesTitles(chatTitles)
	}
	return slices.DeleteFunc(entries, func(entry domain.SummaryEntry) bool { return !matched[entry.ChatID] })
}

func threadText(thread *string) string {
	if thread == nil {
		return ""
	}
	return *thread
}

// metadataOf is the value of the metadata bullet "- name: value" of a summary; empty when it has none.
func metadataOf(body, name string) string {
	for _, line := range strings.Split(body, "\n") {
		if value, found := strings.CutPrefix(line, "- "+name+": "); found {
			return value
		}
	}
	return ""
}

// PruneSummaries deletes the summary files last modified before cutoff and returns how many it deleted.
func PruneSummaries(root Root, cutoff time.Time) (int, error) {
	removed := 0
	base := filepath.Join(string(root), "summaries")
	err := filepath.WalkDir(base, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			if errors.Is(walkErr, fs.ErrNotExist) {
				return nil
			}
			return walkErr
		}
		if entry.IsDir() || filepath.Ext(path) != ".md" {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if info.ModTime().Before(cutoff) {
			if err := os.Remove(path); err != nil {
				return err
			}
			removed++
		}
		return nil
	})
	if err != nil {
		return removed, fmt.Errorf("prune summaries: %w", err)
	}
	return removed, nil
}
