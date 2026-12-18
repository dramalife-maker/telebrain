package studio

import (
	"context"
	"log/slog"
	"strings"
	"unicode/utf8"

	"telebrain/domain/agent"
	"telebrain/domain/studio"
	"telebrain/services/mcp"
)

// runWorker runs the one turn of a worker and writes how it ended.
func (manager *Manager) runWorker(worker *live) {
	defer manager.group.Done()
	manager.record(worker, studio.EventStarted, "worker 開始", false)
	err := manager.turn(worker, agent.RunStudioWorker, studio.WorkerPrompt(worker.row.TaskText))
	if manager.isEnded(worker) {
		return
	}
	if err != nil {
		summary := "worker 失敗：" + oneLine(err.Error(), studio.MaxSummaryChars-len("worker 失敗："))
		manager.conclude(worker, studio.SessionFailed, &studio.Event{Kind: studio.EventFailed, Summary: summary}, false, studio.EventPrompt(worker.row.ID, studio.EventFailed, summary))
		return
	}
	manager.mutex.Lock()
	reported := worker.doneKnown
	manager.mutex.Unlock()
	if reported {
		manager.conclude(worker, studio.SessionDone, nil, false, "")
		return
	}
	manager.conclude(worker, studio.SessionDone, &studio.Event{Kind: studio.EventDone, Summary: "完成"}, false, studio.EventPrompt(worker.row.ID, studio.EventDone, "完成"))
}

// workerEvent is studio_event of a worker: an event that is stored and pushed to its window.
func (manager *Manager) workerEvent(ctx context.Context, worker *live, arguments mcp.StudioEventArguments) string {
	kind := studio.EventKind(strings.TrimSpace(arguments.Kind))
	if kind != studio.EventProgress && kind != studio.EventBlocked && kind != studio.EventDone {
		return "錯誤：kind 只能是 progress、blocked 或 done。"
	}
	summary := strings.TrimSpace(arguments.Summary)
	if length := utf8.RuneCountInString(summary); length < 1 || length > studio.MaxSummaryChars {
		return "錯誤：summary 必須是 1 到 200 字。"
	}
	manager.mutex.Lock()
	if worker.ended {
		manager.mutex.Unlock()
		return "錯誤：這個 worker 已經結束。"
	}
	manager.mutex.Unlock()
	if _, err := manager.deps.Repo.AppendEvent(context.WithoutCancel(ctx), studio.Event{
		StudioID: worker.row.StudioID, SessionID: worker.row.ID, Kind: kind, Summary: summary, CreatedAt: manager.now(),
	}); err != nil {
		slog.WarnContext(ctx, "could not store a studio worker event", "session", worker.row.ID, "error", err)
		return "錯誤：事件沒有存進去，請再試一次。"
	}
	switch kind {
	case studio.EventBlocked:
		manager.setStatus(worker, studio.SessionBlocked)
	case studio.EventProgress:
		manager.setStatus(worker, studio.SessionRunning)
	case studio.EventDone:
		manager.mutex.Lock()
		worker.doneKnown = true
		manager.mutex.Unlock()
	}
	manager.mutex.Lock()
	if window := manager.sessions[*worker.row.ParentID]; window != nil && !window.ended {
		window.queue = append(window.queue, studio.EventPrompt(worker.row.ID, kind, summary))
		wake(window)
	}
	manager.mutex.Unlock()
	return "事件已記錄，已推給窗口。"
}
