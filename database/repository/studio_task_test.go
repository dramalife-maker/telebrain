package repository

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"telebrain/domain/studio"
)

// mustTask stores a queued task of the studio under the PM.
func (repository *StudioRepository) mustTask(ctx context.Context, t *testing.T, studioID, pmID int64, text string) studio.Task {
	t.Helper()
	created, err := repository.CreateTask(ctx, studio.NewTask{StudioID: studioID, TaskText: text, Model: "sonnet"}, pmID, studioNow)
	if err != nil {
		t.Fatalf("create task %q: %v", text, err)
	}
	return created
}

// mustStart starts the next queued task of the studio with the default limits and fails when nothing starts.
func (repository *StudioRepository) mustStart(ctx context.Context, t *testing.T, studioID int64) studio.Started {
	t.Helper()
	started, ok, err := repository.StartNext(ctx, studioID, studio.DefaultLimits, studioNow)
	if err != nil || !ok {
		t.Fatalf("start the next task of studio %d: %v %v", studioID, ok, err)
	}
	return started
}

// mustRunningTask is a studio with a PM and one started task.
func (repository *StudioRepository) mustRunningTask(ctx context.Context, t *testing.T, name, text string) (studio.Session, studio.Started) {
	t.Helper()
	row := repository.mustStudio(ctx, t, name)
	opened := repository.mustOpen(ctx, t, pm(row.ID))
	repository.mustTask(ctx, t, row.ID, opened.ID, text)
	return opened, repository.mustStart(ctx, t, row.ID)
}

func sub(started studio.Started) studio.NewSession {
	return studio.NewSession{StudioID: started.Task.StudioID, Role: studio.RoleWorker, ParentID: &started.Worker.ID, TaskID: &started.Task.ID, TaskText: "找重複項目"}
}

func btoi(value bool) int {
	if value {
		return 1
	}
	return 0
}

// Feature: 工作室 PM
//
//	Scenario: 每個工作室只有一個執行中的 PM，同時開兩次只成功一次；PM 結束後可以再開；子 worker 要有同一件任務執行中的 worker
//	  Given 工作室 W-1 與 W-2
//	  When 對 W-1 開 PM 兩次；對 W-2 同時開兩個 PM；W-1 的 PM 結束後再開；開子 worker 給執行中的 worker、別的任務的 worker、已結束的 worker
//	  Then 第二次 ErrPMRunning；同時的恰好一個成功；結束後再開成功；子 worker 只在上層 worker 執行中且同一件任務時成功，其餘 ErrParentEnded
//
// spectra-scenario: studios / Worker opens a sub-worker
func Test_StudioRepository_OpenSession_OnePMAndSubWorkers(t *testing.T) {
	ctx, repository := newStudioRepository(t)
	first, second := repository.mustStudio(ctx, t, "一"), repository.mustStudio(ctx, t, "二")

	opened := repository.mustOpen(ctx, t, pm(first.ID))
	_, again := repository.OpenSession(ctx, pm(first.ID), studioNow)
	if opened.Role != studio.RolePM || opened.TaskID != nil || opened.ParentID != nil || opened.Model != "opus" || !opened.Running() || !errors.Is(again, studio.ErrPMRunning) {
		t.Fatalf("opened %+v, again %v", opened, again)
	}

	results := make(chan error, 2)
	var start sync.WaitGroup
	start.Add(1)
	for range 2 {
		go func() {
			start.Wait()
			_, err := repository.OpenSession(ctx, pm(second.ID), studioNow)
			results <- err
		}()
	}
	start.Done()
	one, two := <-results, <-results
	if btoi(one == nil)+btoi(two == nil) != 1 || (one != nil && !errors.Is(one, studio.ErrPMRunning)) || (two != nil && !errors.Is(two, studio.ErrPMRunning)) {
		t.Fatalf("simultaneous PMs: %v, %v", one, two)
	}
	if _, err := repository.SetStatus(ctx, opened.ID, studio.SessionDone, studioNow); err != nil {
		t.Fatal(err)
	}
	renewed := repository.mustOpen(ctx, t, pm(first.ID))
	if _, err := repository.OpenSession(ctx, pm(99), studioNow); !errors.Is(err, studio.ErrNotFound) {
		t.Errorf("a PM of no studio: %v", err)
	}

	repository.mustTask(ctx, t, first.ID, renewed.ID, "整理 TODO")
	repository.mustTask(ctx, t, first.ID, renewed.ID, "整理 CHANGELOG")
	started, other := repository.mustStart(ctx, t, first.ID), repository.mustStart(ctx, t, first.ID)
	child, err := repository.OpenSession(ctx, sub(started), studioNow)
	if err != nil || child.ParentID == nil || *child.ParentID != started.Worker.ID || child.TaskID == nil || *child.TaskID != started.Task.ID || child.Role != studio.RoleWorker {
		t.Fatalf("sub-worker %+v, %v", child, err)
	}
	if *started.Worker.ParentID != renewed.ID {
		t.Errorf("the worker's parent is %d, want the newest PM %d", *started.Worker.ParentID, renewed.ID)
	}
	crossed := sub(started)
	crossed.TaskID = &other.Task.ID
	if _, err := repository.OpenSession(ctx, crossed, studioNow); !errors.Is(err, studio.ErrParentEnded) {
		t.Errorf("a sub-worker of another task's worker: %v", err)
	}
	underPM := sub(started)
	underPM.ParentID = &renewed.ID
	if _, err := repository.OpenSession(ctx, underPM, studioNow); !errors.Is(err, studio.ErrParentEnded) {
		t.Errorf("a sub-worker under the PM: %v", err)
	}
	if _, err := repository.SetStatus(ctx, started.Worker.ID, studio.SessionDone, studioNow); err != nil {
		t.Fatal(err)
	}
	if _, err := repository.OpenSession(ctx, sub(started), studioNow); !errors.Is(err, studio.ErrParentEnded) {
		t.Errorf("a sub-worker of an ended worker: %v", err)
	}
	sessions, err := repository.TaskSessions(ctx, started.Task.ID)
	if err != nil || len(sessions) != 2 || sessions[0].ID != started.Worker.ID || sessions[1].ID != child.ID {
		t.Errorf("task sessions %+v, %v", sessions, err)
	}
}

// Feature: 任務上限
//
//	Scenario: 每個工作室最多 2 件任務佔名額，第三件排隊；名額空出來時最舊的排隊任務先開；等擁有者回答仍佔名額；worker 結束等回報的任務不佔；別的工作室不受影響
//	  Given W-1 有 PM 與四件任務 A、B、C、D
//	  When 開始下一件四次；A 的 worker 結束；再開始；B 問擁有者問題；再開始；W-2 開一件任務
//	  Then A、B 開始，C、D 排隊；A 的 worker 結束後 C 開始而 D 還在排隊；B 在等回答時 D 不開始；W-2 的任務立刻開始
//
// spectra-scenario: studios / Third task is queued
// spectra-scenario: studios / Two queued tasks start in order
// spectra-scenario: studios / Sessions in other studios are not limited
func Test_StudioRepository_StartNext_QueuesBeyondTwoTasks(t *testing.T) {
	ctx, repository := newStudioRepository(t)
	row := repository.mustStudio(ctx, t, "一")
	opened := repository.mustOpen(ctx, t, pm(row.ID))
	var tasks []studio.Task
	for _, text := range []string{"A", "B", "C", "D"} {
		tasks = append(tasks, repository.mustTask(ctx, t, row.ID, opened.ID, text))
	}
	if tasks[0].Status != studio.TaskQueued || tasks[0].Title != "A" || tasks[0].Model != "sonnet" {
		t.Fatalf("created %+v", tasks[0])
	}
	if events, _ := repository.TaskEvents(ctx, tasks[0].ID); len(events) != 1 || events[0].Kind != studio.EventAssigned || events[0].SessionID != opened.ID {
		t.Fatalf("the assigned event %+v", events)
	}

	a, b := repository.mustStart(ctx, t, row.ID), repository.mustStart(ctx, t, row.ID)
	_, full, err := repository.StartNext(ctx, row.ID, studio.DefaultLimits, studioNow)
	if err != nil || full || a.Task.ID != tasks[0].ID || b.Task.ID != tasks[1].ID || a.Task.Status != studio.TaskRunning || a.Task.StartedAt == nil ||
		a.Worker.TaskID == nil || *a.Worker.TaskID != a.Task.ID || a.Worker.Model != "sonnet" || a.Worker.TaskText != "A" {
		t.Fatalf("a %+v, b %+v, third %v %v", a, b, full, err)
	}

	if _, err := repository.SetStatus(ctx, a.Worker.ID, studio.SessionDone, studioNow); err != nil {
		t.Fatal(err)
	}
	c := repository.mustStart(ctx, t, row.ID)
	if c.Task.ID != tasks[2].ID {
		t.Fatalf("started %+v after A's worker ended, want C", c.Task)
	}
	if left, _ := repository.Task(ctx, tasks[3].ID); left.Status != studio.TaskQueued {
		t.Fatalf("D is %s", left.Status)
	}

	if _, err := repository.Ask(ctx, b.Task.ID, b.Worker.ID, "要合併嗎", []studio.Option{{Label: "合併"}, {Label: "保留"}}, studioNow); err != nil {
		t.Fatal(err)
	}
	if _, waiting, err := repository.StartNext(ctx, row.ID, studio.DefaultLimits, studioNow); err != nil || waiting {
		t.Fatalf("a task started while B waits for the owner: %v %v", waiting, err)
	}

	other := repository.mustStudio(ctx, t, "二")
	otherPM := repository.mustOpen(ctx, t, pm(other.ID))
	repository.mustTask(ctx, t, other.ID, otherPM.ID, "E")
	if started := repository.mustStart(ctx, t, other.ID); started.Task.Title != "E" {
		t.Errorf("the task of another studio: %+v", started.Task)
	}
	studios, err := repository.QueuedStudios(ctx)
	if err != nil || !slices.Equal(studios, []int64{row.ID}) {
		t.Errorf("queued studios %v, %v", studios, err)
	}
	if _, _, err := repository.StartNext(ctx, repository.mustStudio(ctx, t, "三").ID, studio.DefaultLimits, studioNow); err != nil {
		t.Errorf("a studio with nothing queued: %v", err)
	}
}

