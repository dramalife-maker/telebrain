package studio

import (
	"context"
	"log/slog"
	"slices"
	"strings"

	"telebrain/domain/studio"
	"telebrain/domain/untrusted"
)

// Answer answers the open question of a task with option choice, counted from 0: the worker gets the label as its next
// prompt, the PM conversation an owner line with it, and the PM a notice. studio.ErrNoQuestion when the task has none,
// studio.ErrChoice for a number with no option.
func (manager *Manager) Answer(ctx context.Context, taskID int64, choice int) (studio.Task, error) {
	if _, err := manager.baseContext(); err != nil {
		return studio.Task{}, err
	}
	task, err := manager.deps.Repo.Task(ctx, taskID)
	if err != nil {
		return studio.Task{}, err
	}
	if task.Status != studio.TaskNeedsYou {
		return studio.Task{}, studio.ErrNoQuestion
	}
	return manager.choose(ctx, task, choice, 0)
}

// AnswerDecision answers the question with the id as Answer does for an option and OwnerToTask for words, and never
// another question. studio.ErrDecisionHandled when it no longer waits, studio.ErrNotFound for no question,
// studio.ErrChoice for a number with no option, studio.ErrOwnerToTask for words that cannot be sent.
func (manager *Manager) AnswerDecision(ctx context.Context, id int64, answer studio.DecisionAnswer) (studio.Task, error) {
	if _, err := manager.baseContext(); err != nil {
		return studio.Task{}, err
	}
	decision, err := manager.deps.Repo.Decision(ctx, id)
	if err != nil {
		return studio.Task{}, err
	}
	if answer.Option != nil {
		return manager.choose(ctx, decision.Task, *answer.Option, id)
	}
	message, err := studio.CleanOwnerToTask(answer.Text)
	if err != nil {
		return studio.Task{}, err
	}
	return manager.tell(ctx, decision.Task, message, id)
}

// choose answers the question of a task that waits with an option; decisionID is the only question it may answer, 0 any.
func (manager *Manager) choose(ctx context.Context, task studio.Task, choice int, decisionID int64) (studio.Task, error) {
	if choice < 0 || choice >= len(task.Options) {
		return studio.Task{}, studio.ErrChoice
	}
	label := task.Options[choice].Label
	prompt := studio.AnswerPrompt(untrusted.Of(label))
	draft := studio.AnswerDraft{TaskID: task.ID, DecisionID: decisionID, Choice: &choice, Summary: answeredSummary(label)}
	var answered studio.Task
	var err error
	if worker := manager.workerOf(task.ID); worker != nil {
		answered, err = manager.answerThenPush(ctx, worker, prompt, draft)
	} else {
		answered, err = manager.answerResumed(ctx, task, draft, prompt)
	}
	if err != nil {
		return studio.Task{}, err
	}
	if _, err := manager.deps.Repo.AppendMessage(manager.store(), studio.Message{
		StudioID: task.StudioID, Role: studio.MessageOwner, Body: label, TaskIDs: []int64{task.ID}, CreatedAt: manager.now(),
	}); err != nil {
		slog.WarnContext(ctx, "could not add the answer to the studio conversation", "task", task.ID, "error", err)
	}
	manager.enqueue(task.StudioID, item{text: studio.AnsweredNotice(answered, untrusted.Of(label))})
	return answered, nil
}

// OwnerToTask sends what the owner said on the task page to the task's worker as the owner's own words, keeps it in the
// worker output and tells the PM; to a task that waits for the owner it counts as the answer, and a task that waits to
// be marked complete goes back to the queue with it (reopen). The errors are
// studio.ErrOwnerToTask, *studio.TaskStatusError for a task that is not running or waiting for the owner, and
// studio.ErrWorkerEnded.
func (manager *Manager) OwnerToTask(ctx context.Context, taskID int64, text string) (studio.Task, error) {
	if _, err := manager.baseContext(); err != nil {
		return studio.Task{}, err
	}
	message, err := studio.CleanOwnerToTask(text)
	if err != nil {
		return studio.Task{}, err
	}
	task, err := manager.deps.Repo.Task(ctx, taskID)
	if err != nil {
		return studio.Task{}, err
	}
	if task.Reviewing() {
		return manager.reopen(ctx, task, message)
	}
	return manager.tell(ctx, task, message, 0)
}

