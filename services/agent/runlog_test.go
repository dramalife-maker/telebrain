package agent_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"testing"

	domain "telebrain/domain/agent"
	"telebrain/services/agent"
)

// loggedFake is a backend whose sessions end their turns with finished and err.
type loggedFake struct {
	finished domain.Finished
	err      error
	openErr  error
	gated    bool
}

func (fake *loggedFake) Open(context.Context, domain.OpenOptions) (domain.Session, error) {
	if fake.openErr != nil {
		return nil, fake.openErr
	}
	return &loggedFakeSession{fake: fake}, nil
}

func (fake *loggedFake) Resume(ctx context.Context, _ string, options domain.OpenOptions) (domain.Session, error) {
	return fake.Open(ctx, options)
}

func (fake *loggedFake) EnforcesPermissionGate() bool { return fake.gated }
func (fake *loggedFake) AsksBeforeEveryTool() bool    { return fake.gated }
func (fake *loggedFake) RunsIsolatedAnalysis() bool   { return false }

type loggedFakeSession struct{ fake *loggedFake }

func (*loggedFakeSession) ID() string { return "s" }
func (session *loggedFakeSession) Prompt(context.Context, string) (domain.Finished, error) {
	return session.fake.finished, session.fake.err
}
func (*loggedFakeSession) Cancel(context.Context) error { return nil }
func (*loggedFakeSession) Close(context.Context) error  { return nil }

type loggedImageFake struct{ loggedFake }

func (fake *loggedImageFake) Open(context.Context, domain.OpenOptions) (domain.Session, error) {
	return &loggedImageFakeSession{loggedFakeSession{fake: &fake.loggedFake}}, nil
}

func (fake *loggedImageFake) Resume(ctx context.Context, _ string, options domain.OpenOptions) (domain.Session, error) {
	return fake.Open(ctx, options)
}

type loggedImageFakeSession struct{ loggedFakeSession }

func (session *loggedImageFakeSession) PromptWithImages(ctx context.Context, text string, _ []string) (domain.Finished, error) {
	return session.Prompt(ctx, text)
}

// captureRunLines is the "ai run" lines written while act runs; it swaps the default logger, so no parallel tests.
func captureRunLines(t *testing.T, act func()) []map[string]any {
	t.Helper()
	return captureLines(t, "ai run", act)
}

// captureLines is the lines with message written while act runs, every line when message is empty; it swaps the default
// logger, so no parallel tests.
func captureLines(t *testing.T, message string, act func()) []map[string]any {
	t.Helper()
	var buffer bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buffer, nil)))
	defer slog.SetDefault(previous)
	act()
	var lines []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(buffer.String()), "\n") {
		var decoded map[string]any
		if json.Unmarshal([]byte(line), &decoded) == nil && (message == "" || decoded["msg"] == message) {
			lines = append(lines, decoded)
		}
	}
	return lines
}

func count(value int64) *int64 { return &value }

