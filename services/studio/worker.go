package studio

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"unicode/utf8"

	"telebrain/domain/studio"
	"telebrain/domain/untrusted"
	"telebrain/services/mcp"
)

// startQueued starts the queued tasks of a studio while it has free slots, oldest first, each with its worker, and
// returns those whose worker opened.
func (manager *Manager) startQueued(studioID int64) []studio.Task {
	var running []studio.Task
	for {
		manager.mutex.Lock()
		accepting := manager.accepting
		manager.mutex.Unlock()
		if !accepting {
			return running
		}
		started, found, err := manager.deps.Repo.StartNext(manager.store(), studioID, manager.options.Limits, manager.now())
		if err != nil {
			slog.WarnContext(manager.work(), "could not start a queued studio task", "studio", studioID, "error", err)
			return running
		}
		if !found {
			return running
		}
		prompt, again := manager.firstPrompt(started)
		if _, _, _, err := manager.open(started.Worker, kindWorker, prompt, again); err != nil && !errors.Is(err, errStoppedWhileOpening) {
			summary := oneLine("worker 沒能開起來："+err.Error(), studio.MaxSummaryChars)
			manager.failTask(started.Task, summary)
		} else if err == nil {
			running = append(running, started.Task)
		}
	}
}

// firstPrompt is the first prompt of the worker of a started task, and what it goes on with: nothing for a new task; for
// one a restart interrupted or the owner stopped, the agent session of its last worker, or a new one that is told the steps and the last
// event of that worker.
func (manager *Manager) firstPrompt(started studio.Started) (func(studio.Access) string, *resumption) {
	ctx := manager.store()
	fresh := func(access studio.Access) string {
		return studio.WorkerPrompt(untrusted.Of(started.Task.TaskText), access)
	}
	sessions, err := manager.deps.Repo.TaskSessions(ctx, started.Task.ID)
	if err != nil {
		slog.WarnContext(ctx, "could not read the earlier workers of a studio task", "task", started.Task.ID, "error", err)
		return fresh, nil
	}
	earlier := mainWorker(sessions, started.Worker.ID)
	if earlier == nil {
		return fresh, nil
	}
	history := manager.historyOf(ctx, started.Task.ID, earlier.ID)
	if earlier.Status == studio.SessionDone {
		return manager.reopenedPrompt(ctx, started.Task, *earlier, history)
	}
	why, suffix, continued := history.why, "", studio.ContinuePrompt
	// it waited for the owner on a question whose options were not kept
	askAgain := history.answered == "" && history.unanswered != ""
	switch {
	case history.answered != "":
		suffix = manager.keptAnswer(ctx, started.Task.ID, earlier.ID, history.answered)
	case askAgain:
		continued = studio.AskAgainPrompt
	}
	otherwise := func(access studio.Access) string {
		prompt := studio.ResumedWorkerPrompt(why, started.Task, untrusted.Of(history.last), access) + suffix
		if askAgain {
			prompt += studio.AskAgainNote(why, untrusted.Of(history.unanswered))
		}
		return prompt
	}
	if earlier.ACPSessionID == nil {
		return otherwise, nil
	}
	again := &resumption{agentSessionID: *earlier.ACPSessionID, otherwise: otherwise}
	return func(access studio.Access) string { return continued(why, access) + suffix }, again
}

// reopenedPrompt is firstPrompt for a task the owner wants more of after its worker earlier ended done: the agent session
// of that worker is resumed with studio.ReopenedPrompt, or a new one gets studio.ReopenedWorkerPrompt; either ends with
// the owner's words, the newest owner line kept in the output of that worker after it ended, or ownerWordsOfSummary of
// the summary of the queued event once the output is pruned.
func (manager *Manager) reopenedPrompt(ctx context.Context, task studio.Task, earlier studio.Session, history interruption) (func(studio.Access) string, *resumption) {
	words := ownerWordsOfSummary(history.reopened)
	if line, ok := manager.ownerLineAfter(ctx, task.ID, earlier); ok {
		words = studio.OwnerToWorkerPrompt(line)
	}
	suffix := "\n\n" + words
	otherwise := func(access studio.Access) string {
		return studio.ReopenedWorkerPrompt(task, untrusted.Of(history.last), access) + suffix
	}
	if earlier.ACPSessionID == nil {
		return otherwise, nil
	}
	again := &resumption{agentSessionID: *earlier.ACPSessionID, otherwise: otherwise}
	return func(access studio.Access) string { return studio.ReopenedPrompt(access) + suffix }, again
}