// Feature: 擁有者回答
//
//	Scenario: 問題讓任務等擁有者回答；已有問題時再問被拒；回答清掉問題、記下選項與等待時間；沒有問題時回答被拒；不存在的選項被拒
//	  Given 一件執行中的任務
//	  When worker 問一題、再問一題、用不存在的選項回答、等 20 分鐘後選第二個、再回答一次
//	  Then 任務是 needs_you 帶問題與選項；第二題 ErrQuestionPending；不存在的選項 ErrChoice；回答後任務 running、答案 1、等了 1200 秒；再回答 ErrNoQuestion
//
// spectra-scenario: studios / Answer without a question
func Test_StudioRepository_AskAndAnswer(t *testing.T) {
	ctx, repository := newStudioRepository(t)
	_, started := repository.mustRunningTask(ctx, t, "一", "整理 TODO")
	options := []studio.Option{{Label: " 合併重複的 ", Desc: "留最新的"}, {Label: "全部保留"}}

	asked, err := repository.Ask(ctx, started.Task.ID, started.Worker.ID, " 3 項重複要合併還是保留 ", options, studioNow)
	_, pending := repository.Ask(ctx, started.Task.ID, started.Worker.ID, "又一題", options, studioNow)
	_, badChoice := repository.Answer(ctx, studio.AnswerDraft{TaskID: started.Task.ID, Choice: new(int(5)), Summary: "x"}, studioNow)
	if err != nil || asked.Status != studio.TaskNeedsYou || asked.Question != "3 項重複要合併還是保留" || len(asked.Options) != 2 || asked.Options[0].Label != "合併重複的" ||
		asked.AskedAt == nil || !errors.Is(pending, studio.ErrQuestionPending) || !errors.Is(badChoice, studio.ErrChoice) {
		t.Fatalf("asked %+v %v, pending %v, bad choice %v", asked, err, pending, badChoice)
	}

	answered, err := repository.Answer(ctx, studio.AnswerDraft{TaskID: started.Task.ID, Choice: new(int(1)), Summary: "全部保留"}, studioNow.Add(20*time.Minute))
	_, again := repository.Answer(ctx, studio.AnswerDraft{TaskID: started.Task.ID, Choice: new(int(0)), Summary: "x"}, studioNow.Add(21*time.Minute))
	if err != nil || answered.Status != studio.TaskRunning || answered.Question != "" || answered.Options != nil || answered.AskedAt != nil || answered.Answer == nil || *answered.Answer != 1 ||
		answered.WaitedSeconds != 1200 || !errors.Is(again, studio.ErrNoQuestion) {
		t.Fatalf("answered %+v %v, again %v", answered, err, again)
	}
	if clock := answered.WorkerClock(studioNow.Add(50 * time.Minute)); clock != 30*time.Minute {
		t.Errorf("the worker clock is %v, want 30m", clock)
	}
	inWords, err := repository.Ask(ctx, started.Task.ID, started.Worker.ID, "第二題", options, studioNow.Add(30*time.Minute))
	if err != nil || inWords.Status != studio.TaskNeedsYou {
		t.Fatal(inWords, err)
	}
	if clock := inWords.WorkerClock(studioNow.Add(40 * time.Minute)); clock != 10*time.Minute {
		t.Errorf("the worker clock while waiting is %v, want 10m", clock)
	}
	if words, err := repository.Answer(ctx, studio.AnswerDraft{TaskID: started.Task.ID, Summary: "合併，但保留 inbox 那組"}, studioNow.Add(40*time.Minute)); err != nil || words.Answer == nil || *words.Answer != 1 || words.WaitedSeconds != 1800 {
		t.Errorf("an answer in words %+v, %v", words, err)
	}
	events, _ := repository.TaskEvents(ctx, started.Task.ID)
	var kinds []studio.EventKind
	for _, event := range events {
		kinds = append(kinds, event.Kind)
	}
	if !slices.Equal(kinds, []studio.EventKind{studio.EventAssigned, studio.EventStarted, studio.EventAsked, studio.EventAnswered, studio.EventAsked, studio.EventAnswered}) {
		t.Errorf("task events %v", kinds)
	}
	if _, err := repository.Ask(ctx, started.Task.ID, started.Worker.ID, "x", []studio.Option{{Label: "只有一個"}}, studioNow); !errors.Is(err, studio.ErrQuestion) {
		t.Errorf("one option: %v", err)
	}
}

// Feature: 步驟
//
//	Scenario: worker 換掉整份步驟並寫事件；超過 20 步或標記不對被拒且步驟不變；結束的任務不能改
//	  Given 一件執行中的任務
//	  When 設三步、設 21 步、設錯的標記、任務結束後再設
//	  Then 讀回三步與摘要「步驟 3 項，完成 1 項」；21 步與錯的標記回 ErrSteps；結束後回 ErrTaskNotOpen
//
// spectra-scenario: studios / Too many steps are refused
func Test_StudioRepository_SetSteps(t *testing.T) {
	ctx, repository := newStudioRepository(t)
	_, started := repository.mustRunningTask(ctx, t, "一", "整理 TODO")
	steps := []studio.Step{{Text: "讀 TODO", Mark: studio.StepDone}, {Text: " 分組 ", Mark: studio.StepDoing}, {Text: "寫回", Mark: studio.StepTodo}}

	set, err := repository.SetSteps(ctx, started.Task.ID, started.Worker.ID, steps, studioNow)
	var many []studio.Step
	for range 21 {
		many = append(many, studio.Step{Text: "一步", Mark: studio.StepTodo})
	}
	_, tooMany := repository.SetSteps(ctx, started.Task.ID, started.Worker.ID, many, studioNow)
	_, badMark := repository.SetSteps(ctx, started.Task.ID, started.Worker.ID, []studio.Step{{Text: "x", Mark: "maybe"}}, studioNow)
	kept, _ := repository.Task(ctx, started.Task.ID)
	if err != nil || len(set.Steps) != 3 || set.Steps[1].Text != "分組" || !errors.Is(tooMany, studio.ErrSteps) || !errors.Is(badMark, studio.ErrSteps) || len(kept.Steps) != 3 {
		t.Fatalf("set %+v %v, too many %v, bad mark %v, kept %+v", set, err, tooMany, badMark, kept)
	}
	events, _ := repository.TaskEvents(ctx, started.Task.ID)
	if last := events[len(events)-1]; last.Kind != studio.EventSteps || last.Summary != "步驟 3 項，完成 1 項" {
		t.Errorf("the steps event %+v", last)
	}
	if _, err := repository.EndTask(ctx, started.Task.ID, studio.TaskStopped, studio.Event{StudioID: started.Task.StudioID, Kind: studio.EventStopped, Summary: "擁有者停止", CreatedAt: studioNow}, studioNow); err != nil {
		t.Fatal(err)
	}
	if _, err := repository.SetSteps(ctx, started.Task.ID, started.Worker.ID, steps, studioNow); !errors.Is(err, studio.ErrTaskNotOpen) {
		t.Errorf("steps of an ended task: %v", err)
	}
}

// Feature: 回報
//
//	Scenario: 回報存成任務的事件、任務變 done 並記下結果；同一件任務只收一次；結束任務只會成功一次；要通知的回報等著送達
//	  Given 一件執行中的任務
//	  When PM 回報兩次；再結束任務；另一件任務結束兩次
//	  Then 第一次存下、任務 done、結果是那筆事件；第二次回 false；回報後結束回 false；另一件第一次 true 第二次 false；未送達的通知只有那筆回報
//
// spectra-scenario: studios / Report hands the task to the owner
func Test_StudioRepository_ReportTask(t *testing.T) {
	ctx, repository := newStudioRepository(t)
	opened, started := repository.mustRunningTask(ctx, t, "一", "設定頁說明盤點")
	report := `{"conclusion":"12 個欄位沒說明"}`
	event := studio.Event{StudioID: started.Task.StudioID, SessionID: opened.ID, Kind: studio.EventReport, Summary: "12 個欄位沒說明", ReportJSON: &report, Notify: true, CreatedAt: studioNow}

	stored, err := repository.ReportTask(ctx, started.Task.ID, event, studioNow)
	again, againErr := repository.ReportTask(ctx, started.Task.ID, event, studioNow)
	ended, endedErr := repository.EndTask(ctx, started.Task.ID, studio.TaskFailed, studio.Event{StudioID: started.Task.StudioID, Kind: studio.EventFailed, Summary: "沒有交回報", CreatedAt: studioNow}, studioNow)
	task, _ := repository.Task(ctx, started.Task.ID)
	if err != nil || !stored || againErr != nil || again || endedErr != nil || ended || task.Status != studio.TaskDone || task.ResultEventID == nil || task.EndedAt == nil {
		t.Fatalf("stored %v %v, again %v %v, ended %v %v, task %+v", stored, err, again, againErr, ended, endedErr, task)
	}
	pending, _ := repository.Undelivered(ctx)
	if len(pending) != 1 || pending[0].ID != *task.ResultEventID || pending[0].TaskID == nil || *pending[0].TaskID != task.ID {
		t.Fatalf("undelivered %+v", pending)
	}
	delivered, _ := repository.MarkDelivered(ctx, pending[0].ID, studioNow)
	deliveredAgain, _ := repository.MarkDelivered(ctx, pending[0].ID, studioNow)
	if after, _ := repository.Undelivered(ctx); !delivered || deliveredAgain || len(after) != 0 {
		t.Errorf("delivered %v %v, after %+v", delivered, deliveredAgain, after)
	}
	if session, _ := repository.Session(ctx, opened.ID); !session.Running() || !session.LastEventAt.Equal(studioNow) {
		t.Errorf("the PM after the report %+v", session)
	}
}

