package studio

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"telebrain/domain/agent"
	"telebrain/domain/studio"
	"telebrain/services/mcp"
)

// windowStep is what a window does after a turn.
type windowStep int

const (
	windowPrompt windowStep = iota
	windowReported
	windowSilent
	windowGone
)

// runWindow runs the turns of a window: the opening prompt, then the events its workers push, one turn at a time, until
// it reports, fails, or is stopped.
func (manager *Manager) runWindow(window *live, prompt string) {
	defer manager.group.Done()
	for {
		err := manager.turn(window, agent.RunStudioWindow, prompt)
		if manager.isEnded(window) {
			return
		}
		if err != nil {
			manager.failWindow(window, "窗口失敗："+oneLine(err.Error(), studio.MaxSummaryChars))
			return
		}
		next, step := manager.afterWindowTurn(window)
		switch step {
		case windowGone:
			return
		case windowReported:
			manager.finishWindow(window)
			return
		case windowSilent:
			manager.failWindow(window, "沒有交回報")
			return
		}
		prompt = next
	}
}

// afterWindowTurn decides what follows a turn of the window: the next queued event, the report it has handed in, a wait
// while a worker runs, the one reminder, or the end of a window that stayed silent after it.
func (manager *Manager) afterWindowTurn(window *live) (string, windowStep) {
	waiting := false
	for {
		manager.mutex.Lock()
		switch {
		case window.ended:
			manager.mutex.Unlock()
			return "", windowGone
		case window.reported:
			manager.mutex.Unlock()
			return "", windowReported
		case len(window.queue) > 0:
			next := window.queue[0]
			window.queue = window.queue[1:]
			manager.mutex.Unlock()
			return next, windowPrompt
		case manager.runningWorkers(window) > 0:
			manager.mutex.Unlock()
			if !waiting {
				waiting = true
				manager.setStatus(window, studio.SessionIdle)
			}
			select {
			case <-window.wake:
			case <-window.ctx.Done():
				return "", windowGone
			}
		case !window.reminded:
			window.reminded = true
			manager.mutex.Unlock()
			return studio.ReminderPrompt(), windowPrompt
		default:
			manager.mutex.Unlock()
			return "", windowSilent
		}
	}
}

// runningWorkers counts the live workers of a window; the caller holds the mutex.
func (manager *Manager) runningWorkers(window *live) int {
	count := 0
	for _, session := range manager.sessions {
		if session.row.ParentID != nil && *session.row.ParentID == window.row.ID && !session.ended {
			count++
		}
	}
	return count
}

func (manager *Manager) setStatus(session *live, status studio.SessionStatus) {
	if _, err := manager.deps.Repo.SetStatus(context.WithoutCancel(manager.work()), session.row.ID, status, manager.now()); err != nil {
		slog.WarnContext(manager.work(), "could not move a studio session to a new status", "session", session.row.ID, "status", status, "error", err)
	}
}

// finishWindow ends a window that handed in its report: its workers stop and the coordinator is told.
func (manager *Manager) finishWindow(window *live) {
	manager.stopWorkers(window, "窗口已交回報")
	if manager.conclude(window, studio.SessionDone, nil, false, "") {
		manager.notify()
	}
}

// failWindow ends a window that failed without a report: its workers stop and the coordinator is told.
func (manager *Manager) failWindow(window *live, summary string) {
	manager.stopWorkers(window, "窗口已結束")
	if manager.conclude(window, studio.SessionFailed, &studio.Event{Kind: studio.EventFailed, Summary: summary, Notify: true}, true, "") {
		manager.notify()
	}
}

// report is studio_report of a window.
func (manager *Manager) report(ctx context.Context, window *live, arguments mcp.StudioReportArguments) string {
	cleaned, err := studio.Report{
		Conclusion: arguments.Conclusion, Summary: arguments.Summary, Blocker: arguments.Blocker, NeedsDecision: arguments.NeedsDecision, Evidence: arguments.Evidence,
	}.Clean()
	if err != nil {
		return "錯誤：" + err.Error() + "。請改短後再交一次，不會幫你截斷。"
	}
	manager.mutex.Lock()
	if window.ended || window.reported {
		manager.mutex.Unlock()
		return "錯誤：這個窗口已經交過回報。"
	}
	window.reported = true
	manager.mutex.Unlock()
	text := cleaned.JSON()
	_, err = manager.deps.Repo.AppendEvent(context.WithoutCancel(ctx), studio.Event{
		StudioID: window.row.StudioID, SessionID: window.row.ID, Kind: studio.EventReport, Summary: cleaned.Conclusion, ReportJSON: &text,
		NeedsDecision: cleaned.NeedsDecision, Notify: true, CreatedAt: manager.now(),
	})
	if err != nil {
		manager.mutex.Lock()
		window.reported = false
		manager.mutex.Unlock()
		slog.WarnContext(ctx, "could not store a studio report", "session", window.row.ID, "error", err)
		return "錯誤：回報沒有存進去，請再交一次。"
	}
	manager.mutex.Lock()
	wake(window)
	manager.mutex.Unlock()
	return "回報已收到，這個窗口隨後會結束。"
}

// spawn is studio_spawn of a window.
func (manager *Manager) spawn(ctx context.Context, window *live, arguments mcp.StudioSpawnArguments) string {
	task, err := studio.CleanTask(arguments.Task)
	if err != nil {
		return "錯誤：" + err.Error() + "。"
	}
	manager.mutex.Lock()
	closed := window.ended || window.reported
	manager.mutex.Unlock()
	if closed {
		return "錯誤：這個窗口已經結束，不能再開 worker。"
	}
	if manager.deps.Models != nil {
		if err := manager.deps.Models.Check(ctx, arguments.Model, arguments.Effort); err != nil {
			return "錯誤：" + err.Error() + "。"
		}
	}
	model, effort := "", ""
	if arguments.Model != nil {
		model = strings.TrimSpace(*arguments.Model)
	}
	if arguments.Effort != nil {
		effort = strings.TrimSpace(*arguments.Effort)
	}
	row, err := manager.deps.Repo.OpenSession(ctx, studio.NewSession{
		StudioID: window.row.StudioID, Role: studio.RoleWorker, ParentID: &window.row.ID, TaskText: task, Model: model, Effort: effort,
	}, manager.options.Limits, manager.now())
	switch {
	case errors.Is(err, studio.ErrWorkerLimit):
		return fmt.Sprintf("錯誤：已達 worker 上限（每個工作室同時最多 %d 個）。等一個 worker 結束再開。", manager.options.Limits.WorkersPerStudio)
	case errors.Is(err, studio.ErrSessionLimit):
		return fmt.Sprintf("錯誤：已達 session 上限（全部工作室同時最多 %d 個，窗口也算）。等一個 session 結束再開。", manager.options.Limits.Sessions)
	case err != nil:
		return "錯誤：開不了 worker：" + err.Error()
	}
	resolved, err := manager.resolve(ctx, window.config)
	if err == nil {
		var folder string
		if folder, err = manager.folder(window.row.StudioID); err == nil {
			var worker *live
			if worker, err = manager.launch(row, window.config, folder, resolved); err == nil {
				manager.group.Add(1)
				go manager.runWorker(worker)
				return fmt.Sprintf("已開 worker %d，它做完或卡住會主動通知你。", row.ID)
			}
		}
	}
	manager.abandon(row, err)
	return "錯誤：開不了 worker：" + err.Error()
}
