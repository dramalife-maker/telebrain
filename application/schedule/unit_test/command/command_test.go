package command_test

import (
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	scheduling "telebrain/application/schedule"
	"telebrain/application/schedule/command"
	"telebrain/application/schedule/unit_test/fake"
	todofake "telebrain/application/todo/unit_test/fake"
	"telebrain/domain/event"
	"telebrain/domain/schedule"
)

func utc(text string) time.Time {
	parsed, err := time.Parse("2006-01-02 15:04", text)
	if err != nil {
		panic(err)
	}
	return parsed
}

func text(value string) *string { return &value }

var settings = schedule.Settings{Agents: []string{"a2", "fake"}, ConfiguredAgents: []string{"a2", "fake", "off"}, AllowedChats: []int64{1001}}

type fixture struct {
	repository *fake.Schedules
	publisher  *todofake.Publisher
	source     fake.Settings
	projects   fake.Projects
	now        time.Time
}

func newFixture() *fixture {
	return &fixture{
		repository: fake.NewSchedules(), publisher: &todofake.Publisher{}, source: fake.Settings{Value: settings},
		projects: fake.Projects{Enabled: map[string]int64{"alpha": 7}, Disabled: []int64{9}}, now: utc("2026-08-01 00:00"),
	}
}

func (f *fixture) clock() time.Time { return f.now }

func (f *fixture) create() *command.CreateSchedule {
	return command.NewCreateSchedule(f.repository, f.source, f.projects, f.publisher, f.clock)
}

func (f *fixture) seed(t *testing.T) int64 {
	t.Helper()
	input := schedule.NewInput{Title: "晨會", Kind: "static", Prompt: "喝水", Cron: "0 9 * * *", IsRecurring: true, Sphere: "personal", ChatID: "1001"}
	id, err := f.create().Handle(t.Context(), input)
	if err != nil {
		t.Fatal(err)
	}
	f.publisher = &todofake.Publisher{}
	return id
}

// Feature: 建立排程
//
//	Scenario: 驗證通過才寫入並發布 schedules；聊天必須在允許清單內；設定未就緒回對應錯誤（go-schedules: Shared schedule creation validation）
//	  Given 允許的聊天 1001、可用的 agent、固定的現在時間
//	  When 建立合法排程、在允許清單外的聊天、壞的規則、設定未完成、設定無效
//	  Then 合法的得到 id 並發布一次；清單外回「chat_id 不在允許清單內」；壞規則回「錯誤：…」；設定錯誤原樣回傳；失敗時沒有寫入也沒有發布
func Test_CreateSchedule_Handle(t *testing.T) {
	f := newFixture()
	valid := schedule.NewInput{Title: "晨會", Kind: "static", Prompt: "喝水", Cron: "0 9 * * *", IsRecurring: true, Sphere: "personal", ChatID: "1001"}
	outside := valid
	outside.ChatID = "999999"
	bad := valid
	bad.Cron = "61 9 * * *"

	id, err := f.create().Handle(t.Context(), valid)
	published := len(f.publisher.Topics())
	_, outsideErr := f.create().Handle(t.Context(), outside)
	_, badErr := f.create().Handle(t.Context(), bad)
	stored, _ := f.repository.List(t.Context())

	if err != nil || id != 1 || published != 1 || f.publisher.Topics()[0] != event.TopicSchedules {
		t.Fatalf("create: id %d err %v published %v", id, err, f.publisher.Topics())
	}
	if outsideErr == nil || outsideErr.Error() != "chat_id 不在允許清單內" {
		t.Fatalf("outside %v", outsideErr)
	}
	if badErr == nil || !strings.HasPrefix(badErr.Error(), "錯誤：cron 規格看不懂：") || len(stored) != 1 {
		t.Fatalf("bad %v, stored %d", badErr, len(stored))
	}
	f.source = fake.Settings{Err: scheduling.ErrSetupIncomplete}
	_, setupErr := f.create().Handle(t.Context(), valid)
	f.source = fake.Settings{Err: &scheduling.InvalidSettingsError{Reason: "壞掉"}}
	_, invalidErr := f.create().Handle(t.Context(), valid)
	if !errors.Is(setupErr, scheduling.ErrSetupIncomplete) || invalidErr == nil || invalidErr.Error() != "設定無效：壞掉" {
		t.Fatalf("setup %v, invalid %v", setupErr, invalidErr)
	}
}