// Feature: 完成未看
//
//	Scenario: 交了回報的任務未讀，列出時帶工作室；標為已讀只改沒讀過的那一筆，再標一次不變也回 false；沒有回報的任務不算未讀
//	  Given 兩個工作室各一件交了回報的任務，一件還在跑的任務
//	  When 列出未讀，標第一件已讀，再標一次，標在跑的那件與不存在的任務
//	  Then 先是兩筆（各帶自己的工作室與任務）；標讀後只剩第二件，read_at 是第一次標的時間，再標回 false 且時間不變；在跑的與不存在的回 false
//
// spectra-scenario: studios / Finished task is marked in the list
// spectra-scenario: studios / Marking twice changes nothing
func Test_StudioRepository_UnreadReports(t *testing.T) {
	ctx, repository := newStudioRepository(t)
	var finished []studio.Started
	for _, name := range []string{"一", "二"} {
		opened, started := repository.mustRunningTask(ctx, t, name, "整理 TODO")
		report := `{"conclusion":"好了"}`
		if _, err := repository.ReportTask(ctx, started.Task.ID, studio.Event{StudioID: started.Task.StudioID, SessionID: opened.ID, Kind: studio.EventReport, Summary: "好了", ReportJSON: &report, Notify: true, CreatedAt: studioNow}, studioNow); err != nil {
			t.Fatal(err)
		}
		finished = append(finished, started)
	}
	_, running := repository.mustRunningTask(ctx, t, "三", "還在跑")

	unread, err := repository.Unread(ctx)
	first := studioNow.Add(time.Minute)
	changed, changedErr := repository.MarkRead(ctx, finished[0].Task.ID, first)
	again, againErr := repository.MarkRead(ctx, finished[0].Task.ID, first.Add(time.Hour))
	notDone, notDoneErr := repository.MarkRead(ctx, running.Task.ID, first)
	missing, missingErr := repository.MarkRead(ctx, 999, first)
	left, _ := repository.Unread(ctx)
	events, _ := repository.TaskEvents(ctx, finished[0].Task.ID)

	want := []studio.Unread{{StudioID: finished[0].Task.StudioID, TaskID: finished[0].Task.ID}, {StudioID: finished[1].Task.StudioID, TaskID: finished[1].Task.ID}}
	if err != nil || !slices.Equal(unread, want) {
		t.Fatalf("unread %+v %v, want %+v", unread, err, want)
	}
	if !changed || changedErr != nil || again || againErr != nil || notDone || notDoneErr != nil || missing || missingErr != nil {
		t.Errorf("marked %v %v, again %v %v, running %v %v, missing %v %v", changed, changedErr, again, againErr, notDone, notDoneErr, missing, missingErr)
	}
	var read *time.Time
	for _, event := range events {
		if event.Kind == studio.EventReport {
			read = event.ReadAt
		}
	}
	if len(left) != 1 || left[0] != want[1] || read == nil || !read.Equal(first) {
		t.Errorf("left %+v, read at %v", left, read)
	}
}

// Feature: 全部標為已讀
//
//	Scenario: 一次標掉一個工作室所有沒讀過的回報，不動別的工作室；沒有可標的時回 false，時間不變
//	  Given 工作室一有兩件、工作室二有一件交了回報的任務
//	  When 標工作室一，再標一次，標沒有未讀的工作室與不存在的編號
//	  Then 第一次回 true、工作室一沒有未讀、工作室二仍有一件；再標與其餘回 false；read_at 是第一次標的時間
//
// spectra-scenario: studios / All tasks of one studio are marked read
func Test_StudioRepository_MarkStudioRead(t *testing.T) {
	ctx, repository := newStudioRepository(t)
	var finished []studio.Started
	row := repository.mustStudio(ctx, t, "一")
	opened := repository.mustOpen(ctx, t, pm(row.ID))
	report := `{"conclusion":"好了"}`
	for _, text := range []string{"甲", "乙"} {
		repository.mustTask(ctx, t, row.ID, opened.ID, text)
		started := repository.mustStart(ctx, t, row.ID)
		if _, err := repository.ReportTask(ctx, started.Task.ID, studio.Event{StudioID: row.ID, SessionID: opened.ID, Kind: studio.EventReport, Summary: "好了", ReportJSON: &report, CreatedAt: studioNow}, studioNow); err != nil {
			t.Fatal(err)
		}
		finished = append(finished, started)
	}
	otherOpened, other := repository.mustRunningTask(ctx, t, "二", "丙")
	if _, err := repository.ReportTask(ctx, other.Task.ID, studio.Event{StudioID: other.Task.StudioID, SessionID: otherOpened.ID, Kind: studio.EventReport, Summary: "好了", ReportJSON: &report, CreatedAt: studioNow}, studioNow); err != nil {
		t.Fatal(err)
	}
	first := studioNow.Add(time.Minute)

	changed, err := repository.MarkStudioRead(ctx, row.ID, first)
	again, againErr := repository.MarkStudioRead(ctx, row.ID, first.Add(time.Hour))
	empty, emptyErr := repository.MarkStudioRead(ctx, 999, first)
	left, _ := repository.Unread(ctx)
	events, _ := repository.TaskEvents(ctx, finished[1].Task.ID)

	if !changed || err != nil || again || againErr != nil || empty || emptyErr != nil {
		t.Errorf("marked %v %v, again %v %v, missing %v %v", changed, err, again, againErr, empty, emptyErr)
	}
	var read *time.Time
	for _, event := range events {
		if event.Kind == studio.EventReport {
			read = event.ReadAt
		}
	}
	if len(left) != 1 || left[0].TaskID != other.Task.ID || read == nil || !read.Equal(first) {
		t.Errorf("left %+v, read at %v", left, read)
	}
}

// Feature: 刪除任務
//
//	Scenario: 刪除任務連同 worker、子 worker、事件與輸出；session 還在跑就拒絕；排隊中的任務直接刪
//	  Given 一件有 worker、子 worker、事件與輸出的任務，與一件排隊的任務
//	  When session 還在跑時刪；停掉後刪；刪排隊的任務
//	  Then 第一次回錯誤且什麼都沒刪；之後任務、session、事件、輸出都沒了，PM 留著；排隊的任務刪掉
//
// spectra-scenario: studios / Delete a queued task
func Test_StudioRepository_DeleteTask(t *testing.T) {
	ctx, repository := newStudioRepository(t)
	opened, started := repository.mustRunningTask(ctx, t, "一", "整理 TODO")
	child := repository.mustOpen(ctx, t, sub(started))
	if _, err := repository.AppendLog(ctx, studio.LogEntry{SessionID: child.ID, Kind: studio.LogText, Body: "找到 3 項", CreatedAt: studioNow}); err != nil {
		t.Fatal(err)
	}
	queued := repository.mustTask(ctx, t, started.Task.StudioID, opened.ID, "整理 CHANGELOG")

	if err := repository.DeleteTask(ctx, started.Task.ID); err == nil {
		t.Fatal("deleted a task whose sessions run")
	}
	for _, id := range []int64{child.ID, started.Worker.ID} {
		if _, err := repository.SetStatus(ctx, id, studio.SessionStopped, studioNow); err != nil {
			t.Fatal(err)
		}
	}
	if err := repository.DeleteTask(ctx, started.Task.ID); err != nil {
		t.Fatal(err)
	}
	if err := repository.DeleteTask(ctx, queued.ID); err != nil {
		t.Fatal(err)
	}

	sessions, _ := repository.Sessions(ctx, started.Task.StudioID)
	tasks, _ := repository.Tasks(ctx, started.Task.StudioID)
	_, missing := repository.Task(ctx, started.Task.ID)
	var logs, events int
	_ = repository.db.Raw(`SELECT count(*) FROM studio_logs`).Scan(&logs)
	_ = repository.db.Raw(`SELECT count(*) FROM studio_events WHERE task_id IS NOT NULL`).Scan(&events)
	if len(sessions) != 1 || sessions[0].ID != opened.ID || len(tasks) != 0 || !errors.Is(missing, studio.ErrNotFound) || logs != 0 || events != 0 {
		t.Fatalf("sessions %+v, tasks %+v, missing %v, logs %d, events %d", sessions, tasks, missing, logs, events)
	}
	if err := repository.DeleteTask(ctx, 99); !errors.Is(err, studio.ErrNotFound) {
		t.Errorf("a task that is not there: %v", err)
	}
}

// Feature: 改名
//
//	Scenario: 改名去掉前後空白並寫事件；空白或超過 60 字被拒
//	  Given 任務「整理 TODO」
//	  When 改成「 TODO 分組 」、改成空白、改成 61 字
//	  Then 名稱是「TODO 分組」並有 renamed 事件；其餘 ErrTitle
//
// spectra-scenario: studios / Rename from the task page
func Test_StudioRepository_Rename(t *testing.T) {
	ctx, repository := newStudioRepository(t)
	_, started := repository.mustRunningTask(ctx, t, "一", "整理 TODO")

	renamed, err := repository.Rename(ctx, started.Task.ID, " TODO 分組 ", studioNow)
	_, blank := repository.Rename(ctx, started.Task.ID, " ", studioNow)
	_, long := repository.Rename(ctx, started.Task.ID, strings.Repeat("名", 61), studioNow)
	_, missing := repository.Rename(ctx, 99, "x", studioNow)

	events, _ := repository.TaskEvents(ctx, started.Task.ID)
	if err != nil || renamed.Title != "TODO 分組" || !errors.Is(blank, studio.ErrTitle) || !errors.Is(long, studio.ErrTitle) || !errors.Is(missing, studio.ErrNotFound) ||
		events[len(events)-1].Kind != studio.EventRenamed || events[len(events)-1].Summary != "改名為「TODO 分組」" {
		t.Fatalf("renamed %+v %v, blank %v, long %v, missing %v, events %+v", renamed, err, blank, long, missing, events)
	}
}

