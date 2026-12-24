package repository

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"telebrain/domain/studio"

	"pkg/rdbms"

	"gorm.io/gorm"
)

// lifecycleTask is a task brought to a state, with the PM of its studio and its newest worker (zero before it started).
type lifecycleTask struct {
	ctx        context.Context
	repository *StudioRepository
	pm         studio.Session
	task       studio.Task
	worker     studio.Session
}

// lifecycleFixture brings a new task to state through the writes the system makes on the way.
type lifecycleFixture struct {
	name  string
	state studio.TaskState
	build func(t *testing.T, task *lifecycleTask)
}

var lifecycleAt = studioNow.Add(time.Hour)

func (task *lifecycleTask) start(t *testing.T) {
	t.Helper()
	started := task.repository.mustStart(task.ctx, t, task.task.StudioID)
	task.task, task.worker = started.Task, started.Worker
}

func (task *lifecycleTask) ask(t *testing.T) {
	t.Helper()
	if _, err := task.repository.Ask(task.ctx, task.task.ID, task.worker.ID, "合併還是保留", []studio.Option{{Label: "合併"}, {Label: "保留"}}, studioNow); err != nil {
		t.Fatal(err)
	}
}

func (task *lifecycleTask) endWorker(t *testing.T, status studio.SessionStatus) {
	t.Helper()
	if ended, err := task.repository.EndSession(task.ctx, task.worker.ID, status, nil, studioNow); err != nil || !ended {
		t.Fatalf("end worker %d: %v %v", task.worker.ID, ended, err)
	}
}

func (task *lifecycleTask) end(t *testing.T, status studio.TaskStatus, summary string) {
	t.Helper()
	if ended, err := task.repository.EndTask(task.ctx, task.task.ID, status, studio.Event{StudioID: task.task.StudioID, Kind: studio.EventFailed, Summary: summary, CreatedAt: studioNow}, studioNow); err != nil || !ended {
		t.Fatalf("end task %d as %s: %v %v", task.task.ID, status, ended, err)
	}
}

func (task *lifecycleTask) restart(t *testing.T) {
	t.Helper()
	if _, err := task.repository.InterruptRunning(task.ctx, studioNow); err != nil {
		t.Fatal(err)
	}
}

func (task *lifecycleTask) report() (bool, error) {
	text := `{"conclusion":"做完了"}`
	return task.repository.ReportTask(task.ctx, task.task.ID, studio.Event{
		StudioID: task.task.StudioID, SessionID: task.pm.ID, Kind: studio.EventReport, Summary: "做完了", ReportJSON: &text, Notify: true, CreatedAt: lifecycleAt,
	}, lifecycleAt)
}

func (task *lifecycleTask) mustReport(t *testing.T) {
	t.Helper()
	if stored, err := task.report(); err != nil || !stored {
		t.Fatalf("report task %d: %v %v", task.task.ID, stored, err)
	}
}

// endOpenSessions ends every session of the task that has not ended as stopped, newest first, as Manager.stopSessions
// does for sessions this process does not hold.
func (task *lifecycleTask) endOpenSessions() error {
	sessions, err := task.repository.TaskSessions(task.ctx, task.task.ID)
	if err != nil {
		return err
	}
	slices.Reverse(sessions)
	for _, row := range sessions {
		if !row.Running() {
			continue
		}
		if _, err := task.repository.EndSession(task.ctx, row.ID, studio.SessionStopped, &studio.Event{
			StudioID: row.StudioID, SessionID: row.ID, TaskID: row.TaskID, Kind: studio.EventStopped, Summary: "被擁有者停止", CreatedAt: lifecycleAt,
		}, lifecycleAt); err != nil {
			return err
		}
	}
	return nil
}

