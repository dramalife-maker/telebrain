package mcp

import (
	"context"
	"strings"
	"testing"
	"time"

	scheduling "telebrain/application/schedule"
	schedulecommand "telebrain/application/schedule/command"
	schedulequery "telebrain/application/schedule/query"
	schedulefake "telebrain/application/schedule/unit_test/fake"
	todofake "telebrain/application/todo/unit_test/fake"
	"telebrain/domain/schedule"
)

type fixedThreads map[string]string

func (threads fixedThreads) SoleThread(_ context.Context, chatID string) (string, bool) {
	thread, found := threads[chatID]
	return thread, found
}

type recordingExecutor struct{ ids []int64 }

func (executor *recordingExecutor) ExecuteNow(_ context.Context, id int64) string {
	executor.ids = append(executor.ids, id)
	return "已執行排程 #1（喝水）。"
}

type scheduleFixture struct {
	tools      *ScheduleTools
	repository *schedulefake.Schedules
	executor   *recordingExecutor
	now        *time.Time
}

func newScheduleFixture(threads ThreadResolver) *scheduleFixture {
	repository, publisher := schedulefake.NewSchedules(), &todofake.Publisher{}
	now := time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	var settings scheduling.SettingsSource = schedulefake.Settings{Value: schedule.Settings{Timezone: "Asia/Taipei", Agents: []string{"a2", "fake"}, ConfiguredAgents: []string{"a2", "fake"}, AllowedChats: []int64{1001}}}
	projects := schedulefake.Projects{Enabled: map[string]int64{"alpha": 7}}
	executor := &recordingExecutor{}
	tools := NewScheduleTools(
		schedulecommand.NewCreateSchedule(repository, settings, projects, publisher, clock), schedulecommand.NewEditSchedule(repository, settings, projects, publisher, clock),
		schedulecommand.NewCancelSchedule(repository, publisher), schedulecommand.NewPauseSchedule(repository, publisher, clock),
		schedulecommand.NewResumeSchedule(repository, settings, publisher, clock),
		schedulequery.NewListForTool(repository), schedulequery.NewGetSchedule(repository), threads, executor,
	)
	return &scheduleFixture{tools: tools, repository: repository, executor: executor, now: &now}
}

func staticArguments() ScheduleAddArguments {
	return ScheduleAddArguments{Title: "喝水", Kind: "static", Prompt: "記得喝水", Cron: "0 9 * * *", IsRecurring: true, Sphere: "personal", ChatID: "1001"}
}

// Feature: MCP 排程工具
//
//	Scenario: schedule_add 回含完整 prompt 的摘要；漏帶 thread 時以該聊天唯一的 session 補上，明確傳值不被覆蓋；驗證失敗回「錯誤：…」且不寫入（go-schedules: Schedule summaries include the prompt content）
//	  Given 聊天 1001 只有一個 thread 為 55 的 session
//	  When 加 static 排程（沒帶 thread）、加帶 thread 77 的、加 static 帶 agent_type 的、加未知 agent 的、加過期一次性
//	  Then 成功的回「已建立排程 #1。」加一行摘要，thread 分別是 55 與 77；失敗的回對應的「錯誤：…」；只存了兩筆
func Test_ScheduleTools_Add(t *testing.T) {
	fixture := newScheduleFixture(fixedThreads{"1001": "55"})
	withThread := staticArguments()
	withThread.ThreadID = ptrID("77")
	staticWithAgent := staticArguments()
	staticWithAgent.AgentType = pointerTo("fake")
	unknownAgent := staticArguments()
	unknownAgent.Kind, unknownAgent.AgentType = "agent", pointerTo("nope")
	expired := staticArguments()
	expired.Cron, expired.IsRecurring = "2026-07-01 09:00", false

	first := fixture.tools.Add(t.Context(), staticArguments())
	second := fixture.tools.Add(t.Context(), withThread)
	staticErr := fixture.tools.Add(t.Context(), staticWithAgent)
	agentErr := fixture.tools.Add(t.Context(), unknownAgent)
	expiredErr := fixture.tools.Add(t.Context(), expired)

	stored, _ := fixture.repository.List(t.Context())
	wantFirst := "已建立排程 #1。\n#1 [personal] static 喝水 (cron:0 9 * * *) → 下次 2026-08-01 01:00:00 UTC · chat=1001 thread=55 · prompt=記得喝水"
	if first != wantFirst || !strings.Contains(second, "chat=1001 thread=77") {
		t.Fatalf("first %q\nsecond %q", first, second)
	}
	if staticErr != "錯誤：kind=static 時不能設定 agent_type、agent_model 或 project。" || agentErr != `錯誤：沒有 "nope" 這個 agent。可用的是：["a2", "fake"]` ||
		expiredErr != `錯誤："2026-07-01 09:00" 已經過去了，排這個時間永遠不會觸發。` || len(stored) != 2 {
		t.Fatalf("static %q, agent %q, expired %q, stored %d", staticErr, agentErr, expiredErr, len(stored))
	}
}

