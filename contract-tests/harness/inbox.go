package harness

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// EnableInbox mutates config so feed-mode receive and digest can start.
// dm / group are chat ids (optional labels via EnableInboxLabeled).
func EnableInbox(dm, group []int64) func(map[string]any) {
	return EnableInboxLabeled(whitelistEntries(dm, nil), whitelistEntries(group, nil))
}

// EnableInboxLabeled sets dm/group whitelist entries as {chat_id, label?}.
func EnableInboxLabeled(dm, group []map[string]any) func(map[string]any) {
	return func(config map[string]any) {
		inbox, _ := config["inbox"].(map[string]any)
		if inbox == nil {
			inbox = map[string]any{}
			config["inbox"] = inbox
		}
		if dm == nil {
			dm = []map[string]any{}
		}
		if group == nil {
			group = []map[string]any{}
		}
		inbox["user_client_configured"] = true
		inbox["advice_enabled"] = false
		inbox["dm_whitelist"] = dm
		inbox["group_whitelist"] = group
		inbox["digest_times"] = []any{"12:30", "20:00"}
	}
}

func whitelistEntries(ids []int64, labels map[int64]string) []map[string]any {
	out := make([]map[string]any, 0, len(ids))
	for _, id := range ids {
		entry := map[string]any{"chat_id": id}
		if labels != nil {
			if label, ok := labels[id]; ok {
				entry["label"] = label
			}
		}
		out = append(out, entry)
	}
	return out
}

// InboxRoot is <dbDir>/.brain/inbox.
func (instance *Instance) InboxRoot() string {
	return filepath.Join(filepath.Dir(instance.DBPath), ".brain", "inbox")
}

// ChatJSONLPath is the per-chat capture file.
func (instance *Instance) ChatJSONLPath(chatID int64) string {
	return filepath.Join(instance.InboxRoot(), "chats", strconv.FormatInt(chatID, 10)+".jsonl")
}

// ReadChatJSONL returns parsed JSON objects per non-empty line.
func (instance *Instance) ReadChatJSONL(t testing.TB, chatID int64) []map[string]any {
	t.Helper()
	path := instance.ChatJSONLPath(chatID)
	file, err := os.Open(path)
	if err != nil {
		t.Fatalf("open jsonl %s: %v", path, err)
	}
	defer file.Close()
	var rows []map[string]any
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var row map[string]any
		if err := json.Unmarshal([]byte(line), &row); err != nil {
			t.Fatalf("parse jsonl line %q: %v", line, err)
		}
		rows = append(rows, row)
	}
	if err := scanner.Err(); err != nil {
		t.Fatalf("read jsonl: %v", err)
	}
	return rows
}

// WaitChatJSONL waits until the chat JSONL exists and has at least minLines.
func (instance *Instance) WaitChatJSONL(t testing.TB, chatID int64, minLines int, timeout time.Duration) []map[string]any {
	t.Helper()
	var rows []map[string]any
	Eventually(t, timeout, "jsonl for chat "+strconv.FormatInt(chatID, 10), func() bool {
		path := instance.ChatJSONLPath(chatID)
		if _, err := os.Stat(path); err != nil {
			return false
		}
		rows = instance.ReadChatJSONL(t, chatID)
		return len(rows) >= minLines
	})
	return rows
}

// ListSummaryFiles lists markdown summaries under inbox/summaries.
func (instance *Instance) ListSummaryFiles(t testing.TB) []string {
	t.Helper()
	root := filepath.Join(instance.InboxRoot(), "summaries")
	var paths []string
	_ = filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil || info == nil || info.IsDir() {
			return nil
		}
		if strings.HasSuffix(info.Name(), ".md") {
			paths = append(paths, path)
		}
		return nil
	})
	return paths
}

// ClassifierYesRule makes the fake agent answer inbox classifier prompts with yes.
func ClassifierYesRule() Rule {
	return Rule{Match: "請求或待辦", Actions: []Action{{Reply: "yes"}}}
}

// ClassifierNoRule makes the fake agent answer inbox classifier prompts with no.
func ClassifierNoRule() Rule {
	return Rule{Match: "請求或待辦", Actions: []Action{{Reply: "no"}}}
}

// ClassifierGarbageRule makes the fake agent answer with unparseable text.
func ClassifierGarbageRule() Rule {
	return Rule{Match: "請求或待辦", Actions: []Action{{Reply: "maybe later"}}}
}