// tell sends the owner's words to the worker of an open task; as an answer they may only answer the question decisionID,
// 0 any.
func (manager *Manager) tell(ctx context.Context, task studio.Task, message string, decisionID int64) (studio.Task, error) {
	taskID := task.ID
	updated, worker, err := manager.sendWorker(ctx, task, studio.OwnerToWorkerPrompt(message), &studio.AnswerDraft{TaskID: taskID, DecisionID: decisionID, Summary: "擁有者在任務頁回答"})
	if err != nil {
		return studio.Task{}, err
	}
	// with no worker the answer is already in the output of the interrupted one
	if worker != nil {
		if _, err := manager.deps.Repo.AppendLog(manager.store(), studio.LogEntry{SessionID: worker.row.ID, Kind: studio.LogOwner, Body: studio.CutLog(message), CreatedAt: manager.now()}); err != nil {
			slog.WarnContext(ctx, "could not keep an owner message in the worker output", "task", taskID, "error", err)
		}
	}
	manager.enqueue(task.StudioID, item{text: studio.OwnerSpokeNotice(updated, message)})
	return updated, nil
}

// reopen puts a task that waits for the owner to mark it complete back in the queue because the owner wants more:
// message is kept in the output of the task's last worker as the owner's, the PM is told, and the task starts when the
// studio has room and is not paused. *studio.TaskStatusError when the task no longer waits.
func (manager *Manager) reopen(ctx context.Context, task studio.Task, message string) (studio.Task, error) {
	reopened, err := manager.deps.Repo.ReopenTask(ctx, task.ID, reopenedSummary(message), manager.now())
	if err != nil {
		return studio.Task{}, err
	}
	sessions, err := manager.deps.Repo.TaskSessions(ctx, task.ID)
	if err != nil {
		slog.WarnContext(ctx, "could not read the workers of a reopened studio task", "task", task.ID, "error", err)
	} else if last := mainWorker(sessions, 0); last != nil && !last.Running() {
		if _, err := manager.deps.Repo.AppendLog(manager.store(), studio.LogEntry{SessionID: last.ID, Kind: studio.LogOwner, Body: studio.CutLog(message), CreatedAt: manager.now()}); err != nil {
			slog.WarnContext(ctx, "could not keep an owner message for a reopened studio task", "task", task.ID, "error", err)
		}
	}
	manager.enqueue(task.StudioID, item{text: studio.ReopenedNotice(reopened, message)})
	manager.startQueued(task.StudioID)
	return manager.deps.Repo.Task(ctx, task.ID)
}

// CompleteTask marks a task that waits for the owner complete, marks its report read and tells the PM without a turn
// of its own; a task marked already is returned as it is. *studio.TaskStatusError for a task in another status.
func (manager *Manager) CompleteTask(ctx context.Context, taskID int64) (studio.Task, error) {
	if _, err := manager.baseContext(); err != nil {
		return studio.Task{}, err
	}
	task, changed, err := manager.deps.Repo.CompleteTask(ctx, taskID, manager.now())
	if err != nil || !changed {
		return task, err
	}
	if _, err := manager.deps.Repo.MarkRead(manager.store(), taskID, manager.now()); err != nil {
		slog.WarnContext(ctx, "could not mark the report of a completed studio task read", "task", taskID, "error", err)
	}
	manager.enqueue(task.StudioID, item{text: studio.CompletedNotice(task), passive: true})
	return task, nil
}

// answerResumed answers a resumed task that waits for the owner and has no worker yet: given, what the worker is to be
// told, is kept in the output of the interrupted worker, the task goes to the queue and starts when the studio has room
// and is not paused. studio.ErrWorkerEnded for a task that was not resumed.
func (manager *Manager) answerResumed(ctx context.Context, task studio.Task, draft studio.AnswerDraft, given string) (studio.Task, error) {
	// one answer at a time, so the words of an answer that comes too late are not kept
	manager.answering.Lock()
	defer manager.answering.Unlock()
	sessions, err := manager.deps.Repo.TaskSessions(ctx, task.ID)
	if err != nil {
		return studio.Task{}, err
	}
	interrupted := mainWorker(sessions, 0)
	if interrupted == nil || interrupted.Running() {
		return studio.Task{}, studio.ErrWorkerEnded
	}
	if err := manager.stillWaits(ctx, draft); err != nil {
		return studio.Task{}, err
	}
	if _, err := manager.deps.Repo.AppendLog(manager.store(), studio.LogEntry{SessionID: interrupted.ID, Kind: studio.LogOwner, Body: studio.CutLog(given), CreatedAt: manager.now()}); err != nil {
		slog.WarnContext(ctx, "could not keep the answer for a resumed studio task", "task", task.ID, "error", err)
	}
	if _, err := manager.deps.Repo.Answer(ctx, draft, manager.now()); err != nil {
		return studio.Task{}, err
	}
	manager.alignNotice()
	manager.startQueued(task.StudioID)
	return manager.deps.Repo.Task(ctx, task.ID)
}