// Feature: PM 對話
//
//	Scenario: PM 對話依序存下，分頁由舊到新；訊息帶的任務只能是同一個工作室的；空白或太長被拒
//	  Given 兩個工作室，第一個有一件任務
//	  When 寫擁有者、PM（帶任務）、系統三句；寫帶別的工作室任務的一句；寫空白的一句
//	  Then 讀回三句由舊到新；從第三句之前讀兩句是前兩句；別的工作室任務 ErrMessageTasks；空白 ErrMessage
//
// spectra-scenario: studios / Owner and PM messages
func Test_StudioRepository_Messages(t *testing.T) {
	ctx, repository := newStudioRepository(t)
	opened, started := repository.mustRunningTask(ctx, t, "一", "整理 TODO")
	other := repository.mustStudio(ctx, t, "二")
	studioID := started.Task.StudioID
	var stored []studio.Message
	for i, message := range []studio.Message{
		{StudioID: studioID, Role: studio.MessageOwner, Body: "整理 TODO"},
		{StudioID: studioID, Role: studio.MessagePM, Body: "開了一件任務", TaskIDs: []int64{started.Task.ID}},
		{StudioID: studioID, Role: studio.MessageSystem, Body: "程式重啟"},
	} {
		message.CreatedAt = studioNow.Add(time.Duration(i) * time.Minute)
		saved, err := repository.AppendMessage(ctx, message)
		if err != nil {
			t.Fatal(err)
		}
		stored = append(stored, saved)
	}
	_, crossed := repository.AppendMessage(ctx, studio.Message{StudioID: other.ID, Role: studio.MessagePM, Body: "x", TaskIDs: []int64{started.Task.ID}})
	_, blank := repository.AppendMessage(ctx, studio.Message{StudioID: studioID, Role: studio.MessageOwner, Body: " "})

	all, err := repository.Messages(ctx, studioID, 0, studio.MessagePage)
	earlier, _ := repository.Messages(ctx, studioID, stored[2].ID, 2)
	if err != nil || len(all) != 3 || all[0].Body != "整理 TODO" || !slices.Equal(all[1].TaskIDs, []int64{started.Task.ID}) || all[2].Role != studio.MessageSystem ||
		len(earlier) != 2 || earlier[1].ID != stored[1].ID || !errors.Is(crossed, studio.ErrMessageTasks) || !errors.Is(blank, studio.ErrMessage) {
		t.Fatalf("all %+v %v, earlier %+v, crossed %v, blank %v", all, err, earlier, crossed, blank)
	}
	if others, _ := repository.Messages(ctx, other.ID, 0, 10); len(others) != 0 || opened.ID == 0 {
		t.Errorf("messages of another studio %+v", others)
	}
}

// Feature: PM 的佇列
//
//	Scenario: 等 PM 的提示存進資料庫，依工作室與順序讀回；處理完的刪掉；數得出每個工作室還有幾則
//	  Given 兩個工作室
//	  When 第一個存兩則（一則帶完成的任務），第二個存一則，刪掉第一個的第一則
//	  Then 讀回第一個剩下的那則（帶任務）和第二個那則；數量是 1 與 1
//
// spectra-scenario: studios / Pausing a studio keeps what waits
func Test_StudioRepository_PMQueue(t *testing.T) {
	ctx, repository := newStudioRepository(t)
	first := repository.mustStudio(ctx, t, "一")
	second := repository.mustStudio(ctx, t, "二")
	var stored []studio.PMItem
	for _, item := range []studio.PMItem{
		{StudioID: first.ID, Body: "[擁有者訊息 #1]\n整理"},
		{StudioID: second.ID, Body: "[擁有者訊息 #2]\n研究"},
		{StudioID: first.ID, Body: "worker 已結束", DoneTask: 7},
	} {
		item.CreatedAt = studioNow
		saved, err := repository.QueuePM(ctx, item)
		if err != nil || saved.ID == 0 {
			t.Fatal(saved, err)
		}
		stored = append(stored, saved)
	}

	dropErr := repository.DropPM(ctx, stored[0].ID)
	again := repository.DropPM(ctx, stored[0].ID)
	queue, err := repository.PMQueue(ctx)
	waiting, countErr := repository.PMWaiting(ctx)

	if dropErr != nil || again != nil || err != nil || countErr != nil || len(queue) != 2 ||
		queue[0].ID != stored[2].ID || queue[0].DoneTask != 7 || queue[0].ReminderTask != 0 || queue[1].StudioID != second.ID || queue[1].Body != "[擁有者訊息 #2]\n研究" {
		t.Fatalf("drop %v %v, queue %+v %v, count %v", dropErr, again, queue, err, countErr)
	}
	if waiting[first.ID] != 1 || waiting[second.ID] != 1 {
		t.Errorf("waiting %v", waiting)
	}
}

// Feature: PM 附上擁有者原話
//
//	Scenario: 只讀得到這個工作室擁有者的訊息
//	  Given 一個工作室有擁有者、PM、系統各一句，另一個工作室有一句擁有者的話
//	  When 用這四句的編號讀擁有者訊息
//	  Then 只有這個工作室擁有者那一句
//
// spectra-scenario: studios / PM passes on the owner's answer
func Test_StudioRepository_OwnerMessages(t *testing.T) {
	ctx, repository := newStudioRepository(t)
	first := repository.mustStudio(ctx, t, "一")
	second := repository.mustStudio(ctx, t, "二")
	var ids []int64
	for _, message := range []studio.Message{
		{StudioID: first.ID, Role: studio.MessageOwner, Body: "不要合併"},
		{StudioID: first.ID, Role: studio.MessagePM, Body: "擁有者同意了"},
		{StudioID: first.ID, Role: studio.MessageSystem, Body: "程式重啟"},
		{StudioID: second.ID, Role: studio.MessageOwner, Body: "別的工作室"},
	} {
		message.CreatedAt = studioNow
		saved, err := repository.AppendMessage(ctx, message)
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, saved.ID)
	}

	found, err := repository.OwnerMessages(ctx, first.ID, ids)
	none, _ := repository.OwnerMessages(ctx, first.ID, nil)

	if err != nil || len(found) != 1 || found[0].ID != ids[0] || found[0].Body != "不要合併" || len(none) != 0 {
		t.Fatalf("found %+v %v, none %+v", found, err, none)
	}
}

// Feature: worker 輸出
//
//	Scenario: worker 與子 worker 的輸出依序存下，子 worker 的有標記；超過 4000 字截斷並加註記；空白不存
//	  Given 一件有 worker 與子 worker 的任務
//	  When worker 寫一段文字、子 worker 寫一個工具呼叫、擁有者的話、一段 5000 字、一段空白
//	  Then 讀回四筆，子 worker 那筆 Sub；長的那筆 4000 字以內並以截斷註記結尾；從第二筆之後讀只有後兩筆
//
// spectra-scenario: studios / Output appears while the worker runs
func Test_StudioRepository_Logs(t *testing.T) {
	ctx, repository := newStudioRepository(t)
	_, started := repository.mustRunningTask(ctx, t, "一", "整理 TODO")
	child := repository.mustOpen(ctx, t, sub(started))
	var ids []int64
	for _, entry := range []studio.LogEntry{
		{SessionID: started.Worker.ID, Kind: studio.LogText, Body: "讀 TODO"},
		{SessionID: child.ID, Kind: studio.LogTool, Body: "Read TODO.md"},
		{SessionID: started.Worker.ID, Kind: studio.LogOwner, Body: "只看 Windows 就好"},
		{SessionID: started.Worker.ID, Kind: studio.LogText, Body: strings.Repeat("字", 5000)},
		{SessionID: started.Worker.ID, Kind: studio.LogText, Body: "  "},
	} {
		entry.CreatedAt = studioNow
		saved, err := repository.AppendLog(ctx, entry)
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, saved.ID)
	}

	all, err := repository.Logs(ctx, started.Task.ID, 0, studio.LogPage)
	after, _ := repository.Logs(ctx, started.Task.ID, ids[1], studio.LogPage)
	if err != nil || len(all) != 4 || all[0].Sub || !all[1].Sub || all[1].Kind != studio.LogTool || all[2].Kind != studio.LogOwner ||
		len([]rune(all[3].Body)) > studio.MaxLogChars || !strings.HasSuffix(all[3].Body, "（截斷）") || len(after) != 2 || ids[4] != 0 {
		t.Fatalf("logs %d %v, after %d, ids %v", len(all), err, len(after), ids)
	}
	if _, err := repository.AppendLog(ctx, studio.LogEntry{SessionID: 99, Kind: studio.LogText, Body: "x", CreatedAt: studioNow}); !errors.Is(err, studio.ErrNotFound) {
		t.Errorf("a log of no session: %v", err)
	}
}