// lifecycleFixtures reach every state of studio.TaskStates; the second of a state reaches it another way.
var lifecycleFixtures = []lifecycleFixture{
	{"queued", studio.TaskStateQueued, func(*testing.T, *lifecycleTask) {}},
	{"running", studio.TaskStateRunning, func(t *testing.T, task *lifecycleTask) { task.start(t) }},
	{"needs_you", studio.TaskStateNeedsYou, func(t *testing.T, task *lifecycleTask) { task.start(t); task.ask(t) }},
	{"awaiting_report", studio.TaskStateAwaitingReport, func(t *testing.T, task *lifecycleTask) {
		task.start(t)
		task.endWorker(t, studio.SessionDone)
	}},
	{"waiting_no_worker", studio.TaskStateWaitingNoWorker, func(t *testing.T, task *lifecycleTask) {
		task.start(t)
		task.ask(t)
		task.restart(t)
		if _, err := task.repository.ResumeTask(task.ctx, task.task.ID, studioNow); err != nil {
			t.Fatal(err)
		}
	}},
	{"review", studio.TaskStateReview, func(t *testing.T, task *lifecycleTask) {
		task.start(t)
		task.endWorker(t, studio.SessionDone)
		task.mustReport(t)
	}},
	{"completed", studio.TaskStateCompleted, func(t *testing.T, task *lifecycleTask) {
		task.start(t)
		task.endWorker(t, studio.SessionDone)
		task.mustReport(t)
		if _, changed, err := task.repository.CompleteTask(task.ctx, task.task.ID, lifecycleAt); err != nil || !changed {
			t.Fatalf("complete: %v %v", changed, err)
		}
	}},
	{"failed by its worker", studio.TaskStateFailed, func(t *testing.T, task *lifecycleTask) {
		task.start(t)
		task.endWorker(t, studio.SessionFailed)
		task.end(t, studio.TaskFailed, "逾時")
	}},
	{"failed by a restart while awaiting its report", studio.TaskStateFailed, func(t *testing.T, task *lifecycleTask) {
		task.start(t)
		task.endWorker(t, studio.SessionDone)
		task.restart(t)
	}},
	{"interrupted while running", studio.TaskStateInterrupted, func(t *testing.T, task *lifecycleTask) { task.start(t); task.restart(t) }},
	{"interrupted while waiting for the owner", studio.TaskStateInterrupted, func(t *testing.T, task *lifecycleTask) {
		task.start(t)
		task.ask(t)
		task.restart(t)
	}},
	{"stopped", studio.TaskStateStopped, func(t *testing.T, task *lifecycleTask) {
		task.start(t)
		task.endWorker(t, studio.SessionStopped)
		task.end(t, studio.TaskStopped, "被擁有者停止")
	}},
}

// lifecycleWrite is a repository write the system makes on a task, done the way its callers do it, with the events of
// studio.TaskTransitions it stores. It answers whether the write took.
type lifecycleWrite struct {
	name   string
	events []studio.TaskEvent
	run    func(task *lifecycleTask) (bool, error)
}