// stillWaits is the error of an answer whose question no longer waits, nil when it does.
func (manager *Manager) stillWaits(ctx context.Context, draft studio.AnswerDraft) error {
	if draft.DecisionID != 0 {
		_, err := manager.deps.Repo.Decision(ctx, draft.DecisionID)
		return err
	}
	task, err := manager.deps.Repo.Task(ctx, draft.TaskID)
	if err == nil && task.Status != studio.TaskNeedsYou {
		return studio.ErrNoQuestion
	}
	return err
}

// RenameTask replaces the title of a task; studio.ErrTitle for a blank or long one.
func (manager *Manager) RenameTask(ctx context.Context, taskID int64, title string) (studio.Task, error) {
	cleaned, err := studio.CleanTitle(title)
	if err != nil {
		return studio.Task{}, err
	}
	return manager.deps.Repo.Rename(ctx, taskID, cleaned, manager.now())
}

// StopTask stops the worker of a task and its sub-workers, deepest first, without any AI, marks the task stopped, tells
// the PM and starts the next queued task. False for a task that has ended; studio.ErrAwaitingReport for one whose worker
// ended done first.
func (manager *Manager) StopTask(ctx context.Context, taskID int64) (bool, error) {
	_, stopped, err := manager.stop(ctx, studio.StopDraft{TaskID: taskID})
	return stopped, err
}

// stopResult is a task that was stopped: how far it was and the queued tasks that started in its place.
type stopResult struct {
	task     studio.Task
	progress studio.Progress
	started  []studio.Task
}

// stop is StopTask, for the owner messages of draft when the coordinator stops the task.
func (manager *Manager) stop(ctx context.Context, draft studio.StopDraft) (stopResult, bool, error) {
	task, err := manager.deps.Repo.Task(ctx, draft.TaskID)
	if err != nil {
		return stopResult{}, false, err
	}
	if task.Status.Ended() {
		return stopResult{}, false, nil
	}
	if err := manager.stopSessions(ctx, task, studio.StoppedSummary); err != nil {
		return stopResult{}, false, err
	}
	stopped, changed, err := manager.deps.Repo.StopTask(ctx, draft, manager.now())
	if err != nil || !changed {
		return stopResult{}, false, err
	}
	// a worker the queue started meanwhile
	if err := manager.stopSessions(ctx, task, studio.StoppedSummary); err != nil {
		slog.WarnContext(ctx, "could not stop the workers of a stopped studio task", "task", task.ID, "error", err)
	}
	sessions, err := manager.deps.Repo.TaskSessions(ctx, task.ID)
	if err != nil {
		slog.WarnContext(ctx, "could not read the workers of a stopped studio task", "task", task.ID, "error", err)
	}
	begun := len(sessions) > 0 || task.StartedAt != nil
	manager.forgetTask(task)
	manager.alignNotice()
	manager.enqueue(task.StudioID, item{text: studio.StoppedNotice(stopped.Task, begun, stopped.Copies)})
	started := manager.startQueued(task.StudioID)
	return stopResult{task: stopped.Task, progress: studio.ProgressOf(stopped.Task, begun), started: started}, true, nil
}

// DeleteTask stops a task's sessions as StopTask does, then deletes the task with its sessions, events, steps and output;
// the PM conversation gets a system line and the PM a notice, and the next queued task starts.
func (manager *Manager) DeleteTask(ctx context.Context, taskID int64) error {
	task, err := manager.deps.Repo.Task(ctx, taskID)
	if err != nil {
		return err
	}
	if err := manager.stopSessions(ctx, task, "任務被刪除"); err != nil {
		return err
	}
	if err := manager.deps.Repo.DeleteTask(ctx, taskID); err != nil {
		return err
	}
	manager.forgetTask(task)
	manager.alignNotice()
	manager.system(task.StudioID, studio.DeletedLine(task))
	manager.enqueue(task.StudioID, item{text: studio.DeletedNotice(task)})
	manager.startQueued(task.StudioID)
	return nil
}

func (manager *Manager) forgetTask(task studio.Task) {
	manager.mutex.Lock()
	delete(manager.runOf(task.StudioID).awaiting, task.ID)
	manager.mutex.Unlock()
}

