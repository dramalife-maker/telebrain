package contracttests

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"telebrain/contract-tests/harness"
)

// Feature: heartbeat
func Test_Heartbeat_OK_SuppressedAndNoPlaceholder(t *testing.T) {
	verifies(t, "heartbeat", "HEARTBEAT_OK replies are suppressed")
	verifies(t, "heartbeat", "Heartbeat turns send no placeholder message")
	verifies(t, "heartbeat", "Heartbeat fires on a configured interval and targets the main conversation")
	verifies(t, "heartbeat", "HEARTBEAT.md gates and drives each heartbeat")

	_, inst := startHeartbeat(t)
	harness.WriteHeartbeatMD(t, inst.Dir, "# Heartbeat\n- check the deploy status\n")
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{
		harness.HeartbeatOKRule(),
		pingRule(),
	}})
	before := len(inst.Bot.ListDelivered(inst.ChatID))
	prompt := waitHeartbeatPrompt(t, inst)
	if !strings.Contains(prompt, "- check the deploy status") {
		t.Fatalf("prompt missing checklist: %q", prompt)
	}
	sleepBrief()
	after := len(inst.Bot.ListDelivered(inst.ChatID))
	if after != before {
		t.Fatalf("HEARTBEAT_OK must not deliver; before=%d after=%d texts=%v", before, after, textsOf(inst))
	}
}

func Test_Heartbeat_SubstantiveReply_Delivered(t *testing.T) {
	verifies(t, "heartbeat", "HEARTBEAT_OK replies are suppressed")

	_, inst := startHeartbeat(t)
	harness.WriteHeartbeatMD(t, inst.Dir, "# Heartbeat\n- check mail\n")
	const report = "部署失敗，請查看"
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{
		harness.HeartbeatReplyRule(report),
		pingRule(),
	}})
	_ = waitHeartbeatPrompt(t, inst)
	got := inst.Bot.WaitExactDelivered(t, inst.ChatID, report, heartbeatTimeout)
	if got.Text() != report {
		t.Fatalf("delivered = %q", got.Text())
	}
}

func Test_Heartbeat_Disabled_DoesNothing(t *testing.T) {
	verifies(t, "heartbeat", "Heartbeat fires on a configured interval and targets the main conversation")

	_, inst := startWith(t, harness.Options{
		MutateConfig: harness.ComposeConfig(withFastScheduler, harness.DisableHeartbeat()),
		AgentNames:   []string{"fake"},
	})
	harness.WriteHeartbeatMD(t, inst.Dir, "# Heartbeat\n- check mail\n")
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{pingRule()}})
	assertNoHeartbeatPrompt(t, inst, heartbeatTimeout)
}

func Test_Heartbeat_MissingFile_Skips(t *testing.T) {
	verifies(t, "heartbeat", "HEARTBEAT.md gates and drives each heartbeat")

	_, inst := startHeartbeat(t)
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{pingRule()}})
	assertNoHeartbeatPrompt(t, inst, heartbeatTimeout)
}

func Test_Heartbeat_OutsideActiveHours_Skips(t *testing.T) {
	verifies(t, "heartbeat", "Heartbeat respects active hours")

	_, inst := startWith(t, harness.Options{
		MutateConfig: withHeartbeatOutsideNow,
		AgentNames:   []string{"fake"},
	})
	harness.WriteHeartbeatMD(t, inst.Dir, "# Heartbeat\n- check mail\n")
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{pingRule()}})
	assertNoHeartbeatPrompt(t, inst, heartbeatTimeout)
}

func Test_Heartbeat_EqualActiveHours_Rejected(t *testing.T) {
	verifies(t, "heartbeat", "Heartbeat respects active hours")

	ctx, inst := startHeartbeat(t)
	raw := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodGet, "/settings/api/config", nil).DecodeObject(t)
	cfg := readObject(t, raw, "config")
	cfg["heartbeat"] = map[string]any{
		"enabled":          true,
		"interval_minutes": 1,
		"active_hours":     "09:00-09:00",
	}
	resp := inst.Console.Call(ctx, t, http.MethodPut, "/settings/api/config", cfg)
	if resp.Status == http.StatusOK {
		t.Fatalf("equal active_hours must be rejected, got OK: %s", resp.Body)
	}
}

func Test_Heartbeat_BusySession_Skipped(t *testing.T) {
	verifies(t, "heartbeat", "Heartbeat skips when the main session is busy")

	_, inst := startHeartbeat(t)
	harness.WriteHeartbeatMD(t, inst.Dir, "# Heartbeat\n- check mail\n")
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{
		{Match: "hold-busy", Actions: []harness.Action{{DelayMs: 75000}, {Reply: "done-busy"}}},
		harness.HeartbeatOKRule(),
		pingRule(),
	}})
	inst.Bot.SendText(inst.ChatID, inst.UserID, "hold-busy")
	assertNoHeartbeatPrompt(t, inst, 70*time.Second)
	inst.Bot.WaitExactDelivered(t, inst.ChatID, "done-busy", 30*time.Second)
}

func Test_Heartbeat_SharesMainSession(t *testing.T) {
	verifies(t, "heartbeat", "Heartbeat shares and creates the main session")

	_, inst := startHeartbeat(t)
	harness.WriteHeartbeatMD(t, inst.Dir, "# Heartbeat\n- check mail\n")
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{
		harness.HeartbeatOKRule(),
		pingRule(),
	}})
	_ = waitHeartbeatPrompt(t, inst)
	sessionsBefore := inst.Agent.ListSessions()
	if len(sessionsBefore) == 0 {
		t.Fatal("heartbeat must open a session")
	}
	inst.Bot.SendText(inst.ChatID, inst.UserID, "ping")
	inst.Bot.WaitExactDelivered(t, inst.ChatID, "pong", eventTimeout)
	sessionsAfter := inst.Agent.ListSessions()
	if len(sessionsAfter) != len(sessionsBefore) {
		t.Fatalf("user message opened extra session: before=%d after=%d", len(sessionsBefore), len(sessionsAfter))
	}
}

func Test_Heartbeat_AgentError_Silent(t *testing.T) {
	verifies(t, "heartbeat", "Heartbeat failures are logged only")

	_, inst := startHeartbeat(t)
	harness.WriteHeartbeatMD(t, inst.Dir, "# Heartbeat\n- check mail\n")
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{
		harness.HeartbeatFailRule("heartbeat boom"),
		pingRule(),
	}})
	before := len(inst.Bot.ListDelivered(inst.ChatID))
	_ = waitHeartbeatPrompt(t, inst)
	sleepBrief()
	after := len(inst.Bot.ListDelivered(inst.ChatID))
	if after != before {
		t.Fatalf("agent error must stay silent; before=%d after=%d texts=%v", before, after, textsOf(inst))
	}
}

func assertNoHeartbeatPrompt(t *testing.T, inst *harness.Instance, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		for _, p := range inst.Agent.ListPrompts() {
			if strings.Contains(p, harness.HeartbeatPromptMarker) {
				t.Fatalf("unexpected heartbeat prompt: %q", p)
			}
		}
		time.Sleep(200 * time.Millisecond)
	}
}

func textsOf(inst *harness.Instance) []string {
	var out []string
	for _, req := range inst.Bot.ListDelivered(inst.ChatID) {
		out = append(out, req.Text())
	}
	return out
}