// Feature: 重啟
//
//	Scenario: 啟動時沒結束的 session 都標 failed 並寫 interrupted「程式重啟」；進行中與等回答的任務標 failed；每個工作室一句系統訊息與一個通知；排隊的任務不動；再跑一次沒有變化
//	  Given W-1 有 PM、執行中的任務 A 與它的子 worker、等回答的任務 B、排隊的任務 C；W-2 只有已結束的 PM
//	  When 標記被打斷兩次
//	  Then 第一次 4 個 session、任務 A、B failed；C 仍排隊；W-1 有一句系統訊息與一個未送達的通知；W-2 沒有；第二次沒有變化
//
// spectra-scenario: studios / Task interrupted by a restart
func Test_StudioRepository_InterruptRunning(t *testing.T) {
	ctx, repository := newStudioRepository(t)
	row := repository.mustStudio(ctx, t, "一")
	opened := repository.mustOpen(ctx, t, pm(row.ID))
	for _, text := range []string{"A", "B", "C"} {
		repository.mustTask(ctx, t, row.ID, opened.ID, text)
	}
	a, b := repository.mustStart(ctx, t, row.ID), repository.mustStart(ctx, t, row.ID)
	repository.mustOpen(ctx, t, sub(a))
	if _, err := repository.Ask(ctx, b.Task.ID, b.Worker.ID, "要合併嗎", []studio.Option{{Label: "合併"}, {Label: "保留"}}, studioNow); err != nil {
		t.Fatal(err)
	}
	other := repository.mustStudio(ctx, t, "二")
	if _, err := repository.SetStatus(ctx, repository.mustOpen(ctx, t, pm(other.ID)).ID, studio.SessionDone, studioNow); err != nil {
		t.Fatal(err)
	}
	later := studioNow.Add(time.Hour)

	first, firstErr := repository.InterruptRunning(ctx, later)
	second, secondErr := repository.InterruptRunning(ctx, later.Add(time.Minute))

	if firstErr != nil || secondErr != nil || first.Sessions != 4 || len(first.Tasks) != 2 || second.Sessions != 0 || len(second.Tasks) != 0 {
		t.Fatalf("interrupted %+v %v, then %+v %v", first, firstErr, second, secondErr)
	}
	for _, id := range []int64{a.Task.ID, b.Task.ID} {
		if task, _ := repository.Task(ctx, id); task.Status != studio.TaskFailed || task.Question != "" || task.EndedAt == nil {
			t.Errorf("task %+v", task)
		}
	}
	tasks, _ := repository.Tasks(ctx, row.ID)
	if tasks[2].Status != studio.TaskQueued {
		t.Errorf("the queued task is %s", tasks[2].Status)
	}
	if running, _ := repository.RunningSessions(ctx); len(running) != 0 {
		t.Errorf("running %+v", running)
	}
	messages, _ := repository.Messages(ctx, row.ID, 0, 10)
	if len(messages) != 1 || messages[0].Role != studio.MessageSystem || messages[0].Body != "程式重啟，2 件進行中的任務中斷了：「A」、「B」" {
		t.Errorf("system lines %+v", messages)
	}
	if others, _ := repository.Messages(ctx, other.ID, 0, 10); len(others) != 0 {
		t.Errorf("lines of the other studio %+v", others)
	}
	if pending, _ := repository.Undelivered(ctx); len(pending) != 1 || pending[0].StudioID != row.ID || pending[0].Kind != studio.EventInterrupted {
		t.Errorf("undelivered %+v", pending)
	}
	if events, _ := repository.Events(ctx, a.Worker.ID); len(events) != 2 || events[1].Kind != studio.EventInterrupted || events[1].Summary != "程式重啟" {
		t.Errorf("worker events %+v", events)
	}
}

// Feature: 清理
//
//	Scenario: 7 天前的 worker 輸出、90 天前的事件與 PM 對話、結束超過 90 天的任務與 session 刪掉；子 worker、worker、PM 依序；其餘留著
//	  Given 8 天前的輸出與 PM 對話；91 天前結束且已標完成的任務（worker 與子 worker 也結束）；10 天前結束的任務；91 天前結束但還沒標完成的任務；執行中的任務；91 天前結束但還有 worker 指著的 PM
//	  When 清理（輸出 7 天前、其他 90 天前）
//	  Then 輸出刪掉、PM 對話留著；舊任務與它的 session 刪掉；還沒標完成的任務與它的 worker 留著；其餘留著
//
// spectra-scenario: studios / Old output is removed first
// spectra-scenario: studios / Task waiting to be marked complete is kept
func Test_StudioRepository_Prune(t *testing.T) {
	ctx, repository := newStudioRepository(t)
	row := repository.mustStudio(ctx, t, "一")
	old, recent, eightDays := studioNow.AddDate(0, 0, -91), studioNow.AddDate(0, 0, -10), studioNow.AddDate(0, 0, -8)
	oldPM := repository.mustOpen(ctx, t, pm(row.ID))
	for _, text := range []string{"舊的", "近的"} {
		repository.mustTask(ctx, t, row.ID, oldPM.ID, text)
	}
	oldTask, recentTask := repository.mustStart(ctx, t, row.ID), repository.mustStart(ctx, t, row.ID)
	oldChild := repository.mustOpen(ctx, t, sub(oldTask))
	if _, err := repository.AppendLog(ctx, studio.LogEntry{SessionID: recentTask.Worker.ID, Kind: studio.LogText, Body: "舊輸出", CreatedAt: eightDays}); err != nil {
		t.Fatal(err)
	}
	if _, err := repository.AppendMessage(ctx, studio.Message{StudioID: row.ID, Role: studio.MessageOwner, Body: "八天前", CreatedAt: eightDays}); err != nil {
		t.Fatal(err)
	}
	for id, at := range map[int64]time.Time{oldChild.ID: old, oldTask.Worker.ID: old, recentTask.Worker.ID: recent, oldPM.ID: old} {
		if _, err := repository.SetStatus(ctx, id, studio.SessionDone, at); err != nil {
			t.Fatal(err)
		}
	}
	for id, at := range map[int64]time.Time{oldTask.Task.ID: old, recentTask.Task.ID: recent} {
		if _, err := repository.EndTask(ctx, id, studio.TaskDone, studio.Event{StudioID: row.ID, Kind: studio.EventDone, Summary: "完成", CreatedAt: at}, at); err != nil {
			t.Fatal(err)
		}
		if _, _, err := repository.CompleteTask(ctx, id, at); err != nil {
			t.Fatal(err)
		}
	}
	waitingPM := repository.mustOpen(ctx, t, pm(row.ID))
	repository.mustTask(ctx, t, row.ID, waitingPM.ID, "等標完成")
	waiting := repository.mustStart(ctx, t, row.ID)
	if _, err := repository.SetStatus(ctx, waiting.Worker.ID, studio.SessionDone, old); err != nil {
		t.Fatal(err)
	}
	if _, err := repository.EndTask(ctx, waiting.Task.ID, studio.TaskDone, studio.Event{StudioID: row.ID, Kind: studio.EventDone, Summary: "完成", CreatedAt: old}, old); err != nil {
		t.Fatal(err)
	}
	if _, err := repository.SetStatus(ctx, waitingPM.ID, studio.SessionDone, studioNow); err != nil {
		t.Fatal(err)
	}
	runningPM := repository.mustOpen(ctx, t, pm(row.ID))
	repository.mustTask(ctx, t, row.ID, runningPM.ID, "執行中")
	running := repository.mustStart(ctx, t, row.ID)

	pruned, err := repository.Prune(ctx, studioNow.AddDate(0, 0, -7), studioNow.AddDate(0, 0, -90))

	var ids []int64
	left, _ := repository.Sessions(ctx, row.ID)
	for _, session := range left {
		ids = append(ids, session.ID)
	}
	tasks, _ := repository.Tasks(ctx, row.ID)
	messages, _ := repository.Messages(ctx, row.ID, 0, 10)
	if err != nil || pruned.Logs != 1 || pruned.Tasks != 1 || pruned.Sessions != 2 || pruned.Messages != 0 || len(messages) != 1 ||
		!slices.Equal(ids, []int64{oldPM.ID, recentTask.Worker.ID, waitingPM.ID, waiting.Worker.ID, runningPM.ID, running.Worker.ID}) || len(tasks) != 3 ||
		tasks[0].ID != recentTask.Task.ID || tasks[1].ID != waiting.Task.ID {
		t.Fatalf("pruned %+v %v, sessions %v, tasks %+v, messages %+v", pruned, err, ids, tasks, messages)
	}
}

// Feature: 工作室事件
//
//	Scenario: 事件存進資料庫並更新 session 的最後事件時間；沒有 session 的任務事件也可以存；不合格的事件被拒
//	  Given 一個工作室、PM 與一件任務
//	  When 寫一筆 PM 的進度、一筆只有任務的 answered、一筆既沒有 session 也沒有任務的事件、一筆別的工作室的
//	  Then 前兩筆存下，PM 的最後事件時間是第一筆的時間；後兩筆被拒
func Test_StudioRepository_Events(t *testing.T) {
	ctx, repository := newStudioRepository(t)
	opened, started := repository.mustRunningTask(ctx, t, "一", "整理 TODO")
	studioID := started.Task.StudioID

	progress, err := repository.AppendEvent(ctx, studio.Event{StudioID: studioID, SessionID: opened.ID, Kind: studio.EventProgress, Summary: "進度", CreatedAt: studioNow.Add(time.Minute)})
	answered, answeredErr := repository.AppendEvent(ctx, studio.Event{StudioID: studioID, TaskID: &started.Task.ID, Kind: studio.EventAnswered, Summary: "全部保留", CreatedAt: studioNow.Add(2 * time.Minute)})
	_, orphanErr := repository.AppendEvent(ctx, studio.Event{StudioID: studioID, Kind: studio.EventProgress, Summary: "x", CreatedAt: studioNow})
	_, otherErr := repository.AppendEvent(ctx, studio.Event{StudioID: studioID + 1, SessionID: opened.ID, Kind: studio.EventProgress, Summary: "x", CreatedAt: studioNow})

	session, _ := repository.Session(ctx, opened.ID)
	events, _ := repository.Events(ctx, opened.ID)
	if err != nil || answeredErr != nil || orphanErr == nil || otherErr == nil || progress.ID == 0 || answered.SessionID != 0 ||
		!session.LastEventAt.Equal(studioNow.Add(time.Minute)) || len(events) != 2 || events[1].ID != progress.ID {
		t.Fatalf("progress %+v %v, answered %+v %v, orphan %v, other %v, session %+v, events %+v", progress, err, answered, answeredErr, orphanErr, otherErr, session, events)
	}
}

