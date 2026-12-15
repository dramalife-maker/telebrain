package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"telebrain/database/models"
	"telebrain/domain/inbox"

	"gorm.io/gorm"
)

// InboxCandidateRepository stores the inbox_candidates and inbox_digest_state tables.
type InboxCandidateRepository struct {
	db *gorm.DB
}

var (
	_ inbox.ProcessedRepository   = (*InboxCandidateRepository)(nil)
	_ inbox.CandidateRepository   = (*InboxCandidateRepository)(nil)
	_ inbox.DigestStateRepository = (*InboxCandidateRepository)(nil)
)

// NewInboxCandidateRepository creates the repository on db.
func NewInboxCandidateRepository(db *gorm.DB) *InboxCandidateRepository {
	return &InboxCandidateRepository{db: db}
}

// stamp is the text a time column stores.
func stamp(at time.Time) string {
	value, _ := models.Time{Time: at}.Value()
	return value.(string)
}

func optionalStamp(at *time.Time) *string {
	if at == nil {
		return nil
	}
	text := stamp(*at)
	return &text
}

func candidateOf(row models.InboxCandidate) inbox.Candidate {
	candidate := inbox.Candidate{
		ID: row.ID, ChatID: row.ChatID, ThreadKey: row.ThreadKey, MessageID: row.MessageID, Label: row.Label, ChatTitle: row.ChatTitle,
		ThreadTitle: row.ThreadTitle, Title: row.Title, Text: row.Text, Status: inbox.CandidateStatus(row.Status), TodoRef: row.TodoRef,
		CreatedAt: row.CreatedAt.Time, UpdatedAt: row.UpdatedAt.Time,
	}
	if row.MessageDate != nil && !row.MessageDate.IsZero() {
		date := row.MessageDate.Time
		candidate.MessageDate = &date
	}
	if row.ClaimedAt != nil && !row.ClaimedAt.IsZero() {
		claimed := row.ClaimedAt.Time
		candidate.ClaimedAt = &claimed
	}
	return candidate
}

// Get implements inbox.CandidateRepository.
func (repository *InboxCandidateRepository) Get(ctx context.Context, id int64) (inbox.Candidate, error) {
	var row models.InboxCandidate
	err := repository.db.WithContext(ctx).Where("id = ?", id).Take(&row).Error
	return candidateResult(row, err)
}

// FindByKey implements inbox.CandidateRepository.
func (repository *InboxCandidateRepository) FindByKey(ctx context.Context, chatID int64, threadKey string, messageID int64) (inbox.Candidate, error) {
	var row models.InboxCandidate
	err := repository.db.WithContext(ctx).Where("chat_id = ? AND thread_key = ? AND message_id = ?", chatID, threadKey, messageID).Take(&row).Error
	return candidateResult(row, err)
}

func candidateResult(row models.InboxCandidate, err error) (inbox.Candidate, error) {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return inbox.Candidate{}, inbox.ErrCandidateNotFound
	}
	if err != nil {
		return inbox.Candidate{}, fmt.Errorf("read inbox candidate: %w", err)
	}
	return candidateOf(row), nil
}

// ListPending implements inbox.CandidateRepository.
func (repository *InboxCandidateRepository) ListPending(ctx context.Context) ([]inbox.Candidate, error) {
	var rows []models.InboxCandidate
	if err := repository.db.WithContext(ctx).Where("status = 'pending'").Order("created_at DESC, id DESC").Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("list pending inbox candidates: %w", err)
	}
	candidates := make([]inbox.Candidate, 0, len(rows))
	for _, row := range rows {
		candidates = append(candidates, candidateOf(row))
	}
	return candidates, nil
}

const upsertCandidate = `INSERT INTO inbox_candidates
	(chat_id, thread_key, message_id, label, chat_title, thread_title, title, message_date, text, status, created_at, updated_at)
	VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, 'pending', ?, ?)
	ON CONFLICT (chat_id, thread_key, message_id) DO UPDATE SET
		label = excluded.label, chat_title = excluded.chat_title, thread_title = excluded.thread_title,
		title = COALESCE(excluded.title, inbox_candidates.title),
		message_date = excluded.message_date, text = excluded.text, updated_at = excluded.updated_at`

