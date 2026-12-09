package scheduler_test

import (
	"strings"
	"sync"
	"testing"

	"telebrain/domain/agent"
	"telebrain/domain/followup"
	"telebrain/domain/schedule"
	"telebrain/services/scheduler"
)

// issuedRun is a run credential the fake registry made.
type issuedRun struct {
	token      string
	followupID int64
	ended      bool
}

// fakeRuns is a scheduler.RunTokens that remembers what it issued.
type fakeRuns struct {
	mutex   sync.Mutex
	issued  []*issuedRun
	results map[int64]string
}

func (runs *fakeRuns) begin(followupID int64) (string, func()) {
	runs.mutex.Lock()
	defer runs.mutex.Unlock()
	run := &issuedRun{token: "run-token-" + string(rune('a'+len(runs.issued))), followupID: followupID}
	runs.issued = append(runs.issued, run)
	return run.token, func() {
		runs.mutex.Lock()
		defer runs.mutex.Unlock()
		run.ended = true
	}
}

func (runs *fakeRuns) BeginScheduled() (string, func())        { return runs.begin(0) }
func (runs *fakeRuns) BeginFollowup(id int64) (string, func()) { return runs.begin(id) }

// recordResult is what the followup_complete tool tells the registry.
func (runs *fakeRuns) recordResult(id int64, summary string) {
	runs.mutex.Lock()
	defer runs.mutex.Unlock()
	if runs.results == nil {
		runs.results = map[int64]string{}
	}
	runs.results[id] = summary
}

func (runs *fakeRuns) TakeFollowupResult(id int64) (string, bool) {
	runs.mutex.Lock()
	defer runs.mutex.Unlock()
	summary, isRecorded := runs.results[id]
	delete(runs.results, id)
	return summary, isRecorded
}

func (runs *fakeRuns) snapshot() []issuedRun {
	runs.mutex.Lock()
	defer runs.mutex.Unlock()
	var copied []issuedRun
	for _, run := range runs.issued {
		copied = append(copied, *run)
	}
	return copied
}

// runTokens is the registry of the scheduler under test; nil when the test removed it.
func (f *fixture) runTokens() scheduler.RunTokens {
	if f.runs == nil {
		return nil
	}
	return f.runs
}

func askFor(tool string) agent.PermissionAsk {
	return agent.PermissionAsk{Title: "mcp__telebrain__" + tool, Kind: "other"}
}

// askForColon is the request of claude-agent-acp 0.112, which titles a tool "<server>: <tool>".
func askForColon(tool string) agent.PermissionAsk {
	return agent.PermissionAsk{Title: "telebrain: " + tool, Kind: "other"}
}

// Feature: 短命 agent 的憑證
//
// spectra-scenario: go-schedules / Followup-only tool is refused in a schedule
//
//	Scenario: 排程 agent 以自己這次執行的 token 連 MCP（不是設定的 token），執行結束就撤銷；它的權限閘放行 send_message 與其他 MCP，不放行追蹤事項專用的 followup_complete（go-short-lived-agent-hardening: Short-lived agents get a minimal tool set）
//	  Given 一筆到期的 agent 排程，設定的 MCP token 為 t
//	  When tick
//	  Then 發出一個排程執行 token（followup 編號 0）；session 的 MCP 伺服器帶的是那個 token；執行後該 token 已撤銷；閘放行 mcp__telebrain__send_message、拒絕 followup_complete 的各種標題形式
func Test_Tick_ScheduledAgentConnectsWithItsRunToken(t *testing.T) {
	f := newFixture(t)
	f.backend.script = func(*fakeSession, string) (agent.Finished, error) {
		f.replies.Put("1001", nil, "好了", "plain")
		return agent.Finished{StopReason: "end_turn"}, nil
	}
	f.put(schedule.Schedule{ID: 1, Title: "晨會", Kind: "agent", Prompt: "整理", Cron: "0 9 * * *", IsRecurring: true, NextRun: at("2026-08-01 01:00"), AgentType: text("fake")})

	f.scheduler().Tick(t.Context())

	issued := f.runs.snapshot()
	options := f.backend.sessions[0].options
	if len(issued) != 1 || issued[0].followupID != 0 || !issued[0].ended {
		t.Fatalf("issued = %+v", issued)
	}
	if len(options.MCPServers) != 1 || options.MCPServers[0].Token != issued[0].token || options.MCPServers[0].Token == "t" || options.MCPServers[0].Name != "telebrain" {
		t.Fatalf("mcp servers = %+v", options.MCPServers)
	}
	if !options.Gate.Allow(t.Context(), askFor("send_message")) || options.Gate.Allow(t.Context(), askFor("followup_complete")) {
		t.Fatal("the gate of a scheduled run must allow send_message and refuse followup_complete")
	}
	if !options.Gate.Allow(t.Context(), askForColon("send_message")) || options.Gate.Allow(t.Context(), askForColon("followup_complete")) {
		t.Fatal("the gate of a scheduled run must allow send_message and refuse followup_complete, also in the server colon title form")
	}
}