var lifecycleWrites = []lifecycleWrite{
	{"StartNext", []studio.TaskEvent{studio.TaskEventStart}, func(task *lifecycleTask) (bool, error) {
		_, found, err := task.repository.StartNext(task.ctx, task.task.StudioID, studio.DefaultLimits, lifecycleAt)
		return found, err
	}},
	{"EndTask(failed)", []studio.TaskEvent{studio.TaskEventOpenFailed, studio.TaskEventNoReport}, func(task *lifecycleTask) (bool, error) {
		return task.repository.EndTask(task.ctx, task.task.ID, studio.TaskFailed, studio.Event{StudioID: task.task.StudioID, Kind: studio.EventFailed, Summary: "失敗", CreatedAt: lifecycleAt}, lifecycleAt)
	}},
	// Manager.failSession: the task fails only when its worker's session was still open.
	{"EndSession(failed)+EndTask(failed)", []studio.TaskEvent{studio.TaskEventWorkerFailed}, func(task *lifecycleTask) (bool, error) {
		if task.worker.ID == 0 {
			return false, nil
		}
		ended, err := task.repository.EndSession(task.ctx, task.worker.ID, studio.SessionFailed, nil, lifecycleAt)
		if err != nil || !ended {
			return false, err
		}
		return task.repository.EndTask(task.ctx, task.task.ID, studio.TaskFailed, studio.Event{StudioID: task.task.StudioID, SessionID: task.worker.ID, Kind: studio.EventFailed, Summary: "逾時", CreatedAt: lifecycleAt}, lifecycleAt)
	}},
	{"Ask", []studio.TaskEvent{studio.TaskEventAsk}, func(task *lifecycleTask) (bool, error) {
		_, err := task.repository.Ask(task.ctx, task.task.ID, task.worker.ID, "要不要也整理 inbox", []studio.Option{{Label: "要"}, {Label: "不要"}}, lifecycleAt)
		return err == nil, err
	}},
	{"Answer", []studio.TaskEvent{studio.TaskEventAnswer}, func(task *lifecycleTask) (bool, error) {
		choice := 0
		_, err := task.repository.Answer(task.ctx, task.task.ID, &choice, "擁有者選了「合併」", lifecycleAt)
		return err == nil, err
	}},
	{"EndSession(done)", []studio.TaskEvent{studio.TaskEventWorkerDone}, func(task *lifecycleTask) (bool, error) {
		if task.worker.ID == 0 {
			return false, nil
		}
		return task.repository.EndSession(task.ctx, task.worker.ID, studio.SessionDone, &studio.Event{StudioID: task.task.StudioID, SessionID: task.worker.ID, Kind: studio.EventDone, Summary: "完成", CreatedAt: lifecycleAt}, lifecycleAt)
	}},
	{"ReportTask", []studio.TaskEvent{studio.TaskEventReport}, func(task *lifecycleTask) (bool, error) { return task.report() }},
	{"CompleteTask", []studio.TaskEvent{studio.TaskEventComplete}, func(task *lifecycleTask) (bool, error) {
		_, changed, err := task.repository.CompleteTask(task.ctx, task.task.ID, lifecycleAt)
		return changed, err
	}},
	{"ReopenTask", []studio.TaskEvent{studio.TaskEventReopen}, func(task *lifecycleTask) (bool, error) {
		_, err := task.repository.ReopenTask(task.ctx, task.task.ID, "擁有者要接著做：再補上預設值", lifecycleAt)
		return err == nil, err
	}},
	// Manager.StopTask: its sessions end first, then the task.
	{"stop sessions+EndTask(stopped)", []studio.TaskEvent{studio.TaskEventStop}, func(task *lifecycleTask) (bool, error) {
		if err := task.endOpenSessions(); err != nil {
			return false, err
		}
		return task.repository.EndTask(task.ctx, task.task.ID, studio.TaskStopped, studio.Event{StudioID: task.task.StudioID, Kind: studio.EventStopped, Summary: "被擁有者停止", CreatedAt: lifecycleAt}, lifecycleAt)
	}},
	// Manager.DeleteTask: its sessions end first, then the task goes.
	{"stop sessions+DeleteTask", []studio.TaskEvent{studio.TaskEventDelete}, func(task *lifecycleTask) (bool, error) {
		if err := task.endOpenSessions(); err != nil {
			return false, err
		}
		err := task.repository.DeleteTask(task.ctx, task.task.ID)
		return err == nil, err
	}},
	{"InterruptRunning", []studio.TaskEvent{studio.TaskEventRestart}, func(task *lifecycleTask) (bool, error) {
		interrupted, err := task.repository.InterruptRunning(task.ctx, lifecycleAt)
		return slices.ContainsFunc(interrupted.Tasks, func(ended studio.Task) bool { return ended.ID == task.task.ID }), err
	}},
	{"ResumeTask", []studio.TaskEvent{studio.TaskEventResume}, func(task *lifecycleTask) (bool, error) {
		_, err := task.repository.ResumeTask(task.ctx, task.task.ID, lifecycleAt)
		return err == nil, err
	}},
}

// repositoryOutcome is what a write does to a task in a state for which studio.TaskTransitions has no move: the write
// takes and the task ends in state. guard names the check outside the repository that keeps the write from being made
// there.
type repositoryOutcome struct {
	took  bool
	state studio.TaskState
	guard string
}