// Feature: 編輯排程（大腦工具）
//
//	Scenario: 只改帶值的欄位，規則重算下一次，kind 切換時清掉不相干欄位，錯誤文字比照 Rust 版（go-schedules: Schedule summaries include the prompt content）
//	  Given 一筆 static 排程、一筆已結束的排程
//	  When 改 prompt、改規則、改成 agent（缺 agent_type、未知 agent、未知專案、合法）、static 帶 agent 欄位、清掉 thread、改已結束與不存在的排程、什麼都不帶
//	  Then 各自回對應的結果或錯誤；合法的修改被存下並發布，失敗的不寫入
func Test_EditSchedule_Handle_Table(t *testing.T) {
	tests := []struct {
		name    string
		input   command.EditInput
		wantErr string
		check   func(*testing.T, schedule.Schedule)
	}{
		{name: "prompt", input: command.EditInput{Prompt: text(" 改成別的提醒 ")}, check: func(t *testing.T, row schedule.Schedule) {
			if row.Prompt != "改成別的提醒" || row.Title != "晨會" {
				t.Fatalf("row = %+v", row)
			}
		}},
		{name: "rule", input: command.EditInput{Cron: text("30 10 * * 1")}, check: func(t *testing.T, row schedule.Schedule) {
			if row.Cron != "30 10 * * 1" || !row.NextRun.Equal(utc("2026-08-03 02:30")) {
				t.Fatalf("row = %+v", row)
			}
		}},
		{name: "once becomes recurring only with the flag", input: command.EditInput{IsRecurring: ptr(false)}, wantErr: "錯誤：once 的時間要像"},
		{name: "to agent", input: command.EditInput{Kind: text("agent"), AgentType: text("fake"), AgentModel: text("opus"), Project: text("alpha")}, check: func(t *testing.T, row schedule.Schedule) {
			if row.Kind != "agent" || *row.AgentType != "fake" || *row.AgentModel != "opus" || *row.ProjectID != 7 {
				t.Fatalf("row = %+v", row)
			}
		}},
		{name: "to agent without a type", input: command.EditInput{Kind: text("agent")}, wantErr: "錯誤：kind=agent 時必須指定 agent_type。"},
		{name: "to an unknown agent", input: command.EditInput{Kind: text("agent"), AgentType: text("nope")}, wantErr: `錯誤：沒有 "nope" 這個 agent。可用的是：["a2", "fake"]`},
		{name: "to an unknown project", input: command.EditInput{Kind: text("agent"), AgentType: text("fake"), Project: text("ghost")}, wantErr: `錯誤：沒有註冊過的專案叫 "ghost"。有的是：["alpha"]`},
		{name: "static with an agent field", input: command.EditInput{AgentType: text("fake")}, wantErr: "錯誤：kind=static 時不能設定 agent_type、agent_model 或 project。"},
		{name: "blank title", input: command.EditInput{Title: text(" ")}, wantErr: "錯誤：title 不能是空的。"},
		{name: "blank prompt", input: command.EditInput{Prompt: text("")}, wantErr: "錯誤：prompt 不能是空的。"},
		{name: "bad sphere", input: command.EditInput{Sphere: text("family")}, wantErr: `錯誤：sphere 只能是 ["personal", "work"]。`},
		{name: "blank chat", input: command.EditInput{ChatID: text(" ")}, wantErr: "錯誤：chat_id 不能是空的。"},
		{name: "bad kind", input: command.EditInput{Kind: text("weird")}, wantErr: `錯誤：kind 只能是 ["static", "agent"]。`},
		{name: "nothing to change", input: command.EditInput{}, wantErr: "沒有帶任何要改的欄位"},
		{name: "thread", input: command.EditInput{ThreadID: text("1348")}, check: func(t *testing.T, row schedule.Schedule) {
			if row.ThreadID == nil || *row.ThreadID != 1348 {
				t.Fatalf("row = %+v", row)
			}
		}},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			f := newFixture()
			id := f.seed(t)
			if testCase.name == "once becomes recurring only with the flag" {
				once := "2026-08-05 09:00"
				_, _ = f.repository.Update(t.Context(), id, schedule.Update{Cron: &once, IsRecurring: ptr(false)})
				testCase.input.IsRecurring = ptr(true)
				testCase.input.Cron = text("明天")
				testCase.input.IsRecurring = ptr(false)
			}
			testCase.input.ID = id

			row, err := command.NewEditSchedule(f.repository, f.source, f.projects, f.publisher, f.clock).Handle(t.Context(), testCase.input)

			if testCase.wantErr != "" {
				if err == nil || !strings.HasPrefix(err.Error(), testCase.wantErr) || len(f.publisher.Topics()) != 0 {
					t.Fatalf("err = %v (published %v), want %q", err, f.publisher.Topics(), testCase.wantErr)
				}
				return
			}
			if err != nil || len(f.publisher.Topics()) != 1 {
				t.Fatalf("err %v, published %v", err, f.publisher.Topics())
			}
			testCase.check(t, row)
		})
	}
}

