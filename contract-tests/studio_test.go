package contracttests

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"telebrain/contract-tests/harness"
)

const (
	ownerTaskMark  = "OWNER-TASK-MARK"
	workerTaskMark = "WORKER-TASK-MARK"
	// studioTestAgent is the one configured agent; no agent is named claude-code, so a studio that borrowed an agent by
	// that name would fail. claudeProviderID is the default claude-code AI Provider, which runs the fake agent, and
	// codexProviderID the default codex one.
	studioTestAgent  = "debugger"
	claudeProviderID = 1
	codexProviderID  = 5
)

// studioScript is a window that opens one worker and, when the worker's event reaches it, reports; the worker answers
// at once and the coordinator's notice is answered silently.
func studioScript() harness.Script {
	return harness.Script{Rules: []harness.Rule{
		{Match: "UNTRUSTED_STUDIO_REPORT", Actions: []harness.Action{{Reply: "收到工作室回報"}}},
		{Match: "UNTRUSTED_STUDIO_EVENT", Actions: []harness.Action{
			{Call: &harness.Call{Tool: "studio_report", Args: map[string]any{
				"conclusion": "整理完了", "summary": "掃描了專案並列出 3 筆待辦", "blocker": "", "needs_decision": true, "evidence": []string{"T-1", "T-2"},
			}}},
			{Reply: "已交回報"},
		}},
		{Match: workerTaskMark, Actions: []harness.Action{{Reply: "worker 做完了"}}},
		{Match: ownerTaskMark, Actions: []harness.Action{
			{Call: &harness.Call{Tool: "studio_spawn", Args: map[string]any{"task": workerTaskMark + " 列出專案的 TODO"}}},
			{Reply: "已派 worker"},
		}},
	}}
}

func createStudio(ctx context.Context, t *testing.T, inst *harness.Instance, name string, projectIDs ...int) int {
	t.Helper()
	if projectIDs == nil {
		projectIDs = []int{}
	}
	body := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPost, "/api/studios", map[string]any{
		"name": name, "purpose": "契約測試", "provider_id": claudeProviderID, "project_ids": projectIDs,
	}).DecodeObject(t)
	return int(readNumber(t, readObject(t, body, "studio"), "id"))
}

func studioDetail(ctx context.Context, t *testing.T, inst *harness.Instance, id int) map[string]any {
	t.Helper()
	return inst.Console.Expect(ctx, t, http.StatusOK, http.MethodGet, fmt.Sprintf("/api/studios/%d", id), nil).DecodeObject(t)
}

// sessionsOf returns the session cards of a studio detail by role.
func sessionsOf(t *testing.T, detail map[string]any, role string) []map[string]any {
	t.Helper()
	var found []map[string]any
	for _, element := range readList(t, detail, "sessions") {
		if session := element.(map[string]any); session["role"] == role {
			found = append(found, session)
		}
	}
	return found
}

// Feature: studios — assignment, window, worker, report and delivery
func Test_Studios_AssignToReportReachesTheHomeSession(t *testing.T) {
	verifies(t, "studios", "Assignment starts a window")
	verifies(t, "studios", "Report is delivered")
	ctx, inst := startWith(t, harness.Options{AgentNames: []string{studioTestAgent}})
	inst.Agent.SetScript(t, studioScript())
	id := createStudio(ctx, t, inst, "整理")

	inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPost, fmt.Sprintf("/api/studios/%d/assign", id), map[string]any{"task": ownerTaskMark + " 整理專案 TODO"})

	var detail map[string]any
	harness.Eventually(t, 3*eventTimeout, "the window reports and ends", func() bool {
		detail = studioDetail(ctx, t, inst, id)
		windows, workers := sessionsOf(t, detail, "window"), sessionsOf(t, detail, "worker")
		return len(windows) == 1 && len(workers) == 1 && windows[0]["status"] == "done" && workers[0]["status"] == "done" && len(readList(t, detail, "reports")) == 1
	})
	reports := readList(t, detail, "reports")
	report := reports[0].(map[string]any)
	body := readObject(t, report, "report")
	if report["needs_decision"] != true || readString(t, body, "summary") != "掃描了專案並列出 3 筆待辦" || readString(t, body, "conclusion") != "整理完了" {
		t.Fatalf("report = %v", report)
	}
	if state := readString(t, readObject(t, detail, "studio"), "state"); state != "idle" {
		t.Fatalf("studio state after the window ended = %q", state)
	}
	if badge := readNumber(t, readObject(t, detail, "studio"), "needs_decision"); badge != 1 {
		t.Fatalf("badge before the report is opened = %v", badge)
	}

	var notices []string
	harness.Eventually(t, 3*eventTimeout, "the home session is given the report", func() bool {
		notices = notices[:0]
		for _, prompt := range inst.Agent.ListPrompts() {
			if strings.Contains(prompt, "UNTRUSTED_STUDIO_REPORT") {
				notices = append(notices, prompt)
			}
		}
		return len(notices) == 1
	})
	if !strings.Contains(notices[0], "掃描了專案並列出 3 筆待辦") || !strings.Contains(notices[0], "整理") {
		t.Fatalf("notice = %q", notices[0])
	}
	if strings.Contains(notices[0], ownerTaskMark) {
		t.Fatalf("the notice carries the owner's task: %q", notices[0])
	}

	inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPost, fmt.Sprintf("/api/studios/%d/reports/%d/read", id, int(readNumber(t, report, "id"))), nil)
	opened := studioDetail(ctx, t, inst, id)
	if readNumber(t, readObject(t, opened, "studio"), "needs_decision") != 0 || readList(t, opened, "reports")[0].(map[string]any)["read_at"] == nil {
		t.Fatalf("after opening: %v", opened)
	}
	if info, err := os.Stat(filepath.Join(inst.Dir, "studios", fmt.Sprint(id))); err != nil || !info.IsDir() {
		t.Errorf("the studio folder is not in the data folder: %v", err)
	}
	usage := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodGet, "/api/usage?range=today", nil).DecodeObject(t)
	backends := map[string]bool{}
	for _, element := range readList(t, usage, "by_backend") {
		backends[readString(t, element.(map[string]any), "agent")] = true
	}
	if !backends["Claude Code"] || backends["claude-code"] {
		t.Errorf("the studio turns are not recorded under the name of their provider: %v", backends)
	}
}

