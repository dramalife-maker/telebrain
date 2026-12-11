package contracttests

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"telebrain/contract-tests/harness"
)

// Feature: heartbeat — ticks driven by POST /test/tick/heartbeat (no timer wait).
func Test_Heartbeat_OK_SuppressedAndNoPlaceholder(t *testing.T) {
	verifies(t, "heartbeat", "HEARTBEAT_OK replies are suppressed")
	verifies(t, "heartbeat", "Heartbeat turns send no placeholder message")
	verifies(t, "heartbeat", "Heartbeat fires on a configured interval and targets the main conversation")
	verifies(t, "heartbeat", "HEARTBEAT.md gates and drives each heartbeat")

	ctx, inst := startHeartbeat(t)
	harness.WriteHeartbeatMD(t, inst.Dir, "# Heartbeat\n- check the deploy status\n")
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{
		harness.HeartbeatOKRule(),
		pingRule(),
	}})
	before := len(inst.Bot.ListDelivered(inst.ChatID))
	result := inst.TriggerHeartbeatTick(ctx, t)
	if result["status"] != "ran" || result["outcome"] != "silent" {
		t.Fatalf("tick = %v", result)
	}
	prompt := inst.Agent.WaitPrompt(t, harness.HeartbeatPromptMarker, eventTimeout)
	if !strings.Contains(prompt, "- check the deploy status") {
		t.Fatalf("prompt missing checklist: %q", prompt)
	}
	after := len(inst.Bot.ListDelivered(inst.ChatID))
	if after != before {
		t.Fatalf("HEARTBEAT_OK must not deliver; before=%d after=%d texts=%v", before, after, textsOf(inst))
	}
}

func Test_Heartbeat_SubstantiveReply_Delivered(t *testing.T) {
	verifies(t, "heartbeat", "HEARTBEAT_OK replies are suppressed")

	ctx, inst := startHeartbeat(t)
	harness.WriteHeartbeatMD(t, inst.Dir, "# Heartbeat\n- check mail\n")
	const report = "部署失敗，請查看"
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{
		harness.HeartbeatReplyRule(report),
		pingRule(),
	}})
	result := inst.TriggerHeartbeatTick(ctx, t)
	if result["status"] != "ran" || result["outcome"] != "delivered" {
		t.Fatalf("tick = %v", result)
	}
	got := inst.Bot.WaitExactDelivered(t, inst.ChatID, report, eventTimeout)
	if got.Text() != report {
		t.Fatalf("delivered = %q", got.Text())
	}
}

func Test_Heartbeat_Disabled_DoesNothing(t *testing.T) {
	verifies(t, "heartbeat", "Heartbeat fires on a configured interval and targets the main conversation")

	ctx, inst := startWith(t, harness.Options{
		MutateConfig: harness.ComposeConfig(withFastScheduler, harness.DisableHeartbeat()),
		AgentNames:   []string{"fake"},
	})
	harness.WriteHeartbeatMD(t, inst.Dir, "# Heartbeat\n- check mail\n")
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{pingRule()}})
	result := inst.TriggerHeartbeatTick(ctx, t)
	if result["status"] != "skipped" || result["reason"] != "disabled" {
		t.Fatalf("tick = %v", result)
	}
	assertNoHeartbeatPromptNow(t, inst)
}

func Test_Heartbeat_MissingFile_Skips(t *testing.T) {
	verifies(t, "heartbeat", "HEARTBEAT.md gates and drives each heartbeat")

	ctx, inst := startHeartbeat(t)
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{pingRule()}})
	result := inst.TriggerHeartbeatTick(ctx, t)
	if result["status"] != "skipped" || result["reason"] != "empty_checklist" {
		t.Fatalf("tick = %v", result)
	}
	assertNoHeartbeatPromptNow(t, inst)
}

func Test_Heartbeat_OutsideActiveHours_Skips(t *testing.T) {
	verifies(t, "heartbeat", "Heartbeat respects active hours")

	ctx, inst := startWith(t, harness.Options{
		MutateConfig: withHeartbeatOutsideNow,
		AgentNames:   []string{"fake"},
	})
	harness.WriteHeartbeatMD(t, inst.Dir, "# Heartbeat\n- check mail\n")
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{pingRule()}})
	result := inst.TriggerHeartbeatTick(ctx, t)
	if result["status"] != "skipped" || result["reason"] != "outside_active_hours" {
		t.Fatalf("tick = %v", result)
	}
	assertNoHeartbeatPromptNow(t, inst)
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

