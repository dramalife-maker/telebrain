package repository

import (
	"context"
	"fmt"

	"telebrain/domain/inbox"
)

var (
	_ inbox.AdviceSessionStore  = (*InboxAdviceRepository)(nil)
	_ inbox.AdviceSessionEraser = (*InboxAdviceRepository)(nil)
)

// LoadSession implements inbox.AdviceSessionStore.
func (repository *InboxAdviceRepository) LoadSession(ctx context.Context, adviceID int64) (inbox.AdviceSession, bool, error) {
	var rows []struct {
		Agent        string
		AcpSessionID string
	}
	err := repository.db.WithContext(ctx).Raw(`SELECT s.agent AS agent, s.acp_session_id AS acp_session_id FROM inbox_advice_sessions s
		JOIN inbox_advice_batches b ON b.id = s.advice_id
		WHERE s.advice_id = ? AND b.resolved_at IS NULL`, adviceID).Scan(&rows).Error
	if err != nil {
		return inbox.AdviceSession{}, false, fmt.Errorf("load advice session: %w", err)
	}
	if len(rows) == 0 {
		return inbox.AdviceSession{}, false, nil
	}
	return inbox.AdviceSession{Agent: rows[0].Agent, SessionID: rows[0].AcpSessionID}, true, nil
}

// SaveSession implements inbox.AdviceSessionStore.
func (repository *InboxAdviceRepository) SaveSession(ctx context.Context, adviceID int64, session inbox.AdviceSession) error {
	err := repository.db.WithContext(ctx).Exec(`INSERT INTO inbox_advice_sessions (advice_id, agent, acp_session_id, updated_at)
		VALUES (?, ?, ?, datetime('now'))
		ON CONFLICT (advice_id) DO UPDATE SET
			agent = excluded.agent, acp_session_id = excluded.acp_session_id, updated_at = excluded.updated_at`,
		adviceID, session.Agent, session.SessionID).Error
	if err != nil {
		return fmt.Errorf("save advice session: %w", err)
	}
	return nil
}

// DeleteSession implements inbox.AdviceSessionEraser.
func (repository *InboxAdviceRepository) DeleteSession(ctx context.Context, adviceID int64) error {
	if err := repository.db.WithContext(ctx).Exec(`DELETE FROM inbox_advice_sessions WHERE advice_id = ?`, adviceID).Error; err != nil {
		return fmt.Errorf("delete advice session: %w", err)
	}
	return nil
}