// repositoryTakes are the writes the repository takes from a fixture although the table has no move for them; every
// other such write is refused and leaves the task as it was.
var repositoryTakes = map[string]repositoryOutcome{
	"queued / EndTask(failed)":                                   {true, studio.TaskStateFailed, "failTask 只在 StartNext 之後；afterPMTurn 只看 worker 結束過的任務"},
	"queued / ReportTask":                                        {true, studio.TaskStateReview, "Manager.report 拒絕 StartedAt 為 nil 的任務"},
	"running / ReportTask":                                       {true, studio.TaskStateReview, "Manager.report 拒絕 worker 還在跑的任務"},
	"needs_you / EndTask(failed)":                                {true, studio.TaskStateFailed, "afterPMTurn 只看 worker 已結束的任務；failTask 只在 StartNext 之後"},
	"needs_you / EndSession(done)":                               {true, studio.TaskStateWaitingNoWorker, "Manager.event 在有問題等擁有者時拒絕 done；settle 不結束等擁有者的 worker"},
	"needs_you / ReportTask":                                     {true, studio.TaskStateReview, "Manager.report 拒絕 worker 還在跑的任務"},
	"awaiting_report / Ask":                                      {true, studio.TaskStateWaitingNoWorker, "studio_ask 只有還在跑的 worker 叫得到（Manager.workerClosed）"},
	"waiting_no_worker / EndTask(failed)":                        {true, studio.TaskStateInterrupted, "沒有呼叫端：沒有 worker 就不會逾時或失敗，也不在 awaiting 裡"},
	"waiting_no_worker / ReportTask":                             {true, studio.TaskStateReview, "沒有擋：Manager.report 只看 ResultEventID、StartedAt 與有沒有 session 在跑"},
	"failed by its worker / ReportTask":                          {true, studio.TaskStateFailed, "沒有擋：回報存下並送協調者，任務仍是失敗"},
	"stopped / ReportTask":                                       {true, studio.TaskStateStopped, "沒有擋：回報存下並送協調者，任務仍是停止"},
	"interrupted while running / ReportTask":                     {true, studio.TaskStateInterrupted, "沒有擋：回報存下並送協調者；之後接續時 result_event_id 不清"},
	"interrupted while waiting for the owner / ReportTask":       {true, studio.TaskStateInterrupted, "沒有擋：同上"},
	"failed by a restart while awaiting its report / ReportTask": {true, studio.TaskStateFailed, "沒有擋：重啟前排給 PM 的 done 通知留在 studio_pm_queue，PM 重開後照樣交回報"},
}

// lifecycleStateOf is the lifecycle state of the task, studio.TaskStateDeleted when it is gone.
func lifecycleStateOf(t *testing.T, task *lifecycleTask) studio.TaskState {
	t.Helper()
	stored, err := task.repository.Task(task.ctx, task.task.ID)
	if errors.Is(err, studio.ErrNotFound) {
		return studio.TaskStateDeleted
	}
	if err != nil {
		t.Fatal(err)
	}
	sessions, err := task.repository.TaskSessions(task.ctx, task.task.ID)
	if err != nil {
		t.Fatal(err)
	}
	resumable, err := task.repository.Resumable(task.ctx, task.task.ID)
	if err != nil {
		t.Fatal(err)
	}
	return studio.TaskStateOf(stored, studio.TaskFacts{SessionOpen: slices.ContainsFunc(sessions, studio.Session.Running), Resumable: resumable})
}

// newLifecycleTask is a studio with a PM and one task brought by fixture to its state, in a copy of the migrated
// database template.
func newLifecycleTask(t *testing.T, template *gorm.DB, fixture lifecycleFixture) *lifecycleTask {
	t.Helper()
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "studio.db")
	if err := template.WithContext(ctx).Exec(`VACUUM INTO ?`, path).Error; err != nil {
		t.Fatal(err)
	}
	db, err := rdbms.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rdbms.Close(db) })
	repository := NewStudioRepository(db)
	row := repository.mustStudio(ctx, t, "一")
	task := &lifecycleTask{ctx: ctx, repository: repository, pm: repository.mustOpen(ctx, t, pm(row.ID))}
	task.task = repository.mustTask(ctx, t, row.ID, task.pm.ID, "整理 TODO")
	fixture.build(t, task)
	if got := lifecycleStateOf(t, task); got != fixture.state {
		t.Fatalf("fixture %q reaches %q, want %q", fixture.name, got, fixture.state)
	}
	return task
}