func Test_Heartbeat_BusySession_StillRuns(t *testing.T) {
	verifies(t, "heartbeat", "Heartbeat runs in its own short-lived session")

	ctx, inst := startHeartbeat(t)
	harness.WriteHeartbeatMD(t, inst.Dir, "# Heartbeat\n- check mail\n")
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{
		{Match: "hold-busy", Actions: []harness.Action{{DelayMs: 5000}, {Reply: "done-busy"}}},
		harness.HeartbeatOKRule(),
		pingRule(),
	}})
	inst.Bot.SendText(inst.ChatID, inst.UserID, "hold-busy")
	time.Sleep(200 * time.Millisecond)
	result := inst.TriggerHeartbeatTick(ctx, t)
	if result["status"] != "ran" || result["outcome"] != "silent" {
		t.Fatalf("tick while busy = %v", result)
	}
	inst.Bot.WaitExactDelivered(t, inst.ChatID, "done-busy", eventTimeout)
}

func Test_Heartbeat_OwnSession_AndReminderForTheNextMessage(t *testing.T) {
	verifies(t, "heartbeat", "Heartbeat runs in its own short-lived session")
	verifies(t, "heartbeat", "Delivered heartbeat reminders are noted to the main conversation")

	ctx, inst := startHeartbeat(t)
	harness.WriteHeartbeatMD(t, inst.Dir, "# Heartbeat\n- check mail\n")
	const report = "部署失敗，請查看"
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{
		harness.HeartbeatReplyRule(report),
		pingRule(),
	}})
	inst.Bot.SendText(inst.ChatID, inst.UserID, "ping")
	inst.Bot.WaitExactDelivered(t, inst.ChatID, "pong", eventTimeout)
	sessionsBefore := len(inst.Agent.ListSessions())
	if result := inst.TriggerHeartbeatTick(ctx, t); result["outcome"] != "delivered" {
		t.Fatalf("tick = %v", result)
	}
	sessionsAfter := len(inst.Agent.ListSessions())

	inst.Bot.SendText(inst.ChatID, inst.UserID, "ping-again")
	noted := inst.Agent.WaitPrompt(t, "ping-again", eventTimeout)

	if sessionsAfter != sessionsBefore+1 {
		t.Fatalf("sessions before=%d after=%d, want one of its own", sessionsBefore, sessionsAfter)
	}
	header := strings.Index(noted, "[背景提醒紀錄")
	if header < 0 || !strings.Contains(noted, report) || header > strings.Index(noted, "ping-again") {
		t.Fatalf("next prompt = %q", noted)
	}
}
func Test_Heartbeat_AgentError_Silent(t *testing.T) {
	verifies(t, "heartbeat", "Heartbeat failures are logged only")

	ctx, inst := startHeartbeat(t)
	harness.WriteHeartbeatMD(t, inst.Dir, "# Heartbeat\n- check mail\n")
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{
		harness.HeartbeatFailRule("heartbeat boom"),
		pingRule(),
	}})
	before := len(inst.Bot.ListDelivered(inst.ChatID))
	result := inst.TriggerHeartbeatTick(ctx, t)
	if result["status"] != "ran" || result["outcome"] != "failed" {
		t.Fatalf("tick = %v", result)
	}
	after := len(inst.Bot.ListDelivered(inst.ChatID))
	if after != before {
		t.Fatalf("agent error must stay silent; before=%d after=%d texts=%v", before, after, textsOf(inst))
	}
}

func assertNoHeartbeatPromptNow(t *testing.T, inst *harness.Instance) {
	t.Helper()
	for _, p := range inst.Agent.ListPrompts() {
		if strings.Contains(p, harness.HeartbeatPromptMarker) {
			t.Fatalf("unexpected heartbeat prompt: %q", p)
		}
	}
}

func textsOf(inst *harness.Instance) []string {
	var out []string
	for _, req := range inst.Bot.ListDelivered(inst.ChatID) {
		out = append(out, req.Text())
	}
	return out
}
