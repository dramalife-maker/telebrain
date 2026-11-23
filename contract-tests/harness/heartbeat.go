package harness

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// HeartbeatFileName is the checklist file at the brain workdir root.
const HeartbeatFileName = "HEARTBEAT.md"

// HeartbeatPromptMarker is the substring every heartbeat prompt contains.
const HeartbeatPromptMarker = "[heartbeat]"

// FollowupPromptMarker is the substring every short-lived followup agent prompt contains.
const FollowupPromptMarker = "這是 followup 自動追蹤"

// FollowupResultMarker is the silent brain notify for followup_complete.
const FollowupResultMarker = "[系統通知｜交辦完成結果]"

// ComposeConfig runs mutators in order.
func ComposeConfig(mutators ...func(map[string]any)) func(map[string]any) {
	return func(config map[string]any) {
		for _, mutate := range mutators {
			if mutate != nil {
				mutate(config)
			}
		}
	}
}

// EnableHeartbeat sets heartbeat.enabled, interval_minutes, and optional active_hours.
// intervalMinutes must be ≥ 1 (Rust validation).
func EnableHeartbeat(intervalMinutes int, activeHours string) func(map[string]any) {
	return func(config map[string]any) {
		heartbeat := map[string]any{
			"enabled":          true,
			"interval_minutes": intervalMinutes,
		}
		if strings.TrimSpace(activeHours) != "" {
			heartbeat["active_hours"] = activeHours
		}
		config["heartbeat"] = heartbeat
	}
}

// DisableHeartbeat sets heartbeat.enabled false.
func DisableHeartbeat() func(map[string]any) {
	return func(config map[string]any) {
		config["heartbeat"] = map[string]any{
			"enabled":          false,
			"interval_minutes": 1,
		}
	}
}

// ActiveHoursAround returns HH:MM-HH:MM covering now±before/after in the scheduler timezone.
// Start and end must differ; if they collide, end is nudged by one minute.
func ActiveHoursAround(now time.Time, before, after time.Duration) string {
	loc := InboxSchedulerLoc()
	local := now.In(loc)
	start := local.Add(-before).Format("15:04")
	end := local.Add(after).Format("15:04")
	if start == end {
		end = local.Add(after + time.Minute).Format("15:04")
	}
	return start + "-" + end
}

// ActiveHoursExcluding returns a one-hour window starting three hours after now (scheduler local).
func ActiveHoursExcluding(now time.Time) string {
	loc := InboxSchedulerLoc()
	local := now.In(loc)
	start := local.Add(3 * time.Hour).Format("15:04")
	end := local.Add(4 * time.Hour).Format("15:04")
	if start == end {
		end = local.Add(4*time.Hour + time.Minute).Format("15:04")
	}
	return start + "-" + end
}

// ActiveHoursContains reports whether localHHMM (HH:MM) falls in window (HH:MM-HH:MM).
// Start inclusive, end exclusive; overnight when start > end. Equal start/end is an error.
func ActiveHoursContains(window, localHHMM string) (bool, error) {
	start, end, err := parseActiveHours(window)
	if err != nil {
		return false, err
	}
	t, err := parseClock(localHHMM)
	if err != nil {
		return false, err
	}
	if start.Before(end) {
		return !t.Before(start) && t.Before(end), nil
	}
	return !t.Before(start) || t.Before(end), nil
}

func parseActiveHours(window string) (start, end time.Time, err error) {
	parts := strings.Split(strings.TrimSpace(window), "-")
	if len(parts) != 2 {
		return time.Time{}, time.Time{}, fmt.Errorf("%q 不是 HH:MM-HH:MM 格式", window)
	}
	start, err = parseClock(parts[0])
	if err != nil {
		return time.Time{}, time.Time{}, fmt.Errorf("%q 不是 HH:MM-HH:MM 格式", window)
	}
	end, err = parseClock(parts[1])
	if err != nil {
		return time.Time{}, time.Time{}, fmt.Errorf("%q 不是 HH:MM-HH:MM 格式", window)
	}
	if start.Equal(end) {
		return time.Time{}, time.Time{}, fmt.Errorf("%q 的起訖時間不得相同", window)
	}
	return start, end, nil
}

func parseClock(hhmm string) (time.Time, error) {
	return time.Parse("15:04", strings.TrimSpace(hhmm))
}

// BrainHeartbeatPath is <instanceDir>/.brain/HEARTBEAT.md.
func BrainHeartbeatPath(instanceDir string) string {
	return filepath.Join(instanceDir, ".brain", HeartbeatFileName)
}

// WriteHeartbeatMD writes content to the instance brain workdir HEARTBEAT.md.
func WriteHeartbeatMD(t testing.TB, instanceDir, content string) {
	t.Helper()
	path := BrainHeartbeatPath(instanceDir)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir brain workdir: %v", err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write HEARTBEAT.md: %v", err)
	}
}

// ReadHeartbeatMD returns HEARTBEAT.md contents, or "" when absent.
func ReadHeartbeatMD(t testing.TB, instanceDir string) string {
	t.Helper()
	data, err := os.ReadFile(BrainHeartbeatPath(instanceDir))
	if err != nil {
		if os.IsNotExist(err) {
			return ""
		}
		t.Fatalf("read HEARTBEAT.md: %v", err)
	}
	return string(data)
}

