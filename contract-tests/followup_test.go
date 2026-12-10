package contracttests

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"telebrain/contract-tests/harness"
)

// Feature: async-mcp-followup
func Test_Followup_AddListCancel_AndNotInSchedules(t *testing.T) {
	verifies(t, "async-mcp-followup", "Followups are stored separately from schedules")
	verifies(t, "async-mcp-followup", "Brain can create cancel and list followups via MCP")

	ctx, inst := startWith(t, harness.Options{
		MutateConfig: withFastScheduler,
		AgentNames:   []string{"fake"},
	})
	client := inst.NewMCPClient(ctx, t)

	added := inst.CallTool(ctx, t, client, "followup_add", map[string]any{
		"title":      "查 CI",
		"prompt":     "看看 pipeline 好了沒",
		"chat_id":    strconv.FormatInt(inst.ChatID, 10),
		"agent_type": "fake",
	})
	if !strings.Contains(added, "已建立 followup F-") {
		t.Fatalf("followup_add = %q", added)
	}
	id, err := harness.ParseFollowupID(added)
	if err != nil {
		t.Fatal(err)
	}
	listed := inst.CallTool(ctx, t, client, "followup_list", nil)
	if !strings.Contains(listed, "F-"+strconv.FormatInt(id, 10)) && !strings.Contains(listed, strconv.FormatInt(id, 10)) {
		t.Fatalf("followup_list missing id: %q", listed)
	}
	if !strings.Contains(listed, "300") && !strings.Contains(added, "300") {
		// default interval appears on the detail line
		t.Fatalf("default interval missing: add=%q list=%q", added, listed)
	}
	schedules := inst.CallTool(ctx, t, client, "schedule_list", nil)
	if strings.Contains(schedules, "查 CI") || strings.Contains(schedules, "看看 pipeline") {
		t.Fatalf("schedule_list must not include followup: %q", schedules)
	}

	badAgent := inst.CallTool(ctx, t, client, "followup_add", map[string]any{
		"title": "x", "prompt": "y", "chat_id": strconv.FormatInt(inst.ChatID, 10), "agent_type": "no-such-agent",
	})
	if !strings.Contains(badAgent, "錯誤") {
		t.Fatalf("unknown agent = %q", badAgent)
	}

	cancelled := inst.CallTool(ctx, t, client, "followup_cancel", map[string]any{"followup_id": id})
	if !strings.Contains(cancelled, "已取消") {
		t.Fatalf("cancel = %q", cancelled)
	}
	if afterCancel := inst.CallTool(ctx, t, client, "followup_list", nil); strings.Contains(afterCancel, "查 CI") {
		t.Fatalf("a cancelled followup is still listed: %q", afterCancel)
	}
	again := inst.CallTool(ctx, t, client, "followup_cancel", map[string]any{"followup_id": id})
	if !strings.Contains(again, "錯誤") {
		t.Fatalf("cancel again = %q", again)
	}
}

func Test_Followup_RestartKeepsActive(t *testing.T) {
	verifies(t, "async-mcp-followup", "Followups are stored separately from schedules")

	ctx, inst := startWith(t, harness.Options{
		MutateConfig: withFastScheduler,
		AgentNames:   []string{"fake"},
	})
	client := inst.NewMCPClient(ctx, t)
	added := inst.CallTool(ctx, t, client, "followup_add", map[string]any{
		"title": "persist", "prompt": "keep me", "chat_id": strconv.FormatInt(inst.ChatID, 10),
		"agent_type": "fake", "interval_seconds": 60,
	})
	id, err := harness.ParseFollowupID(added)
	if err != nil {
		t.Fatal(err)
	}
	before := harness.FollowupNextRun(t, inst, id)
	inst.Restart(ctx, t)
	client2 := inst.NewMCPClient(ctx, t)
	listed := inst.CallTool(ctx, t, client2, "followup_list", nil)
	if !strings.Contains(listed, "persist") {
		t.Fatalf("after restart list = %q", listed)
	}
	after := harness.FollowupNextRun(t, inst, id)
	if after != before {
		t.Fatalf("next_run changed across restart: %q → %q", before, after)
	}
}

