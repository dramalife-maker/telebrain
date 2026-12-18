package studio

import (
	"context"
	"slices"

	"telebrain/domain/studio"
)

// Stop stops a session of a studio without any AI: its turn is cancelled, its agent session closed, its token revoked, its
// status set to stopped and a stopped event written. A window stops its running workers first; a worker tells its window.
// It returns false for a session that has ended already, and studio.ErrNotFound for one that does not exist.
func (manager *Manager) Stop(ctx context.Context, sessionID int64) (bool, error) {
	row, err := manager.deps.Repo.Session(ctx, sessionID)
	if err != nil {
		return false, err
	}
	if !row.Running() {
		return false, nil
	}
	manager.mutex.Lock()
	session := manager.sessions[sessionID]
	manager.mutex.Unlock()
	if session == nil {
		return manager.stopUnlive(ctx, row)
	}
	tell := ""
	if row.Role == studio.RoleWindow {
		manager.stopWorkers(session, "窗口被擁有者停止")
	} else {
		tell = studio.EventPrompt(row.ID, studio.EventStopped, "被擁有者停止")
	}
	return manager.conclude(session, studio.SessionStopped, &studio.Event{Kind: studio.EventStopped, Summary: "被擁有者停止"}, true, tell), nil
}

// stopUnlive ends a session the database says runs but this process does not hold.
func (manager *Manager) stopUnlive(ctx context.Context, row studio.Session) (bool, error) {
	changed, err := manager.deps.Repo.SetStatus(ctx, row.ID, studio.SessionStopped, manager.now())
	if err != nil || !changed {
		return false, err
	}
	_, err = manager.deps.Repo.AppendEvent(ctx, studio.Event{StudioID: row.StudioID, SessionID: row.ID, Kind: studio.EventStopped, Summary: "被擁有者停止", CreatedAt: manager.now()})
	return true, err
}

// CheckTimeouts stops what has run past its limit: a window after studio.WindowTimeout, which stops its workers first and
// is told to the coordinator, and a worker after studio.WorkerTimeout, which is told to its window.
func (manager *Manager) CheckTimeouts(_ context.Context) {
	now := manager.now()
	manager.mutex.Lock()
	all := make([]*live, 0, len(manager.sessions))
	for _, session := range manager.sessions {
		all = append(all, session)
	}
	manager.mutex.Unlock()
	slices.SortFunc(all, func(left, right *live) int { return int(left.row.ID - right.row.ID) })
	for _, session := range all {
		if session.row.Role == studio.RoleWindow && now.Sub(session.row.StartedAt) >= studio.WindowTimeout {
			manager.stopWorkers(session, "窗口逾時")
			if manager.conclude(session, studio.SessionFailed, &studio.Event{Kind: studio.EventFailed, Summary: "逾時", Notify: true}, true, "") {
				manager.notify()
			}
		}
	}
	for _, session := range all {
		if session.row.Role == studio.RoleWorker && now.Sub(session.row.StartedAt) >= studio.WorkerTimeout {
			manager.conclude(session, studio.SessionFailed, &studio.Event{Kind: studio.EventFailed, Summary: "逾時"}, true, studio.EventPrompt(session.row.ID, studio.EventFailed, "逾時"))
		}
	}
}
