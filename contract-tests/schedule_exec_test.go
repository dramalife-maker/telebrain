package contracttests

import (
	"context"
	"strings"
	"testing"
	"time"

	"telebrain/contract-tests/harness"
)

// Feature: 靜態／agent 排程執行與 schedule_execute
//
//	Scenario: static 原文送出且不推進 lifecycle；agent 經 catalog 執行並帶 MCP；
//	連續兩次 agent 不 resume；execute 拒絕未知／非 active；結果短字串；brain list 含工具
//
//	對應 openspec schedule-management: Static schedule triggers…；Agent schedule triggers…；
//	Schedule triggers do not persist run records…；Caller can force-execute…；
//	schedule_execute is available to the resident brain
func Test_Schedule_ExecuteStaticAndAgent(t *testing.T) {
	verifies(t, "schedule-management", "Static schedule triggers send prompt content verbatim")
	verifies(t, "schedule-management", "Agent schedule triggers execute via the catalog agent")
	verifies(t, "schedule-management", "Schedule triggers do not persist run records or resumable sessions")
	verifies(t, "schedule-management", "Caller can force-execute an active schedule immediately without advancing lifecycle")
	verifies(t, "schedule-management", "schedule_execute is available to the resident brain")
	ctx, inst := startWith(t, harness.Options{MutateConfig: withFastScheduler, AgentNames: []string{"fake"}})
	client := inst.NewMCPClient(ctx, t)

	tools, err := client.ListTools(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !containsAny(tools, "schedule_execute") {
		t.Fatalf("tools missing schedule_execute: %v", tools)
	}

	static := inst.CreateSchedule(ctx, t, inst.DefaultStaticSchedule("喝水", waterReminder, "0 9 * * *", true))
	beforeNext := ptrString(static.NextRun)
	beforeStatus := static.Status
	reply := inst.MCPScheduleExecute(ctx, t, client, static.ID)
	if !strings.Contains(reply, "已執行排程 #") || !strings.Contains(reply, strconvID(static.ID)) {
		t.Fatalf("execute reply = %q", reply)
	}
	if strings.Contains(reply, waterReminder) && len([]rune(reply)) > 80 {
		t.Fatalf("execute reply should stay short: %q", reply)
	}
	inst.Bot.WaitExactDelivered(t, inst.ChatID, waterReminder, scheduleExecTimeout)
	after := inst.GetSchedule(ctx, t, static.ID)
	if after.Status != beforeStatus || ptrString(after.NextRun) != beforeNext {
		t.Fatalf("lifecycle changed: before status=%s next=%s after=%+v", beforeStatus, beforeNext, after)
	}
	if ptrString(after.LastResult) != "ok" {
		t.Fatalf("last_result = %v", after.LastResult)
	}

	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{
		harness.AgentScheduleReplyRule(agentSchedulePrompt, itoa(inst.ChatID), agentScheduleReply),
	}})
	agent := inst.CreateSchedule(ctx, t, inst.DefaultAgentSchedule("晨會", agentSchedulePrompt, "0 9 * * *", "fake", true))
	agentBefore := inst.GetSchedule(ctx, t, agent.ID)
	inst.Agent.ClearLog(t)
	agentReply := inst.MCPScheduleExecute(ctx, t, client, agent.ID)
	if !strings.Contains(agentReply, "已執行排程 #") {
		t.Fatalf("agent execute = %q", agentReply)
	}
	inst.Bot.WaitExactDelivered(t, inst.ChatID, agentScheduleReply, scheduleExecTimeout)
	sessions := inst.Agent.ListPromptedSessions()
	if len(sessions) == 0 {
		t.Fatal("agent schedule opened no session")
	}
	if sessions[0].Cwd == "" {
		t.Fatalf("agent session missing cwd: %+v", sessions[0])
	}
	// Fresh MCP attach: schedule session should be able to call send_message (already did).
	firstID := sessions[0].ID
	inst.Agent.ClearLog(t)
	_ = inst.MCPScheduleExecute(ctx, t, client, agent.ID)
	inst.Bot.WaitExactDelivered(t, inst.ChatID, agentScheduleReply, scheduleExecTimeout)
	if resumes := inst.Agent.ListResumes(); len(resumes) != 0 {
		t.Fatalf("second trigger must not resume: %v", resumes)
	}
	second := inst.Agent.ListPromptedSessions()
	if len(second) == 0 {
		t.Fatal("second trigger opened no session")
	}
	if second[0].ID == firstID {
		t.Fatalf("second trigger reused session %s", firstID)
	}
	agentAfter := inst.GetSchedule(ctx, t, agent.ID)
	if agentAfter.Status != agentBefore.Status || ptrString(agentAfter.NextRun) != ptrString(agentBefore.NextRun) {
		t.Fatalf("agent lifecycle changed: %+v → %+v", agentBefore, agentAfter)
	}

	if msg := inst.MCPScheduleExecute(ctx, t, client, 999999); !strings.Contains(msg, "錯誤") {
		t.Fatalf("unknown id = %q", msg)
	}
	removed := inst.MCPScheduleRemove(ctx, t, client, static.ID)
	if !strings.Contains(removed, "已取消") {
		t.Fatalf("remove = %q", removed)
	}
	doneRow := inst.GetSchedule(ctx, t, static.ID)
	if doneRow.Status != "done" {
		t.Fatalf("after remove status = %s", doneRow.Status)
	}
	if msg := inst.MCPScheduleExecute(ctx, t, client, static.ID); !strings.Contains(msg, "錯誤") || !strings.Contains(msg, "active") {
		t.Fatalf("non-active execute = %q", msg)
	}
}

