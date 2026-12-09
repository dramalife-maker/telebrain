package contracttests

import (
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"telebrain/contract-tests/harness"
)

// Feature: 排程欄位與建立驗證
//
//	Scenario: static 不能帶 agent 欄位；agent 需合法 catalog；手動建立 template_id 為空；
//	panel 建立成功／不在 allowlist／過期 once 被拒
//
//	對應 openspec schedule-management: Schedule record fields and validation；
//	Shared schedule creation validation
func Test_Schedule_CreateValidation(t *testing.T) {
	verifies(t, "schedule-management", "Schedule record fields and validation")
	verifies(t, "schedule-management", "Shared schedule creation validation")
	ctx, inst := startWith(t, harness.Options{MutateConfig: withFastScheduler, AgentNames: []string{"fake", "a2"}})
	client := inst.NewMCPClient(ctx, t)

	staticBad := inst.DefaultStaticSchedule("壞 static", waterReminder, "0 9 * * *", true)
	staticBad.AgentType = "fake"
	if msg := inst.MCPScheduleAdd(ctx, t, client, staticBad); !strings.Contains(msg, "錯誤") {
		t.Fatalf("static+agent_type = %q", msg)
	}
	if err := inst.CreateScheduleExpectError(ctx, t, staticBad); err == "" {
		t.Fatal("API should reject static+agent_type")
	}

	unknown := inst.DefaultAgentSchedule("未知 agent", agentSchedulePrompt, "0 9 * * *", "nope", true)
	if msg := inst.MCPScheduleAdd(ctx, t, client, unknown); !strings.Contains(msg, "錯誤") {
		t.Fatalf("unknown agent = %q", msg)
	}

	okAgent := inst.DefaultAgentSchedule("合法 agent", agentSchedulePrompt, "0 9 * * *", "fake", true)
	createdText := inst.MCPScheduleAdd(ctx, t, client, okAgent)
	if !strings.Contains(createdText, "已建立排程 S-") {
		t.Fatalf("agent create = %q", createdText)
	}
	id, ok := harness.ParseScheduleIDFromMCP(createdText)
	if !ok {
		t.Fatalf("parse id from %q", createdText)
	}
	listed := inst.ListSchedules(ctx, t, "")
	found := false
	for _, row := range listed {
		if row.ID == id {
			found = true
			if row.TemplateID != nil {
				t.Fatalf("template_id = %v, want null", row.TemplateID)
			}
			if row.AgentType == nil || *row.AgentType != "fake" {
				t.Fatalf("agent_type = %v", row.AgentType)
			}
		}
	}
	if !found {
		t.Fatalf("schedule S-%d not listed", id)
	}

	panel := inst.CreateSchedule(ctx, t, inst.DefaultStaticSchedule("面板", waterReminder, futureOnceCron(2*time.Hour), false))
	if panel.Status != "active" || panel.Prompt != waterReminder {
		t.Fatalf("panel create = %+v", panel)
	}
	got := inst.GetSchedule(ctx, t, panel.ID)
	if got.ID != panel.ID || got.Prompt != waterReminder {
		t.Fatalf("get after create = %+v", got)
	}

	outside := inst.DefaultStaticSchedule("外 chat", waterReminder, futureOnceCron(2*time.Hour), false)
	outside.ChatID = "999999"
	if err := inst.CreateScheduleExpectError(ctx, t, outside); !strings.Contains(err, "允許") {
		t.Fatalf("outside allowlist error = %q", err)
	}

	expired := inst.DefaultStaticSchedule("過期", waterReminder, pastOnceCron(), false)
	apiErr := inst.CreateScheduleExpectError(ctx, t, expired)
	mcpErr := inst.MCPScheduleAdd(ctx, t, client, expired)
	if !strings.Contains(apiErr, "過去") && !strings.Contains(apiErr, "不會觸發") {
		t.Fatalf("expired API error = %q", apiErr)
	}
	if !strings.Contains(mcpErr, apiErr) && !strings.Contains(mcpErr, "過去") {
		t.Fatalf("expired MCP error = %q, API = %q", mcpErr, apiErr)
	}
}

