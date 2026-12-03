package contracttests

import (
	"context"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"telebrain/contract-tests/harness"
)

const (
	// forumChatID is a negative chat id so FakeBot marks the chat as a forum.
	forumChatID = int64(-2001)
	// closeTopicID is a non-home topic used by /close scenarios.
	closeTopicID = int64(42)

	closeHomeRejected = "不可關閉主場（General／home thread）。"
	closeUsage        = "用法：/close"
	closedPrefix      = "已關閉 topic"
	systemUpdated     = "system prompt 已更新。"
	systemCleared     = "system prompt 已清除。"
)

// projectPath returns the on-disk path Options.Projects creates for name under the instance directory.
func projectPath(inst *harness.Instance, name string) string {
	return filepath.Join(inst.Dir, "projects", name)
}

// accessNoteMarker is in the silent turn that tells a new session its projects and memory file.
const accessNoteMarker = "你的記憶檔是 "

// withoutAccessNote requires the first prompt of a new session to be its access note and returns the prompts after it.
func withoutAccessNote(t *testing.T, prompts []string) []string {
	t.Helper()
	if len(prompts) == 0 || !strings.Contains(prompts[0], accessNoteMarker) {
		t.Fatalf("a new session does not start with the access note: %q", prompts)
	}
	return prompts[1:]
}

// agentHome is the default home of the agent with the id; a single configured agent has id 1.
func agentHome(inst *harness.Instance, id int64) string {
	return filepath.Join(inst.Dir, "agents", strconv.FormatInt(id, 10))
}

// brainWorkdir is telebrain's own folder beside the database; no session runs in it.
func brainWorkdir(inst *harness.Instance) string {
	return filepath.Join(inst.Dir, ".brain")
}

// normalizePath strips Windows extended prefixes and cleans for comparison.
func normalizePath(path string) string {
	path = strings.TrimPrefix(path, `\\?\`)
	return strings.ToLower(filepath.Clean(path))
}

// samePath reports whether left and right name the same directory after cleaning.
func samePath(left, right string) bool {
	return normalizePath(left) == normalizePath(right)
}

// savedSession finds the sessions row for the instance chat and optional topic.
func savedSession(ctx context.Context, t *testing.T, inst *harness.Instance, threadID int64) harness.SavedSession {
	t.Helper()
	for _, saved := range inst.ListSavedSessions(ctx, t) {
		if saved.ChatID != itoa(inst.ChatID) {
			continue
		}
		if threadID == 0 && saved.ThreadID == nil {
			return saved
		}
		if threadID != 0 && saved.ThreadID != nil && *saved.ThreadID == harness.ThreadText(threadID) {
			return saved
		}
	}
	t.Fatalf("no saved session for chat %d topic %d: %+v", inst.ChatID, threadID, inst.ListSavedSessions(ctx, t))
	return harness.SavedSession{}
}
