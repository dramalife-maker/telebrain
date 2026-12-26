package studio

// TaskState is where a task stands in its lifecycle: the stored status, told apart further by whether its worker
// session runs, whether it has a report, whether the owner marked it complete, and whether a restart interrupted its
// last worker. TaskStateOf derives it; it is never stored.
type TaskState string

// States of a task's lifecycle. TaskStateNew is before the task exists and TaskStateDeleted after it is gone.
const (
	TaskStateNew TaskState = "new"
	// TaskStateQueued is status queued.
	TaskStateQueued TaskState = "queued"
	// TaskStateRunning is status running with a worker session that has not ended.
	TaskStateRunning TaskState = "running"
	// TaskStateNeedsYou is status needs_you with a worker session that has not ended.
	TaskStateNeedsYou TaskState = "needs_you"
	// TaskStateAwaitingReport is status running whose worker ended and which has no report.
	TaskStateAwaitingReport TaskState = "awaiting_report"
	// TaskStateWaitingNoWorker is status needs_you with no session that has not ended: a resumed task whose question
	// came back.
	TaskStateWaitingNoWorker TaskState = "waiting_no_worker"
	// TaskStateReview is status done without a completion time (Task.Reviewing).
	TaskStateReview TaskState = "review"
	// TaskStateCompleted is status done with a completion time.
	TaskStateCompleted TaskState = "completed"
	// TaskStateFailed is status failed that ResumeTask refuses.
	TaskStateFailed TaskState = "failed"
	// TaskStateInterrupted is status failed that ResumeTask takes: a restart interrupted its last worker.
	TaskStateInterrupted TaskState = "interrupted"
	// TaskStateStopped is status stopped; ResumeTask takes it.
	TaskStateStopped TaskState = "stopped"
	TaskStateDeleted TaskState = "deleted"
)

// TaskStates are the states a task can be in while it exists, in the order the statechart lists them.
var TaskStates = []TaskState{
	TaskStateQueued, TaskStateRunning, TaskStateNeedsYou, TaskStateAwaitingReport, TaskStateWaitingNoWorker,
	TaskStateReview, TaskStateCompleted, TaskStateFailed, TaskStateInterrupted, TaskStateStopped,
}

// TaskStateNames are the names of the states in the statechart.
var TaskStateNames = map[TaskState]string{
	TaskStateQueued:          "排隊中",
	TaskStateRunning:         "進行中（worker 在跑）",
	TaskStateNeedsYou:        "等擁有者回答",
	TaskStateAwaitingReport:  "等 PM 回報（worker 已結束）",
	TaskStateWaitingNoWorker: "等擁有者回答（接續後，沒有 worker）",
	TaskStateReview:          "可以標完成",
	TaskStateCompleted:       "已完成",
	TaskStateFailed:          "失敗",
	TaskStateInterrupted:     "被重啟中斷（可接續）",
	TaskStateStopped:         "已停止（可接續）",
	TaskStateDeleted:         "已刪除",
}

// TaskFacts are what TaskStateOf needs besides the task row: whether a session of the task has not ended, and whether
// ResumeTask would take it.
type TaskFacts struct {
	SessionOpen bool
	Resumable   bool
}

// TaskStateOf is the lifecycle state of a stored task.
func TaskStateOf(task Task, facts TaskFacts) TaskState {
	switch task.Status {
	case TaskQueued:
		return TaskStateQueued
	case TaskRunning:
		if facts.SessionOpen {
			return TaskStateRunning
		}
		return TaskStateAwaitingReport
	case TaskNeedsYou:
		if facts.SessionOpen {
			return TaskStateNeedsYou
		}
		return TaskStateWaitingNoWorker
	case TaskDone:
		if task.CompletedAt == nil {
			return TaskStateReview
		}
		return TaskStateCompleted
	case TaskFailed:
		if facts.Resumable {
			return TaskStateInterrupted
		}
		return TaskStateFailed
	case TaskStopped:
		return TaskStateStopped
	}
	return ""
}

// TaskEvent is what moves a task from one state to another.
type TaskEvent string