const ensureCandidate = `INSERT INTO inbox_candidates
	(chat_id, thread_key, message_id, label, chat_title, thread_title, title, message_date, text, status, created_at, updated_at)
	VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, 'pending', ?, ?)
	ON CONFLICT (chat_id, thread_key, message_id) DO NOTHING`

// Ensure implements inbox.CandidateRepository.
func (repository *InboxCandidateRepository) Ensure(ctx context.Context, found inbox.NewCandidate, now time.Time) (inbox.Candidate, error) {
	candidate := found.Normalized()
	err := repository.db.WithContext(ctx).Exec(ensureCandidate, candidate.ChatID, candidate.ThreadKey, candidate.MessageID, candidate.Label, candidate.ChatTitle,
		candidate.ThreadTitle, candidate.Title, optionalStamp(candidate.MessageDate), candidate.Text, stamp(now), stamp(now)).Error
	if err != nil {
		return inbox.Candidate{}, fmt.Errorf("ensure inbox candidate %d/%d: %w", candidate.ChatID, candidate.MessageID, err)
	}
	return repository.FindByKey(ctx, candidate.ChatID, candidate.ThreadKey, candidate.MessageID)
}

const saveWatermark = `INSERT INTO inbox_digest_state (id, last_end) VALUES (1, ?)
	ON CONFLICT (id) DO UPDATE SET last_end = excluded.last_end`

// SaveDigest implements inbox.CandidateRepository.
func (repository *InboxCandidateRepository) SaveDigest(ctx context.Context, run inbox.DigestRun) error {
	return repository.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for _, found := range run.Candidates {
			candidate := found.Normalized()
			err := tx.Exec(upsertCandidate, candidate.ChatID, candidate.ThreadKey, candidate.MessageID, candidate.Label, candidate.ChatTitle,
				candidate.ThreadTitle, candidate.Title, optionalStamp(candidate.MessageDate), candidate.Text, stamp(run.At), stamp(run.At)).Error
			if err != nil {
				return fmt.Errorf("save inbox candidate %d/%d: %w", candidate.ChatID, candidate.MessageID, err)
			}
		}
		if err := tx.Exec(saveWatermark, stamp(run.End)).Error; err != nil {
			return fmt.Errorf("move the digest watermark: %w", err)
		}
		return nil
	})
}

// Claim implements inbox.CandidateRepository.
func (repository *InboxCandidateRepository) Claim(ctx context.Context, id int64, now time.Time) (time.Time, error) {
	result := repository.db.WithContext(ctx).Exec(
		`UPDATE inbox_candidates SET claimed_at = ?, updated_at = ?
		 WHERE id = ? AND status = 'pending' AND (claimed_at IS NULL OR claimed_at < ?)`,
		stamp(now), stamp(now), id, stamp(now.Add(-inbox.ClaimLease)))
	if result.Error != nil {
		return time.Time{}, fmt.Errorf("claim inbox candidate: %w", result.Error)
	}
	if result.RowsAffected == 1 {
		return now, nil
	}
	return time.Time{}, repository.whyNotPending(ctx, id)
}

// whyNotPending says why a conditional update of a pending candidate changed no row.
func (repository *InboxCandidateRepository) whyNotPending(ctx context.Context, id int64) error {
	candidate, err := repository.Get(ctx, id)
	if err != nil {
		return err
	}
	if candidate.Status != inbox.Pending {
		return inbox.ErrAlreadyProcessed
	}
	return inbox.ErrProcessing
}

// Complete implements inbox.CandidateRepository.
func (repository *InboxCandidateRepository) Complete(ctx context.Context, id int64, claim time.Time, todoRef string, now time.Time) error {
	result := repository.db.WithContext(ctx).Exec(
		`UPDATE inbox_candidates SET status = 'captured', todo_ref = ?, claimed_at = NULL, updated_at = ?
		 WHERE id = ? AND status = 'pending' AND claimed_at = ?`,
		todoRef, stamp(now), id, stamp(claim))
	if result.Error != nil {
		return fmt.Errorf("complete inbox candidate: %w", result.Error)
	}
	if result.RowsAffected != 1 {
		return inbox.ErrClaimLost
	}
	return nil
}

// Release implements inbox.CandidateRepository.
func (repository *InboxCandidateRepository) Release(ctx context.Context, id int64, claim time.Time) error {
	err := repository.db.WithContext(ctx).Exec(
		`UPDATE inbox_candidates SET claimed_at = NULL WHERE id = ? AND status = 'pending' AND claimed_at = ?`, id, stamp(claim)).Error
	if err != nil {
		return fmt.Errorf("release inbox candidate: %w", err)
	}
	return nil
}

