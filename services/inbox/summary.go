package inbox

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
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
