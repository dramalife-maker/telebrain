package schedule_test

import (
	"context"
	"strings"
	"testing"

	"telebrain/domain/schedule"
)

type fakeProjects struct{ ids map[string]int64 }

func (projects fakeProjects) Find(_ context.Context, name string) (int64, bool, error) {
	id, found := projects.ids[name]
	return id, found, nil
}

func (projects fakeProjects) Names(context.Context) ([]string, error) {
	var names []string
	for name := range projects.ids {
		names = append(names, name)
	}
	return names, nil
}

func (projects fakeProjects) Exists(_ context.Context, id int64) (bool, error) {
	for _, known := range projects.ids {
		if known == id {
			return true, nil
		}
	}
	return false, nil
}

func text(value string) *string { return &value }

var testSettings = schedule.Settings{Timezone: "Asia/Taipei", Agents: []string{"a2", "fake"}}

func validInput() schedule.NewInput {
	return schedule.NewInput{Title: " 喝水 ", Kind: "static", Prompt: " 記得喝水 ", Cron: "0 9 * * *", IsRecurring: true, Sphere: "personal", ChatID: "1001"}
}

// Feature: 新排程的共用驗證
//
//	Scenario: static 與 agent 排程的欄位規則與錯誤文字比照 Rust 版（go-schedules: Shared schedule creation validation）
//	  Given 專案 alpha、可用的 agent a2 與 fake，與一份合法的 static 輸入
//	  When 修改各個欄位後驗證
//	  Then 合法的回草稿（欄位去空白、chat_id 轉整數、下次執行為 UTC 01:00）；其餘回對應的「錯誤：…」文字：缺欄位、kind／sphere 不合法、static 帶了 agent 欄位、agent 缺或未知 agent_type、未知專案、chat_id 不是整數
func Test_ValidateNew_Table(t *testing.T) {
	now := utc("2026-08-01 00:00")
	projects := fakeProjects{ids: map[string]int64{"alpha": 7}}
	tests := []struct {
		name    string
		mutate  func(*schedule.NewInput)
		wantErr string
	}{
		{name: "valid static"},
		{name: "valid agent with a project", mutate: func(input *schedule.NewInput) {
			input.Kind, input.AgentType, input.Project, input.AgentModel = "agent", text("fake"), text("alpha"), text("opus")
		}},
		{name: "blank chat", mutate: func(input *schedule.NewInput) { input.ChatID = " " }, wantErr: "錯誤：chat_id 不能是空的。"},
		{name: "blank title", mutate: func(input *schedule.NewInput) { input.Title = " " }, wantErr: "錯誤：title 不能是空的。"},
		{name: "blank prompt", mutate: func(input *schedule.NewInput) { input.Prompt = "" }, wantErr: "錯誤：prompt 不能是空的。"},
		{name: "bad cron", mutate: func(input *schedule.NewInput) { input.Cron = "61 9 * * *" }, wantErr: "錯誤：cron 規格看不懂："},
		{name: "bad kind", mutate: func(input *schedule.NewInput) { input.Kind = "weird" }, wantErr: `錯誤：kind 只能是 ["static", "agent"]。`},
		{name: "bad sphere", mutate: func(input *schedule.NewInput) { input.Sphere = "family" }, wantErr: `錯誤：sphere 只能是 ["personal", "work"]。`},
		{name: "static with an agent", mutate: func(input *schedule.NewInput) { input.AgentType = text("fake") }, wantErr: "錯誤：kind=static 時不能設定 agent_type、agent_model 或 project。"},
		{name: "static with a project", mutate: func(input *schedule.NewInput) { input.Project = text("alpha") }, wantErr: "錯誤：kind=static 時不能設定 agent_type、agent_model 或 project。"},
		{name: "agent without an agent type", mutate: func(input *schedule.NewInput) { input.Kind = "agent" }, wantErr: "錯誤：kind=agent 時必須指定 agent_type。"},
		{name: "agent with an unknown type", mutate: func(input *schedule.NewInput) { input.Kind, input.AgentType = "agent", text("nope") }, wantErr: `錯誤：沒有 "nope" 這個 agent。可用的是：["a2", "fake"]`},
		{name: "blank project", mutate: func(input *schedule.NewInput) {
			input.Kind, input.AgentType, input.Project = "agent", text("fake"), text("")
		}, wantErr: "錯誤：要指定 project。先用 project_list 看有哪些。"},
		{name: "unknown project", mutate: func(input *schedule.NewInput) {
			input.Kind, input.AgentType, input.Project = "agent", text("fake"), text("ghost")
		}, wantErr: `錯誤：沒有註冊過的專案叫 "ghost"。有的是：["alpha"]`},
		{name: "chat id that is not an integer", mutate: func(input *schedule.NewInput) { input.ChatID = "abc" }, wantErr: "錯誤：chat_id 必須是整數。"},
		{name: "thread id that is not an integer", mutate: func(input *schedule.NewInput) { input.ThreadID = text("x") }, wantErr: "錯誤：message_thread_id 必須是整數。"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			input := validInput()
			if testCase.mutate != nil {
				testCase.mutate(&input)
			}

			draft, err := schedule.ValidateNew(t.Context(), input, testSettings, projects, now)

			if testCase.wantErr != "" {
				if err == nil || !strings.HasPrefix(err.Error(), testCase.wantErr) {
					t.Fatalf("err = %v, want %q", err, testCase.wantErr)
				}
				return
			}
			if err != nil || draft.Title != "喝水" || draft.Prompt != "記得喝水" || draft.ChatID != 1001 || !draft.NextRun.Equal(utc("2026-08-01 01:00")) {
				t.Fatalf("draft = %+v, err %v", draft, err)
			}
		})
	}
}