// Dismiss implements inbox.CandidateRepository.
func (repository *InboxCandidateRepository) Dismiss(ctx context.Context, id int64, now time.Time) error {
	result := repository.db.WithContext(ctx).Exec(
		`UPDATE inbox_candidates SET status = 'dismissed', claimed_at = NULL, updated_at = ?
		 WHERE id = ? AND status = 'pending' AND (claimed_at IS NULL OR claimed_at < ?)`,
		stamp(now), id, stamp(now.Add(-inbox.ClaimLease)))
	if result.Error != nil {
		return fmt.Errorf("dismiss inbox candidate: %w", result.Error)
	}
	if result.RowsAffected == 1 {
		return nil
	}
	return repository.whyNotPending(ctx, id)
}

// Restore implements inbox.CandidateRepository.
func (repository *InboxCandidateRepository) Restore(ctx context.Context, id int64, now time.Time) error {
	result := repository.db.WithContext(ctx).Exec(
		`UPDATE inbox_candidates SET status = 'pending', todo_ref = NULL, updated_at = ? WHERE id = ? AND status = 'dismissed'`, stamp(now), id)
	if result.Error != nil {
		return fmt.Errorf("restore inbox candidate: %w", result.Error)
	}
	if result.RowsAffected == 1 {
		return nil
	}
	if _, err := repository.Get(ctx, id); err != nil {
		return err
	}
	return inbox.ErrNotDismissed
}

// DeleteProcessedBefore implements inbox.CandidateRepository.
func (repository *InboxCandidateRepository) DeleteProcessedBefore(ctx context.Context, cutoff time.Time) (int64, error) {
	result := repository.db.WithContext(ctx).Exec(
		`DELETE FROM inbox_candidates WHERE status IN ('captured', 'dismissed') AND updated_at < ?`, stamp(cutoff))
	if result.Error != nil {
		return 0, fmt.Errorf("delete processed inbox candidates: %w", result.Error)
	}
	return result.RowsAffected, nil
}

// LastEnd implements inbox.DigestStateRepository.
func (repository *InboxCandidateRepository) LastEnd(ctx context.Context) (*time.Time, error) {
	var rows []struct{ LastEnd *models.Time }
	if err := repository.db.WithContext(ctx).Raw("SELECT last_end FROM inbox_digest_state WHERE id = 1").Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("read the digest watermark: %w", err)
	}
	if len(rows) == 0 || rows[0].LastEnd == nil || rows[0].LastEnd.IsZero() {
		return nil, nil
	}
	end := rows[0].LastEnd.Time
	return &end, nil
}

// ImportOnce implements inbox.DigestStateRepository.
func (repository *InboxCandidateRepository) ImportOnce(ctx context.Context, lastEnd *time.Time) (bool, error) {
	result := repository.db.WithContext(ctx).Exec(`INSERT INTO inbox_digest_state (id, last_end) VALUES (1, ?) ON CONFLICT (id) DO NOTHING`, optionalStamp(lastEnd))
	if result.Error != nil {
		return false, fmt.Errorf("import the digest watermark: %w", result.Error)
	}
	return result.RowsAffected == 1, nil
}

// ListProcessed implements inbox.ProcessedRepository: the messages whose candidate was captured or dismissed.
func (repository *InboxCandidateRepository) ListProcessed(ctx context.Context) (inbox.ProcessedSet, error) {
	rows, err := repository.db.WithContext(ctx).
		Raw("SELECT chat_id, thread_key, message_id FROM inbox_candidates WHERE status IN ('captured', 'dismissed')").Rows()
	if err != nil {
		return nil, fmt.Errorf("list processed inbox candidates: %w", err)
	}
	defer rows.Close()
	processed := inbox.ProcessedSet{}
	for rows.Next() {
		var key inbox.ProcessedKey
		if err := rows.Scan(&key.ChatID, &key.ThreadKey, &key.MessageID); err != nil {
			return nil, fmt.Errorf("scan processed inbox candidate: %w", err)
		}
		processed[key] = struct{}{}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list processed inbox candidates: %w", err)
	}
	return processed, nil
}