// Events of a task's lifecycle.
const (
	TaskEventCreate       TaskEvent = "create"
	TaskEventStart        TaskEvent = "start"
	TaskEventOpenFailed   TaskEvent = "open_failed"
	TaskEventAsk          TaskEvent = "ask"
	TaskEventAnswer       TaskEvent = "answer"
	TaskEventWorkerDone   TaskEvent = "worker_done"
	TaskEventWorkerFailed TaskEvent = "worker_failed"
	TaskEventReport       TaskEvent = "report"
	TaskEventNoReport     TaskEvent = "no_report"
	TaskEventComplete     TaskEvent = "complete"
	TaskEventReopen       TaskEvent = "reopen"
	TaskEventStop         TaskEvent = "stop"
	TaskEventDelete       TaskEvent = "delete"
	TaskEventRestart      TaskEvent = "restart"
	TaskEventResume       TaskEvent = "resume"
)

// TaskEventNames are the names of the events in the statechart.
var TaskEventNames = map[TaskEvent]string{
	TaskEventCreate:       "PM 開任務（studio_task_new）",
	TaskEventStart:        "開始",
	TaskEventOpenFailed:   "worker 開不起來",
	TaskEventAsk:          "worker 問擁有者（studio_ask）",
	TaskEventAnswer:       "擁有者回答（按鈕、任務頁、Mini App、PM 轉述擁有者在工作室說的話）",
	TaskEventWorkerDone:   "worker 結束（done）",
	TaskEventWorkerFailed: "worker 失敗或逾時",
	TaskEventReport:       "PM 交回報（studio_report）",
	TaskEventNoReport:     "提醒後仍沒交回報",
	TaskEventComplete:     "擁有者標為完成",
	TaskEventReopen:       "擁有者在任務頁要接著做",
	TaskEventStop:         "擁有者停止（任務頁，或請協調者停）",
	TaskEventDelete:       "擁有者刪除（先停掉 worker）",
	TaskEventRestart:      "程式重啟",
	TaskEventResume:       "擁有者按接續",
}

// Transition is one allowed move: Event takes a task in From to To when Guard holds (empty for always). Code names the
// repository write that stores it and the function that calls it.
type Transition struct {
	From  TaskState
	Event TaskEvent
	To    TaskState
	Guard string
	Code  string
}

// Code of the transitions.
const (
	codeCreate     = "Repository.CreateTask ← Manager.taskNew"
	codeStart      = "Repository.StartNext ← Manager.startQueued"
	codeOpenFailed = "Repository.EndTask(failed) ← Manager.startQueued → failTask"
	codeAsk        = "Repository.Ask ← Manager.ask"
	codeAnswer     = "Repository.Answer ← Manager.Answer、AnswerDecision、sendWorker → answerThenPush"
	codeAnswerNone = "Repository.Answer ← Manager.Answer、AnswerDecision、sendWorker → answerResumed"
	codeWorkerDone = "Repository.EndSession(done) ← Manager.finishSession → conclude"
	codeFailed     = "Repository.EndTask(failed) ← Manager.failSession（pumpWorker、CheckTimeouts）"
	codeReport     = "Repository.ReportTask ← Manager.report"
	codeNoReport   = "Repository.EndTask(failed) ← Manager.afterPMTurn"
	codeComplete   = "Repository.CompleteTask ← Manager.CompleteTask"
	codeReopen     = "Repository.ReopenTask ← Manager.OwnerToTask → reopen"
	codeStop       = "Repository.StopTask ← Manager.stop（StopTask、StudioStop）"
	codeDelete     = "Repository.DeleteTask ← Manager.DeleteTask（stopSessions 先停）"
	codeRestart    = "Repository.InterruptRunning ← Manager.Recover"
	codeRestartPM  = "Repository.InterruptRunning ← Manager.Recover；Manager.Start → doneAgain"
	codeResume     = "Repository.ResumeTask ← Manager.ResumeTask"
)