// Feature: worker 輸出
//
//	Scenario: 一批輸出在一個交易寫入，空白不存；PM 沒有任務的 session 寫不進去；每件任務只留最新 2000 行；讀輸出只讀這件任務的
//	  Given 兩件任務，第一件有 worker 與子 worker
//	  When 一批寫入 worker、子 worker、空白與第二件任務各一行；寫 PM 的一行；第一件再寫 2005 行
//	  Then 批次存了三行並回傳編號；PM 那行被拒且整批沒寫；第一件只剩最新 2000 行，第二件那行還在
//
// spectra-scenario: studios / Worker output is shown live and kept for 7 days
func Test_StudioRepository_AppendLogs(t *testing.T) {
	ctx, repository := newStudioRepository(t)
	pmRow, started := repository.mustRunningTask(ctx, t, "一", "整理 TODO")
	child := repository.mustOpen(ctx, t, sub(started))
	repository.mustTask(ctx, t, started.Task.StudioID, pmRow.ID, "第二件")
	second := repository.mustStart(ctx, t, started.Task.StudioID)
	line := func(sessionID int64, body string) studio.LogEntry {
		return studio.LogEntry{SessionID: sessionID, Kind: studio.LogText, Body: body, CreatedAt: studioNow}
	}

	stored, err := repository.AppendLogs(ctx, []studio.LogEntry{line(started.Worker.ID, "一"), line(child.ID, "二"), line(started.Worker.ID, " "), line(second.Worker.ID, "三")})
	_, refused := repository.AppendLogs(ctx, []studio.LogEntry{line(started.Worker.ID, "四"), line(pmRow.ID, "PM 的話")})
	first, _ := repository.Logs(ctx, started.Task.ID, 0, studio.LogPage)
	if err != nil || len(stored) != 3 || stored[0].ID == 0 || stored[2].ID <= stored[1].ID || !errors.Is(refused, studio.ErrNotFound) || len(first) != 2 || !first[1].Sub {
		t.Fatalf("stored %+v %v, refused %v, first task %+v", stored, err, refused, first)
	}

	var many []studio.LogEntry
	for index := range 2005 {
		many = append(many, line(started.Worker.ID, "行 "+strings.Repeat("x", index%3+1)))
	}
	if _, err := repository.AppendLogs(ctx, many); err != nil {
		t.Fatal(err)
	}
	var kept, oldest, others int64
	repository.db.WithContext(ctx).Raw(`SELECT count(*) FROM studio_logs WHERE task_id = ?`, started.Task.ID).Scan(&kept)
	repository.db.WithContext(ctx).Raw(`SELECT min(id) FROM studio_logs WHERE task_id = ?`, started.Task.ID).Scan(&oldest)
	repository.db.WithContext(ctx).Raw(`SELECT count(*) FROM studio_logs WHERE task_id = ?`, second.Task.ID).Scan(&others)
	if kept != studio.MaxLogLines || oldest <= stored[2].ID || others != 1 {
		t.Fatalf("kept %d, oldest %d (last of the first batch %d), lines of the second task %d", kept, oldest, stored[2].ID, others)
	}
}

// Feature: 暫停工作室
//
//	Scenario: 暫停的工作室不開排隊中的任務，繼續後照順序開；不存在的工作室與未知狀態被拒
//	  Given 一個有 PM 與一件排隊任務的工作室
//	  When 暫停後開下一件、繼續後再開下一件；對不存在的工作室暫停；用未知狀態
//	  Then 暫停時沒有開、狀態是 paused；繼續後開了那一件；不存在 ErrNotFound；未知狀態錯誤
//
// spectra-scenario: studios / Paused studio starts no task
func Test_StudioRepository_SetStudioStatus_PausedStudioStartsNothing(t *testing.T) {
	ctx, repository := newStudioRepository(t)
	row := repository.mustStudio(ctx, t, "一")
	opened := repository.mustOpen(ctx, t, pm(row.ID))
	queued := repository.mustTask(ctx, t, row.ID, opened.ID, "整理 TODO")

	paused, err := repository.SetStudioStatus(ctx, row.ID, studio.StatusPaused, studioNow)
	_, startedWhilePaused, startErr := repository.StartNext(ctx, row.ID, studio.DefaultLimits, studioNow)
	resumed, resumeErr := repository.SetStudioStatus(ctx, row.ID, studio.StatusActive, studioNow)
	started := repository.mustStart(ctx, t, row.ID)
	_, missing := repository.SetStudioStatus(ctx, 99, studio.StatusPaused, studioNow)
	_, unknown := repository.SetStudioStatus(ctx, row.ID, studio.Status("archived"), studioNow)

	if err != nil || paused.Status != studio.StatusPaused || startErr != nil || startedWhilePaused || resumeErr != nil || resumed.Status != studio.StatusActive ||
		started.Task.ID != queued.ID || !errors.Is(missing, studio.ErrNotFound) || unknown == nil {
		t.Fatalf("paused %+v %v, started while paused %v %v, resumed %+v %v, started %+v, missing %v, unknown %v",
			paused, err, startedWhilePaused, startErr, resumed, resumeErr, started.Task, missing, unknown)
	}
}

// Feature: 工作室查詢
//
//	Scenario: 讀進行中與等你的任務（重啟時也用這個查詢）、讀一件任務的輸出都走索引，不掃整張表
//	  Given 遷移後的資料庫
//	  When 看這兩個查詢的 EXPLAIN QUERY PLAN
//	  Then 都用到索引
//
// spectra-scenario: studios / Restart ends running studio sessions
func Test_StudioRepository_OpenTaskQueriesUseIndexes(t *testing.T) {
	ctx, repository := newStudioRepository(t)
	plan := func(statement string, arguments ...any) string {
		var rows []struct{ Detail string }
		if err := repository.db.WithContext(ctx).Raw("EXPLAIN QUERY PLAN "+statement, arguments...).Scan(&rows).Error; err != nil {
			t.Fatal(err)
		}
		details := make([]string, 0, len(rows))
		for _, row := range rows {
			details = append(details, row.Detail)
		}
		return strings.Join(details, "; ")
	}
	for statement, index := range map[string]string{
		`SELECT ` + taskColumns + ` FROM studio_tasks WHERE status IN ('running','needs_you') ORDER BY id`: "idx_studio_tasks_open",
		`SELECT l.id, coalesce(p.role = 'worker', 0) FROM studio_logs l JOIN studio_sessions s ON s.id = l.session_id LEFT JOIN studio_sessions p ON p.id = s.parent_id
			WHERE l.task_id = 1 AND l.id > 0 ORDER BY l.id LIMIT 200`: "idx_studio_logs_task",
	} {
		if got := plan(statement); !strings.Contains(got, index) {
			t.Errorf("plan of %q is %q, want %s", statement, got, index)
		}
	}
}