// ownerLineAfter is the newest owner line in the output of a worker session written after the session ended; false
// when there is none.
func (manager *Manager) ownerLineAfter(ctx context.Context, taskID int64, session studio.Session) (string, bool) {
	entries, err := manager.deps.Repo.Logs(ctx, taskID, 0, studio.MaxLogLines)
	if err != nil {
		slog.WarnContext(ctx, "could not read the owner words of a reopened studio task", "task", taskID, "error", err)
		return "", false
	}
	for index := len(entries) - 1; index >= 0; index-- {
		entry := entries[index]
		if entry.SessionID == session.ID && entry.Kind == studio.LogOwner && session.EndedAt != nil && !entry.CreatedAt.Before(*session.EndedAt) {
			return entry.Body, true
		}
	}
	return "", false
}

// interruption is what the events of a task tell the worker that goes on after the interrupted or stopped one.
type interruption struct {
	// why is what ended the task last.
	why studio.Break
	// last is the summary of the last event of the earlier worker.
	last string
	// answered is the summary of the answer the owner gave after the earlier worker ended, "" for none.
	answered string
	// unanswered is the summary of the question the owner has not answered, "" for none.
	unanswered string
	// reopened is the summary of the newest queued event, which holds the owner's words for a reopened task.
	reopened string
}

func (manager *Manager) historyOf(ctx context.Context, taskID, sessionID int64) interruption {
	history := interruption{last: "（沒有）"}
	events, err := manager.deps.Repo.TaskEvents(ctx, taskID)
	if err != nil {
		slog.WarnContext(ctx, "could not read the events of a resumed studio task", "task", taskID, "error", err)
		return history
	}
	interrupted := false
	for _, event := range events {
		ending := event.Kind == studio.EventInterrupted || event.Kind == studio.EventStopped
		if event.SessionID == sessionID && !ending {
			history.last = event.Summary
		}
		switch {
		case event.Kind == studio.EventAsked:
			history.unanswered = event.Summary
		case event.Kind == studio.EventAnswered:
			history.unanswered = ""
			if interrupted {
				history.answered = event.Summary
			}
		case ending && event.SessionID == sessionID:
			interrupted, history.why = true, studio.BreakRestart
			if event.Kind == studio.EventStopped {
				history.why = studio.BreakStopped
			}
		// the task itself was stopped, also while it was queued again
		case event.Kind == studio.EventStopped && event.SessionID == 0:
			history.why = studio.BreakStopped
		case event.Kind == studio.EventQueued:
			history.reopened = event.Summary
		}
	}
	return history
}

// mainWorker is the newest worker session of a task among sessions, leaving out the session except and the sub-workers,
// whose parent is a session of the same task; nil when there is none.
func mainWorker(sessions []studio.Session, except int64) *studio.Session {
	ofTask := map[int64]bool{}
	for _, row := range sessions {
		ofTask[row.ID] = true
	}
	var found *studio.Session
	for _, row := range sessions {
		sub := row.ParentID != nil && ofTask[*row.ParentID]
		if row.Role == studio.RoleWorker && !sub && row.ID != except && (found == nil || row.ID > found.ID) {
			found = &row
		}
	}
	return found
}

// keptAnswer is what the worker is to be told of an answer given after the worker session was interrupted, as the end of
// a prompt: the newest owner line in the output of that session, or answerOfSummary of summary once the output is pruned.
func (manager *Manager) keptAnswer(ctx context.Context, taskID, sessionID int64, summary string) string {
	entries, err := manager.deps.Repo.Logs(ctx, taskID, 0, studio.MaxLogLines)
	if err != nil {
		slog.WarnContext(ctx, "could not read the answer of a resumed studio task", "task", taskID, "error", err)
	}
	for index := len(entries) - 1; index >= 0; index-- {
		if entries[index].SessionID == sessionID && entries[index].Kind == studio.LogOwner {
			return "\n\n" + entries[index].Body
		}
	}
	return "\n\n" + answerOfSummary(summary)
}