func ptr[T any](value T) *T { return &value }

// Feature: 編輯排程（大腦工具）
//
//	Scenario: 改成 static 時清掉 agent、model 與專案；已結束與不存在的排程各回對應錯誤（go-schedules: Schedule lifecycle status transitions）
//	  Given 一筆綁專案的 agent 排程與一筆已取消的排程
//	  When 改 kind 為 static、改已取消的排程、改不存在的 id
//	  Then agent、model、專案都被清掉；已取消的回 FinishedError 帶狀態 done；不存在的回 NotFoundError
func Test_EditSchedule_StaticClearsAgentFields_AndRejectsFinishedAndMissing(t *testing.T) {
	f := newFixture()
	id := f.seed(t)
	edit := command.NewEditSchedule(f.repository, f.source, f.projects, f.publisher, f.clock)
	_, err := edit.Handle(t.Context(), command.EditInput{ID: id, Kind: text("agent"), AgentType: text("fake"), AgentModel: text("opus"), Project: text("alpha")})
	row, staticErr := edit.Handle(t.Context(), command.EditInput{ID: id, Kind: text("static")})
	doneID := f.seed(t)
	_, _ = command.NewCancelSchedule(f.repository, f.publisher).Handle(t.Context(), doneID)

	_, finished := edit.Handle(t.Context(), command.EditInput{ID: doneID, Prompt: text("x")})
	_, missing := edit.Handle(t.Context(), command.EditInput{ID: 999, Prompt: text("x")})

	var finishedErr *schedule.FinishedError
	var missingErr *schedule.NotFoundError
	if err != nil || staticErr != nil || row.Kind != "static" || row.AgentType != nil || row.AgentModel != nil || row.ProjectID != nil {
		t.Fatalf("err %v %v, row %+v", err, staticErr, row)
	}
	if !errors.As(finished, &finishedErr) || finishedErr.Status != "done" || !errors.As(missing, &missingErr) || missingErr.ID != 999 {
		t.Fatalf("finished %v, missing %v", finished, missing)
	}
}

