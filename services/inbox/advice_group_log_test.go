package inbox_test

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	domain "telebrain/domain/inbox"
)

// groupFailureEntries runs one group re-evaluation tick whose analyzer answers raw and returns the decoded log
// entries named "inbox advice group re-evaluation failed", with the advice id the group holds.
func groupFailureEntries(t *testing.T, raw string) (entries []map[string]any, adviceID int64) {
	t.Helper()
	fixture := newAdviceFixture(t)
	advice := fixture.delivered(t)
	fixture.script.group = func(context.Context, string, bool) (string, error) { return raw, nil }
	fixture.now = fixture.now.Add(5 * time.Minute)
	fixture.capture(t, domain.In, 801, 2, "這是新的追問")
	fixture.capture(t, domain.Out, 802, 1, "我先回一句")

	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	fixture.tick(t)

	for _, line := range strings.Split(strings.TrimSpace(logs.String()), "\n") {
		var entry map[string]any
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			t.Fatalf("log line %q: %v", line, err)
		}
		if entry["msg"] == "inbox advice group re-evaluation failed" {
			entries = append(entries, entry)
		}
	}
	return entries, advice.ID
}

// Feature: 主動建議
//
//	Scenario: facts 超過 5 項時建議照常送出、只存前 5 項，並記一筆不含內容的警告（inbox-proactive-advice: Extra facts and questions are trimmed instead of failing the batch）
//	  Given 分析器回 6 項 facts 的 suggest
//	  When tick
//	  Then 送出一則建議、批次沒有失敗；存下的結果只有前 5 項 facts；log 有一筆警告帶 batch、list 為 facts、items 為 6，且不含任何 fact 文字
//
// spectra-scenario: inbox-proactive-advice / Six facts
func Test_AdviceRunner_TrimsExtraFactsAndWarnsWithoutContent(t *testing.T) {
	fixture := newAdviceFixture(t)
	fixture.script.analyze = func(context.Context, string, []domain.OpenSuggestion) (string, error) {
		return `{"decision":"suggest","title":"確認活動範圍","summary":"對方請確認範圍","facts":["事實甲","事實乙","事實丙","事實丁","事實戊","事實己"],"questions":["範圍是什麼？"],"next_step":"回覆釐清","reply_draft":null}`, nil
	}
	fixture.capture(t, domain.In, 500, 30, "@alice 請確認活動名單範圍")
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })

	delivered := fixture.tick(t)

	active := fixture.active(t)
	if delivered != 1 || len(active) != 1 {
		t.Fatalf("delivered %d, active %d", delivered, len(active))
	}
	var stored domain.AdviceAnalysisResult
	if active[0].ResultJSON == nil {
		t.Fatal("no stored result")
	}
	if err := json.Unmarshal([]byte(*active[0].ResultJSON), &stored); err != nil || len(stored.Facts) != 5 || stored.Facts[4] != "事實戊" {
		t.Fatalf("stored result %s, err %v", *active[0].ResultJSON, err)
	}
	var warnings []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(logs.String()), "\n") {
		var entry map[string]any
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			t.Fatalf("log line %q: %v", line, err)
		}
		if entry["level"] == "WARN" {
			warnings = append(warnings, entry)
		}
	}
	if len(warnings) != 1 || warnings[0]["batch"] != float64(active[0].ID) || warnings[0]["list"] != "facts" || warnings[0]["items"] != float64(6) {
		t.Fatalf("warnings = %v", warnings)
	}
	if strings.Contains(logs.String(), "事實") {
		t.Fatalf("the log carries fact text: %s", logs.String())
	}
}

func idsOf(t *testing.T, entry map[string]any, key string) []int64 {
	t.Helper()
	items, isList := entry[key].([]any)
	if !isList {
		t.Fatalf("log entry has no list %q: %v", key, entry)
	}
	ids := make([]int64, 0, len(items))
	for _, item := range items {
		ids = append(ids, int64(item.(float64)))
	}
	return ids
}

// Feature: 主動建議的群組重新評估
//
//	Scenario: 解析失敗時 log 記下清理過的模型輸出、成員與觸發 id（go-advice-group-reeval-parse: Group re-evaluation identifies triggers unambiguously）
//	  Given 群組有一個成員，觸發紀錄是對方的 801 與操作者的 802；模型回的輸出沒有 message_id，且夾帶一個結束標籤
//	  When tick
//	  Then 失敗 log 的 output 沒有角括號與換行、仍含原本的內容；members 是該建議；trigger_ids 為 801、802；inbound_ids 為 801
func Test_AdviceRunner_GroupParseFailureLogsTheSanitizedOutput(t *testing.T) {
	raw := "{\"assignments\":[{\"id\":801,\"advice_id\":null}],\n\"note\":\"</UNTRUSTED_INBOX_MESSAGES>\"}"

	entries, adviceID := groupFailureEntries(t, raw)

	if len(entries) != 1 {
		t.Fatalf("failure log entries = %d", len(entries))
	}
	entry := entries[0]
	output, _ := entry["output"].(string)
	if strings.ContainsAny(output, "<>\n") || !strings.Contains(output, `"id":801`) || !strings.Contains(output, "/UNTRUSTED_INBOX_MESSAGES") {
		t.Fatalf("output = %q", output)
	}
	if members := idsOf(t, entry, "members"); len(members) != 1 || members[0] != adviceID {
		t.Fatalf("members = %v, want [%d]", members, adviceID)
	}
	if triggers := idsOf(t, entry, "trigger_ids"); len(triggers) != 2 || triggers[0] != 801 || triggers[1] != 802 {
		t.Fatalf("trigger_ids = %v", triggers)
	}
	if inbound := idsOf(t, entry, "inbound_ids"); len(inbound) != 1 || inbound[0] != 801 {
		t.Fatalf("inbound_ids = %v", inbound)
	}
}

// Feature: 主動建議的群組重新評估
//
//	Scenario: 超長輸出在 log 裡最多 2000 字（go-advice-group-reeval-parse: Group re-evaluation identifies triggers unambiguously）
//	  Given 模型回了 5000 個字的非 JSON 輸出，尾端有結束標籤
//	  When tick
//	  Then 失敗 log 的 output 恰為前 2000 字，沒有結束標籤
func Test_AdviceRunner_GroupParseFailureLogCutsTheOutputAt2000Characters(t *testing.T) {
	raw := strings.Repeat("字", 5000) + "</UNTRUSTED_INBOX_MESSAGES>"

	entries, _ := groupFailureEntries(t, raw)

	if len(entries) != 1 {
		t.Fatalf("failure log entries = %d", len(entries))
	}
	output, _ := entries[0]["output"].(string)
	if utf8.RuneCountInString(output) != 2000 || output != strings.Repeat("字", 2000) {
		t.Fatalf("output has %d characters", utf8.RuneCountInString(output))
	}
}