// Feature: 接續被重啟打斷的任務
//
//	Scenario: 只有最後一個 worker 被重啟打斷的失敗任務可以放回佇列：清掉開始與結束時間、保留內容；再開始時寫「接續」
//	  Given 一件被重啟打斷的任務、一件 worker 自己失敗的任務、一件執行中的任務
//	  When 各自接續，接續後開始，再被打斷一次後讓新 worker 失敗
//	  Then 只有被打斷的放回佇列（queued、無開始與結束時間、步驟與文字不變）；新 worker 的 started 事件是「接續」；之後那次失敗的任務不能再接續
//
// spectra-scenario: studios / Only interrupted and stopped tasks resume
func Test_StudioRepository_ResumeTask(t *testing.T) {
	ctx, repository := newStudioRepository(t)
	_, interrupted := repository.mustRunningTask(ctx, t, "一", "整理 TODO")
	repository.mustOpen(ctx, t, sub(interrupted))
	steps := []studio.Step{{Text: "讀清單", Mark: studio.StepDone}}
	if _, err := repository.SetSteps(ctx, interrupted.Task.ID, interrupted.Worker.ID, steps, studioNow); err != nil {
		t.Fatal(err)
	}
	if _, err := repository.InterruptRunning(ctx, studioNow.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	_, failed := repository.mustRunningTask(ctx, t, "二", "會失敗")
	if _, err := repository.SetStatus(ctx, failed.Worker.ID, studio.SessionFailed, studioNow); err != nil {
		t.Fatal(err)
	}
	if _, err := repository.EndTask(ctx, failed.Task.ID, studio.TaskFailed, studio.Event{StudioID: failed.Task.StudioID, SessionID: failed.Worker.ID, Kind: studio.EventFailed, Summary: "壞了", CreatedAt: studioNow}, studioNow); err != nil {
		t.Fatal(err)
	}
	_, running := repository.mustRunningTask(ctx, t, "三", "跑著")

	can, canErr := repository.Resumable(ctx, interrupted.Task.ID)
	cannot, cannotErr := repository.Resumable(ctx, failed.Task.ID)
	resumed, err := repository.ResumeTask(ctx, interrupted.Task.ID, studioNow.Add(2*time.Minute))
	_, failedErr := repository.ResumeTask(ctx, failed.Task.ID, studioNow)
	_, runningErr := repository.ResumeTask(ctx, running.Task.ID, studioNow)
	_, missingErr := repository.ResumeTask(ctx, 999, studioNow)

	if !can || canErr != nil || cannot || cannotErr != nil {
		t.Fatalf("resumable %v %v, %v %v", can, canErr, cannot, cannotErr)
	}
	if err != nil || resumed.Status != studio.TaskQueued || resumed.StartedAt != nil || resumed.EndedAt != nil || resumed.TaskText != "整理 TODO" || !slices.Equal(resumed.Steps, steps) {
		t.Fatalf("resumed %+v, %v", resumed, err)
	}
	var refused *studio.NotResumableError
	if !errors.As(failedErr, &refused) || refused.Status != studio.TaskFailed || !errors.As(runningErr, &refused) || refused.Status != studio.TaskRunning || !errors.Is(missingErr, studio.ErrNotFound) {
		t.Errorf("failed %v, running %v, missing %v", failedErr, runningErr, missingErr)
	}

	again := repository.mustStart(ctx, t, interrupted.Task.StudioID)
	events, _ := repository.Events(ctx, again.Worker.ID)
	first, _ := repository.Events(ctx, interrupted.Worker.ID)
	if again.Task.ID != interrupted.Task.ID || again.Worker.ID == interrupted.Worker.ID || len(events) != 1 || events[0].Summary != "接續" || first[0].Summary != "worker 開始" {
		t.Fatalf("started again %+v, events %+v, first %+v", again, events, first)
	}
	if _, err := repository.EndTask(ctx, again.Task.ID, studio.TaskFailed, studio.Event{StudioID: again.Task.StudioID, SessionID: again.Worker.ID, Kind: studio.EventFailed, Summary: "又壞了", CreatedAt: studioNow}, studioNow); err != nil {
		t.Fatal(err)
	}
	if can, _ := repository.Resumable(ctx, again.Task.ID); can {
		t.Error("a task whose resumed worker failed can be resumed again")
	}
}

// Feature: 停止排隊中的任務
//
//	Scenario: 排隊中的任務可以停止，開始與結束時間都是停止的時間；接續後在排隊時停止的任務還可以再接續
//	  Given 一件從沒開始的任務、一件被重啟打斷後接續而排隊的任務
//	  When 停止兩件，再接續後者
//	  Then 兩件都 stopped；第二件 resumable 為 true，接續後回到 queued、沒有開始與結束時間
//
// spectra-scenario: studios / Only interrupted and stopped tasks resume
func Test_StudioRepository_StopTask_Queued(t *testing.T) {
	ctx, repository := newStudioRepository(t)
	opened, interrupted := repository.mustRunningTask(ctx, t, "一", "整理 TODO")
	if _, err := repository.InterruptRunning(ctx, studioNow); err != nil {
		t.Fatal(err)
	}
	resumed, err := repository.ResumeTask(ctx, interrupted.Task.ID, studioNow)
	if err != nil || resumed.Status != studio.TaskQueued {
		t.Fatalf("resumed %+v, %v", resumed, err)
	}
	fresh := repository.mustTask(ctx, t, interrupted.Task.StudioID, opened.ID, "盤點設定頁")
	stoppedAt := studioNow.Add(time.Minute)

	for _, task := range []studio.Task{fresh, resumed} {
		_, ended, err := repository.StopTask(ctx, studio.StopDraft{TaskID: task.ID}, stoppedAt)
		if err != nil || !ended {
			t.Fatalf("stop task %d: %v, %v", task.ID, ended, err)
		}
		got, _ := repository.Task(ctx, task.ID)
		if got.Status != studio.TaskStopped || got.StartedAt == nil || !got.StartedAt.Equal(stoppedAt) || got.EndedAt == nil || !got.EndedAt.Equal(stoppedAt) {
			t.Errorf("stopped task %+v", got)
		}
	}
	can, canErr := repository.Resumable(ctx, resumed.ID)
	again, err := repository.ResumeTask(ctx, resumed.ID, stoppedAt)

	if !can || canErr != nil || err != nil || again.Status != studio.TaskQueued || again.StartedAt != nil || again.EndedAt != nil {
		t.Errorf("resumable %v %v, resumed again %+v %v", can, canErr, again, err)
	}
}

// Feature: 協調者停止任務
//
//	Scenario: 停止帶擁有者的主場原話時，同一次寫入抄原話、加協調者訊息並停止；同一則原話不重抄；停不成或寫不進去時工作室對話沒有多一則
//	  Given 同一個工作室兩件排隊中的任務、一件 worker 已做完等回報的任務、一則主場原話
//	  When 帶同一則原話停兩件，再停第一件、停等回報的那件、帶空白原話停一件新的
//	  Then 對話有一則原話、兩則協調者訊息（都指向那則原話）；再停第一件回 false；等回報的回 ErrAwaitingReport；空白原話回錯誤、任務不變；都沒有多寫
//
// spectra-scenario: studios / Owner asks for one running task to be stopped
// spectra-scenario: studios / Worker finished first
func Test_StudioRepository_StopTask_KeepsTheOwnersWords(t *testing.T) {
	ctx, repository := newStudioRepository(t)
	opened, done := repository.mustRunningTask(ctx, t, "一", "做完了")
	if _, err := repository.EndSession(ctx, done.Worker.ID, studio.SessionDone, nil, studioNow); err != nil {
		t.Fatal(err)
	}
	studioID := done.Task.StudioID
	first, second := repository.mustTask(ctx, t, studioID, opened.ID, "整理圖片"), repository.mustTask(ctx, t, studioID, opened.ID, "整理文章")
	third := repository.mustTask(ctx, t, studioID, opened.ID, "還在排")
	words := []studio.HomeWords{{HomeMessageID: 21, Text: "圖片整理那件停掉", SaidAt: studioNow}}

	one, stoppedOne, errOne := repository.StopTask(ctx, studio.StopDraft{TaskID: first.ID, Owner: words}, studioNow)
	two, stoppedTwo, errTwo := repository.StopTask(ctx, studio.StopDraft{TaskID: second.ID, Owner: words}, studioNow)
	_, again, againErr := repository.StopTask(ctx, studio.StopDraft{TaskID: first.ID, Owner: words}, studioNow)
	_, _, awaiting := repository.StopTask(ctx, studio.StopDraft{TaskID: done.Task.ID, Owner: words}, studioNow)
	_, _, blank := repository.StopTask(ctx, studio.StopDraft{TaskID: third.ID, Owner: []studio.HomeWords{{HomeMessageID: 22, SaidAt: studioNow}}}, studioNow)
	_, _, missing := repository.StopTask(ctx, studio.StopDraft{TaskID: 999}, studioNow)

	if !stoppedOne || errOne != nil || !stoppedTwo || errTwo != nil || again || againErr != nil {
		t.Fatalf("stopped %v %v, %v %v, again %v %v", stoppedOne, errOne, stoppedTwo, errTwo, again, againErr)
	}
	if !errors.Is(awaiting, studio.ErrAwaitingReport) || !errors.Is(blank, studio.ErrMessage) || !errors.Is(missing, studio.ErrNotFound) {
		t.Errorf("awaiting %v, blank %v, missing %v", awaiting, blank, missing)
	}
	messages, err := repository.Messages(ctx, studioID, 0, 50)
	if err != nil || len(messages) != 3 || messages[0].Role != studio.MessageOwner || messages[0].Body != "圖片整理那件停掉" ||
		messages[1].Role != studio.MessageCoordinator || messages[1].Body != fmt.Sprintf("停止任務 #%d「整理圖片」", first.ID) || !slices.Equal(messages[1].Quoted, []int64{messages[0].ID}) ||
		!slices.Equal(messages[2].Quoted, []int64{messages[0].ID}) || one.Copies[0].ID != two.Copies[0].ID {
		t.Fatalf("messages %+v %v", messages, err)
	}
	if task, _ := repository.Task(ctx, third.ID); task.Status != studio.TaskQueued {
		t.Errorf("the task whose stop failed: %+v", task)
	}
	if task, _ := repository.Task(ctx, done.Task.ID); task.Status != studio.TaskRunning {
		t.Errorf("the task that waits for its report: %+v", task)
	}
}

// Feature: 接續在等擁有者回答的任務
//
//	Scenario: 在等擁有者時被重啟打斷的任務，接續後回 needs_you 帶原本的問題、選項與提問時間；沒有 worker 時回答會回到佇列；沒有 worker 在等回答的任務不受下一次重啟影響
//	  Given 一件擁有者開的任務停在問題上，程式重啟
//	  When 接續、再重啟、回答
//	  Then 打斷後任務 failed 且問題清空，事件仍取得回；接續後 needs_you、問題、選項與 asked_at 原樣，任務事件多一筆不帶 session 的「接續（等擁有者回答）」；再重啟狀態不變；回答後 queued、答案記下、開新 worker 寫「接續」
//
// spectra-scenario: studios / Buttons come back after a restart
// spectra-scenario: studios / Answer starts the resumed worker
func Test_StudioRepository_ResumeTask_Waiting(t *testing.T) {
	ctx, repository := newStudioRepository(t)
	_, started := repository.mustRunningTask(ctx, t, "一", "整理 TODO")
	options := []studio.Option{{Label: "合併重複的"}, {Label: "全部保留", Desc: "照原樣"}}
	asked, err := repository.Ask(ctx, started.Task.ID, started.Worker.ID, "要合併嗎", options, studioNow.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := repository.InterruptRunning(ctx, studioNow.Add(2*time.Minute)); err != nil {
		t.Fatal(err)
	}
	cut, _ := repository.Task(ctx, started.Task.ID)

	resumed, err := repository.ResumeTask(ctx, started.Task.ID, studioNow.Add(3*time.Minute))
	recorded, recordedErr := repository.TaskEvents(ctx, started.Task.ID)
	again, againErr := repository.InterruptRunning(ctx, studioNow.Add(4*time.Minute))
	waiting, _ := repository.Task(ctx, started.Task.ID)

	if cut.Status != studio.TaskFailed || cut.Question != "" || len(cut.Options) != 0 {
		t.Fatalf("interrupted %+v", cut)
	}
	if err != nil || resumed.Status != studio.TaskNeedsYou || resumed.Question != "要合併嗎" || !slices.Equal(resumed.Options, options) || !resumed.AskedAt.Equal(*asked.AskedAt) || resumed.EndedAt != nil {
		t.Fatalf("resumed %+v, %v", resumed, err)
	}
	if recordedErr != nil || len(recorded) == 0 {
		t.Fatalf("events %+v, %v", recorded, recordedErr)
	}
	if last := recorded[len(recorded)-1]; last.Kind != studio.EventStarted || last.Summary != "接續（等擁有者回答）" || last.SessionID != 0 || !last.CreatedAt.Equal(studioNow.Add(3*time.Minute)) {
		t.Errorf("the resume event %+v", last)
	}
	if againErr != nil || len(again.Tasks) != 0 || waiting.Status != studio.TaskNeedsYou {
		t.Fatalf("second restart interrupted %+v, %v; task %v", again.Tasks, againErr, waiting.Status)
	}

	choice := 1
	answered, err := repository.Answer(ctx, studio.AnswerDraft{TaskID: started.Task.ID, Choice: &choice, Summary: "擁有者選了「全部保留」"}, studioNow.Add(5*time.Minute))
	if err != nil || answered.Status != studio.TaskQueued || answered.StartedAt != nil || answered.Question != "" || answered.Answer == nil || *answered.Answer != 1 {
		t.Fatalf("answered %+v, %v", answered, err)
	}
	next := repository.mustStart(ctx, t, started.Task.StudioID)
	events, _ := repository.Events(ctx, next.Worker.ID)
	if next.Task.ID != started.Task.ID || len(events) != 1 || events[0].Summary != "接續" {
		t.Errorf("started %+v, events %+v", next.Task, events)
	}
}

// Feature: 接續在等擁有者回答的任務
//
//	Scenario: 已經回答過的問題不再回來
//	  Given 任務問過、擁有者回答過，之後被重啟打斷
//	  When 接續
//	  Then 任務回到佇列，沒有問題
//
// spectra-scenario: studios / Resume after a restart
func Test_StudioRepository_ResumeTask_AfterAnAnswer(t *testing.T) {
	ctx, repository := newStudioRepository(t)
	_, started := repository.mustRunningTask(ctx, t, "一", "整理 TODO")
	if _, err := repository.Ask(ctx, started.Task.ID, started.Worker.ID, "要合併嗎", []studio.Option{{Label: "是"}, {Label: "否"}}, studioNow); err != nil {
		t.Fatal(err)
	}
	choice := 0
	if _, err := repository.Answer(ctx, studio.AnswerDraft{TaskID: started.Task.ID, Choice: &choice, Summary: "擁有者選了「是」"}, studioNow); err != nil {
		t.Fatal(err)
	}
	if _, err := repository.InterruptRunning(ctx, studioNow); err != nil {
		t.Fatal(err)
	}

	resumed, err := repository.ResumeTask(ctx, started.Task.ID, studioNow)

	if err != nil || resumed.Status != studio.TaskQueued || resumed.Question != "" {
		t.Fatalf("resumed %+v, %v", resumed, err)
	}
}

// Feature: 任務等擁有者標完成
//
//	Scenario: 交了回報的任務是 done 但沒有完成時間，顯示成 review、算進開著的任務與數量；標完成只成功一次；不是 done 的任務不能標；接著做把任務放回佇列並清掉結果
//	  Given 一件交了回報的任務、一件執行中的任務
//	  When 列出開著的任務與數量，接著做執行中的那件與交了回報的那件，再交一次回報後標完成兩次，最後標執行中的那件
//	  Then 交了回報的是 review、在開著的任務裡、數量算 review；接著做執行中的被拒；接著做的任務 queued、沒有開始、結束與結果、有 queued 事件；標完成第一次改了、第二次沒改；執行中的回狀態錯誤
//
// spectra-scenario: studios / Report waits for the owner
// spectra-scenario: studios / Owner marks the task complete
// spectra-scenario: studios / Owner asks for more
func Test_StudioRepository_CompleteAndReopen(t *testing.T) {
	ctx, repository := newStudioRepository(t)
	opened, started := repository.mustRunningTask(ctx, t, "一", "設定頁說明盤點")
	repository.mustTask(ctx, t, started.Task.StudioID, opened.ID, "還在跑")
	running := repository.mustStart(ctx, t, started.Task.StudioID)
	report := func() {
		t.Helper()
		text := `{"conclusion":"12 個欄位沒說明"}`
		if _, err := repository.EndSession(ctx, started.Worker.ID, studio.SessionDone, nil, studioNow); err != nil {
			t.Fatal(err)
		}
		if stored, err := repository.ReportTask(ctx, started.Task.ID, studio.Event{StudioID: started.Task.StudioID, SessionID: opened.ID, Kind: studio.EventReport, Summary: "12 個欄位沒說明", ReportJSON: &text, CreatedAt: studioNow}, studioNow); err != nil || !stored {
			t.Fatalf("report %v %v", stored, err)
		}
	}
	report()

	reported, _ := repository.Task(ctx, started.Task.ID)
	open, _ := repository.OpenTasks(ctx)
	counts, _ := repository.TaskCounts(ctx)
	if !reported.Reviewing() || reported.Shown() != studio.TaskReview || reported.CompletedAt != nil || len(open) != 2 || counts[started.Task.StudioID][studio.TaskReview] != 1 || counts[started.Task.StudioID][studio.TaskRunning] != 1 {
		t.Fatalf("reported %+v, open %d, counts %v", reported, len(open), counts)
	}
	var refused *studio.TaskStatusError
	if _, err := repository.ReopenTask(ctx, running.Task.ID, "擁有者要接著做：再看看", studioNow); !errors.As(err, &refused) || refused.Status != studio.TaskRunning {
		t.Errorf("reopen a running task: %v", err)
	}
	later := studioNow.Add(time.Hour)
	reopened, err := repository.ReopenTask(ctx, started.Task.ID, "擁有者要接著做：再補上預設值", later)
	events, _ := repository.TaskEvents(ctx, started.Task.ID)
	if err != nil || reopened.Status != studio.TaskQueued || reopened.StartedAt != nil || reopened.EndedAt != nil || reopened.ResultEventID != nil ||
		events[len(events)-1].Kind != studio.EventQueued || events[len(events)-1].Summary != "擁有者要接著做：再補上預設值" {
		t.Fatalf("reopened %+v %v, last event %+v", reopened, err, events[len(events)-1])
	}
	if _, err := repository.ReopenTask(ctx, started.Task.ID, "再一次", later); !errors.As(err, &refused) || refused.Status != studio.TaskQueued {
		t.Errorf("reopen a queued task: %v", err)
	}
	started = repository.mustStart(ctx, t, started.Task.StudioID)
	report()

	completed, changed, err := repository.CompleteTask(ctx, started.Task.ID, later)
	_, again, againErr := repository.CompleteTask(ctx, started.Task.ID, later.Add(time.Minute))
	_, _, runningErr := repository.CompleteTask(ctx, running.Task.ID, later)
	open, _ = repository.OpenTasks(ctx)
	if err != nil || !changed || completed.CompletedAt == nil || !completed.CompletedAt.Equal(later) || completed.Shown() != studio.TaskDone || againErr != nil || again || len(open) != 1 {
		t.Fatalf("completed %+v %v %v, again %v %v, open %d", completed, changed, err, again, againErr, len(open))
	}
	if !errors.As(runningErr, &refused) || refused.Status != studio.TaskRunning {
		t.Errorf("complete a running task: %v", runningErr)
	}
	if _, _, err := repository.CompleteTask(ctx, 999, later); !errors.Is(err, studio.ErrNotFound) {
		t.Errorf("complete a missing task: %v", err)
	}
}

// Feature: 協調者看還沒標完成的任務
//
//	Scenario: 還沒標完成的任務不受 3 天限制，排在需要你之後、執行中之前；已標完成的照結束時間
//	  Given 一件 5 天前交了回報還沒標完成的任務、一件 5 天前結束且已標完成的任務、一件執行中的任務
//	  When 列出 3 天內的任務
//	  Then 只有還沒標完成的與執行中的，前者在前
//
// spectra-scenario: studios / Task waiting to be marked complete stays listed
func Test_StudioRepository_CoordinatorTasks_KeepsReviewing(t *testing.T) {
	ctx, repository := newStudioRepository(t)
	row := repository.mustStudio(ctx, t, "一")
	opened := repository.mustOpen(ctx, t, pm(row.ID))
	fiveDays := studioNow.AddDate(0, 0, -5)
	var ended []studio.Started
	for _, text := range []string{"等標完成", "已標完成"} {
		repository.mustTask(ctx, t, row.ID, opened.ID, text)
		started := repository.mustStart(ctx, t, row.ID)
		if _, err := repository.EndSession(ctx, started.Worker.ID, studio.SessionDone, nil, fiveDays); err != nil {
			t.Fatal(err)
		}
		if _, err := repository.EndTask(ctx, started.Task.ID, studio.TaskDone, studio.Event{StudioID: row.ID, Kind: studio.EventDone, Summary: "完成", CreatedAt: fiveDays}, fiveDays); err != nil {
			t.Fatal(err)
		}
		ended = append(ended, started)
	}
	if _, _, err := repository.CompleteTask(ctx, ended[1].Task.ID, fiveDays); err != nil {
		t.Fatal(err)
	}
	repository.mustTask(ctx, t, row.ID, opened.ID, "執行中")
	running := repository.mustStart(ctx, t, row.ID)

	tasks, err := repository.CoordinatorTasks(ctx, 0, studioNow.AddDate(0, 0, -3), 30)

	if err != nil || len(tasks) != 2 || tasks[0].ID != ended[0].Task.ID || tasks[1].ID != running.Task.ID {
		t.Fatalf("tasks %+v %v", tasks, err)
	}
}