func Test_Followup_Due_Complete_NotifiesBrainOnly(t *testing.T) {
	verifies(t, "async-mcp-followup", "Due followups run a fresh short-lived agent")
	verifies(t, "async-mcp-followup", "Completing a followup notifies the resident brain with the final result only")

	ctx, inst := startWith(t, harness.Options{
		MutateConfig: withFastScheduler,
		AgentNames:   []string{"fake"},
	})
	// Open the main brain session first so silent notify can land immediately.
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{pingRule()}})
	inst.Bot.SendText(inst.ChatID, inst.UserID, "ping")
	inst.Bot.WaitExactDelivered(t, inst.ChatID, "pong", eventTimeout)
	sessionsBefore := len(inst.Agent.ListSessions())

	client := inst.NewMCPClient(ctx, t)
	added := inst.CallTool(ctx, t, client, "followup_add", map[string]any{
		"title": "done-soon", "prompt": "finish work", "chat_id": strconv.FormatInt(inst.ChatID, 10),
		"agent_type": "fake", "interval_seconds": 60,
	})
	id, err := harness.ParseFollowupID(added)
	if err != nil {
		t.Fatal(err)
	}
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{
		harness.FollowupCompleteRule(id, followupSummary),
		{Match: harness.FollowupResultMarker, Actions: []harness.Action{{Reply: "noted"}}},
		pingRule(),
	}})
	harness.ForceFollowupDue(t, inst, id)
	prompt := inst.Agent.WaitPrompt(t, harness.FollowupPromptMarker, followupTimeout)
	if !strings.Contains(prompt, "finish work") || !strings.Contains(prompt, strconv.FormatInt(id, 10)) {
		t.Fatalf("followup prompt = %q", prompt)
	}
	// Fresh session for the followup agent (not resume of brain).
	harness.Eventually(t, followupTimeout, "followup session opened", func() bool {
		return len(inst.Agent.ListSessions()) > sessionsBefore
	})

	notify := inst.Agent.WaitPrompt(t, harness.FollowupResultMarker, followupTimeout)
	if !strings.Contains(notify, followupSummary) {
		t.Fatalf("brain notify = %q", notify)
	}
	// Final user-visible result is delivered (relay put_if_absent of summary) as a rich message.
	harness.Eventually(t, followupTimeout, "result summary sent as a rich message", func() bool {
		return slices.ContainsFunc(inst.Bot.ListRequestsTo(inst.ChatID), func(request harness.BotRequest) bool {
			return request.Method == "sendRichMessage" && strings.Contains(fmt.Sprint(request.Params["rich_message"]), followupSummary)
		})
	})
	// The result was given to the brain, so the followup is gone from the list.
	harness.Eventually(t, followupTimeout, "completed followup deleted after delivery", func() bool {
		return !strings.Contains(inst.CallTool(ctx, t, client, "followup_list", nil), "done-soon")
	})

	for _, mem := range inst.ListMemories(ctx, t) {
		if strings.Contains(mem.Content, followupSummary) {
			t.Fatalf("followup_complete must not write memories: %+v", mem)
		}
	}
}

func Test_Followup_Incomplete_Reschedules(t *testing.T) {
	verifies(t, "async-mcp-followup", "Incomplete attempts reschedule until limit then abandon")
	verifies(t, "async-mcp-followup", "Due followups run a fresh short-lived agent")

	ctx, inst := startWith(t, harness.Options{
		MutateConfig: withFastScheduler,
		AgentNames:   []string{"fake"},
	})
	client := inst.NewMCPClient(ctx, t)
	added := inst.CallTool(ctx, t, client, "followup_add", map[string]any{
		"title": "retry", "prompt": "not done yet", "chat_id": strconv.FormatInt(inst.ChatID, 10),
		"agent_type": "fake", "interval_seconds": 60,
	})
	id, err := harness.ParseFollowupID(added)
	if err != nil {
		t.Fatal(err)
	}
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{
		harness.FollowupProgressRule(inst.ChatID, followupProgressText),
		pingRule(),
	}})
	harness.ForceFollowupDue(t, inst, id)
	_ = inst.Agent.WaitPrompt(t, harness.FollowupPromptMarker, followupTimeout)
	inst.Bot.WaitDelivered(t, inst.ChatID, followupProgressText, followupTimeout)

	// Brain must not receive a completion notify for progress-only.
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		for _, p := range inst.Agent.ListPrompts() {
			if strings.Contains(p, harness.FollowupResultMarker) {
				t.Fatalf("progress must not silent-notify brain: %q", p)
			}
		}
		time.Sleep(100 * time.Millisecond)
	}

	harness.Eventually(t, followupTimeout, "attempt_count advanced", func() bool {
		listed := inst.CallTool(ctx, t, client, "followup_list", nil)
		return strings.Contains(listed, "retry") && !harness.IsFollowupEpoch(harness.FollowupNextRun(t, inst, id))
	})
	next := harness.FollowupNextRun(t, inst, id)
	if harness.IsFollowupEpoch(next) {
		t.Fatalf("next_run still forced epoch: %q", next)
	}
}

func Test_Followup_Complete_WhileBusy_ThenDrains(t *testing.T) {
	verifies(t, "async-mcp-followup", "Completing a followup notifies the resident brain with the final result only")

	ctx, inst := startWith(t, harness.Options{
		MutateConfig: withFastScheduler,
		AgentNames:   []string{"fake"},
	})
	client := inst.NewMCPClient(ctx, t)
	added := inst.CallTool(ctx, t, client, "followup_add", map[string]any{
		"title": "busy-drain", "prompt": "finish", "chat_id": strconv.FormatInt(inst.ChatID, 10),
		"agent_type": "fake", "interval_seconds": 60,
	})
	id, err := harness.ParseFollowupID(added)
	if err != nil {
		t.Fatal(err)
	}
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{
		{Match: "hold-brain", Actions: []harness.Action{{DelayMs: 8000}, {Reply: "brain-done"}}},
		harness.FollowupCompleteRule(id, "佇列結果"),
		{Match: harness.FollowupResultMarker, Actions: []harness.Action{{Reply: "ack"}}},
		pingRule(),
	}})
	inst.Bot.SendText(inst.ChatID, inst.UserID, "hold-brain")
	time.Sleep(300 * time.Millisecond)
	harness.ForceFollowupDue(t, inst, id)
	_ = inst.Agent.WaitPrompt(t, harness.FollowupPromptMarker, followupTimeout)
	inst.Bot.WaitExactDelivered(t, inst.ChatID, "brain-done", followupTimeout)
	// Pending silent notify drains at the start of the next brain turn.
	inst.Bot.SendText(inst.ChatID, inst.UserID, "ping")
	notify := inst.Agent.WaitPrompt(t, harness.FollowupResultMarker, followupTimeout)
	if !strings.Contains(notify, "佇列結果") {
		t.Fatalf("drained notify = %q", notify)
	}
}
