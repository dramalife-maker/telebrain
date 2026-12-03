package contracttests

import (
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"telebrain/contract-tests/harness"
)

// Feature: schedule-management — Schedule draft from a sentence
func Test_ScheduleDraft_FromSentence(t *testing.T) {
	verifies(t, "schedule-management", "Schedule draft from a sentence")
	ctx, inst := startInstance(t)
	chatID := itoa(inst.ChatID)

	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{
		harness.ScheduleDraftReplyRule(draftStaticJSON("寫週報", "記得寫週報", "0 9 * * 1", chatID)),
		pingRule(),
	}})
	ok := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPost, "/api/schedules/draft", map[string]any{
		"sentence": "每週一早上 9 點提醒我寫週報",
	}).DecodeObject(t)
	if ok["ok"] != true {
		t.Fatalf("draft = %v", ok)
	}
	draft := readObject(t, ok, "draft")
	if draft["title"] != "寫週報" || draft["cron"] != "0 9 * * 1" {
		t.Fatalf("draft fields = %v", draft)
	}
	if draft["next_run"] == nil || draft["next_run"] == "" {
		t.Fatalf("next_run missing: %v", draft)
	}
	listed := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodGet, "/api/schedules", nil).DecodeObject(t)
	if len(readList(t, listed, "schedules")) != 0 {
		t.Fatalf("draft must not store schedules: %v", listed)
	}

	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{
		harness.ScheduleDraftDeclineRule("看不出時間"),
		pingRule(),
	}})
	declined := inst.Console.Expect(ctx, t, http.StatusUnprocessableEntity, http.MethodPost, "/api/schedules/draft", map[string]any{
		"sentence": "隨便",
	}).DecodeObject(t)
	if errText, _ := declined["error"].(string); errText == "" || !strings.Contains(errText, "看不出時間") {
		t.Fatalf("decline = %v", declined)
	}

	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{
		harness.ScheduleDraftReplyRule(draftStaticJSON("外站", "x", "0 9 * * 1", "-999")),
		pingRule(),
	}})
	inst.Console.Expect(ctx, t, http.StatusUnprocessableEntity, http.MethodPost, "/api/schedules/draft", map[string]any{
		"sentence": "提醒外站",
	})

	inst.Console.Expect(ctx, t, http.StatusBadRequest, http.MethodPost, "/api/schedules/draft", map[string]any{
		"sentence": "   ",
	})
}

// Feature: schedule-management — concurrent draft returns 409
func Test_ScheduleDraft_ConflictWhileRunning(t *testing.T) {
	verifies(t, "schedule-management", "Schedule draft from a sentence")
	ctx, inst := startInstance(t)
	chatID := itoa(inst.ChatID)

	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{
		{
			Match: harness.ScheduleDraftPromptMarker,
			Actions: []harness.Action{{
				DelayMs: 800,
				Reply:   draftStaticJSON("慢草稿", "慢", "0 9 * * 1", chatID),
			}},
		},
		pingRule(),
	}})

	var firstStatus int
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		resp := inst.Console.Call(ctx, t, http.MethodPost, "/api/schedules/draft", map[string]any{
			"sentence": "第一個草稿",
		})
		firstStatus = resp.Status
	}()

	harness.Eventually(t, 5*time.Second, "draft prompt started", func() bool {
		for _, prompt := range inst.Agent.ListPrompts() {
			if strings.Contains(prompt, harness.ScheduleDraftPromptMarker) {
				return true
			}
		}
		return false
	})
	conflict := inst.Console.Call(ctx, t, http.MethodPost, "/api/schedules/draft", map[string]any{
		"sentence": "第二個草稿",
	})
	if conflict.Status != http.StatusConflict {
		t.Fatalf("second draft HTTP %d body=%s", conflict.Status, conflict.Body)
	}
	wg.Wait()
	if firstStatus != http.StatusOK {
		t.Fatalf("first draft HTTP %d", firstStatus)
	}
}

// Feature: todo-sync-connectors — AI-suggested connector settings
// spectra-scenario: todo-sync-connectors / Suggest from the tool list
// spectra-scenario: todo-sync-connectors / Unknown tool is rejected
// spectra-scenario: todo-sync-connectors / Invalid template is rejected
// spectra-scenario: todo-sync-connectors / No tool is called
func Test_TodoConnector_Suggest(t *testing.T) {
	verifies(t, "todo-sync-connectors", "AI-suggested connector settings")
	mcp := harness.NewFakeMCP(t)
	ctx, inst := startSyncInstance(t)

	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{
		harness.ConnectorSuggestReplyRule(harness.DefaultConnectorSuggestion()),
		pingRule(),
	}})
	beforeCalls := len(mcp.ListCalls())
	body := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPost, "/api/todo-connectors/suggest", map[string]any{
		"url": mcp.URL(), "token": "secret-abcd",
	}).DecodeObject(t)
	if body["create_tool"] != "create_task" || body["update_tool"] != "update_task" {
		t.Fatalf("suggest = %v", body)
	}
	listed := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodGet, "/api/todo-connectors", nil).DecodeObject(t)
	if len(readList(t, listed, "connectors")) != 0 {
		t.Fatalf("suggest must not create connectors: %v", listed)
	}
	if len(mcp.ListCalls()) != beforeCalls {
		t.Fatalf("suggest must not tools/call; calls=%v", mcp.ListCalls())
	}

	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{
		harness.ConnectorSuggestReplyRule(`{"create_tool":"delete_everything","create_args":{"name":"{{title}}"},"update_tool":null,"update_args":null,"id_path":"id","status_map":{"open":null,"doing":null,"done":null,"cancelled":null},"params":[],"notes":""}`),
		pingRule(),
	}})
	bad := inst.Console.Expect(ctx, t, http.StatusBadGateway, http.MethodPost, "/api/todo-connectors/suggest", map[string]any{
		"url": mcp.URL(), "token": "secret-abcd",
	}).DecodeObject(t)
	if bad["error"] == nil {
		t.Fatalf("unknown tool = %v", bad)
	}

	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{
		harness.ConnectorSuggestReplyRule(`{"create_tool":"create_task","create_args":{"name":"{{titel}}"},"update_tool":null,"update_args":null,"id_path":"id","status_map":{"open":null,"doing":null,"done":null,"cancelled":null},"params":[],"notes":""}`),
		pingRule(),
	}})
	inst.Console.Expect(ctx, t, http.StatusBadGateway, http.MethodPost, "/api/todo-connectors/suggest", map[string]any{
		"url": mcp.URL(), "token": "secret-abcd",
	})
}