// Feature: 新排程的共用驗證
//
//	Scenario: agent 排程保留 agent、model 與專案 id，thread 轉成整數，空白 thread 視為沒有（go-schedules: Shared schedule creation validation）
//	  Given agent 排程輸入帶 agent_type、agent_model、專案 alpha 與 thread「1348」
//	  When 驗證
//	  Then 草稿帶 agent fake、model opus、專案 id 7、thread 1348；thread 為空字串時沒有 thread
func Test_ValidateNew_AgentFields(t *testing.T) {
	input := validInput()
	input.Kind, input.AgentType, input.AgentModel, input.Project, input.ThreadID = "agent", text("fake"), text("opus"), text("alpha"), text("1348")
	projects := fakeProjects{ids: map[string]int64{"alpha": 7}}

	draft, err := schedule.ValidateNew(t.Context(), input, testSettings, projects, utc("2026-08-01 00:00"))
	input.ThreadID = text("")
	blank, blankErr := schedule.ValidateNew(t.Context(), input, testSettings, projects, utc("2026-08-01 00:00"))

	if err != nil || blankErr != nil || *draft.AgentType != "fake" || *draft.AgentModel != "opus" || *draft.ProjectID != 7 || *draft.ThreadID != 1348 || blank.ThreadID != nil {
		t.Fatalf("draft %+v (%v), blank thread %+v (%v)", draft, err, blank, blankErr)
	}
}

func sampleSchedule() schedule.Schedule {
	next := utc("2026-08-02 01:00")
	return schedule.Schedule{
		ID: 5, Title: "晨會", Kind: "agent", Prompt: "整理待辦", Cron: "0 9 * * *", IsRecurring: true, NextRun: &next, Status: "active",
		ChatID: 1001, Sphere: "work", AgentType: text("fake"),
	}
}