// Feature: agent 排程的權限標題
//
//	Scenario: claude-agent-acp 0.112 的「<server>: <tool>」標題放行 telebrain 的工具，別的 server 的同格式標題拒絕
//	  Given 一筆 agent 排程，假 agent 先以 "telebrain: send_message" 徵詢權限，允許後才呼叫 send_message
//	  When 執行排程；再把標題換成 "other: send_message" 執行一次
//	  Then 第一次權限被允許且訊息送達；第二次權限被拒絕且訊息沒有再送出
//
//	對應 openspec go-schedules: Permission titles of current claude-agent-acp are recognized
func Test_Schedule_AgentPermissionTitleServerColon(t *testing.T) {
	verifies(t, "go-schedules", "Permission titles of current claude-agent-acp are recognized")
	ctx, inst := startWith(t, harness.Options{MutateConfig: withFastScheduler, AgentNames: []string{"fake"}})
	client := inst.NewMCPClient(ctx, t)
	row := inst.CreateSchedule(ctx, t, inst.DefaultAgentSchedule("晨報", agentSchedulePrompt, "0 9 * * *", "fake", true))

	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{
		harness.AgentScheduleAskedReplyRule(agentSchedulePrompt, "other", "telebrain: send_message", itoa(inst.ChatID), agentScheduleReply),
	}})
	inst.Agent.ClearLog(t)
	inst.MCPScheduleExecute(ctx, t, client, row.ID)
	inst.Bot.WaitExactDelivered(t, inst.ChatID, agentScheduleReply, scheduleExecTimeout)
	if allowed := inst.Agent.WaitPermission(t, "other", "telebrain: send_message", scheduleExecTimeout); !allowed.Allowed {
		t.Fatalf("telebrain: send_message was refused: %+v", allowed)
	}

	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{
		harness.AgentScheduleAskedReplyRule(agentSchedulePrompt, "other", "other: send_message", itoa(inst.ChatID), agentScheduleReply),
	}})
	inst.Agent.ClearLog(t)
	inst.MCPScheduleExecute(ctx, t, client, row.ID)
	if refused := inst.Agent.WaitPermission(t, "other", "other: send_message", scheduleExecTimeout); refused.Allowed {
		t.Fatalf("other: send_message was allowed: %+v", refused)
	}
	if count := inst.Bot.CountExactDelivered(inst.ChatID, agentScheduleReply); count != 1 {
		t.Fatalf("the reply was delivered %d times, want only the first run", count)
	}
}

