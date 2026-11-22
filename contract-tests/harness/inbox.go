package harness

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// InboxSchedulerLocation is the timezone used to format digest_times HH:MM.
// Matches telebrain's default scheduler.timezone (Asia/Taipei).
const InboxSchedulerLocation = "Asia/Taipei"

// digestSlotLookback is how far before "now" the sole digest_times entry is placed.
// Rust force_digest_window with no last_digest_end starts at the previous slot;
// this keeps that start well before ObservedMessageTime(now).
const digestSlotLookback = 3 * time.Hour

// observedMessageLookback is how far before "now" ObservedText stamps the message.
const observedMessageLookback = 2 * time.Minute

// InboxSchedulerLoc returns Asia/Taipei, or a fixed +08:00 zone if the tz database is missing.
func InboxSchedulerLoc() *time.Location {
	loc, err := time.LoadLocation(InboxSchedulerLocation)
	if err != nil {
		return time.FixedZone("CST", 8*3600)
	}
	return loc
}

// DigestTimesForForceWindow returns one HH:MM slot (scheduler local) at now−3h.
// With no last_digest_end, force_digest_window uses that slot as period_start.
func DigestTimesForForceWindow(now time.Time) []string {
	local := now.In(InboxSchedulerLoc()).Add(-digestSlotLookback)
	return []string{local.Format("15:04")}
}

// ObservedMessageTime is the wall time stamped on ObservedText / ObservedOutgoing.
func ObservedMessageTime(now time.Time) time.Time {
	return now.Add(-observedMessageLookback)
}

// PreviousDigestSlotStart is the absolute local time of the sole DigestTimesForForceWindow
// entry on the same calendar day as now (for assertions against force_digest_window).
func PreviousDigestSlotStart(now time.Time) time.Time {
	loc := InboxSchedulerLoc()
	local := now.In(loc)
	slot := DigestTimesForForceWindow(now)[0]
	hour, _ := strconv.Atoi(slot[:2])
	min, _ := strconv.Atoi(slot[3:5])
	return time.Date(local.Year(), local.Month(), local.Day(), hour, min, 0, 0, loc)
}

// EnableInbox mutates config so feed-mode receive and digest can start.
// dm / group are chat ids (optional labels via EnableInboxLabeled).
func EnableInbox(dm, group []int64) func(map[string]any) {
	return EnableInboxLabeled(whitelistEntries(dm, nil), whitelistEntries(group, nil))
}

// EnableInboxAdvice is EnableInbox with advice_enabled true.
func EnableInboxAdvice(dm, group []int64) func(map[string]any) {
	base := EnableInbox(dm, group)
	return func(config map[string]any) {
		base(config)
		inbox := config["inbox"].(map[string]any)
		inbox["advice_enabled"] = true
	}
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
		times := DigestTimesForForceWindow(time.Now())
		digestTimes := make([]any, len(times))
		for i, t := range times {
			digestTimes[i] = t
		}
		inbox["digest_times"] = digestTimes
	}
}