// Feature: MCP 排程工具
//
//	Scenario: schedule_list 截斷長 prompt、schedule_get 給完整內容；沒有排程與找不到各有固定文字（go-schedules: Caller can fetch one schedule by id）
//	  Given 沒有排程；之後有一筆 100 字 prompt 的排程
//	  When 列出、取得該筆、取得不存在的 id
//	  Then 空時回「目前沒有排程。」；列表的 prompt 只有 60 字加「…」；取得的 prompt 完整；不存在回「錯誤：找不到排程 #999。」
func Test_ScheduleTools_ListAndGet(t *testing.T) {
	fixture := newScheduleFixture(nil)
	empty := fixture.tools.List(t.Context())
	long := staticArguments()
	long.Prompt = strings.Repeat("排程內容很長", 20)
	fixture.tools.Add(t.Context(), long)

	listed := fixture.tools.List(t.Context())
	detail := fixture.tools.Get(t.Context(), ScheduleIDArguments{ScheduleID: 1})
	missing := fixture.tools.Get(t.Context(), ScheduleIDArguments{ScheduleID: 999})

	if empty != "目前沒有排程。" || !strings.HasSuffix(listed, "prompt="+string([]rune(long.Prompt)[:60])+"…") || !strings.HasSuffix(detail, "prompt="+long.Prompt) || missing != "錯誤：找不到排程 #999。" {
		t.Fatalf("empty %q\nlisted %q\ndetail %q\nmissing %q", empty, listed, detail, missing)
	}
}

// Feature: MCP 排程工具
//
//	Scenario: schedule_edit 只改帶值的欄位並回更新後的摘要；沒帶欄位、已結束與不存在各有文字（go-schedules: Schedule summaries include the prompt content）
//	  Given 一筆排程與一筆已取消的排程
//	  When 改 prompt、什麼都不帶、改已取消的、改不存在的、清掉 thread
//	  Then 回「排程 #1 已更新。」加新摘要；「沒有帶任何要改的欄位。」；「錯誤：排程 #2 已經是 done，不能編輯。」；「錯誤：找不到排程 #999。」；thread 被清掉
func Test_ScheduleTools_Edit(t *testing.T) {
	fixture := newScheduleFixture(nil)
	withThread := staticArguments()
	withThread.ThreadID = ptrID("55")
	fixture.tools.Add(t.Context(), withThread)
	fixture.tools.Add(t.Context(), staticArguments())
	fixture.tools.Remove(t.Context(), ScheduleIDArguments{ScheduleID: 2})

	edited := fixture.tools.Edit(t.Context(), ScheduleEditArguments{ScheduleID: 1, Prompt: pointerTo("改成別的提醒")})
	nothing := fixture.tools.Edit(t.Context(), ScheduleEditArguments{ScheduleID: 1})
	finished := fixture.tools.Edit(t.Context(), ScheduleEditArguments{ScheduleID: 2, Prompt: pointerTo("x")})
	missing := fixture.tools.Edit(t.Context(), ScheduleEditArguments{ScheduleID: 999, Prompt: pointerTo("x")})
	cleared := fixture.tools.Edit(t.Context(), ScheduleEditArguments{ScheduleID: 1, ThreadID: ptrID("")})

	if !strings.HasPrefix(edited, "排程 #1 已更新。\n#1 ") || !strings.Contains(edited, "prompt=改成別的提醒") || nothing != "沒有帶任何要改的欄位。" ||
		finished != "錯誤：排程 #2 已經是 done，不能編輯。" || missing != "錯誤：找不到排程 #999。" || strings.Contains(cleared, "thread=") {
		t.Fatalf("edited %q\nnothing %q\nfinished %q\nmissing %q\ncleared %q", edited, nothing, finished, missing, cleared)
	}
}