// ResumeTask puts a stopped task or one a restart interrupted back in the queue, tells the PM and starts it when the studio has room
// and is not paused. ErrNotRunning, studio.ErrNotFound and *studio.NotResumableError otherwise.
func (manager *Manager) ResumeTask(ctx context.Context, taskID int64) (studio.Task, error) {
	if _, err := manager.baseContext(); err != nil {
		return studio.Task{}, err
	}
	before, err := manager.deps.Repo.Task(ctx, taskID)
	if err != nil {
		return studio.Task{}, err
	}
	task, err := manager.deps.Repo.ResumeTask(ctx, taskID, manager.now())
	if err != nil {
		return studio.Task{}, err
	}
	manager.enqueue(task.StudioID, item{text: studio.ResumedNotice(before.Status, task)})
	manager.startQueued(task.StudioID)
	return manager.deps.Repo.Task(ctx, taskID)
}

// failTask marks a task failed and tells the PM.
func (manager *Manager) failTask(task studio.Task, summary string) {
	if _, err := manager.deps.Repo.EndTask(manager.store(), task.ID, studio.TaskFailed, studio.Event{
		StudioID: task.StudioID, Kind: studio.EventFailed, Summary: summary, CreatedAt: manager.now(),
	}, manager.now()); err != nil {
		slog.WarnContext(manager.work(), "could not fail a studio task", "task", task.ID, "error", err)
	}
	manager.enqueue(task.StudioID, item{text: studio.TaskEventPrompt(task, studio.EventFailed, untrusted.Of(summary))})
}

// push queues a prompt for a worker or sub-worker and runs its queue when it is not running; false for one that ended.
func (manager *Manager) push(session *live, prompt string) bool {
	manager.mutex.Lock()
	defer manager.mutex.Unlock()
	if session.ended {
		return false
	}
	session.queue = append(session.queue, prompt)
	manager.startPumpLocked(session)
	return true
}

// pumpWorker gives a worker or sub-worker its prompts one turn at a time, and decides what follows when none waits.
func (manager *Manager) pumpWorker(session *live) {
	defer manager.group.Done()
	for {
		manager.mutex.Lock()
		if session.ended || len(session.queue) == 0 {
			session.pumping = false
			manager.mutex.Unlock()
			manager.settle(session)
			return
		}
		prompt := session.queue[0]
		session.queue = session.queue[1:]
		manager.mutex.Unlock()
		_, err := manager.turn(session, prompt)
		if manager.isEnded(session) {
			manager.mutex.Lock()
			session.pumping = false
			manager.mutex.Unlock()
			return
		}
		if err != nil {
			manager.failSession(session, "worker 失敗："+oneLine(err.Error(), studio.MaxSummaryChars-len([]rune("worker 失敗："))), false)
			return
		}
		manager.mutex.Lock()
		done := session.doneKnown
		manager.mutex.Unlock()
		if done {
			manager.finishSession(session)
			return
		}
	}
}

// settle decides what follows a worker that has nothing to do: a sub-worker ends; a worker keeps waiting while its task
// waits for the owner or a sub-worker runs, and ends otherwise.
func (manager *Manager) settle(session *live) {
	if manager.isEnded(session) {
		return
	}
	if session.kind == kindWorker {
		task, err := manager.deps.Repo.Task(manager.store(), session.taskID())
		if err != nil {
			slog.WarnContext(manager.work(), "could not read the task of a studio worker", "session", session.row.ID, "error", err)
			return
		}
		if task.Status == studio.TaskNeedsYou || len(manager.childrenOf(session)) > 0 {
			return
		}
	}
	manager.mutex.Lock()
	busy := session.pumping || len(session.queue) > 0
	manager.mutex.Unlock()
	if !busy {
		manager.finishSession(session)
	}
}

// finishSession ends a worker or sub-worker that is done: its sub-workers stop, and its parent or the PM is told. A
// worker leaves its task waiting for the PM's report and frees its slot.
func (manager *Manager) finishSession(session *live) {
	manager.stopTree(session, "上層 worker 已結束")
	manager.mutex.Lock()
	summary, known := session.doneSummary, session.doneKnown
	manager.mutex.Unlock()
	var last *studio.Event
	if !known {
		summary = "完成"
		last = &studio.Event{Kind: studio.EventDone, Summary: summary}
	}
	if session.kind == kindSub {
		if !manager.isEnded(session) {
			manager.tellParent(session, studio.EventDone, summary)
		}
		manager.conclude(session, studio.SessionDone, last, false)
		return
	}
	if !manager.conclude(session, studio.SessionDone, last, false) {
		return
	}
	task, err := manager.deps.Repo.Task(manager.store(), session.taskID())
	if err == nil {
		manager.enqueue(task.StudioID, item{text: studio.TaskEventPrompt(task, studio.EventDone, untrusted.Of(summary)), doneTask: task.ID})
	}
	manager.startQueued(session.row.StudioID)
}