// Feature: 編輯排程（主控台）
//
//	Scenario: 主控台以整份欄位取代，agent 區塊決定 kind，文字比照 Rust 版（go-schedules: Schedule data and tool parity）
//	  Given 一筆 static 排程，agent 與專案存在
//	  When 取代成 agent 排程、取代回 static、缺 cron 或 is_recurring 其一、空白標題、未知 agent、未知專案、已結束與不存在的排程
//	  Then 合法的存下並發布；其餘回沒有「錯誤：」前綴的 400 文字，或 NotFound／Finished
func Test_ReplaceSchedule_Handle(t *testing.T) {
	f := newFixture()
	id := f.seed(t)
	replace := command.NewReplaceSchedule(f.repository, f.source, f.projects, f.publisher, f.clock)
	base := command.ReplaceInput{ID: id, Title: " 新標題 ", Prompt: " 新內容 ", Sphere: "work", ChatID: "1001", ThreadID: text("1348")}
	withAgent := base
	withAgent.Agent = &command.ReplaceAgent{AgentType: "fake", AgentModel: text(" opus "), ProjectID: ptr(int64(7))}
	withAgent.Cron, withAgent.IsRecurring = text("30 10 * * 1"), ptr(true)

	agentErr := replace.Handle(t.Context(), withAgent)
	asAgent, _ := f.repository.Get(t.Context(), id)
	staticErr := replace.Handle(t.Context(), base)
	asStatic, _ := f.repository.Get(t.Context(), id)
	published := len(f.publisher.Topics())

	tests := []struct {
		name    string
		mutate  func(*command.ReplaceInput)
		wantErr string
	}{
		{name: "only a cron", mutate: func(input *command.ReplaceInput) { input.Cron = text("0 9 * * *") }, wantErr: "請同時提供 cron 與 is_recurring"},
		{name: "blank title", mutate: func(input *command.ReplaceInput) { input.Title = " " }, wantErr: "標題不可為空"},
		{name: "blank prompt", mutate: func(input *command.ReplaceInput) { input.Prompt = "" }, wantErr: "prompt 不可為空"},
		{name: "bad sphere", mutate: func(input *command.ReplaceInput) { input.Sphere = "family" }, wantErr: `sphere 只能是 ["personal", "work"]`},
		{name: "blank chat", mutate: func(input *command.ReplaceInput) { input.ChatID = "" }, wantErr: "chat_id 不可為空"},
		{name: "blank agent type", mutate: func(input *command.ReplaceInput) { input.Agent = &command.ReplaceAgent{AgentType: " "} }, wantErr: "agent_type 不可為空"},
		{name: "unknown agent", mutate: func(input *command.ReplaceInput) { input.Agent = &command.ReplaceAgent{AgentType: "nope"} }, wantErr: `沒有 "nope" 這個 agent`},
		{name: "unknown project", mutate: func(input *command.ReplaceInput) {
			input.Agent = &command.ReplaceAgent{AgentType: "fake", ProjectID: ptr(int64(99))}
		}, wantErr: "找不到專案"},
		{name: "bad rule", mutate: func(input *command.ReplaceInput) { input.Cron, input.IsRecurring = text("61 9 * * *"), ptr(true) }, wantErr: "錯誤：cron 規格看不懂："},
	}
	for _, testCase := range tests {
		input := base
		testCase.mutate(&input)
		err := replace.Handle(t.Context(), input)
		if err == nil || !strings.HasPrefix(err.Error(), testCase.wantErr) {
			t.Errorf("%s: err = %v, want %q", testCase.name, err, testCase.wantErr)
		}
	}
	disabledProject := withAgent
	disabledProject.Agent = &command.ReplaceAgent{AgentType: "off", ProjectID: ptr(int64(9))}
	disabledErr := replace.Handle(t.Context(), disabledProject)
	doneID := f.seed(t)
	_, _ = command.NewCancelSchedule(f.repository, f.publisher).Handle(t.Context(), doneID)
	finished := base
	finished.ID = doneID
	missing := base
	missing.ID = 999

	var finishedErr *schedule.FinishedError
	var missingErr *schedule.NotFoundError
	if agentErr != nil || asAgent.Kind != "agent" || asAgent.Title != "新標題" || asAgent.Prompt != "新內容" || asAgent.Sphere != "work" || *asAgent.ThreadID != 1348 ||
		*asAgent.AgentType != "fake" || *asAgent.AgentModel != "opus" || *asAgent.ProjectID != 7 || asAgent.Cron != "30 10 * * 1" || !asAgent.NextRun.Equal(utc("2026-08-03 02:30")) {
		t.Fatalf("agent replace: %v %+v", agentErr, asAgent)
	}
	if staticErr != nil || asStatic.Kind != "static" || asStatic.AgentType != nil || asStatic.AgentModel != nil || asStatic.ProjectID != nil || published != 2 {
		t.Fatalf("static replace: %v %+v published %d", staticErr, asStatic, published)
	}
	if disabledErr != nil {
		t.Fatalf("a configured but disabled agent with a disabled project was refused: %v", disabledErr)
	}
	if !errors.As(replace.Handle(t.Context(), finished), &finishedErr) || !errors.As(replace.Handle(t.Context(), missing), &missingErr) {
		t.Fatal("finished and missing schedules were not reported")
	}
}

// Feature: 暫停排程
//
//	Scenario: 暫停保留下次執行，重複暫停、已結束與不存在各有結果，讀寫之間被改掉時以當下狀態回報（go-schedules: Schedule pause and resume）
//	  Given 一筆進行中的排程
//	  When 暫停兩次、暫停已取消的、暫停不存在的；另一筆在讀與寫之間被取消
//	  Then Paused、AlreadyPaused、PauseOfFinished、PauseOfMissing；只有第一次發布；被取消的那筆回 PauseOfFinished
func Test_PauseSchedule_Handle(t *testing.T) {
	f := newFixture()
	id := f.seed(t)
	pause := command.NewPauseSchedule(f.repository, f.publisher, f.clock)

	first, _ := pause.Handle(t.Context(), id)
	again, _ := pause.Handle(t.Context(), id)
	row, _ := f.repository.Get(t.Context(), id)
	doneID := f.seed(t)
	_, _ = command.NewCancelSchedule(f.repository, f.publisher).Handle(t.Context(), doneID)
	done, _ := pause.Handle(t.Context(), doneID)
	missing, _ := pause.Handle(t.Context(), 999)
	racing := f.seed(t)
	f.repository.Hook = func(int64) {
		f.repository.Hook = nil
		_, _ = f.repository.Cancel(t.Context(), racing)
	}
	raced, raceErr := pause.Handle(t.Context(), racing)

	if first != schedule.Paused || again != schedule.AlreadyPaused || row.PausedAt == nil || !row.NextRun.Equal(utc("2026-08-01 01:00")) {
		t.Fatalf("pause: %v %v %+v", first, again, row)
	}
	if done != schedule.PauseOfFinished || missing != schedule.PauseOfMissing || raceErr != nil || raced != schedule.PauseOfFinished {
		t.Fatalf("done %v, missing %v, raced %v (%v)", done, missing, raced, raceErr)
	}
}