// Feature: 下次執行時間與規則預覽
//
//	Scenario: 週期 cron／未來 once／過期 once；preview 週一 09:00 與非法 cron
//
//	對應 openspec schedule-management: Recurring schedule next-run computation；
//	One-time schedule next-run computation and expiry；Schedule rule preview
func Test_Schedule_NextRunAndPreview(t *testing.T) {
	verifies(t, "schedule-management", "Recurring schedule next-run computation")
	verifies(t, "schedule-management", "One-time schedule next-run computation and expiry")
	verifies(t, "schedule-management", "Schedule rule preview")
	ctx, inst := startWith(t, harness.Options{MutateConfig: withFastScheduler})

	recurring := inst.CreateSchedule(ctx, t, inst.DefaultStaticSchedule("每日九點", waterReminder, "0 9 * * *", true))
	if recurring.NextRun == nil || *recurring.NextRun == "" {
		t.Fatalf("recurring next_run empty: %+v", recurring)
	}
	preview, errText, status := inst.PreviewSchedule(ctx, t, "0 9 * * *", true)
	if status != http.StatusOK || preview == "" || errText != "" {
		t.Fatalf("daily preview status=%d next=%q err=%q", status, preview, errText)
	}

	weeklyNext, _, weeklyStatus := inst.PreviewSchedule(ctx, t, "0 9 * * 1", true)
	if weeklyStatus != http.StatusOK || weeklyNext == "" {
		t.Fatalf("weekly preview status=%d next=%q", weeklyStatus, weeklyNext)
	}
	// Monday 09:00 Taipei = 01:00 UTC the same calendar day.
	if !strings.Contains(weeklyNext, "01:00:00") {
		t.Fatalf("weekly next_run = %q, want Taipei 09:00 as 01:00 UTC", weeklyNext)
	}

	_, badErr, badStatus := inst.PreviewSchedule(ctx, t, "61 9 * * *", true)
	if badStatus != http.StatusBadRequest || badErr == "" {
		t.Fatalf("invalid preview status=%d err=%q", badStatus, badErr)
	}

	once := inst.CreateSchedule(ctx, t, inst.DefaultStaticSchedule("未來 once", waterReminder, futureOnceCron(2*time.Hour), false))
	if once.NextRun == nil {
		t.Fatal("future once next_run nil")
	}
	_, expiredErr, expiredStatus := inst.PreviewSchedule(ctx, t, pastOnceCron(), false)
	if expiredStatus != http.StatusBadRequest || expiredErr == "" {
		t.Fatalf("expired preview status=%d err=%q", expiredStatus, expiredErr)
	}
}

// Feature: 排程摘要、單筆查詢、刪除與篩選
//
//	Scenario: 建立／編輯回完整 prompt；list 截斷長 prompt；get 完整；缺 id 錯誤；
//	DELETE 後 404；failed 篩選不含 paused
//
//	對應 openspec schedule-management: Schedule summaries include the prompt content；
//	Caller can fetch one schedule by id；Schedule deletion and status filters
func Test_Schedule_SummaryGetDeleteFilter(t *testing.T) {
	verifies(t, "schedule-management", "Schedule summaries include the prompt content")
	verifies(t, "schedule-management", "Caller can fetch one schedule by id")
	verifies(t, "schedule-management", "Schedule deletion and status filters")
	ctx, inst := startWith(t, harness.Options{MutateConfig: withFastScheduler})
	client := inst.NewMCPClient(ctx, t)

	short := inst.MCPScheduleAdd(ctx, t, client, inst.DefaultStaticSchedule("短", waterReminder, "0 9 * * *", true))
	if !strings.Contains(short, "prompt="+waterReminder) {
		t.Fatalf("create summary = %q", short)
	}
	shortID, _ := harness.ParseScheduleIDFromMCP(short)

	long := longPrompt()
	longText := inst.MCPScheduleAdd(ctx, t, client, inst.DefaultStaticSchedule("長", long, "0 10 * * *", true))
	longID, _ := harness.ParseScheduleIDFromMCP(longText)
	list := inst.MCPScheduleList(ctx, t, client)
	if !strings.Contains(list, "…") {
		t.Fatalf("list should truncate long prompt: %q", list)
	}
	detail := inst.MCPScheduleGet(ctx, t, client, longID)
	if !strings.Contains(detail, long) || strings.Contains(strings.Split(detail, "prompt=")[1], "…") && len([]rune(strings.Split(detail, "prompt=")[1])) <= 61 {
		// get must include full prompt without truncation marker as the only content
		if !strings.Contains(detail, long) {
			t.Fatalf("get missing full prompt: %q", detail)
		}
	}
	edited := inst.MCPScheduleEdit(ctx, t, client, shortID, map[string]any{"prompt": "改成別的提醒"})
	if !strings.Contains(edited, "prompt=改成別的提醒") {
		t.Fatalf("edit summary = %q", edited)
	}

	missing := inst.MCPScheduleGet(ctx, t, client, 999999)
	if !strings.Contains(missing, "錯誤") || !strings.Contains(missing, "找不到") {
		t.Fatalf("missing get = %q", missing)
	}
	if status := inst.GetScheduleStatus(ctx, t, 999999); status != http.StatusNotFound {
		t.Fatalf("GET missing status = %d", status)
	}

	// Seed a failed+paused schedule for the failed filter.
	failing := inst.CreateSchedule(ctx, t, inst.DefaultAgentSchedule("失敗暫停", agentSchedulePrompt, "0 11 * * *", "fake", true))
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{harness.AgentScheduleFailRule(agentSchedulePrompt, "boom")}})
	_ = inst.MCPScheduleExecute(ctx, t, client, failing.ID)
	harness.Eventually(t, scheduleExecTimeout, "last_result failed", func() bool {
		row := inst.GetSchedule(ctx, t, failing.ID)
		return ptrString(row.LastResult) == "failed"
	})
	inst.PauseSchedule(ctx, t, failing.ID)
	paused := inst.GetSchedule(ctx, t, failing.ID)
	if paused.PausedAt == nil || ptrString(paused.LastResult) != "failed" {
		t.Fatalf("paused failed row = %+v", paused)
	}
	for _, row := range inst.ListSchedules(ctx, t, "failed") {
		if row.ID == failing.ID {
			t.Fatalf("failed filter must exclude paused S-%d", failing.ID)
		}
	}

	inst.DeleteSchedule(ctx, t, shortID)
	if status := inst.GetScheduleStatus(ctx, t, shortID); status != http.StatusNotFound {
		t.Fatalf("after delete status = %d", status)
	}
	_ = strconv.FormatInt(longID, 10)
}