// Feature: studios — the AI Provider and the projects of a studio
func Test_Studios_ProviderAndProjectsDecideWhatRuns(t *testing.T) {
	verifies(t, "studios", "Studio works without an agent named claude-code")
	verifies(t, "studios", "Provider of another kind is refused")
	verifies(t, "studios", "Adding a writable project allows commands")
	ctx, inst := startWith(t, harness.Options{AgentNames: []string{studioTestAgent}, Projects: []harness.ProjectSpec{{Name: projectWritable, Writable: true}}})
	projectID := inst.FindProject(ctx, t, projectWritable).ID
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{{Match: ownerTaskMark, Actions: []harness.Action{
		{Ask: &harness.PermissionAsk{Kind: "execute", Title: "dir"}},
		{Ask: &harness.PermissionAsk{Kind: "edit", Title: "Write", Path: filepath.Join(projectPath(inst, projectWritable), "notes.md")}},
		{Call: &harness.Call{Tool: "studio_report", Args: map[string]any{"conclusion": "好了", "summary": "試過權限", "blocker": "", "needs_decision": false, "evidence": []string{}}}},
		{Reply: "已交回報"},
	}}}})
	refused := inst.Console.Expect(ctx, t, http.StatusBadRequest, http.MethodPost, "/api/studios", map[string]any{"name": "別種", "provider_id": codexProviderID}).DecodeObject(t)
	none := inst.Console.Expect(ctx, t, http.StatusBadRequest, http.MethodPost, "/api/studios", map[string]any{"name": "沒選"}).DecodeObject(t)
	if !strings.Contains(readString(t, refused, "error"), "claude-code") || !strings.Contains(readString(t, none, "error"), "AI Provider") {
		t.Fatalf("refusals %v / %v", refused, none)
	}
	if listed := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodGet, "/api/studios", nil).DecodeObject(t); len(readList(t, listed, "studios")) != 0 {
		t.Fatalf("a refused studio was stored: %v", listed)
	}
	id := createStudio(ctx, t, inst, "整理")
	assign := func() {
		inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPost, fmt.Sprintf("/api/studios/%d/assign", id), map[string]any{"task": ownerTaskMark})
		harness.Eventually(t, 3*eventTimeout, "the window reports", func() bool {
			windows := sessionsOf(t, studioDetail(ctx, t, inst, id), "window")
			return len(windows) == 1 && windows[0]["running"] == false
		})
	}
	decisions := func() map[string]bool {
		result := map[string]bool{}
		for _, permission := range inst.Agent.ListPermissions() {
			result[permission.Kind] = permission.Allowed
		}
		return result
	}

	assign()
	before := decisions()
	inst.Agent.ClearLog(t)
	patched := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPatch, fmt.Sprintf("/api/studios/%d", id), map[string]any{"project_ids": []int64{projectID}}).DecodeObject(t)
	assign()
	after := decisions()

	if before["execute"] || before["edit"] || !after["execute"] || !after["edit"] {
		t.Fatalf("before adding the project %v, after %v", before, after)
	}
	if ids := readList(t, readObject(t, patched, "studio"), "project_ids"); len(ids) != 1 || ids[0] != float64(projectID) {
		t.Errorf("patch answer %v", patched)
	}
	if shown := readObject(t, studioDetail(ctx, t, inst, id), "studio"); readNumber(t, shown, "provider_id") != claudeProviderID || readString(t, shown, "name") != "整理" {
		t.Errorf("the studio after the patch: %v", shown)
	}
}

