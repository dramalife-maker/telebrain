package inbox_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"testing"

	"telebrain/domain/agent"
	domain "telebrain/domain/inbox"
	agentservice "telebrain/services/agent"
	"telebrain/services/inbox"
)

// runLines captures the "ai run" lines written while act runs, decoded; it swaps the default logger of the process, so
// the test must not run in parallel.
func runLines(t *testing.T, act func()) []map[string]any {
	t.Helper()
	var buffer bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buffer, nil)))
	defer slog.SetDefault(previous)
	act()
	var lines []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(buffer.String()), "\n") {
		var decoded map[string]any
		if json.Unmarshal([]byte(line), &decoded) == nil && decoded["msg"] == "ai run" {
			lines = append(lines, decoded)
		}
	}
	return lines
}

// Feature: AI 用量日誌
//
//	Scenario: 收件匣的每一種一次性回合都指定工作種類（ai-run-log: Every AI turn writes one usage log line）
//	  Given 分析、重新評估、群組重新評估、習慣學習與摘要分類
//	  When 各執行一次
//	  Then 工作種類依序是 advice_analysis、advice_reeval、advice_reeval、habit_learning、digest_classify
func Test_Inbox_StatesTheRunKindOfEveryTurn(t *testing.T) {
	backend := &scriptedBackend{answers: []string{"{}", "{}", "{}", "{}", "yes"}}
	resolver := &resolverFake{backend: backend}
	name := func(context.Context) (string, error) { return "claude", nil }
	analyzer := &inbox.AgentAdviceAnalyzer{Resolver: resolver, AgentName: name}
	classifier := &inbox.AgentClassifier{Resolver: resolver, AgentName: name}
	ctx := t.Context()

	_, _ = analyzer.Analyze(ctx, "快照", nil, nil, nil)
	_, _ = analyzer.Reevaluate(ctx, "新訊息", domain.ReevalLevel(0), "2026-12-10", nil)
	_, _ = analyzer.ReevaluateGroup(ctx, "新訊息", map[int64]domain.ReevalLevel{}, "2026-12-10", nil)
	_, _ = analyzer.ProposeHabits(ctx, domain.HabitInput{})
	_, _, _ = classifier.IsRequestOrTask(ctx, domain.Record{Text: str("請安排")})
	_, _ = analyzer.Screen(ctx, domain.BuildScreenPrompt(nil, nil))
	_, _ = classifier.SummarizeTopic(ctx, domain.BuildTopicSummaryPrompt(nil))

	want := []agent.RunKind{agent.RunAdviceAnalysis, agent.RunAdviceReeval, agent.RunAdviceReeval, agent.RunHabitLearning, agent.RunDigestClassify,
		agent.RunAdviceScreen, agent.RunDigestSummary}
	if !slices.Equal(backend.kinds, want) {
		t.Fatalf("run kinds = %v, want %v", backend.kinds, want)
	}
}

// Feature: AI 用量日誌
//
//	Scenario: 背景建議分析寫一行日誌（ai-run-log: Every AI turn writes one usage log line / Background advice analysis is logged）
//	  Given agent claude 的建議分析回合成功
//	  When 分析
//	  Then 恰一行 msg="ai run"，kind=advice_analysis、agent=claude、model=default、duration_ms 為數字、ok=true，沒有提示與回答內容
//
// spectra-scenario: ai-run-log / Background advice analysis is logged
// spectra-scenario: ai-run-log / No content in the line
func Test_Inbox_AnalysisIsLoggedWithoutItsContent(t *testing.T) {
	backend := &scriptedBackend{answers: []string{"機密回答內容"}}
	analyzer := &inbox.AgentAdviceAnalyzer{
		Resolver:  &resolverFake{backend: agentservice.Logged(backend, "claude", nil)},
		AgentName: func(context.Context) (string, error) { return "claude", nil },
	}

	lines := runLines(t, func() { _, _ = analyzer.Analyze(t.Context(), "機密快照內容", nil, nil, nil) })

	if len(lines) != 1 {
		t.Fatalf("lines = %v", lines)
	}
	line := lines[0]
	if line["kind"] != "advice_analysis" || line["agent"] != "claude" || line["model"] != "default" || line["ok"] != true || line["level"] != "INFO" {
		t.Fatalf("line = %v", line)
	}
	if _, isNumber := line["duration_ms"].(float64); !isNumber {
		t.Fatalf("duration_ms = %v", line["duration_ms"])
	}
	if text, _ := json.Marshal(line); strings.Contains(string(text), "機密") {
		t.Fatalf("the line carries content: %s", text)
	}
}

// Feature: AI 用量日誌
//
//	Scenario: 摘要分類回合逾時也寫一行，ok 為 false（ai-run-log: Every AI turn writes one usage log line / Failed turn is logged）
//	  Given 分類回合的 agent 逾時
//	  When 判定
//	  Then 恰一行 kind=digest_classify、ok=false
//
// spectra-scenario: ai-run-log / Failed turn is logged
func Test_Inbox_TimedOutClassificationIsLogged(t *testing.T) {
	backend := &scriptedBackend{promptEr: &agent.TimeoutError{Phase: agent.PhasePrompt, Seconds: 600}}
	classifier := &inbox.AgentClassifier{
		Resolver:  &resolverFake{backend: agentservice.Logged(backend, "claude", nil)},
		AgentName: func(context.Context) (string, error) { return "claude", nil },
	}
	var classifyErr error

	lines := runLines(t, func() {
		_, _, classifyErr = classifier.IsRequestOrTask(t.Context(), domain.Record{Text: str("請安排")})
	})

	var timeout *agent.TimeoutError
	if !errors.As(classifyErr, &timeout) {
		t.Fatalf("error = %v", classifyErr)
	}
	if len(lines) != 1 || lines[0]["kind"] != "digest_classify" || lines[0]["ok"] != false {
		t.Fatalf("lines = %v", lines)
	}
}