// Feature: 排程失敗回報與結果記錄
//
//	Scenario: agent 失敗通知聊天並寫 last_result=failed；成功後清掉 last_error
//
//	對應 openspec schedule-management: Schedule trigger failures are reported via chat…；
//	Schedule run outcome is recorded
func Test_Schedule_FailureReportedAndOutcomeRecorded(t *testing.T) {
	verifies(t, "schedule-management", "Schedule trigger failures are reported via chat, not silently persisted")
	verifies(t, "schedule-management", "Schedule run outcome is recorded")
	ctx, inst := startWith(t, harness.Options{MutateConfig: withFastScheduler})
	client := inst.NewMCPClient(ctx, t)
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{
		harness.AgentScheduleFailRule(agentSchedulePrompt, "agent boom"),
	}})
	row := inst.CreateSchedule(ctx, t, inst.DefaultAgentSchedule("會失敗", agentSchedulePrompt, "0 9 * * *", "fake", true))
	msg := inst.MCPScheduleExecute(ctx, t, client, row.ID)
	if !strings.Contains(msg, "錯誤") {
		t.Fatalf("execute should surface failure: %q", msg)
	}
	inst.Bot.WaitDelivered(t, inst.ChatID, "排程 #", scheduleExecTimeout)
	failed := inst.GetSchedule(ctx, t, row.ID)
	if ptrString(failed.LastResult) != "failed" || ptrString(failed.LastError) == "" {
		t.Fatalf("failed row = %+v", failed)
	}

	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{
		harness.AgentScheduleReplyRule(agentSchedulePrompt, itoa(inst.ChatID), agentScheduleReply),
	}})
	okMsg := inst.MCPScheduleExecute(ctx, t, client, row.ID)
	if !strings.Contains(okMsg, "已執行排程 #") {
		t.Fatalf("success execute = %q", okMsg)
	}
	inst.Bot.WaitExactDelivered(t, inst.ChatID, agentScheduleReply, scheduleExecTimeout)
	ok := inst.GetSchedule(ctx, t, row.ID)
	if ptrString(ok.LastResult) != "ok" || ok.LastError != nil && *ok.LastError != "" {
		t.Fatalf("after success = %+v", ok)
	}
}