// EnableTodoDestinationMcpAgent sets inbox todo destination to mcp_agent.
func EnableTodoDestinationMcpAgent(name, url, token, instruction string) func(map[string]any) {
	return func(config map[string]any) {
		inbox, _ := config["inbox"].(map[string]any)
		if inbox == nil {
			inbox = map[string]any{}
			config["inbox"] = inbox
		}
		inbox["todo_destination"] = "mcp_agent"
		inbox["todo_mcp_name"] = name
		inbox["todo_mcp_url"] = url
		inbox["todo_mcp_token"] = token
		inbox["todo_instruction"] = instruction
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

const (
	adviceAnalyzeMatch = "inbox discussion advisor"
	adviceReevalMatch  = "re-evaluating an inbox suggestion"
	adviceGroupMatch   = "re-evaluating a topic group"
	mcpAgentSinkMatch  = "<<<INBOX_ITEM_BEGIN>>>"
	adviceSuggestJSON  = `{"decision":"suggest","duplicate_of":null,"summary":"對方請確認範圍","facts":["來源有請求"],"questions":["範圍是什麼？"],"next_step":"回覆釐清","reply_draft":"請問細部範圍？"}`
	adviceSkipJSON     = `{"decision":"skip","duplicate_of":null,"summary":"","facts":[],"questions":[],"next_step":"","reply_draft":null}`
	adviceGarbageJSON  = `not-json-at-all`
	reevalResolvedJSON = `{"decision":"resolved","summary":"","facts":[],"questions":[],"next_step":"","reply_draft":null}`
)

// AdviceSuggestRule answers initial Advice analysis with a valid suggest result.
func AdviceSuggestRule() Rule {
	return Rule{Match: adviceAnalyzeMatch, Actions: []Action{{Reply: adviceSuggestJSON}}}
}

// AdviceSkipRule answers initial Advice analysis with decision skip.
func AdviceSkipRule() Rule {
	return Rule{Match: adviceAnalyzeMatch, Actions: []Action{{Reply: adviceSkipJSON}}}
}

// AdviceDuplicateRule answers initial analysis with duplicate_of id.
func AdviceDuplicateRule(ofID int64) Rule {
	body := fmt.Sprintf(
		`{"decision":"duplicate","duplicate_of":%d,"summary":"","facts":[],"questions":[],"next_step":"","reply_draft":null}`,
		ofID,
	)
	return Rule{Match: adviceAnalyzeMatch, Actions: []Action{{Reply: body}}}
}

// AdviceGarbageRule answers initial analysis with invalid JSON.
func AdviceGarbageRule() Rule {
	return Rule{Match: adviceAnalyzeMatch, Actions: []Action{{Reply: adviceGarbageJSON}}}
}

// AdviceAnalyzeFailRule ends the analysis turn with a JSON-RPC error.
func AdviceAnalyzeFailRule() Rule {
	return Rule{Match: adviceAnalyzeMatch, Actions: []Action{{Fail: "analyzer boom"}}}
}

// ReevalResolvedRule answers single-suggestion re-evaluation with resolved.
func ReevalResolvedRule() Rule {
	return Rule{Match: adviceReevalMatch, Actions: []Action{{Reply: reevalResolvedJSON}}}
}

// ReevalUpdateRule answers single-suggestion re-evaluation with an update.
func ReevalUpdateRule(summary string) Rule {
	body := fmt.Sprintf(
		`{"decision":"update","summary":%q,"facts":["已更新"],"questions":["還要什麼？"],"next_step":"再確認","reply_draft":"收到，謝謝"}`,
		summary,
	)
	return Rule{Match: adviceReevalMatch, Actions: []Action{{Reply: body}}}
}

// GroupReevalResolvedRule assigns inbound messageID to adviceID and resolves it.
func GroupReevalResolvedRule(messageID, adviceID int64) Rule {
	body := fmt.Sprintf(
		`{"assignments":[{"message_id":%d,"advice_id":%d}],"suggestions":[{"advice_id":%d,"decision":"resolved","summary":"","facts":[],"questions":[],"next_step":"","reply_draft":null}]}`,
		messageID, adviceID, adviceID,
	)
	return Rule{Match: adviceGroupMatch, Actions: []Action{{Reply: body}}}
}

// GroupReevalOutboundResolvedRule resolves a member when only outbound triggered (empty assignments).
func GroupReevalOutboundResolvedRule(adviceID int64) Rule {
	body := fmt.Sprintf(
		`{"assignments":[],"suggestions":[{"advice_id":%d,"decision":"resolved","summary":"","facts":[],"questions":[],"next_step":"","reply_draft":null}]}`,
		adviceID,
	)
	return Rule{Match: adviceGroupMatch, Actions: []Action{{Reply: body}}}
}

// GroupReevalUpdateRule assigns inbound messageID to adviceID and updates it.
func GroupReevalUpdateRule(messageID, adviceID int64, summary string) Rule {
	body := fmt.Sprintf(
		`{"assignments":[{"message_id":%d,"advice_id":%d}],"suggestions":[{"advice_id":%d,"decision":"update","summary":%q,"facts":["對方補充"],"questions":["還需確認？"],"next_step":"回覆","reply_draft":"收到補充"}]}`,
		messageID, adviceID, adviceID, summary,
	)
	return Rule{Match: adviceGroupMatch, Actions: []Action{{Reply: body}}}
}

// GroupReevalNullAssignRule assigns inbound to null (new matter) and leaves member unchanged.
func GroupReevalNullAssignRule(messageID, adviceID int64) Rule {
	body := fmt.Sprintf(
		`{"assignments":[{"message_id":%d,"advice_id":null}],"suggestions":[{"advice_id":%d,"decision":"unchanged"}]}`,
		messageID, adviceID,
	)
	return Rule{Match: adviceGroupMatch, Actions: []Action{{Reply: body}}}
}

// GroupReevalInvalidAssignRule omits a required inbound id (invalid output).
func GroupReevalInvalidAssignRule() Rule {
	return Rule{Match: adviceGroupMatch, Actions: []Action{{Reply: `{"assignments":[],"suggestions":[]}`}}}
}

// McpAgentRefRule answers an mcp_agent sink session with a REF line.
func McpAgentRefRule(ref string) Rule {
	return Rule{Match: mcpAgentSinkMatch, Actions: []Action{{Reply: "ok\nREF: " + ref + "\n"}}}
}

// McpAgentMissingRefRule answers an mcp_agent sink session without a REF line.
func McpAgentMissingRefRule() Rule {
	return Rule{Match: mcpAgentSinkMatch, Actions: []Action{{Reply: "done without ref"}}}
}

// DiscussionAckRule replies briefly to ordinary brain prompts (discussion turns).
func DiscussionAckRule() Rule {
	return Rule{Match: "", Actions: []Action{{Reply: "討論回覆"}}}
}

// ReadAdviceList returns the advice array from a GET /api/inbox body.
func ReadAdviceList(t testing.TB, listing map[string]any) []map[string]any {
	t.Helper()
	raw, _ := listing["advice"].([]any)
	out := make([]map[string]any, 0, len(raw))
	for _, item := range raw {
		if obj, ok := item.(map[string]any); ok {
			out = append(out, obj)
		}
	}
	return out
}

// WaitAdviceListed waits until GET /api/inbox lists at least min advice items.
func (instance *Instance) WaitAdviceListed(t testing.TB, getListing func() map[string]any, min int, timeout time.Duration) []map[string]any {
	t.Helper()
	var advice []map[string]any
	Eventually(t, timeout, fmt.Sprintf("advice list >= %d", min), func() bool {
		advice = ReadAdviceList(t, getListing())
		return len(advice) >= min
	})
	return advice
}

// WaitAdviceAbsent waits until no advice with id remains in GET /api/inbox.
func (instance *Instance) WaitAdviceAbsent(t testing.TB, getListing func() map[string]any, id int64, timeout time.Duration) {
	t.Helper()
	Eventually(t, timeout, fmt.Sprintf("advice %d absent", id), func() bool {
		for _, item := range ReadAdviceList(t, getListing()) {
			if adviceID, ok := item["id"].(float64); ok && int64(adviceID) == id {
				return false
			}
		}
		return true
	})
}

// CountAdviceNotices counts home messages whose text contains the Advice notice marker.
func (instance *Instance) CountAdviceNotices(chatID int64) int {
	count := 0
	for _, req := range instance.Bot.ListDelivered(chatID) {
		if req.Method == "sendMessage" && strings.Contains(req.Text(), "Inbox 建議 #") {
			count++
		}
	}
	return count
}