// TaskTransitions are every move a task can make. A pair of state and event that is not listed leaves the task as it
// is: the write is refused or changes nothing.
var TaskTransitions = []Transition{
	{TaskStateNew, TaskEventCreate, TaskStateQueued, "", codeCreate},

	{TaskStateQueued, TaskEventStart, TaskStateRunning, "有空位、工作室沒暫停", codeStart},
	{TaskStateQueued, TaskEventStop, TaskStateStopped, "", codeStop},

	{TaskStateRunning, TaskEventOpenFailed, TaskStateFailed, "", codeOpenFailed},
	{TaskStateRunning, TaskEventAsk, TaskStateNeedsYou, "", codeAsk},
	{TaskStateRunning, TaskEventWorkerDone, TaskStateAwaitingReport, "", codeWorkerDone},
	{TaskStateRunning, TaskEventWorkerFailed, TaskStateFailed, "", codeFailed},
	{TaskStateRunning, TaskEventStop, TaskStateStopped, "", codeStop},
	{TaskStateRunning, TaskEventRestart, TaskStateInterrupted, "", codeRestart},

	{TaskStateNeedsYou, TaskEventAnswer, TaskStateRunning, "", codeAnswer},
	{TaskStateNeedsYou, TaskEventWorkerFailed, TaskStateFailed, "", codeFailed},
	{TaskStateNeedsYou, TaskEventStop, TaskStateStopped, "", codeStop},
	{TaskStateNeedsYou, TaskEventRestart, TaskStateInterrupted, "", codeRestart},

	{TaskStateAwaitingReport, TaskEventReport, TaskStateReview, "", codeReport},
	{TaskStateAwaitingReport, TaskEventNoReport, TaskStateFailed, "", codeNoReport},
	{TaskStateAwaitingReport, TaskEventRestart, TaskStateAwaitingReport, "PM 再收到一次 done 事件", codeRestartPM},

	{TaskStateWaitingNoWorker, TaskEventAnswer, TaskStateQueued, "", codeAnswerNone},
	{TaskStateWaitingNoWorker, TaskEventStop, TaskStateStopped, "", codeStop},

	{TaskStateReview, TaskEventComplete, TaskStateCompleted, "", codeComplete},
	{TaskStateReview, TaskEventReopen, TaskStateQueued, "", codeReopen},

	{TaskStateInterrupted, TaskEventResume, TaskStateQueued, "中斷時沒有問題在等", codeResume},
	{TaskStateInterrupted, TaskEventResume, TaskStateWaitingNoWorker, "中斷時有問題在等擁有者", codeResume},

	{TaskStateStopped, TaskEventResume, TaskStateQueued, "停止時沒有問題在等", codeResume},
	{TaskStateStopped, TaskEventResume, TaskStateWaitingNoWorker, "停止時有問題在等擁有者", codeResume},

	{TaskStateQueued, TaskEventDelete, TaskStateDeleted, "", codeDelete},
	{TaskStateRunning, TaskEventDelete, TaskStateDeleted, "", codeDelete},
	{TaskStateNeedsYou, TaskEventDelete, TaskStateDeleted, "", codeDelete},
	{TaskStateAwaitingReport, TaskEventDelete, TaskStateDeleted, "", codeDelete},
	{TaskStateWaitingNoWorker, TaskEventDelete, TaskStateDeleted, "", codeDelete},
	{TaskStateReview, TaskEventDelete, TaskStateDeleted, "", codeDelete},
	{TaskStateCompleted, TaskEventDelete, TaskStateDeleted, "", codeDelete},
	{TaskStateFailed, TaskEventDelete, TaskStateDeleted, "", codeDelete},
	{TaskStateInterrupted, TaskEventDelete, TaskStateDeleted, "", codeDelete},
	{TaskStateStopped, TaskEventDelete, TaskStateDeleted, "", codeDelete},
}

// NextTaskStates are the states event can take a task in from to; none when the table has no such move. Resume has two:
// the queue, or waiting for the owner again when the task had an open question when it was interrupted or stopped.
func NextTaskStates(from TaskState, event TaskEvent) []TaskState {
	var next []TaskState
	for _, transition := range TaskTransitions {
		if transition.From == from && transition.Event == event {
			next = append(next, transition.To)
		}
	}
	return next
}

// TaskTransitionAllowed reports whether event may take a task in from to to.
func TaskTransitionAllowed(from TaskState, event TaskEvent, to TaskState) bool {
	for _, transition := range TaskTransitions {
		if transition.From == from && transition.Event == event && transition.To == to {
			return true
		}
	}
	return false
}