// Feature: 暫停／恢復與生命週期
//
//	Scenario: 暫停後 tick 不觸發；恢復略過錯過的時間；過期 once 無法恢復；
//	once 到期觸發後 status=done；取消 recurring 變 done
//
//	對應 openspec schedule-management: Schedule pause and resume；
//	Schedule lifecycle status transitions
func Test_Schedule_PauseResumeAndLifecycle(t *testing.T) {
	verifies(t, "schedule-management", "Schedule pause and resume")
	verifies(t, "schedule-management", "Schedule lifecycle status transitions")
	// Time-driven section may wait up to one minute boundary; keep the I/O context above that.
	ctx := harness.NewContext(t, 3*time.Minute)
	inst := harness.Start(ctx, t, harness.Options{MutateConfig: withFastScheduler})
	client := inst.NewMCPClient(ctx, t)

	// Pause / resume next_run for a daily 07:00 cron.
	daily := inst.CreateSchedule(ctx, t, inst.DefaultStaticSchedule("七點", "七點提醒", "0 7 * * *", true))
	inst.PauseSchedule(ctx, t, daily.ID)
	paused := inst.GetSchedule(ctx, t, daily.ID)
	if paused.PausedAt == nil {
		t.Fatal("paused_at nil")
	}
	resume := inst.ResumeSchedule(ctx, t, daily.ID)
	if resume["ok"] != true {
		t.Fatalf("resume = %v", resume)
	}
	resumed := inst.GetSchedule(ctx, t, daily.ID)
	if resumed.PausedAt != nil {
		t.Fatalf("still paused: %+v", resumed)
	}
	if resumed.NextRun == nil || *resumed.NextRun == "" {
		t.Fatal("resume next_run empty")
	}

	// Cancel recurring → done.
	cancelTarget := inst.CreateSchedule(ctx, t, inst.DefaultStaticSchedule("取消我", "取消", "0 8 * * *", true))
	if msg := inst.MCPScheduleRemove(ctx, t, client, cancelTarget.ID); !strings.Contains(msg, "已取消") {
		t.Fatalf("cancel = %q", msg)
	}
	if inst.GetSchedule(ctx, t, cancelTarget.ID).Status != "done" {
		t.Fatal("cancel did not mark done")
	}

	// One shared minute: active one-time fires→done; sibling paused does not fire; after the
	// minute passes, resuming the paused one-time fails as expired.
	fireAt := futureOnceCron(0)
	location := locationOrTaipei()
	now := time.Now().In(location)
	target, _ := time.ParseInLocation("2006-01-02 15:04", fireAt, location)
	if target.Sub(now) < 8*time.Second {
		fireAt = futureOnceCron(time.Minute)
		target, _ = time.ParseInLocation("2006-01-02 15:04", fireAt, location)
	}
	waitBudget := time.Until(target.UTC()) + 25*time.Second
	if waitBudget > 90*time.Second {
		t.Skipf("time-driven wait %v exceeds 90s budget", waitBudget)
	}
	fireContent := "一次觸發原文"
	pausedContent := "不應送出的暫停排程"
	firing := inst.CreateSchedule(ctx, t, inst.DefaultStaticSchedule("即將觸發", fireContent, fireAt, false))
	pausedRow := inst.CreateSchedule(ctx, t, inst.DefaultStaticSchedule("暫停不觸發", pausedContent, fireAt, false))
	inst.PauseSchedule(ctx, t, pausedRow.ID)

	inst.Bot.WaitExactDelivered(t, inst.ChatID, fireContent, waitBudget)
	done := waitScheduleStatus(ctx, t, inst, firing.ID, "done")
	if done.Status != "done" {
		t.Fatalf("one-time after fire = %+v", done)
	}
	if inst.Bot.CountExactDelivered(inst.ChatID, pausedContent) > 0 {
		t.Fatalf("paused schedule delivered %q", pausedContent)
	}
	stillPaused := inst.GetSchedule(ctx, t, pausedRow.ID)
	if stillPaused.Status != "active" || stillPaused.PausedAt == nil {
		t.Fatalf("paused row = %+v", stillPaused)
	}
	// Target minute has passed (fire already happened); resume must fail as expired.
	errText := inst.ResumeScheduleExpectError(ctx, t, pausedRow.ID)
	if !strings.Contains(errText, scheduleExpiredText) {
		mcpResume := inst.MCPScheduleResume(ctx, t, client, pausedRow.ID)
		if !strings.Contains(mcpResume, scheduleExpiredText) {
			t.Fatalf("expired resume API=%q MCP=%q", errText, mcpResume)
		}
	}
	if inst.GetSchedule(ctx, t, pausedRow.ID).PausedAt == nil {
		t.Fatal("expired resume must stay paused")
	}
}

func strconvID(id int64) string { return itoa(id) }

func waitScheduleStatus(ctx context.Context, t *testing.T, inst *harness.Instance, id int64, status string) harness.Schedule {
	t.Helper()
	var got harness.Schedule
	harness.Eventually(t, scheduleExecTimeout, "schedule status "+status, func() bool {
		got = inst.GetSchedule(ctx, t, id)
		return got.Status == status
	})
	return got
}