// Feature: 排程摘要文字
//
//	Scenario: 一行摘要的各部分與 Rust 版一致：狀態標記、下次時間（UTC）、上次執行、目的地、agent、prompt 截斷（go-schedules: Schedule summaries include the prompt content）
//	  Given 一筆 agent 排程，再依序改成暫停、已結束、有失敗紀錄、有 thread 與 model 與專案、長 prompt
//	  When 產生一行摘要
//	  Then 各情況輸出對應文字；列表模式把超過 60 個字的 prompt 截斷並加「…」，單筆模式不截斷
func Test_Line_Table(t *testing.T) {
	base := sampleSchedule()
	paused := base
	pausedAt := utc("2026-08-01 03:00")
	paused.PausedAt = &pausedAt
	done := base
	done.Status = "done"
	failed := base
	lastRun, result, reason := utc("2026-08-01 02:00"), "failed", "boom\nsecond line"
	failed.LastRunAt, failed.LastResult, failed.LastError = &lastRun, &result, &reason
	routed := base
	thread, project, model := int64(1348), int64(3), "opus"
	routed.ThreadID, routed.AgentModel, routed.ProjectID = &thread, &model, &project
	static := base
	static.Kind, static.AgentType = "static", nil
	once := base
	once.IsRecurring, once.Cron, once.NextRun = false, "2026-08-03 09:00", nil
	long := base
	long.Prompt = strings.Repeat("字", 70)

	tests := []struct {
		name     string
		row      schedule.Schedule
		truncate bool
		want     string
	}{
		{name: "active agent", row: base, want: "#5 [work] agent 晨會 (cron:0 9 * * *) → 下次 2026-08-02 01:00:00 UTC · chat=1001 agent=fake · prompt=整理待辦"},
		{name: "paused", row: paused, want: "#5 [paused] [work] agent 晨會 (cron:0 9 * * *) → 下次 2026-08-02 01:00:00 UTC · chat=1001 agent=fake · prompt=整理待辦"},
		{name: "done", row: done, want: "#5 [done] [work] agent 晨會 (cron:0 9 * * *) → 下次 2026-08-02 01:00:00 UTC · chat=1001 agent=fake · prompt=整理待辦"},
		{name: "failed last run", row: failed, want: "#5 [work] agent 晨會 (cron:0 9 * * *) → 下次 2026-08-02 01:00:00 UTC · 上次 2026-08-01 02:00:00 UTC failed（boom） · chat=1001 agent=fake · prompt=整理待辦"},
		{name: "thread model and project", row: routed, want: "#5 [work] agent 晨會 (cron:0 9 * * *) → 下次 2026-08-02 01:00:00 UTC · chat=1001 thread=1348 agent=fake model=opus project_id=3 · prompt=整理待辦"},
		{name: "static", row: static, want: "#5 [work] static 晨會 (cron:0 9 * * *) → 下次 2026-08-02 01:00:00 UTC · chat=1001 · prompt=整理待辦"},
		{name: "one time without a next run", row: once, want: "#5 [work] agent 晨會 (once:2026-08-03 09:00) → 下次 未排定 UTC · chat=1001 agent=fake · prompt=整理待辦"},
		{name: "long prompt in a list", row: long, truncate: true, want: "#5 [work] agent 晨會 (cron:0 9 * * *) → 下次 2026-08-02 01:00:00 UTC · chat=1001 agent=fake · prompt=" + strings.Repeat("字", 60) + "…"},
		{name: "long prompt in one schedule", row: long, want: "#5 [work] agent 晨會 (cron:0 9 * * *) → 下次 2026-08-02 01:00:00 UTC · chat=1001 agent=fake · prompt=" + strings.Repeat("字", 70)},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			if got := schedule.Line(testCase.row, testCase.truncate); got != testCase.want {
				t.Fatalf("Line =\n%q\nwant\n%q", got, testCase.want)
			}
		})
	}
}

// Feature: 排程狀態篩選
//
//	Scenario: active 是進行中且未暫停，paused 是進行中且暫停，failed 是進行中、未暫停且上次失敗，done 是已結束，未知值都不符合（go-schedules: Schedule deletion and status filters）
//	  Given 進行中、暫停、失敗暫停、已結束的排程
//	  When 依各篩選值比對
//	  Then 結果符合規則；failed 篩選不含暫停的
func Test_MatchesStatus_Table(t *testing.T) {
	active := sampleSchedule()
	paused := sampleSchedule()
	at, failedText := utc("2026-08-01 03:00"), "failed"
	paused.PausedAt = &at
	failedActive := sampleSchedule()
	failedActive.LastResult = &failedText
	failedPaused := failedActive
	failedPaused.PausedAt = &at
	done := sampleSchedule()
	done.Status = "done"

	tests := []struct {
		filter string
		row    schedule.Schedule
		want   bool
	}{
		{"active", active, true}, {"active", paused, false}, {"active", done, false},
		{"paused", paused, true}, {"paused", active, false},
		{"failed", failedActive, true}, {"failed", failedPaused, false}, {"failed", active, false},
		{"done", done, true}, {"done", active, false},
		{"nonsense", active, false},
	}
	for _, testCase := range tests {
		if got := schedule.MatchesStatus(testCase.row, testCase.filter); got != testCase.want {
			t.Errorf("MatchesStatus(%q) = %v, want %v", testCase.filter, got, testCase.want)
		}
	}
}