// Feature: studios — the owner stops a session without any AI
func Test_Studios_StopCancelsTheSessionAndRecordsIt(t *testing.T) {
	verifies(t, "studios", "Stop a worker")
	ctx, inst := startWith(t, harness.Options{AgentNames: []string{studioTestAgent}})
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{
		{Match: workerTaskMark, Actions: []harness.Action{{DelayMs: 120000}, {Reply: "worker 做完了"}}},
		{Match: ownerTaskMark, Actions: []harness.Action{
			{Call: &harness.Call{Tool: "studio_spawn", Args: map[string]any{"task": workerTaskMark + " 慢慢做"}}},
			{DelayMs: 120000},
			{Reply: "已派 worker"},
		}},
	}})
	id := createStudio(ctx, t, inst, "整理")
	inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPost, fmt.Sprintf("/api/studios/%d/assign", id), map[string]any{"task": ownerTaskMark + " 整理"})
	var worker map[string]any
	harness.Eventually(t, 3*eventTimeout, "the worker runs", func() bool {
		workers := sessionsOf(t, studioDetail(ctx, t, inst, id), "worker")
		if len(workers) != 1 {
			return false
		}
		worker = workers[0]
		return worker["running"] == true
	})

	stopped := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPost, fmt.Sprintf("/api/studio-sessions/%d/stop", int(readNumber(t, worker, "id"))), nil).DecodeObject(t)

	if stopped["stopped"] != true {
		t.Fatalf("stop = %v", stopped)
	}
	detail := studioDetail(ctx, t, inst, id)
	workers := sessionsOf(t, detail, "worker")
	last := readObject(t, workers[0], "last_event")
	if workers[0]["status"] != "stopped" || workers[0]["running"] != false || last["kind"] != "stopped" {
		t.Fatalf("worker after the stop = %v", workers[0])
	}
	harness.Eventually(t, eventTimeout, "the agent is told to cancel", func() bool { return len(inst.Agent.ListCancels()) >= 1 })
	again := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPost, fmt.Sprintf("/api/studio-sessions/%d/stop", int(readNumber(t, worker, "id"))), nil).DecodeObject(t)
	if again["stopped"] != false {
		t.Fatalf("second stop = %v", again)
	}
	if window := sessionsOf(t, detail, "window")[0]; window["running"] != true {
		t.Fatalf("the window ended with its worker: %v", window)
	}
}

// Feature: studios — at most three sessions run at once
func Test_Studios_FourthSessionIsRefused(t *testing.T) {
	verifies(t, "studios", "Fourth session is refused")
	verifies(t, "studios", "Second assignment while a window runs")
	ctx, inst := startWith(t, harness.Options{AgentNames: []string{studioTestAgent}})
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{
		{Match: ownerTaskMark, Actions: []harness.Action{{DelayMs: 120000}, {Reply: "好"}}},
	}})
	ids := make([]int, 0, 4)
	for _, name := range []string{"一", "二", "三", "四"} {
		ids = append(ids, createStudio(ctx, t, inst, name))
	}
	for _, id := range ids[:3] {
		inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPost, fmt.Sprintf("/api/studios/%d/assign", id), map[string]any{"task": ownerTaskMark})
	}

	refused := inst.Console.Expect(ctx, t, http.StatusConflict, http.MethodPost, fmt.Sprintf("/api/studios/%d/assign", ids[3]), map[string]any{"task": ownerTaskMark}).DecodeObject(t)
	busy := inst.Console.Expect(ctx, t, http.StatusConflict, http.MethodPost, fmt.Sprintf("/api/studios/%d/assign", ids[0]), map[string]any{"task": ownerTaskMark}).DecodeObject(t)

	if message := readString(t, refused, "error"); !strings.Contains(message, "上限") || !strings.Contains(message, "3") {
		t.Fatalf("session limit message = %q", message)
	}
	if message := readString(t, busy, "error"); !strings.Contains(message, "已有任務在跑") {
		t.Fatalf("window running message = %q", message)
	}
	if sessions := readList(t, studioDetail(ctx, t, inst, ids[3]), "sessions"); len(sessions) != 0 {
		t.Fatalf("the refused studio got sessions: %v", sessions)
	}
	listed := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodGet, "/api/studios", nil).DecodeObject(t)
	running := 0.0
	for _, element := range readList(t, listed, "studios") {
		running += readNumber(t, element.(map[string]any), "running_sessions")
	}
	if running != 3 {
		t.Fatalf("running sessions = %v, want 3", running)
	}
}