// failSession ends a worker or sub-worker that failed or timed out: its sub-workers stop; a sub-worker tells its parent,
// a worker fails its task, tells the PM and frees its slot.
func (manager *Manager) failSession(session *live, summary string, abort bool) {
	manager.stopTree(session, "上層 worker 已結束")
	if session.kind == kindSub {
		if !manager.isEnded(session) {
			manager.tellParent(session, studio.EventFailed, summary)
		}
		manager.conclude(session, studio.SessionFailed, &studio.Event{Kind: studio.EventFailed, Summary: summary}, abort)
		return
	}
	if !manager.conclude(session, studio.SessionFailed, nil, abort) {
		return
	}
	task, err := manager.deps.Repo.Task(manager.store(), session.taskID())
	if err != nil {
		slog.WarnContext(manager.work(), "could not read the task of a failed studio worker", "session", session.row.ID, "error", err)
		return
	}
	if _, err := manager.deps.Repo.EndTask(manager.store(), task.ID, studio.TaskFailed, studio.Event{
		StudioID: task.StudioID, SessionID: session.row.ID, Kind: studio.EventFailed, Summary: summary, CreatedAt: manager.now(),
	}, manager.now()); err != nil {
		slog.WarnContext(manager.work(), "could not fail a studio task", "task", task.ID, "error", err)
	}
	manager.enqueue(task.StudioID, item{text: studio.TaskEventPrompt(task, studio.EventFailed, untrusted.Of(summary))})
	manager.startQueued(session.row.StudioID)
}

// tellParent pushes an event of a sub-worker to the worker that opened it.
func (manager *Manager) tellParent(sub *live, kind studio.EventKind, summary string) {
	manager.mutex.Lock()
	parent := manager.sessions[*sub.row.ParentID]
	manager.mutex.Unlock()
	if parent != nil {
		manager.push(parent, studio.SubEventPrompt(sub.row.ID, kind, untrusted.Of(summary)))
	}
}

// workerOf is the live worker of a task, nil when it has none.
func (manager *Manager) workerOf(taskID int64) *live {
	manager.mutex.Lock()
	defer manager.mutex.Unlock()
	for _, session := range manager.sessions {
		if session.kind == kindWorker && session.taskID() == taskID && !session.ended {
			return session
		}
	}
	return nil
}

// toWorker sends a prompt to the worker of a running task, or of a task that waits for the owner, where it counts as the
// answer; summary is the answered event of such a task. A task in another status is a *studio.TaskStatusError, and one
// whose worker ended is studio.ErrWorkerEnded.
func (manager *Manager) toWorker(ctx context.Context, task studio.Task, prompt, summary string) (studio.Task, *live, error) {
	return manager.sendWorker(ctx, task, prompt, true, summary)
}

// sendWorker gives the worker of an open task its next prompt; answers clears the question of a task that waits for
// the owner, with summary as the answered event.
func (manager *Manager) sendWorker(ctx context.Context, task studio.Task, prompt string, answers bool, summary string) (studio.Task, *live, error) {
	if !task.Status.Open() {
		return studio.Task{}, nil, &studio.TaskStatusError{Status: task.Status}
	}
	worker := manager.workerOf(task.ID)
	if worker == nil {
		if task.Status == studio.TaskNeedsYou && answers {
			// a resumed task that waits for the owner; no worker is returned
			answered, err := manager.answerResumed(ctx, task, nil, summary, prompt)
			return answered, nil, err
		}
		return studio.Task{}, nil, studio.ErrWorkerEnded
	}
	if task.Status != studio.TaskNeedsYou || !answers {
		if !manager.push(worker, prompt) {
			return studio.Task{}, nil, studio.ErrWorkerEnded
		}
		return task, worker, nil
	}
	answered, err := manager.answerThenPush(worker, prompt, func() (studio.Task, error) {
		return manager.deps.Repo.Answer(ctx, task.ID, nil, summary, manager.now())
	})
	if err != nil {
		return studio.Task{}, nil, err
	}
	return answered, worker, nil
}