// Feature: 短命 agent 的憑證
//
//	Scenario: followup 的 agent 以綁定該筆編號的 token 連 MCP，結束就撤銷；它的權限閘另外放行 followup_complete（go-short-lived-agent-hardening: Followup completion is bound to the running followup）
//	  Given 一筆到期的 followup（編號 1）
//	  When tick
//	  Then 發出一個 followup 編號 1 的執行 token；session 帶那個 token；執行後已撤銷；閘放行 send_message 與 followup_complete
func Test_Followup_AgentConnectsWithATokenBoundToItsFollowup(t *testing.T) {
	f := newFixture(t)
	id := f.putFollowup(followup.Followup{})

	f.scheduler().Tick(t.Context())

	issued := f.runs.snapshot()
	options := f.backend.sessions[0].options
	if len(issued) != 1 || issued[0].followupID != id || !issued[0].ended || options.MCPServers[0].Token != issued[0].token {
		t.Fatalf("issued %+v, servers %+v", issued, options.MCPServers)
	}
	if !options.Gate.Allow(t.Context(), askFor("send_message")) || !options.Gate.Allow(t.Context(), askFor("followup_complete")) {
		t.Fatal("the gate of a followup run must allow send_message and followup_complete")
	}
	if !options.Gate.Allow(t.Context(), askForColon("send_message")) || !options.Gate.Allow(t.Context(), askForColon("followup_complete")) {
		t.Fatal("the gate of a followup run must allow send_message and followup_complete, also in the server colon title form")
	}
}

// Feature: 短命 agent 的憑證
//
//	Scenario: 沒有發憑證的管道時 agent 不會啟動，也不會退回用設定的 token：排程回報失敗、followup 計一次嘗試（go-short-lived-agent-hardening: Short-lived agents get a minimal tool set）
//	  Given 沒有執行憑證管道的排程器；一筆到期的 agent 排程與一筆到期的 followup
//	  When tick
//	  Then 沒有開任何 session；聊天收到含「未設定短命 agent 的執行憑證」的失敗通知；followup 仍 active 且 attempt_count 為 1
func Test_Tick_WithoutRunCredentialsNoAgentStarts(t *testing.T) {
	f := newFixture(t)
	f.runs = nil
	f.put(schedule.Schedule{ID: 1, Title: "晨會", Kind: "agent", Prompt: "整理", Cron: "0 9 * * *", IsRecurring: true, NextRun: at("2026-08-01 01:00"), AgentType: text("fake")})
	id := f.putFollowup(followup.Followup{})

	f.scheduler().Tick(t.Context())

	row := f.followup(t, id)
	notices := strings.Join(f.messenger.texts(), "\n")
	if len(f.backend.sessions) != 0 || strings.Count(notices, "未設定短命 agent 的執行憑證") != 2 || row.Status != followup.StatusActive || row.AttemptCount != 1 {
		t.Fatalf("sessions %d, notices %q, followup %+v", len(f.backend.sessions), notices, row)
	}
}