// stopSessions stops the running sessions of a task, sub-workers before their worker; sessions the database says run
// but this process does not hold are ended in the database.
func (manager *Manager) stopSessions(ctx context.Context, task studio.Task, reason string) error {
	if worker := manager.workerOf(task.ID); worker != nil {
		manager.stopTree(worker, reason)
		manager.conclude(worker, studio.SessionStopped, &studio.Event{Kind: studio.EventStopped, Summary: reason}, true)
	}
	sessions, err := manager.deps.Repo.TaskSessions(ctx, task.ID)
	if err != nil {
		return err
	}
	slices.Reverse(sessions)
	for _, row := range sessions {
		if !row.Running() {
			continue
		}
		if _, err := manager.deps.Repo.EndSession(ctx, row.ID, studio.SessionStopped, &studio.Event{
			StudioID: row.StudioID, SessionID: row.ID, TaskID: row.TaskID, Kind: studio.EventStopped, Summary: reason, CreatedAt: manager.now(),
		}, manager.now()); err != nil {
			return err
		}
	}
	return nil
}

// CheckTimeouts stops each worker whose clock, without the waits for the owner, reached studio.WorkerTimeout, with its
// sub-workers; its task fails and the PM is told. A sub-worker has the deadline of its task and is stopped as well when
// its parent has ended.
func (manager *Manager) CheckTimeouts(ctx context.Context) {
	manager.mutex.Lock()
	var workers, subs, orphans []*live
	for _, session := range manager.sessions {
		switch {
		case session.ended:
		case session.kind == kindWorker:
			workers = append(workers, session)
		case session.kind == kindSub:
			if parent := manager.sessions[*session.row.ParentID]; parent == nil || parent.ended {
				orphans = append(orphans, session)
			} else {
				subs = append(subs, session)
			}
		}
	}
	manager.mutex.Unlock()
	byID := func(left, right *live) int { return int(left.row.ID - right.row.ID) }
	slices.SortFunc(workers, byID)
	slices.SortFunc(subs, byID)
	slices.SortFunc(orphans, byID)
	for _, orphan := range orphans {
		manager.stopTree(orphan, "上層 worker 已結束")
		manager.conclude(orphan, studio.SessionStopped, &studio.Event{Kind: studio.EventStopped, Summary: "上層 worker 已結束"}, true)
	}
	now := manager.now()
	for _, session := range append(workers, subs...) {
		if manager.isEnded(session) {
			continue
		}
		task, err := manager.deps.Repo.Task(ctx, session.taskID())
		if err != nil {
			slog.WarnContext(ctx, "could not read the task of a studio worker", "session", session.row.ID, "error", err)
			continue
		}
		if task.WorkerClock(now) >= studio.WorkerTimeout {
			manager.failSession(session, "逾時", true)
		}
	}
}

// SetPaused pauses or resumes a studio. A paused studio starts no task and wakes no PM; messages, new tasks and worker
// events wait in order, and running workers finish the turn they are in. Resuming starts what waits.
func (manager *Manager) SetPaused(ctx context.Context, studioID int64, paused bool) (studio.Studio, error) {
	status := studio.StatusActive
	if paused {
		status = studio.StatusPaused
	}
	updated, err := manager.deps.Repo.SetStudioStatus(ctx, studioID, status, manager.now())
	if err != nil {
		return studio.Studio{}, err
	}
	manager.mutex.Lock()
	run := manager.runOf(studioID)
	run.paused = paused
	if !paused {
		manager.pumpLocked(run)
	}
	manager.mutex.Unlock()
	if !paused {
		manager.startQueued(studioID)
	}
	return updated, nil
}

// Summary openings of the events that hold the owner's own choice or words: answeredOpen and answeredClose enclose the
// label of the option the owner chose in its answered event, reopenedOpen comes before the owner's words in the queued
// event of a task the owner wants more of.
const (
	answeredOpen  = "擁有者選了「"
	answeredClose = "」"
	reopenedOpen  = "擁有者要接著做："
)

// answeredSummary is the summary of the answered event of the option label.
func answeredSummary(label string) string {
	return oneLine(answeredOpen+label+answeredClose, studio.MaxSummaryChars)
}

// reopenedSummary is the summary of the queued event of a task the owner wants more of, with the owner's words.
func reopenedSummary(message string) string { return reopenedOpen + message }

// answerOfSummary is what a worker is told of an answer from the summary of its answered event: studio.AnswerPrompt of
// the label for an option the owner chose, otherwise the summary as it is.
func answerOfSummary(summary string) string {
	if label, found := strings.CutPrefix(summary, answeredOpen); found {
		if label, found = strings.CutSuffix(label, answeredClose); found {
			return studio.AnswerPrompt(untrusted.Of(label))
		}
	}
	return summary
}

// ownerWordsOfSummary is what a worker is told of the owner's words from the summary of the queued event of a task the
// owner wants more of: studio.OwnerToWorkerPrompt of the words, otherwise the summary as it is.
func ownerWordsOfSummary(summary string) string {
	if words, found := strings.CutPrefix(summary, reopenedOpen); found {
		return studio.OwnerToWorkerPrompt(words)
	}
	return summary
}