// answerThenPush clears the question of a worker's task with answer and queues prompt for the worker as one step: under
// the manager lock the worker cannot end or start its next turn in between, so it reads the task running when the
// prompt arrives, and a failed write sends it nothing. studio.ErrWorkerEnded for a worker that has ended.
func (manager *Manager) answerThenPush(worker *live, prompt string, answer func() (studio.Task, error)) (studio.Task, error) {
	manager.mutex.Lock()
	defer manager.mutex.Unlock()
	if worker.ended {
		return studio.Task{}, studio.ErrWorkerEnded
	}
	task, err := answer()
	if err != nil {
		return studio.Task{}, err
	}
	worker.queue = append(worker.queue, prompt)
	manager.startPumpLocked(worker)
	return task, nil
}

func (manager *Manager) workerClosed(session *live) string {
	if manager.isEnded(session) {
		return "錯誤：這個 worker 已經結束。"
	}
	return ""
}

// steps is studio_steps of a worker.
func (manager *Manager) steps(ctx context.Context, worker *live, arguments mcp.StudioStepsArguments) string {
	if refusal := manager.workerClosed(worker); refusal != "" {
		return refusal
	}
	steps := make([]studio.Step, 0, len(arguments.Steps))
	for _, step := range arguments.Steps {
		steps = append(steps, studio.Step{Text: step.Text, Mark: studio.StepMark(strings.TrimSpace(step.Mark))})
	}
	cleaned, err := studio.CleanSteps(steps)
	if err == nil && len(cleaned) == 0 {
		err = studio.ErrSteps
	}
	if err != nil {
		return "錯誤：" + err.Error() + "。"
	}
	if _, err := manager.deps.Repo.SetSteps(context.WithoutCancel(ctx), worker.taskID(), worker.row.ID, cleaned, manager.now()); err != nil {
		return "錯誤：" + err.Error() + "。"
	}
	return fmt.Sprintf("步驟已更新，共 %d 步。", len(cleaned))
}

// event is studio_event of a worker or a sub-worker: stored, and pushed to the PM or to the parent worker. A done event
// reaches them when the session ends.
func (manager *Manager) event(ctx context.Context, session *live, arguments mcp.StudioEventArguments) string {
	kind := studio.EventKind(strings.TrimSpace(arguments.Kind))
	if kind != studio.EventProgress && kind != studio.EventBlocked && kind != studio.EventDone {
		return "錯誤：kind 只能是 progress、blocked 或 done。"
	}
	summary := strings.TrimSpace(arguments.Summary)
	if length := utf8.RuneCountInString(summary); length < 1 || length > studio.MaxSummaryChars {
		return fmt.Sprintf("錯誤：summary 必須是 1 到 %d 字。", studio.MaxSummaryChars)
	}
	if refusal := manager.workerClosed(session); refusal != "" {
		return refusal
	}
	if kind == studio.EventDone && session.kind == kindWorker {
		if task, err := manager.deps.Repo.Task(context.WithoutCancel(ctx), session.taskID()); err == nil && task.Status == studio.TaskNeedsYou {
			return "錯誤：你的問題還在等擁有者回答，答案來了再交 done。"
		}
	}
	if _, err := manager.deps.Repo.AppendEvent(context.WithoutCancel(ctx), studio.Event{
		StudioID: session.row.StudioID, SessionID: session.row.ID, TaskID: session.row.TaskID, Kind: kind, Summary: summary, CreatedAt: manager.now(),
	}); err != nil {
		slog.WarnContext(ctx, "could not store a studio worker event", "session", session.row.ID, "error", err)
		return "錯誤：事件沒有存進去，請再試一次。"
	}
	switch kind {
	case studio.EventBlocked:
		manager.setStatus(session, studio.SessionBlocked)
	case studio.EventProgress:
		manager.setStatus(session, studio.SessionRunning)
	case studio.EventDone:
		manager.mutex.Lock()
		session.doneKnown, session.doneSummary = true, summary
		manager.mutex.Unlock()
		return "已記錄；這個回合結束後你就會關閉，結果交給 PM。"
	}
	if session.kind == kindSub {
		manager.tellParent(session, kind, summary)
		return "事件已記錄，已推給開你的 worker。"
	}
	task, err := manager.deps.Repo.Task(context.WithoutCancel(ctx), session.taskID())
	if err != nil {
		return "錯誤：讀不到任務：" + err.Error()
	}
	if kind == studio.EventProgress {
		manager.enqueue(task.StudioID, item{text: studio.TaskEventPrompt(task, kind, untrusted.Of(summary)), passive: true})
		return "事件已記錄；PM 下一次有事要處理時會一起看到。"
	}
	manager.enqueue(task.StudioID, item{text: studio.TaskEventPrompt(task, kind, untrusted.Of(summary))})
	return "事件已記錄，已推給 PM。"
}