// Feature: 恢復排程
//
//	Scenario: 恢復從現在往後重算下一次、不補跑暫停期間的時間；一次性過期、已結束、沒暫停、不存在各有結果（go-schedules: Schedule pause and resume）
//	  Given 暫停中的每日 09:00 排程，現在是 2026-08-05 00:00 UTC
//	  When 恢復、再恢復、恢復過期的一次性排程、恢復已取消的與不存在的
//	  Then Resumed 帶新的下次執行（2026-08-05 01:00 UTC）；沒暫停的回 NotPaused 帶原有下次；過期回 ResumeExpired；其餘 ResumeOfFinished、ResumeOfMissing；過期的仍保持暫停
func Test_ResumeSchedule_Handle(t *testing.T) {
	f := newFixture()
	id := f.seed(t)
	pause := command.NewPauseSchedule(f.repository, f.publisher, f.clock)
	resume := command.NewResumeSchedule(f.repository, f.publisher, f.clock)
	_, _ = pause.Handle(t.Context(), id)
	f.now = utc("2026-08-05 00:00")

	resumed, err := resume.Handle(t.Context(), id)
	notPaused, _ := resume.Handle(t.Context(), id)
	onceID := f.seed(t)
	once := "2026-08-02 09:00"
	_, _ = f.repository.Update(t.Context(), onceID, schedule.Update{Cron: &once, IsRecurring: ptr(false), NextRun: ptr(utc("2026-08-02 01:00"))})
	_, _ = pause.Handle(t.Context(), onceID)
	expired, _ := resume.Handle(t.Context(), onceID)
	stillPaused, _ := f.repository.Get(t.Context(), onceID)
	doneID := f.seed(t)
	_, _ = command.NewCancelSchedule(f.repository, f.publisher).Handle(t.Context(), doneID)
	done, _ := resume.Handle(t.Context(), doneID)
	missing, _ := resume.Handle(t.Context(), 999)

	if err != nil || resumed.Kind != schedule.Resumed || !resumed.Next.Equal(utc("2026-08-05 01:00")) {
		t.Fatalf("resumed %+v %v", resumed, err)
	}
	if notPaused.Kind != schedule.NotPaused || notPaused.Next == nil || !notPaused.Next.Equal(utc("2026-08-05 01:00")) {
		t.Fatalf("not paused %+v", notPaused)
	}
	if expired.Kind != schedule.ResumeExpired || stillPaused.PausedAt == nil || done.Kind != schedule.ResumeOfFinished || missing.Kind != schedule.ResumeOfMissing {
		t.Fatalf("expired %+v paused %v, done %+v, missing %+v", expired, stillPaused.PausedAt, done, missing)
	}
}

// Feature: 取消與刪除排程
//
//	Scenario: 取消把進行中的排程標成 done，刪除不分狀態移除；各自只在真的改到時發布（go-schedules: Schedule deletion and status filters）
//	  Given 一筆進行中的排程
//	  When 取消兩次、刪除兩次
//	  Then 取消第一次 true、第二次 false；刪除第一次 true、第二次 false；各發布一次
func Test_CancelAndDeleteSchedule_Handle(t *testing.T) {
	f := newFixture()
	id := f.seed(t)
	cancel, remove := command.NewCancelSchedule(f.repository, f.publisher), command.NewDeleteSchedule(f.repository, f.publisher)

	first, _ := cancel.Handle(t.Context(), id)
	second, _ := cancel.Handle(t.Context(), id)
	deleted, _ := remove.Handle(t.Context(), id)
	deletedAgain, _ := remove.Handle(t.Context(), id)

	if !first || second || !deleted || deletedAgain || len(f.publisher.Topics()) != 2 {
		t.Fatalf("cancel %v %v, delete %v %v, published %v", first, second, deleted, deletedAgain, f.publisher.Topics())
	}
}

