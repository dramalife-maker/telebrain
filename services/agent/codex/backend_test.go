package codex_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	domain "telebrain/domain/agent"
	"telebrain/services/agent/codex"
)

func TestMain(m *testing.M) {
	if os.Getenv(fakeSleepEnv) != "" {
		time.Sleep(time.Hour)
		return
	}
	if scriptsDir := os.Getenv(fakeScriptsEnv); scriptsDir != "" {
		runFakeCodex(scriptsDir)
		return
	}
	os.Exit(m.Run())
}

// harness runs the backend against the fake codex; scripts maps a 1-based turn number to its JSONL script.
type harness struct {
	t       *testing.T
	backend *codex.Backend
	capture string
	pids    string
}

func newHarness(t *testing.T, scripts map[int]string, options ...codex.Option) *harness {
	t.Helper()
	dir := t.TempDir()
	for turn, script := range scripts {
		if err := os.WriteFile(filepath.Join(dir, strconv.Itoa(turn)+".jsonl"), []byte(script), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	capture, pids := filepath.Join(dir, "capture.log"), filepath.Join(dir, "pids")
	t.Setenv(fakeScriptsEnv, dir)
	t.Setenv(fakeCaptureEnv, capture)
	t.Setenv(fakePIDsEnv, pids)
	return &harness{t: t, backend: codex.NewBackend(os.Args[0], nil, options...), capture: capture, pids: pids}
}

// calls returns what the fake codex processes saw, one entry per process.
func (h *harness) calls() []capturedCall {
	h.t.Helper()
	content, _ := os.ReadFile(h.capture)
	var calls []capturedCall
	for _, line := range strings.Split(strings.TrimSpace(string(content)), "\n") {
		if line == "" {
			continue
		}
		var call capturedCall
		if err := json.Unmarshal([]byte(line), &call); err != nil {
			h.t.Fatalf("capture line %q: %v", line, err)
		}
		calls = append(calls, call)
	}
	return calls
}

// Feature: codex 後端的指令列
//
//	Scenario: 首回合的指令列（go-codex-headless: Each codex turn runs as one exec process）
//	  Given 新 session，工作目錄為暫存目錄，model gpt-5，effort high
//	  When 送出第一個 prompt hello
//	  Then 一個行程執行 exec --json、兩個固定旗標、-C 工作目錄、-m gpt-5、-c model_reasoning_effort=high，最後一個參數是 hello
//
// spectra-scenario: go-inbox-advice / Ordinary turn unchanged
func Test_Backend_FirstTurn_CommandLine(t *testing.T) {
	h := newHarness(t, nil)
	workDir, model, effort := t.TempDir(), "gpt-5", "high"
	session, err := h.backend.Open(t.Context(), domain.OpenOptions{Cwd: workDir, Model: &model, Effort: &effort})
	if err != nil {
		t.Fatal(err)
	}

	finished, err := session.Prompt(t.Context(), "hello")

	want := "exec --json --skip-git-repo-check --dangerously-bypass-approvals-and-sandbox -C " + workDir + " -m gpt-5 -c model_reasoning_effort=high hello"
	calls := h.calls()
	if err != nil || finished.StopReason != "end_turn" || len(calls) != 1 || strings.Join(calls[0].Args, " ") != want {
		t.Fatalf("finished = %+v err = %v calls = %+v, want %q", finished, err, calls, want)
	}
}

// Feature: codex 後端的指令列
//
//	Scenario: 續接回合的指令列（go-codex-headless: Each codex turn runs as one exec process）
//	  Given 以 thread id 019f35d2-aaaa 恢復的 session
//	  When 送出 prompt again
//	  Then 指令列是 exec resume 019f35d2-aaaa --json 與兩個固定旗標、最後一個參數是 again，沒有 -C，行程工作目錄是 session 的目錄
func Test_Backend_ResumedTurn_CommandLine(t *testing.T) {
	h := newHarness(t, nil)
	workDir := t.TempDir()
	session, err := h.backend.Resume(t.Context(), "019f35d2-aaaa", domain.OpenOptions{Cwd: workDir})
	if err != nil {
		t.Fatal(err)
	}

	_, err = session.Prompt(t.Context(), "again")

	want := "exec resume 019f35d2-aaaa --json --skip-git-repo-check --dangerously-bypass-approvals-and-sandbox again"
	calls := h.calls()
	if err != nil || len(calls) != 1 || strings.Join(calls[0].Args, " ") != want {
		t.Fatalf("err = %v calls = %+v, want %q", err, calls, want)
	}
	gotDir, _ := filepath.EvalSymlinks(calls[0].Cwd)
	wantDir, _ := filepath.EvalSymlinks(workDir)
	if gotDir != wantDir {
		t.Fatalf("working directory = %q, want %q", gotDir, wantDir)
	}
}

// Feature: codex 後端的指令列
//
//	Scenario: prompt 的特殊字元不被解讀（go-codex-headless: Each codex turn runs as one exec process）
//	  Given 含雙引號、換行、百分號與反斜線的 prompt
//	  When 送出
//	  Then 行程收到的最後一個參數與 prompt 完全相同，且只有這一個參數帶有該內容
func Test_Backend_Prompt_ArrivesAsOneArgument(t *testing.T) {
	h := newHarness(t, nil)
	prompt := "say \"hi\"\nthen 100% of C:\\temp\\x"
	session, _ := h.backend.Open(t.Context(), domain.OpenOptions{Cwd: t.TempDir()})

	_, err := session.Prompt(t.Context(), prompt)

	calls := h.calls()
	if err != nil || len(calls) != 1 || calls[0].Args[len(calls[0].Args)-1] != prompt {
		t.Fatalf("err = %v calls = %q", err, calls)
	}
}

// Feature: codex 的 session id
//
//	Scenario: 第一回合回報 thread id，第二個 prompt 續接同一個 thread（go-codex-headless: The codex thread id becomes the session id with the first turn）
//	  Given 新 session，第一回合輸出 thread.started T1
//	  When 依序送兩個 prompt
//	  Then 第一回合前 ID 為空、之後為 T1；第二個行程以 exec resume T1 啟動，沒有 -C
func Test_Session_ThreadID_ContinuesInSecondPrompt(t *testing.T) {
	h := newHarness(t, nil)
	session, _ := h.backend.Open(t.Context(), domain.OpenOptions{Cwd: t.TempDir()})
	before := session.ID()

	_, firstErr := session.Prompt(t.Context(), "one")
	afterFirst := session.ID()
	_, secondErr := session.Prompt(t.Context(), "two")

	calls := h.calls()
	if firstErr != nil || secondErr != nil || before != "" || afterFirst != "T1" || len(calls) != 2 {
		t.Fatalf("ids %q %q errors %v %v calls %d", before, afterFirst, firstErr, secondErr, len(calls))
	}
	if second := strings.Join(calls[1].Args, " "); !strings.HasPrefix(second, "exec resume T1 --json") || strings.Contains(second, " -C ") {
		t.Fatalf("second command line = %q", second)
	}
}
