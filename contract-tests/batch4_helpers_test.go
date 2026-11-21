package contracttests

import (
	"context"
	"encoding/json"
	"path/filepath"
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
	taskOpenedPrefix  = "已在目前聊天開了新 topic"
	projectSwitched   = "已切換到專案"
	systemUpdated     = "system prompt 已更新。"
	systemCleared     = "system prompt 已清除。"
	extractMatch      = "從使用者的 /task 說明中抽出"
)

// extractRule replies to the /task extraction prompt with project and title JSON.
// An empty projectName writes JSON null for project.
func extractRule(projectName, title string) harness.Rule {
	var project any
	if projectName == "" {
		project = nil
	} else {
		project = projectName
	}
	payload, _ := json.Marshal(map[string]any{"project": project, "title": title})
	return harness.Rule{Match: extractMatch, Actions: []harness.Action{{Reply: string(payload)}}}
}

// extractFailRule makes the extraction turn fail with a JSON-RPC error.
func extractFailRule() harness.Rule {
	return harness.Rule{Match: extractMatch, Actions: []harness.Action{{Fail: "extraction boom"}}}
}

// projectPath returns the on-disk path Options.Projects creates for name under the instance directory.
func projectPath(inst *harness.Instance, name string) string {
	return filepath.Join(inst.Dir, "projects", name)
}

// brainWorkdir is the fixed brain working directory for this instance.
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

// waitTopicCreated waits until FakeBot recorded a createForumTopic for the instance chat and returns it.
func waitTopicCreated(t *testing.T, inst *harness.Instance) harness.BotRequest {
	t.Helper()
	return inst.Bot.WaitRequestNamed(t, "createForumTopic", inst.ChatID, eventTimeout)
}

// parseTopicID reads message_thread_id from a createForumTopic request's recorded response is not
// available; tests parse the confirmation reply instead.
func parseTopicIDFromReply(t *testing.T, reply string) int64 {
	t.Helper()
	const marker = "thread="
	index := strings.Index(reply, marker)
	if index < 0 {
		t.Fatalf("reply lacks thread id: %q", reply)
	}
	rest := reply[index+len(marker):]
	end := strings.IndexAny(rest, "，）。")
	if end < 0 {
		end = len(rest)
	}
	var topicID int64
	for _, character := range rest[:end] {
		if character < '0' || character > '9' {
			break
		}
		topicID = topicID*10 + int64(character-'0')
	}
	if topicID == 0 {
		t.Fatalf("could not parse thread id from %q", reply)
	}
	return topicID
}