// Feature: 認領到期排程
//
//	Scenario: 兩個排程器同時認領同一筆到期排程，只有一個成功，且只發布一次（go-schedules: A due schedule is claimed once）
//	  Given 一筆下次執行為 2026-08-01 01:00 UTC 的每日排程
//	  When 10 個 goroutine 同時認領
//	  Then 恰好一個回 true，排程被推進到隔天，只發布一次 schedules
func Test_ClaimSchedule_ConcurrentCallersGrantOne(t *testing.T) {
	f := newFixture()
	id := f.seed(t)
	claim := command.NewClaimSchedule(f.repository, f.publisher)
	const callers = 10
	granted := make([]bool, callers)
	var group sync.WaitGroup
	for caller := range callers {
		group.Add(1)
		go func() {
			defer group.Done()
			granted[caller], _ = claim.Handle(t.Context(), id, utc("2026-08-01 01:00"), schedule.Advance{NextRun: utc("2026-08-02 01:00")})
		}()
	}
	group.Wait()

	wins := 0
	for _, won := range granted {
		if won {
			wins++
		}
	}
	row, _ := f.repository.Get(t.Context(), id)
	if wins != 1 || !row.NextRun.Equal(utc("2026-08-02 01:00")) || len(f.publisher.Topics()) != 1 {
		t.Fatalf("wins %d, next %v, published %v", wins, row.NextRun, f.publisher.Topics())
	}
}

// Feature: 記錄排程執行結果
//
//	Scenario: 寫入結果與失敗原因並發布 schedules（go-schedules: Schedule run outcome is recorded）
//	  Given 一筆排程
//	  When 記錄 failed 與原因
//	  Then 排程帶 failed、原因與時間；發布一次
func Test_RecordScheduleRun_Handle(t *testing.T) {
	f := newFixture()
	id := f.seed(t)

	err := command.NewRecordScheduleRun(f.repository, f.publisher).Handle(t.Context(), id, utc("2026-08-01 02:00"), "failed", text("boom"))

	row, _ := f.repository.Get(t.Context(), id)
	if err != nil || *row.LastResult != "failed" || *row.LastError != "boom" || !row.LastRunAt.Equal(utc("2026-08-01 02:00")) || len(f.publisher.Topics()) != 1 {
		t.Fatalf("err %v, row %+v, published %v", err, row, f.publisher.Topics())
	}
}

// Feature: model 的輸入檢查
//
//	Scenario: 新增、編輯與整份取代排程時，agent_model 藏指令就拒絕，不寫入（go-agent-backends: Agent model and effort values are validated on input）
//	  Given 一筆 static 排程
//	  When 三個入口各帶 agent_model x&calc
//	  Then 都回 RuleError 並提到 agent_model；沒有新排程，原排程不變
//
// spectra-scenario: go-agent-backends / Brain schedules with an injected model
func Test_Schedules_RefuseAnUnsafeAgentModel(t *testing.T) {
	f := newFixture()
	id := f.seed(t)
	before, _ := f.repository.Get(t.Context(), id)

	_, createErr := f.create().Handle(t.Context(), schedule.NewInput{Title: "t", Kind: "agent", Prompt: "p", Cron: "0 9 * * *", IsRecurring: true, Sphere: "work", ChatID: "1001", AgentType: text("fake"), AgentModel: text("x&calc")})
	_, editErr := command.NewEditSchedule(f.repository, f.source, f.projects, f.publisher, f.clock).Handle(t.Context(), command.EditInput{ID: id, Kind: text("agent"), AgentType: text("fake"), AgentModel: text("x&calc")})
	replaceErr := command.NewReplaceSchedule(f.repository, f.source, f.projects, f.publisher, f.clock).Handle(t.Context(), command.ReplaceInput{
		ID: id, Title: "t", Prompt: "p", Sphere: "work", ChatID: "1001", Agent: &command.ReplaceAgent{AgentType: "fake", AgentModel: text("x&calc")}})

	for name, err := range map[string]error{"create": createErr, "edit": editErr, "replace": replaceErr} {
		var rule *schedule.RuleError
		if !errors.As(err, &rule) || !strings.Contains(rule.Message, "agent_model") {
			t.Errorf("%s: err = %v", name, err)
		}
	}
	after, _ := f.repository.Get(t.Context(), id)
	next, _ := f.repository.Get(t.Context(), id+1)
	if after.Kind != before.Kind || after.AgentModel != nil || next != nil {
		t.Fatalf("after %+v, another schedule %+v", after, next)
	}
}