// Feature: AI 用量日誌
//
//	Scenario: 成功、失敗、逾時各寫一行；欄位齊全，沒有提示與回答；有回報用量才寫用量欄位（ai-run-log: Every AI turn writes one usage log line）
//	  Given 回合分別成功（回報四種用量）、失敗、逾時的 agent worker，model 為 sonnet、effort 為 low
//	  When 各送一個回合，工作種類由 context 指定
//	  Then 各恰一行：kind、agent、model、effort、duration_ms、ok；成功那行含四個用量欄位；失敗與逾時 ok=false 且沒有用量欄位；沒有提示文字
//
// spectra-scenario: ai-run-log / Failed turn is logged
// spectra-scenario: ai-run-log / No content in the line
func Test_Logged_WritesOneLineForEveryTurn_Table(t *testing.T) {
	model, effort := "sonnet", "low"
	reported := domain.Finished{StopReason: "end_turn", Usage: &domain.Usage{InputTokens: count(11), OutputTokens: count(22), CacheReadTokens: count(33), CacheWriteTokens: count(44)}}
	cases := []struct {
		name string
		fake *loggedFake
		ok   bool
		use  bool
	}{
		{name: "success with usage", fake: &loggedFake{finished: reported}, ok: true, use: true},
		{name: "success without usage", fake: &loggedFake{finished: domain.Finished{StopReason: "end_turn"}}, ok: true},
		{name: "failure", fake: &loggedFake{err: errors.New("boom")}},
		{name: "time-out", fake: &loggedFake{err: &domain.TimeoutError{Phase: domain.PhasePrompt, Seconds: 600}}},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			session, err := agent.Logged(test.fake, "worker", nil).Open(t.Context(), domain.OpenOptions{Model: &model, Effort: &effort})
			if err != nil {
				t.Fatal(err)
			}
			var promptErr error

			lines := captureRunLines(t, func() {
				_, promptErr = session.Prompt(domain.WithRunKind(t.Context(), domain.RunSchedule), "秘密提示")
			})

			if !errors.Is(promptErr, test.fake.err) || len(lines) != 1 {
				t.Fatalf("error %v, lines %v", promptErr, lines)
			}
			line := lines[0]
			if line["kind"] != "schedule" || line["agent"] != "worker" || line["model"] != "sonnet" || line["effort"] != "low" || line["ok"] != test.ok || line["level"] != "INFO" {
				t.Fatalf("line = %v", line)
			}
			if _, isNumber := line["duration_ms"].(float64); !isNumber {
				t.Fatalf("duration_ms = %v", line["duration_ms"])
			}
			for key, want := range map[string]float64{"input_tokens": 11, "output_tokens": 22, "cache_read_tokens": 33, "cache_write_tokens": 44} {
				value, isPresent := line[key]
				if isPresent != test.use || isPresent && value != want {
					t.Errorf("%s = %v (present %v), want present %v", key, value, isPresent, test.use)
				}
			}
			if text, _ := json.Marshal(line); strings.Contains(string(text), "秘密") {
				t.Fatalf("the line carries the prompt: %s", text)
			}
		})
	}
}

// Feature: AI 用量日誌
//
//	Scenario: 沒指定工作種類記 unknown、沒指定 model 記 default；resume 的 session 與附圖回合同樣記錄；開 session 失敗沒有回合就不寫（ai-run-log: Every AI turn writes one usage log line）
//	  Given 沒有 model 的 agent，一個一般回合、一個附圖回合、一個開不起來的 session
//	  When 送回合
//	  Then 前兩個各一行 kind=unknown、model=default；開不起來的沒有行
func Test_Logged_DefaultsImagesAndOpenFailure(t *testing.T) {
	fake := &loggedImageFake{}
	backend := agent.Logged(fake, "worker", nil)
	session, err := backend.Resume(t.Context(), "id", domain.OpenOptions{})
	if err != nil {
		t.Fatal(err)
	}
	images, takesImages := session.(domain.ImageSession)
	if !takesImages {
		t.Fatal("the wrapped session lost its images")
	}

	lines := captureRunLines(t, func() {
		_, _ = images.Prompt(t.Context(), "a")
		_, _ = images.PromptWithImages(t.Context(), "b", []string{"x.png"})
		_, _ = agent.Logged(&loggedFake{openErr: errors.New("no cli")}, "worker", nil).Open(t.Context(), domain.OpenOptions{})
	})

	if len(lines) != 2 {
		t.Fatalf("lines = %v", lines)
	}
	for _, line := range lines {
		if line["kind"] != "unknown" || line["model"] != "default" || line["effort"] != "" {
			t.Fatalf("line = %v", line)
		}
	}
}

// Feature: AI 用量日誌
//
//	Scenario: 包上日誌的 backend 回答權限閘門的問題和原本一樣（ai-run-log: Every AI turn writes one usage log line）
//	  Given 宣告尊重閘門與沒宣告的 backend
//	  When 用 RequireGated 與 RequireAnalysis 檢查包上後的 backend
//	  Then 結果與原 backend 相同
func Test_Logged_KeepsTheGateAnswers(t *testing.T) {
	gated := domain.Resolved{Backend: agent.Logged(&loggedFake{gated: true}, "a", nil)}
	open := domain.Resolved{Backend: agent.Logged(&loggedFake{}, "a", nil)}

	if domain.RequireGated("a", gated) != nil || domain.RequireAnalysis("a", gated) != nil || !domain.AsksBeforeEveryTool(gated) {
		t.Fatal("a gated backend lost its answers")
	}
	if domain.RequireGated("a", open) == nil || domain.RequireAnalysis("a", open) == nil || domain.AsksBeforeEveryTool(open) {
		t.Fatal("an ungated backend became gated")
	}
}