// Feature: MCP 排程工具
//
//	Scenario: remove、pause、resume 的文字比照 Rust 版（go-schedules: Schedule pause and resume）
//	  Given 一筆每日排程與一筆一次性、時間已過的暫停排程
//	  When 暫停、再暫停、恢復、再恢復、恢復過期的、取消、取消已取消的、暫停已結束與不存在的
//	  Then 「排程 #1 已暫停。」「排程 #1 本來就是暫停中。」「排程 #1 已恢復，下次 … UTC。」「排程 #1 沒有暫停。」「錯誤：這個一次性排程的時間已過，請先修改時間。」「排程 #1 已取消。」「錯誤：找不到可取消的排程 #1。」「錯誤：排程 #1 已結束，無法暫停。」「錯誤：找不到排程 #999。」
func Test_ScheduleTools_PauseResumeRemove(t *testing.T) {
	fixture := newScheduleFixture(nil)
	fixture.tools.Add(t.Context(), staticArguments())
	next, paused := time.Date(2026, 7, 1, 1, 0, 0, 0, time.UTC), time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)
	fixture.repository.Put(schedule.Schedule{ID: 5, Title: "過期", Kind: "static", Prompt: "p", Cron: "2026-07-01 09:00", Status: "active", NextRun: &next, PausedAt: &paused, ChatID: 1001, Sphere: "personal"})
	id := ScheduleIDArguments{ScheduleID: 1}

	first := fixture.tools.Pause(t.Context(), id)
	again := fixture.tools.Pause(t.Context(), id)
	resumed := fixture.tools.Resume(t.Context(), id)
	notPaused := fixture.tools.Resume(t.Context(), id)
	expired := fixture.tools.Resume(t.Context(), ScheduleIDArguments{ScheduleID: 5})
	removed := fixture.tools.Remove(t.Context(), id)
	removedAgain := fixture.tools.Remove(t.Context(), id)
	finished := fixture.tools.Pause(t.Context(), id)
	missing := fixture.tools.Pause(t.Context(), ScheduleIDArguments{ScheduleID: 999})

	want := []string{"排程 #1 已暫停。", "排程 #1 本來就是暫停中。", "排程 #1 已恢復，下次 2026-08-01 01:00:00 UTC。", "排程 #1 沒有暫停。",
		"錯誤：這個一次性排程的時間已過，請先修改時間。", "排程 #1 已取消。", "錯誤：找不到可取消的排程 #1。", "錯誤：排程 #1 已結束，無法暫停。", "錯誤：找不到排程 #999。"}
	got := []string{first, again, resumed, notPaused, expired, removed, removedAgain, finished, missing}
	for index := range want {
		if got[index] != want[index] {
			t.Errorf("reply %d = %q, want %q", index, got[index], want[index])
		}
	}
}

// Feature: MCP 排程工具
//
//	Scenario: schedule_execute 交給排程執行器；沒有執行器時回固定錯誤（go-schedules: Caller can force-execute an active schedule immediately without advancing lifecycle）
//	  Given 帶執行器的工具與不帶執行器的工具
//	  When 執行 id 1
//	  Then 前者回執行器的結果並收到 id 1；後者回「錯誤：排程執行器未就緒。」
func Test_ScheduleTools_Execute(t *testing.T) {
	fixture := newScheduleFixture(nil)
	bare := newScheduleFixture(nil)
	bare.tools.executor = nil

	reply := fixture.tools.Execute(t.Context(), ScheduleIDArguments{ScheduleID: 1})
	notReady := bare.tools.Execute(t.Context(), ScheduleIDArguments{ScheduleID: 1})

	if reply != "已執行排程 #1（喝水）。" || len(fixture.executor.ids) != 1 || fixture.executor.ids[0] != 1 || notReady != "錯誤：排程執行器未就緒。" {
		t.Fatalf("reply %q, ids %v, not ready %q", reply, fixture.executor.ids, notReady)
	}
}

func ptrID(value string) *FlexibleID {
	identifier := FlexibleID(value)
	return &identifier
}