// The Unix epoch as followups.next_run text: UTC text without an offset (the Rust implementation) and Taiwan time
// with +08:00 (the Go implementation). Both are the same instant.
const (
	followupEpochUTC    = "1970-01-01 00:00:00"
	followupEpochTaiwan = "1970-01-01 08:00:00+08:00"
)

// IsFollowupEpoch reports whether next is the followup next_run ForceFollowupDue writes, in either text format.
func IsFollowupEpoch(next string) bool {
	return next == followupEpochUTC || next == followupEpochTaiwan
}

// ForceFollowupDue sets followups.next_run for id to the Unix epoch so the next scheduler poll selects it, in the
// text format the row has now: +08:00 when it ends with +08:00, UTC text otherwise.
// Requires sqlite3 on PATH (WAL-safe with busy_timeout).
func ForceFollowupDue(t testing.TB, instance *Instance, id int64) {
	t.Helper()
	epoch := followupEpochUTC
	if strings.HasSuffix(FollowupNextRun(t, instance, id), "+08:00") {
		epoch = followupEpochTaiwan
	}
	sql := fmt.Sprintf("UPDATE followups SET next_run='%s' WHERE id=%d;", epoch, id)
	out, err := exec.Command("sqlite3", "-cmd", "PRAGMA busy_timeout=5000;", instance.DBPath, sql).CombinedOutput()
	if err != nil {
		t.Fatalf("ForceFollowupDue id=%d: %v\n%s", id, err, out)
	}
}

// FollowupNextRun returns next_run for followup id, or "" when missing.
func FollowupNextRun(t testing.TB, instance *Instance, id int64) string {
	t.Helper()
	sql := fmt.Sprintf("SELECT next_run FROM followups WHERE id=%d;", id)
	out, err := exec.Command("sqlite3", "-cmd", "PRAGMA busy_timeout=5000;", instance.DBPath, sql).CombinedOutput()
	if err != nil {
		t.Fatalf("FollowupNextRun id=%d: %v\n%s", id, err, out)
	}
	return lastNonEmptyLine(string(out))
}

func lastNonEmptyLine(text string) string {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if s := strings.TrimSpace(lines[i]); s != "" {
			return s
		}
	}
	return ""
}

// ParseFollowupID extracts the numeric id from a followup_add success string.
func ParseFollowupID(text string) (int64, error) {
	const marker = "已建立 followup #"
	idx := strings.Index(text, marker)
	if idx < 0 {
		return 0, fmt.Errorf("no followup id in %q", text)
	}
	rest := text[idx+len(marker):]
	end := 0
	for end < len(rest) && rest[end] >= '0' && rest[end] <= '9' {
		end++
	}
	if end == 0 {
		return 0, fmt.Errorf("no digits after marker in %q", text)
	}
	return strconv.ParseInt(rest[:end], 10, 64)
}

// HeartbeatOKRule matches the heartbeat prompt and replies with HEARTBEAT_OK.
func HeartbeatOKRule() Rule {
	return Rule{
		Match:   HeartbeatPromptMarker,
		Actions: []Action{{Reply: "HEARTBEAT_OK"}},
	}
}

// HeartbeatReplyRule matches the heartbeat prompt and streams reply text.
func HeartbeatReplyRule(reply string) Rule {
	return Rule{
		Match:   HeartbeatPromptMarker,
		Actions: []Action{{Reply: reply}},
	}
}

// HeartbeatFailRule matches the heartbeat prompt and ends the turn with a JSON-RPC error.
func HeartbeatFailRule(message string) Rule {
	return Rule{
		Match:   HeartbeatPromptMarker,
		Actions: []Action{{Fail: message}},
	}
}

// FollowupCompleteRule matches the short-lived followup prompt and calls followup_complete.
func FollowupCompleteRule(id int64, summary string) Rule {
	return Rule{
		Match: FollowupPromptMarker,
		Actions: []Action{{
			Call: &Call{
				Tool: "followup_complete",
				Args: map[string]any{
					"followup_id":    id,
					"result_summary": summary,
				},
			},
		}},
	}
}

// FollowupProgressRule sends an intermediate send_message then leaves the followup incomplete.
func FollowupProgressRule(chatID int64, text string) Rule {
	return Rule{
		Match: FollowupPromptMarker,
		Actions: []Action{{
			Call: &Call{
				Tool: "send_message",
				Args: map[string]any{
					"chat_id": strconv.FormatInt(chatID, 10),
					"text":    text,
				},
			},
		}},
	}
}

// TriggerHeartbeatTick POSTs /test/tick/heartbeat and returns the JSON outcome.
func (instance *Instance) TriggerHeartbeatTick(ctx context.Context, t testing.TB) map[string]any {
	t.Helper()
	resp := instance.Console.Expect(ctx, t, http.StatusOK, http.MethodPost, HeartbeatTickPath, nil)
	return resp.DecodeObject(t)
}

// TriggerAdviceTick POSTs /test/tick/advice and returns the JSON outcome.
func (instance *Instance) TriggerAdviceTick(ctx context.Context, t testing.TB) map[string]any {
	t.Helper()
	resp := instance.Console.Expect(ctx, t, http.StatusOK, http.MethodPost, AdviceTickPath, nil)
	return resp.DecodeObject(t)
}
