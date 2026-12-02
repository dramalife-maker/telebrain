package harness

import (
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// ModelSeed is one agent_models row written by SeedCLIModels.
type ModelSeed struct {
	ID      string
	Label   string
	Enabled bool
}

// ExecSQL runs sql against the instance database with sqlite3 (WAL busy_timeout).
func ExecSQL(t testing.TB, instance *Instance, sql string) string {
	t.Helper()
	out, err := exec.Command("sqlite3", "-cmd", "PRAGMA busy_timeout=5000;", instance.DBPath, sql).CombinedOutput()
	if err != nil {
		t.Fatalf("sqlite3: %v\n%s\nsql=%s", err, out, sql)
	}
	return lastNonEmptyLine(string(out))
}

// SetUserClientConfigured sets the state flag the login of the user account writes: the settings API ignores
// inbox.user_client_configured, so an instance that needs the inbox gets the flag from the database.
func (instance *Instance) SetUserClientConfigured(t testing.TB, isConfigured bool) {
	t.Helper()
	if !isConfigured {
		ExecSQL(t, instance, `DELETE FROM app_settings WHERE key = 'state.inbox_user_client_configured';`)
		return
	}
	ExecSQL(t, instance, `INSERT INTO app_settings (key, value, updated_at) VALUES ('state.inbox_user_client_configured', 'true', '2026-12-02 09:00:00+08:00')
		ON CONFLICT(key) DO UPDATE SET value = 'true';`)
}

// SeedCLIModels upserts source=cli rows for profile without invoking any CLI.
func (instance *Instance) SeedCLIModels(t testing.TB, profile string, models []ModelSeed) {
	t.Helper()
	if profile == "" {
		t.Fatal("SeedCLIModels: empty profile")
	}
	for _, model := range models {
		if model.ID == "" {
			t.Fatal("SeedCLIModels: empty model id")
		}
		label := model.Label
		if label == "" {
			label = model.ID
		}
		enabled := 0
		if model.Enabled {
			enabled = 1
		}
		sql := fmt.Sprintf(
			`INSERT OR REPLACE INTO agent_models (profile, model_id, label, source, enabled)
             VALUES (%s, %s, %s, 'cli', %d);`,
			sqliteQuote(profile), sqliteQuote(model.ID), sqliteQuote(label), enabled,
		)
		ExecSQL(t, instance, sql)
	}
}

func sqliteQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "''") + "'"
}

// ScheduleDraftPromptMarker is the fixed prefix of the schedule draft agent prompt.
const ScheduleDraftPromptMarker = "請將使用者描述整理成一個排程"

// ScheduleDraftReplyRule replies to a draft prompt with raw JSON text.
func ScheduleDraftReplyRule(draftJSON string) Rule {
	return Rule{
		Match:   ScheduleDraftPromptMarker,
		Actions: []Action{{Reply: draftJSON}},
	}
}

// ScheduleDraftDeclineRule replies with {"error": reason}.
func ScheduleDraftDeclineRule(reason string) Rule {
	payload, _ := json.Marshal(map[string]any{"error": reason})
	return ScheduleDraftReplyRule(string(payload))
}

// ConnectorSuggestPromptMarker matches the connector suggest analyzer prompt.
const ConnectorSuggestPromptMarker = "UNTRUSTED_TOOL_LIST"

// ConnectorSuggestReplyRule replies to a suggest prompt with raw JSON text.
func ConnectorSuggestReplyRule(suggestionJSON string) Rule {
	return Rule{
		Match:   ConnectorSuggestPromptMarker,
		Actions: []Action{{Reply: suggestionJSON}},
	}
}

// ConnectorOptionsPathsPromptMarker matches the prompt that asks the agent to choose the paths of an options source.
const ConnectorOptionsPathsPromptMarker = "UNTRUSTED_RESULT_SHAPE"

// ConnectorOptionsPathsReplyRule replies to that prompt with raw JSON text.
func ConnectorOptionsPathsReplyRule(pathsJSON string) Rule {
	return Rule{Match: ConnectorOptionsPathsPromptMarker, Actions: []Action{{Reply: pathsJSON}}}
}

// DefaultConnectorSuggestion builds a valid suggest response using create_task / update_task.
func DefaultConnectorSuggestion() string {
	payload, _ := json.Marshal(map[string]any{
		"create_tool": "create_task",
		"create_args": map[string]any{"name": "{{title}}"},
		"update_tool": "update_task",
		"update_args": map[string]any{"task_id": "{{external_id}}"},
		"id_path":     "id",
		"status_map": map[string]any{
			"open": "未開始", "doing": "進行中", "done": "已完成", "cancelled": nil,
		},
		"params": []any{},
		"notes":  "請確認專案",
	})
	return string(payload)
}

// AddDays formats today plus deltaDays as YYYY-MM-DD (local wall calendar date parsing).
func AddDays(today string, deltaDays int) (string, error) {
	day, err := time.ParseInLocation("2006-01-02", today, time.Local)
	if err != nil {
		return "", err
	}
	return day.AddDate(0, 0, deltaDays).Format("2006-01-02"), nil
}

// NextWeekdayOnOrAfter returns the next date with weekday on or after today (YYYY-MM-DD).
func NextWeekdayOnOrAfter(today string, weekday time.Weekday) (string, error) {
	day, err := time.ParseInLocation("2006-01-02", today, time.Local)
	if err != nil {
		return "", err
	}
	for i := 0; i < 7; i++ {
		candidate := day.AddDate(0, 0, i)
		if candidate.Weekday() == weekday {
			return candidate.Format("2006-01-02"), nil
		}
	}
	return "", fmt.Errorf("no weekday %v from %s", weekday, today)
}