// ask is studio_ask of a worker.
func (manager *Manager) ask(ctx context.Context, worker *live, arguments mcp.StudioAskArguments) string {
	if refusal := manager.workerClosed(worker); refusal != "" {
		return refusal
	}
	manager.mutex.Lock()
	done := worker.doneKnown
	manager.mutex.Unlock()
	if done {
		return "錯誤：你已經交了 done，不能再問擁有者。"
	}
	options := make([]studio.Option, 0, len(arguments.Options))
	for _, option := range arguments.Options {
		options = append(options, studio.Option{Label: option.Label, Desc: option.Description})
	}
	question, options, err := studio.CleanQuestion(arguments.Question, options)
	if err != nil {
		return "錯誤：" + err.Error() + "。"
	}
	task, err := manager.deps.Repo.Ask(context.WithoutCancel(ctx), worker.taskID(), worker.row.ID, question, options, manager.now())
	if err != nil {
		return "錯誤：" + err.Error() + "。"
	}
	manager.enqueue(task.StudioID, item{text: studio.AskedPrompt(task)})
	if task.FromCoordinator() {
		manager.notify()
	}
	return "問題已送給擁有者。請結束這個回合；答案會以下一個訊息送來，等待的時間不算進你的時限。"
}

// askPM is studio_ask_pm of a worker: its question goes to the PM, whose answer comes back as a later prompt.
func (manager *Manager) askPM(ctx context.Context, worker *live, arguments mcp.StudioAskPMArguments) string {
	if refusal := manager.workerClosed(worker); refusal != "" {
		return refusal
	}
	question, err := studio.CleanPMQuestion(arguments.Question)
	if err != nil {
		return "錯誤：" + err.Error() + "。"
	}
	task, err := manager.deps.Repo.Task(context.WithoutCancel(ctx), worker.taskID())
	if err != nil {
		return "錯誤：讀不到任務：" + err.Error()
	}
	manager.enqueue(task.StudioID, item{text: studio.AskPMPrompt(task, untrusted.Of(question))})
	return "問題已送給 PM。它只回答查得到的事實，答案會以下一個訊息送來；要擁有者決定的事請用 studio_ask。"
}

// spawn is studio_spawn of a worker: a sub-worker of the same task.
func (manager *Manager) spawn(ctx context.Context, worker *live, arguments mcp.StudioSpawnArguments) string {
	if refusal := manager.workerClosed(worker); refusal != "" {
		return refusal
	}
	task, err := studio.CleanTask(arguments.Task)
	if err != nil {
		return "錯誤：" + err.Error() + "。"
	}
	if err := manager.checkModel(ctx, arguments.Model, arguments.Effort); err != nil {
		return "錯誤：" + err.Error() + "。"
	}
	row, err := manager.deps.Repo.OpenSession(context.WithoutCancel(ctx), studio.NewSession{
		StudioID: worker.row.StudioID, Role: studio.RoleWorker, ParentID: &worker.row.ID, TaskID: worker.row.TaskID, TaskText: task,
		Model: trimmed(arguments.Model), Effort: trimmed(arguments.Effort),
	}, manager.now())
	if errors.Is(err, studio.ErrParentEnded) {
		return "錯誤：這個 worker 已經結束，不能再開子 worker。"
	}
	if err != nil {
		return "錯誤：開不了子 worker：" + err.Error()
	}
	sub, _, _, err := manager.open(row, kindSub, func(access studio.Access) string { return studio.SubWorkerPrompt(untrusted.Of(task), access) }, nil)
	if errors.Is(err, errParentGone) || errors.Is(err, errStoppedWhileOpening) {
		return "錯誤：這個 worker 已經結束，不能再開子 worker。"
	}
	if err != nil {
		return "錯誤：開不了子 worker：" + err.Error()
	}
	manager.record(sub, studio.EventStarted, "子 worker 開始")
	return fmt.Sprintf("已開子 worker %d，它做完或卡住會主動通知你。", row.ID)
}