// Feature: 工作室任務狀態表對得上程式
//
//	Scenario: 從每個狀態做每個改任務狀態的寫入，結果與 domain/studio 的 TaskTransitions 一致
//	  Given 每個狀態一件任務（有的狀態用兩種走法到達），各在自己的暫存資料庫
//	  When 照呼叫端的做法做 StartNext、EndTask、Ask、Answer、結束 worker、ReportTask、CompleteTask、ReopenTask、停止、刪除、InterruptRunning、ResumeTask
//	  Then 表上有的轉換：寫入成功且任務到表上的狀態；表上沒有的：寫入被拒且任務不變，除非列在 repositoryTakes（寫入成功、到的狀態與列的一致，擋在 repository 外面）；表上每個轉換至少走過一次
func Test_StudioRepository_TaskLifecycle_MatchesTheTable(t *testing.T) {
	var mutex sync.Mutex
	covered := map[studio.Transition]bool{}
	used := map[string]bool{}
	_, template, _ := adviceDatabase(t)
	t.Run("writes", func(t *testing.T) {
		for _, fixture := range lifecycleFixtures {
			for _, write := range lifecycleWrites {
				key := fixture.name + " / " + write.name
				t.Run(key, func(t *testing.T) {
					t.Parallel()
					task := newLifecycleTask(t, template, fixture)
					took, err := write.run(task)
					got := lifecycleStateOf(t, task)

					var want []studio.TaskState
					for _, event := range write.events {
						want = append(want, studio.NextTaskStates(fixture.state, event)...)
					}
					outcome, listed := repositoryTakes[key]
					mutex.Lock()
					defer mutex.Unlock()
					switch {
					case len(want) > 0:
						if !took || !slices.Contains(want, got) {
							t.Errorf("took %v (%v), reached %q, the table says %v", took, err, got, want)
						}
						for _, event := range write.events {
							covered[studio.Transition{From: fixture.state, Event: event, To: got}] = true
						}
						if listed {
							t.Error("listed in repositoryTakes but the table has the move")
						}
					case listed:
						used[key] = true
						if took != outcome.took || got != outcome.state {
							t.Errorf("took %v (%v), reached %q; repositoryTakes says took %v, reached %q", took, err, got, outcome.took, outcome.state)
						}
					default:
						if took || got != fixture.state {
							t.Errorf("took %v (%v), reached %q; the table has no move, so it should be refused and stay %q", took, err, got, fixture.state)
						}
					}
				})
			}
		}
	})
	for key := range repositoryTakes {
		if !used[key] {
			t.Errorf("repositoryTakes lists %q, which no fixture and write make", key)
		}
	}
	for _, transition := range studio.TaskTransitions {
		if transition.From == studio.TaskStateNew {
			continue
		}
		if !covered[studio.Transition{From: transition.From, Event: transition.Event, To: transition.To}] {
			t.Errorf("no fixture and write make %s × %s → %s", transition.From, transition.Event, transition.To)
		}
	}
}

// Feature: 工作室任務狀態表對得上程式
//
//	Scenario: 新任務從開任務開始，是排隊中
//	  Given 一個有 PM 的工作室
//	  When CreateTask
//	  Then 任務是表上開任務到的狀態
func Test_StudioRepository_TaskLifecycle_CreateIsQueued(t *testing.T) {
	_, template, _ := adviceDatabase(t)
	task := newLifecycleTask(t, template, lifecycleFixture{name: "created", state: studio.TaskStateQueued, build: func(*testing.T, *lifecycleTask) {}})
	if got, want := lifecycleStateOf(t, task), studio.NextTaskStates(studio.TaskStateNew, studio.TaskEventCreate); !slices.Equal([]studio.TaskState{got}, want) {
		t.Errorf("a new task is %q, the table says %v", got, want)
	}
}
