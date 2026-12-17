package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"telebrain/database/models"
	"telebrain/domain/inbox"

	"gorm.io/gorm"
)

// adviceDueNow is the next_attempt_at of a batch that is due as soon as it exists.
const adviceDueNow = "1970-01-01 08:00:00+08:00"

const (
	reservedNote   = "attempt reserved; outcome unconfirmed"
	exhaustedNote  = "attempt budget exhausted; prior result could not be confirmed"
	reevalAttempts = 3
	topicGroupSize = 5
	openListSize   = 10
	groupWindow    = 24 * time.Hour
	openWindow     = 7 * 24 * time.Hour
	// dismissedWindow is how long the analysis is told about an advice the owner dismissed.
	dismissedWindow = 24 * time.Hour
	openPredicate   = "status = 'sent' AND dismissed_at IS NULL AND resolved_at IS NULL"
)

// errNoRow ends a transaction whose conditional write changed no row.
var errNoRow = errors.New("conditional write changed no row")

// InboxAdviceRepository stores the inbox_advice_batches, inbox_advice_inputs and inbox_advice_messages tables.
type InboxAdviceRepository struct {
	db *gorm.DB
}

var (
	_ inbox.AdviceRepository  = (*InboxAdviceRepository)(nil)
	_ inbox.AutoAskRepository = (*InboxAdviceRepository)(nil)
)

// NewInboxAdviceRepository creates the repository on db.
func NewInboxAdviceRepository(db *gorm.DB) *InboxAdviceRepository {
	return &InboxAdviceRepository{db: db}
}

func adviceOf(row models.InboxAdviceBatch) inbox.AdviceBatch {
	optional := func(at *models.Time) *time.Time {
		if at == nil || at.IsZero() {
			return nil
		}
		value := at.Time
		return &value
	}
	return inbox.AdviceBatch{
		ID: row.ID, SourceChatID: row.SourceChatID, SourceThreadKey: row.SourceThreadKey, SourceChatTitle: row.SourceChatTitle,
		SourceThreadTitle: row.SourceThreadTitle, InputSnapshot: row.InputSnapshot, ResultJSON: nonBlankText(row.ResultJSON),
		Status: inbox.AdviceStatus(row.Status), AnalysisAttempts: row.AnalysisAttempts, DeliveryAttempts: row.DeliveryAttempts,
		NextAttemptAt: row.NextAttemptAt.Time, LastError: row.LastError, HomeChatID: row.HomeChatID, HomeThreadID: row.HomeThreadID,
		SentMessageID: row.SentMessageID, SentAt: optional(row.SentAt), DismissedAt: optional(row.DismissedAt),
		ResolvedAt: optional(row.ResolvedAt), ReevalWatermark: row.ReevalWatermark, ReevalAttempts: row.ReevalAttempts,
		ReevalNextAttemptAt: optional(row.ReevalNextAttemptAt), ProposalJSON: nonBlankText(row.ProposalJSON),
		AnswersJSON: nonBlankText(row.AnswersJSON), TodoRef: nonBlankText(row.TodoRef), CreatedAt: row.CreatedAt.Time, UpdatedAt: row.UpdatedAt.Time,
		AutoAskFingerprint: nonBlankText(row.AutoAskFingerprint), OwnerActedAt: optional(row.OwnerActedAt),
		TrackNextRemindAt: optional(row.TrackNextRemindAt),
	}
}

func nonBlankText(text *string) *string {
	if text == nil || *text == "" {
		return nil
	}
	return text
}

func advicesOf(rows []models.InboxAdviceBatch) []inbox.AdviceBatch {
	batches := make([]inbox.AdviceBatch, 0, len(rows))
	for _, row := range rows {
		batches = append(batches, adviceOf(row))
	}
	return batches
}

// withTodos fills the TodoIDs of the batches from the links, ascending.
func (repository *InboxAdviceRepository) withTodos(ctx context.Context, batches []inbox.AdviceBatch) ([]inbox.AdviceBatch, error) {
	if len(batches) == 0 {
		return batches, nil
	}
	ids := make([]int64, 0, len(batches))
	for _, batch := range batches {
		ids = append(ids, batch.ID)
	}
	var links []struct {
		AdviceID int64
		TodoID   int64
	}
	if err := repository.db.WithContext(ctx).Raw(`SELECT advice_id, todo_id FROM inbox_advice_todos WHERE advice_id IN ? ORDER BY advice_id, todo_id`, ids).Scan(&links).Error; err != nil {
		return nil, fmt.Errorf("read the todos of advice: %w", err)
	}
	todos := map[int64][]int64{}
	for _, link := range links {
		todos[link.AdviceID] = append(todos[link.AdviceID], link.TodoID)
	}
	for index := range batches {
		batches[index].TodoIDs = todos[batches[index].ID]
	}
	return batches, nil
}

// changed runs a conditional write and reports whether it changed a row.
func (repository *InboxAdviceRepository) changed(ctx context.Context, statement string, arguments ...any) (bool, error) {
	result := repository.db.WithContext(ctx).Exec(statement, arguments...)
	return result.RowsAffected == 1, result.Error
}

// CreateBatch implements inbox.AdviceRepository.
func (repository *InboxAdviceRepository) CreateBatch(ctx context.Context, batch inbox.NewAdviceBatch, now time.Time) (int64, bool, error) {
	var id int64
	err := repository.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var err error
		id, err = insertBatch(tx, batch, now)
		return err
	})
	if errors.Is(err, errNoRow) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("create advice batch: %w", err)
	}
	return id, true, nil
}

const insertBatchStatement = `INSERT INTO inbox_advice_batches
	(source_chat_id, source_thread_key, source_chat_title, source_thread_title, input_snapshot, home_chat_id, home_thread_id,
	 status, next_attempt_at, reeval_watermark, created_at, updated_at)
	VALUES (?, ?, ?, ?, ?, ?, ?, 'pending_analysis', ?, ?, ?, ?)`

const insertInputStatement = `INSERT INTO inbox_advice_inputs (batch_id, source_chat_id, source_thread_key, source_message_id, created_at)
	VALUES (?, ?, ?, ?, ?) ON CONFLICT DO NOTHING`

// insertBatch inserts the batch and the ownership of its sources inside tx; errNoRow when a source is already owned.
func insertBatch(tx *gorm.DB, batch inbox.NewAdviceBatch, now time.Time) (int64, error) {
	at := stamp(now)
	if err := tx.Exec(insertBatchStatement, batch.SourceChatID, batch.SourceThreadKey, batch.ChatTitle, batch.ThreadTitle, batch.InputSnapshot,
		batch.HomeChatID, batch.HomeThreadID, adviceDueNow, batch.SnapshotMaxMessageID, at, at).Error; err != nil {
		return 0, err
	}
	var id int64
	if err := tx.Raw("SELECT last_insert_rowid()").Scan(&id).Error; err != nil {
		return 0, err
	}
	for _, source := range batch.Sources {
		result := tx.Exec(insertInputStatement, id, source.ChatID, source.ThreadKey, source.MessageID, at)
		if result.Error != nil {
			return 0, result.Error
		}
		if result.RowsAffected != 1 {
			return 0, errNoRow
		}
	}
	return id, nil
}

// AssignedMessageIDs implements inbox.AdviceRepository.
func (repository *InboxAdviceRepository) AssignedMessageIDs(ctx context.Context, chatID int64, threadKey string) (map[int64]struct{}, error) {
	var ids []int64
	err := repository.db.WithContext(ctx).Raw(`SELECT source_message_id FROM inbox_advice_inputs WHERE source_chat_id = ? AND source_thread_key = ?`,
		chatID, threadKey).Scan(&ids).Error
	if err != nil {
		return nil, fmt.Errorf("list assigned advice sources: %w", err)
	}
	assigned := make(map[int64]struct{}, len(ids))
	for _, id := range ids {
		assigned[id] = struct{}{}
	}
	return assigned, nil
}

// Get implements inbox.AdviceRepository.
func (repository *InboxAdviceRepository) Get(ctx context.Context, id int64) (inbox.AdviceBatch, error) {
	var row models.InboxAdviceBatch
	err := repository.db.WithContext(ctx).Where("id = ?", id).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return inbox.AdviceBatch{}, inbox.ErrAdviceNotFound
	}
	if err != nil {
		return inbox.AdviceBatch{}, fmt.Errorf("read advice: %w", err)
	}
	batches, err := repository.withTodos(ctx, []inbox.AdviceBatch{adviceOf(row)})
	if err != nil {
		return inbox.AdviceBatch{}, err
	}
	return batches[0], nil
}

// RecordSkip implements inbox.AdviceRepository.
func (repository *InboxAdviceRepository) RecordSkip(ctx context.Context, id int64, now time.Time) (bool, error) {
	return repository.changed(ctx, `UPDATE inbox_advice_batches SET status = 'ignored', last_error = NULL, updated_at = ?
		WHERE id = ? AND status = 'pending_analysis'`, stamp(now), id)
}

// RecordSuccess implements inbox.AdviceRepository.
func (repository *InboxAdviceRepository) RecordSuccess(ctx context.Context, id int64, resultJSON string, now time.Time) (bool, error) {
	return repository.changed(ctx, `UPDATE inbox_advice_batches SET status = 'ready', result_json = ?, next_attempt_at = ?, last_error = NULL, updated_at = ?
		WHERE id = ? AND status = 'pending_analysis'`, resultJSON, adviceDueNow, stamp(now), id)
}

// RecordAnalysisFailure implements inbox.AdviceRepository.
func (repository *InboxAdviceRepository) RecordAnalysisFailure(ctx context.Context, id int64, message string, maxAttempts int, now time.Time) (bool, error) {
	return repository.changed(ctx, `UPDATE inbox_advice_batches
		SET status = CASE WHEN analysis_attempts >= ? THEN 'failed' ELSE 'pending_analysis' END, last_error = ?, updated_at = ?
		WHERE id = ? AND status = 'pending_analysis'`, maxAttempts, message, stamp(now), id)
}

// ReserveAnalysis implements inbox.AdviceRepository.
func (repository *InboxAdviceRepository) ReserveAnalysis(ctx context.Context, id int64, now time.Time, maxAttempts int, retryDelay time.Duration) (bool, error) {
	return repository.reserve(ctx, "analysis_attempts", "pending_analysis", id, now, maxAttempts, retryDelay)
}

// ReserveDelivery implements inbox.AdviceRepository.
func (repository *InboxAdviceRepository) ReserveDelivery(ctx context.Context, id int64, now time.Time, maxAttempts int, retryDelay time.Duration) (bool, error) {
	return repository.reserve(ctx, "delivery_attempts", "ready", id, now, maxAttempts, retryDelay)
}

// reserve takes one attempt of the counter column while the batch is in status and due; a batch whose attempts are
// spent becomes failed. The counter and the status are fixed names, never caller text.
func (repository *InboxAdviceRepository) reserve(ctx context.Context, counter, status string, id int64, now time.Time, maxAttempts int, retryDelay time.Duration) (bool, error) {
	at := stamp(now)
	taken, err := repository.changed(ctx, fmt.Sprintf(`UPDATE inbox_advice_batches SET %[1]s = %[1]s + 1, next_attempt_at = ?, last_error = ?, updated_at = ?
		WHERE id = ? AND status = ? AND %[1]s < ? AND next_attempt_at <= ?`, counter), stamp(now.Add(retryDelay)), reservedNote, at, id, status, maxAttempts, at)
	if taken || err != nil {
		return taken, err
	}
	_, err = repository.changed(ctx, fmt.Sprintf(`UPDATE inbox_advice_batches SET status = 'failed', last_error = ?, updated_at = ?
		WHERE id = ? AND status = ? AND %s >= ? AND next_attempt_at <= ?`, counter), exhaustedNote, at, id, status, maxAttempts, at)
	return false, err
}

// RecordDeliverySuccess implements inbox.AdviceRepository.
func (repository *InboxAdviceRepository) RecordDeliverySuccess(ctx context.Context, id int64, sentMessageID int64, remindAt *time.Time, now time.Time) (bool, error) {
	at := stamp(now)
	reminder, arguments := "", []any{sentMessageID, at, at}
	if remindAt != nil {
		reminder = `, track_next_remind_at = CASE WHEN ` + isTracked + ` AND NOT ` + hasLinkedTodo + ` THEN ? ELSE track_next_remind_at END`
		arguments = append(arguments, stamp(*remindAt))
	}
	return repository.changed(ctx, `UPDATE inbox_advice_batches
		SET status = 'sent', sent_message_id = ?, sent_at = ?, last_error = NULL, reeval_watermark = COALESCE(reeval_watermark, 0), updated_at = ?`+reminder+`
		WHERE id = ? AND status IN ('ready', 'expired')`, append(arguments, id)...)
}

// RecordDeliveryFailure implements inbox.AdviceRepository.
func (repository *InboxAdviceRepository) RecordDeliveryFailure(ctx context.Context, id int64, message string, maxAttempts int, now time.Time) (bool, error) {
	return repository.changed(ctx, `UPDATE inbox_advice_batches
		SET status = CASE WHEN delivery_attempts >= ? THEN 'failed' ELSE 'ready' END, last_error = ?, updated_at = ?
		WHERE id = ? AND status = 'ready'`, maxAttempts, message, stamp(now), id)
}

// RecordDeliveryBusy implements inbox.AdviceRepository.
func (repository *InboxAdviceRepository) RecordDeliveryBusy(ctx context.Context, id int64, now time.Time) error {
	_, err := repository.changed(ctx, `UPDATE inbox_advice_batches
		SET delivery_attempts = MAX(delivery_attempts - 1, 0), next_attempt_at = ?, updated_at = ?
		WHERE id = ? AND status = 'ready'`, adviceDueNow, stamp(now), id)
	return err
}

// ReleaseReservations implements inbox.AdviceRepository.
func (repository *InboxAdviceRepository) ReleaseReservations(ctx context.Context, now time.Time) (int64, error) {
	result := repository.db.WithContext(ctx).Exec(`UPDATE inbox_advice_batches SET next_attempt_at = ?, updated_at = ?
		WHERE status IN ('pending_analysis', 'ready') AND last_error = ? AND next_attempt_at > ?`, adviceDueNow, stamp(now), reservedNote, stamp(now))
	if result.Error != nil {
		return 0, fmt.Errorf("release advice reservations: %w", result.Error)
	}
	return result.RowsAffected, nil
}

// Expire implements inbox.AdviceRepository.
func (repository *InboxAdviceRepository) Expire(ctx context.Context, id int64, reason string, now time.Time) (bool, error) {
	return repository.changed(ctx, `UPDATE inbox_advice_batches SET status = 'expired', last_error = ?, updated_at = ?
		WHERE id = ? AND status IN ('pending_analysis', 'ready')`, reason, stamp(now), id)
}

// ExpireStale implements inbox.AdviceRepository.
func (repository *InboxAdviceRepository) ExpireStale(ctx context.Context, rule inbox.AdviceExpiry, now time.Time) (int64, error) {
	notWhitelisted, arguments := "1 = 1", []any{}
	if len(rule.WhitelistedChats) > 0 {
		notWhitelisted, arguments = "source_chat_id NOT IN ?", []any{rule.WhitelistedChats}
	}
	homeMoved := "(home_chat_id != ? OR ifnull(home_thread_id, -1) != ifnull(?, -1))"
	cutoff := stamp(rule.CreatedBefore)
	statement := `UPDATE inbox_advice_batches SET status = 'expired', updated_at = ?,
		last_error = CASE WHEN created_at < ? THEN 'created over 24 hours ago without delivery'
		                  WHEN ` + homeMoved + ` THEN 'home destination changed'
		                  ELSE 'source chat removed from whitelist' END
		WHERE status IN ('pending_analysis', 'ready')
		  AND (created_at < ? OR ` + homeMoved + ` OR ` + notWhitelisted + `)`
	all := append([]any{stamp(now), cutoff, rule.HomeChatID, rule.HomeThreadID, cutoff, rule.HomeChatID, rule.HomeThreadID}, arguments...)
	result := repository.db.WithContext(ctx).Exec(statement, all...)
	if result.Error != nil {
		return 0, fmt.Errorf("expire advice batches: %w", result.Error)
	}
	return result.RowsAffected, nil
}

// Prune implements inbox.AdviceRepository. The decision records and the handled habit proposals made before the cutoff
// are deleted with the batches; the count is that of the batches.
func (repository *InboxAdviceRepository) Prune(ctx context.Context, cutoff time.Time) (int64, error) {
	var pruned int64
	err := repository.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		at := stamp(cutoff)
		if err := tx.Exec(`DELETE FROM inbox_owner_decisions WHERE created_at < ?`, at).Error; err != nil {
			return err
		}
		if err := tx.Exec(`DELETE FROM inbox_habit_proposals WHERE status <> 'pending' AND created_at < ?`, at).Error; err != nil {
			return err
		}
		result := tx.Exec(`DELETE FROM inbox_advice_batches
			WHERE status IN ('ignored', 'sent', 'failed', 'expired') AND updated_at <= ? AND NOT (`+openPredicate+` AND `+isTracked+`)`, at)
		pruned = result.RowsAffected
		return result.Error
	})
	if err != nil {
		return 0, fmt.Errorf("prune advice batches: %w", err)
	}
	return pruned, nil
}
func (repository *InboxAdviceRepository) list(ctx context.Context, query string, arguments ...any) ([]inbox.AdviceBatch, error) {
	var rows []models.InboxAdviceBatch
	if err := repository.db.WithContext(ctx).Raw(query, arguments...).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("list advice: %w", err)
	}
	return repository.withTodos(ctx, advicesOf(rows))
}

// LoadDueAnalysis implements inbox.AdviceRepository.
func (repository *InboxAdviceRepository) LoadDueAnalysis(ctx context.Context, now time.Time, limit int) ([]inbox.AdviceBatch, error) {
	return repository.list(ctx, `SELECT * FROM inbox_advice_batches WHERE status = 'pending_analysis' AND next_attempt_at <= ?
		ORDER BY created_at ASC, id ASC LIMIT ?`, stamp(now), limit)
}

// LoadDueDelivery implements inbox.AdviceRepository.
func (repository *InboxAdviceRepository) LoadDueDelivery(ctx context.Context, now time.Time, limit int) ([]inbox.AdviceBatch, error) {
	return repository.list(ctx, `SELECT * FROM inbox_advice_batches WHERE status = 'ready' AND next_attempt_at <= ?
		ORDER BY created_at ASC, id ASC LIMIT ?`, stamp(now), limit)
}

// ListTopicGroup implements inbox.AdviceRepository.
func (repository *InboxAdviceRepository) ListTopicGroup(ctx context.Context, chatID int64, threadKey string, now time.Time) ([]inbox.AdviceBatch, error) {
	return repository.list(ctx, `SELECT * FROM inbox_advice_batches
		WHERE source_chat_id = ? AND source_thread_key = ? AND `+openPredicate+`
		  AND reeval_watermark IS NOT NULL AND sent_at IS NOT NULL AND (sent_at >= ? AND sent_at <= ? OR `+isTracked+`)
		ORDER BY sent_at DESC, id DESC LIMIT ?`, chatID, threadKey, stamp(now.Add(-groupWindow)), stamp(now), topicGroupSize)
}

// suggestionColumns is what an analysis reads of another advice.
const suggestionColumns = `SELECT id, source_chat_title, source_thread_title,
		CASE WHEN json_valid(result_json) THEN json_extract(result_json, '$.summary') END AS summary
	FROM inbox_advice_batches `

// dismissedColumns is suggestionColumns with the reason of the dismissal: the reason of the newest dismiss, restore
// and memo record of the advice when that one is a dismiss, as dismissedReason reads it; it binds the dismiss action
// twice, then the restore and memo actions.
const dismissedColumns = `SELECT id, source_chat_title, source_thread_title,
		CASE WHEN json_valid(result_json) THEN json_extract(result_json, '$.summary') END AS summary,
		(SELECT CASE WHEN action = ? THEN json_extract(detail, '$.reason') END FROM inbox_owner_decisions
			WHERE advice_id = inbox_advice_batches.id AND action IN (?, ?, ?) ORDER BY created_at DESC, id DESC LIMIT 1) AS reason
	FROM inbox_advice_batches `

// ofChat narrows a suggestion list to one source chat, binding the chat id twice; a nil id keeps every chat.
const ofChat = ` AND (? IS NULL OR source_chat_id = ?)`

// ListOpenSuggestions implements inbox.AdviceRepository.
func (repository *InboxAdviceRepository) ListOpenSuggestions(ctx context.Context, now time.Time, onlyChat *int64) ([]inbox.OpenSuggestion, error) {
	open, err := repository.suggestions(ctx, suggestionColumns+`WHERE dismissed_at IS NULL AND resolved_at IS NULL
		  AND (status = 'ready' OR (status = 'sent' AND sent_at IS NOT NULL AND sent_at >= ? AND sent_at <= ?))`+ofChat+`
		ORDER BY created_at DESC, id DESC LIMIT ?`, stamp(now.Add(-openWindow)), stamp(now), onlyChat, onlyChat, openListSize)
	if err != nil {
		return nil, fmt.Errorf("list open advice: %w", err)
	}
	return open, nil
}

// ListRecentlyDismissed implements inbox.AdviceRepository.
func (repository *InboxAdviceRepository) ListRecentlyDismissed(ctx context.Context, now time.Time, onlyChat *int64) ([]inbox.OpenSuggestion, error) {
	// dismissed_at is always Taiwan time with +08:00, so string order is time order.
	dismissed, err := repository.suggestions(ctx, dismissedColumns+`WHERE dismissed_at >= ? AND dismissed_at <= ?`+ofChat+`
		ORDER BY dismissed_at DESC, id DESC LIMIT ?`, inbox.DecisionDismiss, inbox.DecisionDismiss, inbox.DecisionRestore, inbox.DecisionMemo,
		stamp(now.Add(-dismissedWindow)), stamp(now), onlyChat, onlyChat, openListSize)
	if err != nil {
		return nil, fmt.Errorf("list dismissed advice: %w", err)
	}
	return dismissed, nil
}

func (repository *InboxAdviceRepository) suggestions(ctx context.Context, query string, arguments ...any) ([]inbox.OpenSuggestion, error) {
	var rows []struct {
		ID                int64
		SourceChatTitle   *string
		SourceThreadTitle *string
		Summary           *string
		Reason            *string
	}
	if err := repository.db.WithContext(ctx).Raw(query, arguments...).Scan(&rows).Error; err != nil {
		return nil, err
	}
	suggestions := make([]inbox.OpenSuggestion, 0, len(rows))
	for _, row := range rows {
		suggestion := inbox.OpenSuggestion{ID: row.ID, SourceChatTitle: row.SourceChatTitle, SourceThreadTitle: row.SourceThreadTitle}
		if row.Summary != nil {
			suggestion.Summary = *row.Summary
		}
		if row.Reason != nil {
			if reason := inbox.DismissReason(*row.Reason); reason.Valid() {
				suggestion.Reason = &reason
			}
		}
		suggestions = append(suggestions, suggestion)
	}
	return suggestions, nil
}

// TopicHasUnsent implements inbox.AdviceRepository.
func (repository *InboxAdviceRepository) TopicHasUnsent(ctx context.Context, chatID int64, threadKey string) (bool, error) {
	var count int64
	err := repository.db.WithContext(ctx).Raw(`SELECT count(*) FROM (SELECT 1 FROM inbox_advice_batches
		WHERE source_chat_id = ? AND source_thread_key = ? AND status IN ('pending_analysis', 'ready') LIMIT 1)`, chatID, threadKey).Scan(&count).Error
	return count > 0, err
}

// ListOpenSent implements inbox.AdviceRepository.
func (repository *InboxAdviceRepository) ListOpenSent(ctx context.Context) ([]inbox.AdviceBatch, error) {
	return repository.list(ctx, `SELECT * FROM inbox_advice_batches WHERE `+openPredicate+` AND reeval_watermark IS NOT NULL ORDER BY sent_at ASC, id ASC`)
}

// ListActive implements inbox.AdviceRepository.
func (repository *InboxAdviceRepository) ListActive(ctx context.Context) ([]inbox.AdviceBatch, error) {
	return repository.list(ctx, `SELECT * FROM inbox_advice_batches WHERE `+openPredicate+` ORDER BY sent_at DESC, id DESC`)
}

// ListDelivered implements inbox.AdviceRepository.
func (repository *InboxAdviceRepository) ListDelivered(ctx context.Context) ([]inbox.AdviceBatch, error) {
	return repository.list(ctx, `SELECT * FROM inbox_advice_batches WHERE status = 'sent' ORDER BY id DESC`)
}

// ResolveReply implements inbox.AdviceRepository.
func (repository *InboxAdviceRepository) ResolveReply(ctx context.Context, chatID, messageID int64) (int64, bool, error) {
	var ids []int64
	err := repository.db.WithContext(ctx).Raw(`SELECT id FROM inbox_advice_batches WHERE home_chat_id = ? AND sent_message_id = ? AND status = 'sent' LIMIT 1`,
		chatID, messageID).Scan(&ids).Error
	if err == nil && len(ids) == 0 {
		err = repository.db.WithContext(ctx).Raw(`SELECT advice_id FROM inbox_advice_messages WHERE chat_id = ? AND telegram_message_id = ? LIMIT 1`,
			chatID, messageID).Scan(&ids).Error
	}
	if err != nil || len(ids) == 0 {
		return 0, false, err
	}
	return ids[0], true, nil
}

// ReserveReeval implements inbox.AdviceRepository.
func (repository *InboxAdviceRepository) ReserveReeval(ctx context.Context, id int64, now time.Time, retryDelay time.Duration) (bool, error) {
	return repository.reserveReeval(repository.db.WithContext(ctx), id, now, retryDelay)
}

func (repository *InboxAdviceRepository) reserveReeval(tx *gorm.DB, id int64, now time.Time, retryDelay time.Duration) (bool, error) {
	at := stamp(now)
	result := tx.Exec(`UPDATE inbox_advice_batches SET reeval_attempts = reeval_attempts + 1, reeval_next_attempt_at = ?, updated_at = ?
		WHERE id = ? AND `+openPredicate+` AND reeval_attempts < ? AND (reeval_next_attempt_at IS NULL OR reeval_next_attempt_at <= ?)`,
		stamp(now.Add(retryDelay)), at, id, reevalAttempts, at)
	return result.RowsAffected == 1, result.Error
}

// AdvanceExhaustedReeval implements inbox.AdviceRepository.
func (repository *InboxAdviceRepository) AdvanceExhaustedReeval(ctx context.Context, id int64, watermark int64, now time.Time) error {
	return repository.advanceExhausted(repository.db.WithContext(ctx), id, watermark, now)
}

func (repository *InboxAdviceRepository) advanceExhausted(tx *gorm.DB, id int64, watermark int64, now time.Time) error {
	return tx.Exec(`UPDATE inbox_advice_batches SET reeval_watermark = ?, reeval_attempts = 0, reeval_next_attempt_at = NULL, updated_at = ?
		WHERE id = ? AND `+openPredicate+` AND reeval_attempts >= ?`, watermark, stamp(now), id, reevalAttempts).Error
}

// RecordReevalFailure implements inbox.AdviceRepository.
func (repository *InboxAdviceRepository) RecordReevalFailure(ctx context.Context, id int64, message string, watermark int64, now time.Time) (bool, error) {
	return repository.failReeval(ctx, []int64{id}, message, watermark, now)
}

// RecordGroupReevalFailure implements inbox.AdviceRepository.
func (repository *InboxAdviceRepository) RecordGroupReevalFailure(ctx context.Context, memberIDs []int64, message string, watermark int64, now time.Time) (bool, error) {
	if len(memberIDs) == 0 {
		return false, nil
	}
	return repository.failReeval(ctx, memberIDs, message, watermark, now)
}

// failReeval notes the failure on every member; the attempts of the first member decide whether they are spent, and
// then every member moves to the watermark with its attempts cleared.
func (repository *InboxAdviceRepository) failReeval(ctx context.Context, memberIDs []int64, message string, watermark int64, now time.Time) (bool, error) {
	exhausted := false
	err := repository.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var attempts int
		if err := tx.Raw(`SELECT reeval_attempts FROM inbox_advice_batches WHERE id = ?`, memberIDs[0]).Scan(&attempts).Error; err != nil {
			return err
		}
		exhausted = attempts >= reevalAttempts
		for _, id := range memberIDs {
			statement := `UPDATE inbox_advice_batches SET last_error = ?, updated_at = ? WHERE id = ? AND dismissed_at IS NULL AND resolved_at IS NULL`
			arguments := []any{message, stamp(now), id}
			if exhausted {
				statement = `UPDATE inbox_advice_batches SET reeval_watermark = ?, reeval_attempts = 0, reeval_next_attempt_at = NULL, last_error = ?, updated_at = ?
					WHERE id = ? AND dismissed_at IS NULL AND resolved_at IS NULL`
				arguments = []any{watermark, message, stamp(now), id}
			}
			if err := tx.Exec(statement, arguments...).Error; err != nil {
				return err
			}
		}
		return nil
	})
	return exhausted, err
}

func claimInbound(tx *gorm.DB, id int64, inbound []inbox.SourceRef, now time.Time) error {
	for _, source := range inbound {
		if err := tx.Exec(insertInputStatement, id, source.ChatID, source.ThreadKey, source.MessageID, stamp(now)).Error; err != nil {
			return err
		}
	}
	return nil
}

// commitOpen runs one write that must change exactly the open batch id, and claims the inbound messages with it.
func (repository *InboxAdviceRepository) commitOpen(ctx context.Context, id int64, inbound []inbox.SourceRef, now time.Time, statement string, arguments ...any) (bool, error) {
	return repository.commitOpenThen(ctx, id, inbound, now, nil, statement, arguments...)
}

// commitOpenThen is commitOpen that also runs then, when given, in the same transaction after the write.
func (repository *InboxAdviceRepository) commitOpenThen(ctx context.Context, id int64, inbound []inbox.SourceRef, now time.Time, then func(tx *gorm.DB) error, statement string, arguments ...any) (bool, error) {
	err := repository.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		result := tx.Exec(statement, arguments...)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return errNoRow
		}
		if then != nil {
			if err := then(tx); err != nil {
				return err
			}
		}
		return claimInbound(tx, id, inbound, now)
	})
	if errors.Is(err, errNoRow) {
		return false, nil
	}
	return err == nil, err
}

// CommitReevalResolved implements inbox.AdviceRepository.
func (repository *InboxAdviceRepository) CommitReevalResolved(ctx context.Context, id int64, state inbox.AdviceState, resolvedAt time.Time, watermark int64, inbound []inbox.SourceRef) (bool, error) {
	at := stamp(resolvedAt)
	return repository.commitOpen(ctx, id, inbound, resolvedAt, `UPDATE inbox_advice_batches
		SET `+resolveByReeval+`, reeval_watermark = ?, reeval_attempts = 0, reeval_next_attempt_at = NULL, last_error = NULL, updated_at = ?
		WHERE id = ? AND `+openPredicate+` AND `+matchesState, append([]any{at, at, watermark, at, id}, stateArguments(state)...)...)
}

// automaticallyAnswered holds for a batch an automatic send went out for.
const automaticallyAnswered = `EXISTS (SELECT 1 FROM inbox_advice_outbound o
	WHERE o.advice_id = inbox_advice_batches.id AND o.origin = 'auto' AND o.status = 'sent')`

// resolveByReeval applies a resolved decision of a re-evaluation, binding the resolution time and the time of the mark.
// An automatically answered batch stays unresolved and gets awaiting_owner_since in result_json instead; a resolved
// batch has no next tracking reminder.
const resolveByReeval = `resolved_at = CASE WHEN ` + automaticallyAnswered + ` THEN NULL ELSE ? END,
	track_next_remind_at = CASE WHEN ` + automaticallyAnswered + ` THEN track_next_remind_at ELSE NULL END,
	resolved_by = CASE WHEN ` + automaticallyAnswered + ` THEN NULL ELSE 'reeval' END,
	result_json = CASE WHEN ` + automaticallyAnswered + ` AND json_valid(result_json)
		THEN json_set(result_json, '$.awaiting_owner_since', ?) ELSE result_json END`

// replaceContent writes a new result_json, bound twice, over the stored one while keeping the stored kind, tracking, memo,
// awaiting_owner_since and own_chat_draft as they are at the time of the write, and the stored title when the new one
// has none.
const replaceContent = `result_json = CASE WHEN json_valid(result_json)
	THEN json_patch(json_patch(json_patch('{}', json_object('title', json_extract(result_json, '$.title'))), ?),
		json_object('kind', json_extract(result_json, '$.kind'), 'tracking', json_extract(result_json, '$.tracking'),
			'memo', json_extract(result_json, '$.memo'),
			'awaiting_owner_since', json_extract(result_json, '$.awaiting_owner_since'),
			'own_chat_draft', json_extract(result_json, '$.own_chat_draft')))
	ELSE ? END`

// replaceContentAndKind is replaceContent that takes the kind and tracking of the new result_json.
const replaceContentAndKind = `result_json = CASE WHEN json_valid(result_json)
	THEN json_patch(json_patch(json_patch('{}', json_object('title', json_extract(result_json, '$.title'))), ?),
		json_object('memo', json_extract(result_json, '$.memo'),
			'awaiting_owner_since', json_extract(result_json, '$.awaiting_owner_since'),
			'own_chat_draft', json_extract(result_json, '$.own_chat_draft')))
	ELSE ? END`

// contentWrite is the SET clause of a content change and its arguments.
func contentWrite(change inbox.ContentChange) (string, []any) {
	arguments := []any{change.ResultJSON, change.ResultJSON}
	switch {
	case !change.KindAndTracking:
		return replaceContent, arguments
	case change.KeepRemind:
		return replaceContentAndKind, arguments
	}
	return replaceContentAndKind + `, track_next_remind_at = ?`, append(arguments, optionalStamp(change.TrackNextRemindAt))
}

// CommitReevalUpdate implements inbox.AdviceRepository.
func (repository *InboxAdviceRepository) CommitReevalUpdate(ctx context.Context, id int64, state inbox.AdviceState, resultJSON string, watermark int64, inbound []inbox.SourceRef, now time.Time) (bool, error) {
	return repository.CommitReevalChange(ctx, id, state, inbox.ContentChange{ResultJSON: resultJSON}, watermark, inbound, now)
}

// CommitReevalChange implements inbox.AdviceRepository.
func (repository *InboxAdviceRepository) CommitReevalChange(ctx context.Context, id int64, state inbox.AdviceState, change inbox.ContentChange, watermark int64, inbound []inbox.SourceRef, now time.Time) (bool, error) {
	content, arguments := contentWrite(change)
	condition := openPredicate + ` AND ` + matchesState
	if change.StartsTracking {
		condition += ` AND NOT ` + hasLinkedTodo
	}
	arguments = append(append(arguments, watermark, stamp(now), id), stateArguments(state)...)
	return repository.commitOpenThen(ctx, id, inbound, now, func(tx *gorm.DB) error { return followAdvice(tx, id, now) }, `UPDATE inbox_advice_batches
		SET `+content+`, reeval_watermark = ?, reeval_attempts = 0, reeval_next_attempt_at = NULL, last_error = NULL, updated_at = ?
		WHERE id = ? AND `+condition, arguments...)
}

// CommitReevalSeparate implements inbox.AdviceRepository.
func (repository *InboxAdviceRepository) CommitReevalSeparate(ctx context.Context, id int64, state inbox.AdviceState, watermark int64, now time.Time) (bool, error) {
	return repository.changed(ctx, `UPDATE inbox_advice_batches
		SET reeval_watermark = ?, reeval_attempts = 0, reeval_next_attempt_at = NULL, last_error = NULL, updated_at = ?
		WHERE id = ? AND `+openPredicate+` AND `+matchesState, append([]any{watermark, stamp(now), id}, stateArguments(state)...)...)
}

// CommitReevalUnchanged implements inbox.AdviceRepository.
func (repository *InboxAdviceRepository) CommitReevalUnchanged(ctx context.Context, id int64, state inbox.AdviceState, watermark int64, inbound []inbox.SourceRef, now time.Time) (bool, error) {
	return repository.commitOpen(ctx, id, inbound, now, `UPDATE inbox_advice_batches SET `+memberWatermark+` WHERE id = ? AND `+openPredicate+` AND `+matchesState,
		append([]any{watermark, stamp(now), id}, stateArguments(state)...)...)
}

// ReserveGroupReeval implements inbox.AdviceRepository.
func (repository *InboxAdviceRepository) ReserveGroupReeval(ctx context.Context, memberIDs []int64, now time.Time, retryDelay time.Duration) (bool, error) {
	if len(memberIDs) == 0 {
		return false, nil
	}
	err := repository.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for _, id := range memberIDs {
			reserved, err := repository.reserveReeval(tx, id, now, retryDelay)
			if err != nil {
				return err
			}
			if !reserved {
				return errNoRow
			}
		}
		return nil
	})
	if errors.Is(err, errNoRow) {
		return false, nil
	}
	return err == nil, err
}

// AdvanceExhaustedGroupReeval implements inbox.AdviceRepository.
func (repository *InboxAdviceRepository) AdvanceExhaustedGroupReeval(ctx context.Context, memberIDs []int64, watermark int64, now time.Time) error {
	return repository.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for _, id := range memberIDs {
			if err := repository.advanceExhausted(tx, id, watermark, now); err != nil {
				return err
			}
		}
		return nil
	})
}

// CommitGroupReeval implements inbox.AdviceRepository.
func (repository *InboxAdviceRepository) CommitGroupReeval(ctx context.Context, commit inbox.GroupCommit, now time.Time) ([]int64, bool, error) {
	var dropped []int64
	err := repository.db.WithContext(ctx).Transaction(func(tx *gorm.DB) (err error) {
		if dropped, err = dropStale(tx, commit, now); err != nil {
			return err
		}
		return repository.writeGroup(tx, commit, dropped, now)
	})
	if errors.Is(err, errNoRow) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return dropped, true, nil
}

// dropStale returns the open members of commit that left their state, or that start tracking while a todo is linked, and
// gives back their reserved attempts.
func dropStale(tx *gorm.DB, commit inbox.GroupCommit, now time.Time) ([]int64, error) {
	starting := map[int64]bool{}
	for _, update := range commit.Updates {
		starting[update.AdviceID] = update.StartsTracking
	}
	var dropped []int64
	for _, id := range commit.MemberIDs {
		condition := matchesState
		if starting[id] {
			condition += ` AND NOT ` + hasLinkedTodo
		}
		var stale int64
		if err := tx.Raw(`SELECT count(*) FROM inbox_advice_batches WHERE id = ? AND `+openPredicate+` AND NOT (`+condition+`)`,
			append([]any{id}, stateArguments(commit.States[id])...)...).Scan(&stale).Error; err != nil {
			return nil, err
		}
		if stale == 0 {
			continue
		}
		if err := tx.Exec(`UPDATE inbox_advice_batches SET `+giveBackReeval+` WHERE id = ?`, stamp(now), id).Error; err != nil {
			return nil, err
		}
		dropped = append(dropped, id)
	}
	return dropped, nil
}

const memberWatermark = `reeval_watermark = ?, reeval_attempts = 0, reeval_next_attempt_at = NULL, last_error = NULL, updated_at = ?`

// writeGroup writes a group outcome but for the dropped members inside tx; errNoRow when a member is no longer open or a
// new batch's source is owned.
func (repository *InboxAdviceRepository) writeGroup(tx *gorm.DB, commit inbox.GroupCommit, dropped []int64, now time.Time) error {
	at := stamp(now)
	touch := func(statement string, arguments ...any) error {
		result := tx.Exec(statement+` AND `+openPredicate, arguments...)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return errNoRow
		}
		return nil
	}
	touched := map[int64]bool{}
	for _, id := range dropped {
		touched[id] = true
	}
	for _, update := range commit.Updates {
		if slices.Contains(dropped, update.AdviceID) {
			continue
		}
		content, arguments := contentWrite(update.ContentChange)
		if err := touch(`UPDATE inbox_advice_batches SET `+content+`, `+memberWatermark+` WHERE id = ?`, append(arguments, commit.Watermark, at, update.AdviceID)...); err != nil {
			return err
		}
		if err := followAdvice(tx, update.AdviceID, now); err != nil {
			return err
		}
		touched[update.AdviceID] = true
	}
	for _, id := range commit.Resolutions {
		if slices.Contains(dropped, id) {
			continue
		}
		if err := touch(`UPDATE inbox_advice_batches SET `+resolveByReeval+`, `+memberWatermark+` WHERE id = ?`, stamp(commit.ResolvedAt), stamp(commit.ResolvedAt), commit.Watermark, at, id); err != nil {
			return err
		}
		touched[id] = true
	}
	for _, id := range commit.MemberIDs {
		if touched[id] {
			continue
		}
		if err := touch(`UPDATE inbox_advice_batches SET `+memberWatermark+` WHERE id = ?`, commit.Watermark, at, id); err != nil {
			return err
		}
	}
	members := map[int64]inbox.SourceRef{}
	for _, id := range commit.MemberIDs {
		var row models.InboxAdviceBatch
		if err := tx.Where("id = ?", id).Take(&row).Error; err != nil {
			return err
		}
		members[id] = inbox.SourceRef{ChatID: row.SourceChatID, ThreadKey: row.SourceThreadKey}
	}
	for _, assignment := range commit.Assignments {
		if assignment.AdviceID == nil || slices.Contains(dropped, *assignment.AdviceID) {
			continue
		}
		owner, isMember := members[*assignment.AdviceID]
		if !isMember {
			return errNoRow
		}
		owner.MessageID = assignment.MessageID
		if err := claimInbound(tx, *assignment.AdviceID, []inbox.SourceRef{owner}, now); err != nil {
			return err
		}
	}
	if commit.NewBatch != nil {
		if _, err := insertBatch(tx, *commit.NewBatch, now); err != nil {
			return err
		}
	}
	return nil
}

// SetSourceTitles implements inbox.AdviceRepository.
func (repository *InboxAdviceRepository) SetSourceTitles(ctx context.Context, id int64, chat, topic *string, now time.Time) error {
	return repository.db.WithContext(ctx).Exec(`UPDATE inbox_advice_batches
		SET source_chat_title = COALESCE(NULLIF(trim(source_chat_title), ''), ?),
		    source_thread_title = COALESCE(NULLIF(trim(source_thread_title), ''), ?), updated_at = ?
		WHERE id = ?`, trimmedOrNil(chat), trimmedOrNil(topic), stamp(now), id).Error
}

// SetTodoRef implements inbox.AdviceRepository.
func (repository *InboxAdviceRepository) SetTodoRef(ctx context.Context, id int64, todoRef, autoContent string, now time.Time) (bool, error) {
	todoID, err := todoIDOf(todoRef)
	if err != nil {
		return false, err
	}
	linked := false
	err = repository.db.WithContext(ctx).Transaction(func(tx *gorm.DB) (err error) {
		linked, err = linkAdviceTodo(tx, id, todoID, true, now)
		if err == nil && linked && autoContent != "" {
			err = recordAutoContent(tx, todoID, autoContent, now)
		}
		if err != nil || !linked {
			return err
		}
		return recordDecision(tx, id, inbox.DecisionTodo, map[string]string{"ref": todoRef}, now)
	})
	return linked && err == nil, err
}

// ListAwaitingOwner implements inbox.AdviceRepository.
func (repository *InboxAdviceRepository) ListAwaitingOwner(ctx context.Context, ids []int64) (map[int64]bool, error) {
	waiting := map[int64]bool{}
	if len(ids) == 0 {
		return waiting, nil
	}
	var marked []int64
	// the stored times share one layout and zone, so they compare as text
	err := repository.db.WithContext(ctx).Raw(`WITH marked AS (
			SELECT id, owner_acted_at, json_extract(result_json, '$.awaiting_owner_since') AS since
			FROM inbox_advice_batches WHERE id IN ? AND json_valid(result_json))
		SELECT id FROM marked WHERE since IS NOT NULL
			AND (owner_acted_at IS NULL OR owner_acted_at < since)
			AND NOT EXISTS (SELECT 1 FROM inbox_advice_messages m WHERE m.advice_id = marked.id AND m.role = 'user' AND m.created_at >= since)
			AND NOT EXISTS (SELECT 1 FROM inbox_advice_outbound o WHERE o.advice_id = marked.id AND o.origin = 'manual' AND o.created_at >= since)
			AND NOT EXISTS (SELECT 1 FROM memories k WHERE k.source_advice_id = marked.id AND k.created_at >= since)`, ids).Scan(&marked).Error
	if err != nil {
		return nil, fmt.Errorf("list the advice waiting for the owner: %w", err)
	}
	for _, id := range marked {
		waiting[id] = true
	}
	return waiting, nil
}

// SurfacedSources implements inbox.AdviceRepository.
func (repository *InboxAdviceRepository) SurfacedSources(ctx context.Context) (map[inbox.SourceRef]struct{}, error) {
	var rows []struct {
		SourceChatID    int64
		SourceThreadKey string
		SourceMessageID int64
	}
	err := repository.db.WithContext(ctx).Raw(`SELECT i.source_chat_id, i.source_thread_key, i.source_message_id
		FROM inbox_advice_inputs i JOIN inbox_advice_batches b ON b.id = i.batch_id WHERE b.status IN ('ready', 'sent')`).Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("list surfaced advice sources: %w", err)
	}
	surfaced := make(map[inbox.SourceRef]struct{}, len(rows))
	for _, row := range rows {
		surfaced[inbox.SourceRef{ChatID: row.SourceChatID, ThreadKey: row.SourceThreadKey, MessageID: row.SourceMessageID}] = struct{}{}
	}
	return surfaced, nil
}

// LatestOwnedInbound implements inbox.AdviceRepository.
func (repository *InboxAdviceRepository) LatestOwnedInbound(ctx context.Context, id int64) (inbox.SourceRef, bool, error) {
	var rows []struct {
		SourceChatID    int64
		SourceThreadKey string
		SourceMessageID int64
	}
	err := repository.db.WithContext(ctx).Raw(`SELECT source_chat_id, source_thread_key, source_message_id FROM inbox_advice_inputs
		WHERE batch_id = ? ORDER BY source_message_id DESC LIMIT 1`, id).Scan(&rows).Error
	if err != nil || len(rows) == 0 {
		return inbox.SourceRef{}, false, err
	}
	return inbox.SourceRef{ChatID: rows[0].SourceChatID, ThreadKey: rows[0].SourceThreadKey, MessageID: rows[0].SourceMessageID}, true, nil
}

// Dismiss implements inbox.AdviceRepository.
func (repository *InboxAdviceRepository) Dismiss(ctx context.Context, id int64, reason *inbox.DismissReason, now time.Time) error {
	at := stamp(now)
	changed, err := repository.decided(ctx, id, inbox.DecisionDismiss, now, func(*gorm.DB) (any, error) {
		return reasonDetail(reason), nil
	}, `UPDATE inbox_advice_batches SET dismissed_at = ?, track_next_remind_at = NULL, updated_at = ? WHERE id = ? AND `+openPredicate, at, at, id)
	return repository.actionResult(ctx, id, changed, err)
}

// SetKind implements inbox.AdviceRepository.
func (repository *InboxAdviceRepository) SetKind(ctx context.Context, id int64, kind inbox.AdviceKind, now time.Time) error {
	changed := false
	err := repository.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		before, err := kindIn(tx, id)
		if err != nil {
			return err
		}
		result := tx.Exec(`UPDATE inbox_advice_batches SET `+setResultKind+`, updated_at = ?, owner_acted_at = ? WHERE id = ? AND `+openPredicate,
			kind, stamp(now), stamp(now), id)
		changed = result.RowsAffected == 1
		if result.Error != nil || !changed {
			return result.Error
		}
		return recordKindChange(tx, id, before, kind, now)
	})
	return repository.actionResult(ctx, id, changed && err == nil, err)
}

// Restore implements inbox.AdviceRepository.
func (repository *InboxAdviceRepository) Restore(ctx context.Context, id int64, now time.Time) error {
	changed, err := repository.decided(ctx, id, inbox.DecisionRestore, now, func(tx *gorm.DB) (any, error) {
		reason, err := dismissedReason(tx, id)
		return reasonDetail(reason), err
	}, `UPDATE inbox_advice_batches SET dismissed_at = NULL, updated_at = ?,
		track_next_remind_at = CASE WHEN `+isTracked+` AND NOT `+hasLinkedTodo+` THEN ? ELSE NULL END
		WHERE id = ? AND status = 'sent' AND dismissed_at IS NOT NULL AND resolved_at IS NULL`, stamp(now), stamp(now.Add(inbox.TrackRemindInterval)), id)
	return repository.actionResult(ctx, id, changed, err)
}

// decided runs the update of an owner action on an advice and, when it changed the advice, records the action in the
// same transaction with the detail that detailOf reads in it; a nil detail stores NULL.
func (repository *InboxAdviceRepository) decided(ctx context.Context, id int64, action inbox.DecisionAction, now time.Time, detailOf func(*gorm.DB) (any, error), statement string, arguments ...any) (bool, error) {
	changed := false
	err := repository.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		result := tx.Exec(statement, arguments...)
		changed = result.RowsAffected == 1
		if result.Error != nil || !changed {
			return result.Error
		}
		detail, err := detailOf(tx)
		if err != nil {
			return err
		}
		return recordDecision(tx, id, action, detail, now)
	})
	return changed && err == nil, err
}

// actionResult tells a refused action from a missing advice.
func (repository *InboxAdviceRepository) actionResult(ctx context.Context, id int64, changed bool, err error) error {
	if err != nil || changed {
		return err
	}
	if _, err := repository.Get(ctx, id); err != nil {
		return err
	}
	return inbox.ErrAdviceInvalidState
}

// RecordDiscussionMessage implements inbox.AdviceRepository. A message that is recorded sets updated_at of its advice to
// the time of the message in the same transaction; a duplicate records nothing and changes nothing.
func (repository *InboxAdviceRepository) RecordDiscussionMessage(ctx context.Context, message inbox.AdviceDiscussionMessage, now time.Time) (bool, error) {
	recorded := false
	err := repository.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		result := tx.Exec(`INSERT INTO inbox_advice_messages (advice_id, role, text, via, chat_id, thread_id, telegram_message_id, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT DO NOTHING`, message.AdviceID, message.Role, message.Text, message.Via, message.ChatID,
			message.ThreadID, message.TelegramMessageID, stamp(now))
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return nil
		}
		recorded = true
		return tx.Exec(`UPDATE inbox_advice_batches SET updated_at = ? WHERE id = ?`, stamp(now), message.AdviceID).Error
	})
	if err != nil {
		return false, fmt.Errorf("record advice message: %w", err)
	}
	return recorded, nil
}

// ListDiscussion implements inbox.AdviceRepository.
func (repository *InboxAdviceRepository) ListDiscussion(ctx context.Context, adviceID int64) ([]inbox.AdviceDiscussionEntry, error) {
	var rows []struct {
		ID                int64
		AdviceID          int64
		Role              string
		Text              string
		Via               string
		ChatID            int64
		ThreadID          *int64
		TelegramMessageID *int64
		CreatedAt         models.Time
	}
	err := repository.db.WithContext(ctx).Raw(`SELECT id, advice_id, role, text, via, chat_id, thread_id, telegram_message_id, created_at
		FROM inbox_advice_messages WHERE advice_id = ? ORDER BY id ASC`, adviceID).Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("list advice discussion: %w", err)
	}
	entries := make([]inbox.AdviceDiscussionEntry, 0, len(rows))
	for _, row := range rows {
		entries = append(entries, inbox.AdviceDiscussionEntry{
			ID: row.ID, AdviceID: row.AdviceID, Role: row.Role, Text: row.Text, Via: row.Via, ChatID: row.ChatID, ThreadID: row.ThreadID,
			TelegramMessageID: row.TelegramMessageID, CreatedAt: row.CreatedAt.Time,
		})
	}
	return entries, nil
}

// LastTelegramMessageID implements inbox.AdviceRepository.
func (repository *InboxAdviceRepository) LastTelegramMessageID(ctx context.Context, adviceID int64) (int64, bool, error) {
	var ids []int64
	err := repository.db.WithContext(ctx).Raw(`SELECT telegram_message_id FROM inbox_advice_messages
		WHERE advice_id = ? AND telegram_message_id IS NOT NULL ORDER BY id DESC LIMIT 1`, adviceID).Scan(&ids).Error
	if err != nil || len(ids) == 0 {
		return 0, false, err
	}
	return ids[0], true, nil
}

// SetProposal implements inbox.AdviceRepository.
func (repository *InboxAdviceRepository) SetProposal(ctx context.Context, id int64, proposalJSON, answersJSON *string, now time.Time) (bool, error) {
	changed := false
	err := repository.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var before []struct {
			AnswersJSON *string `gorm:"column:answers_json"`
			ResultJSON  *string `gorm:"column:result_json"`
		}
		if err := tx.Raw(`SELECT answers_json, result_json FROM inbox_advice_batches WHERE id = ?`, id).Scan(&before).Error; err != nil {
			return err
		}
		result := tx.Exec(`UPDATE inbox_advice_batches SET proposal_json = ?, answers_json = ?, updated_at = ? WHERE id = ? AND status = 'sent'`,
			proposalJSON, answersJSON, stamp(now), id)
		changed = result.RowsAffected == 1
		if result.Error != nil || !changed {
			return result.Error
		}
		if err := recordAnswers(tx, id, before[0].ResultJSON, before[0].AnswersJSON, answersJSON, now); err != nil {
			return err
		}
		return followAdvice(tx, id, now)
	})
	return changed && err == nil, err
}

// AdoptDraft implements inbox.AdviceRepository.
func (repository *InboxAdviceRepository) AdoptDraft(ctx context.Context, id int64, resultJSON string, clearAnswers bool, start *inbox.TrackingStart, now time.Time) (bool, error) {
	changed := false
	err := repository.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		before, err := kindIn(tx, id)
		if err != nil {
			return err
		}
		if start != nil {
			if err := refusedForTodo(tx, id); err != nil {
				return err
			}
		}
		result := tx.Exec(`UPDATE inbox_advice_batches SET result_json = ?, proposal_json = NULL,
			answers_json = CASE WHEN ? THEN NULL ELSE answers_json END, updated_at = ?, owner_acted_at = ?
			WHERE id = ? AND status = 'sent' AND proposal_json IS NOT NULL`, resultJSON, clearAnswers, stamp(now), stamp(now), id)
		changed = result.RowsAffected == 1
		if result.Error != nil || !changed {
			return result.Error
		}
		if start != nil {
			encoded, err := json.Marshal(start.Tracking)
			if err != nil {
				return fmt.Errorf("encode the tracking of advice %d: %w", id, err)
			}
			if err := tx.Exec(`UPDATE inbox_advice_batches SET `+startTracked+` WHERE id = ? AND `+mayStartTracking,
				string(encoded), stamp(start.RemindAt), id).Error; err != nil {
				return fmt.Errorf("start tracking advice %d: %w", id, err)
			}
		}
		if err := tx.Exec(`UPDATE inbox_advice_batches SET track_next_remind_at = NULL WHERE id = ? AND NOT `+isTracked, id).Error; err != nil {
			return fmt.Errorf("clear the tracking reminder of advice %d: %w", id, err)
		}
		after, err := kindIn(tx, id)
		if err != nil {
			return err
		}
		if err := recordKindChange(tx, id, before, after, now); err != nil {
			return err
		}
		return followAdvice(tx, id, now)
	})
	return changed && err == nil, err
}

// ClearProposal implements inbox.AdviceRepository.
func (repository *InboxAdviceRepository) ClearProposal(ctx context.Context, id int64, now time.Time) (bool, error) {
	return repository.changed(ctx, `UPDATE inbox_advice_batches SET proposal_json = NULL, updated_at = ?, owner_acted_at = ? WHERE id = ? AND proposal_json IS NOT NULL`, stamp(now), stamp(now), id)
}

// trimmedOrNil is the text without surrounding blanks; nil for missing or blank text.
func trimmedOrNil(text *string) *string {
	if text == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*text)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

// ListAutoAskFacts implements inbox.AutoAskRepository.
func (repository *InboxAdviceRepository) ListAutoAskFacts(ctx context.Context) ([]inbox.AutoAskFacts, error) {
	batches, err := repository.list(ctx, `SELECT * FROM inbox_advice_batches WHERE `+openPredicate+` ORDER BY id ASC`)
	if err != nil {
		return nil, fmt.Errorf("list advice for automatic asking: %w", err)
	}
	facts := make([]inbox.AutoAskFacts, 0, len(batches))
	for _, batch := range batches {
		fact, err := repository.autoAskFactsOf(ctx, batch)
		if err != nil {
			return nil, err
		}
		facts = append(facts, fact)
	}
	return facts, nil
}

func (repository *InboxAdviceRepository) autoAskFactsOf(ctx context.Context, batch inbox.AdviceBatch) (inbox.AutoAskFacts, error) {
	var row struct {
		LatestInput *models.Time
		LatestChat  *models.Time
		Memories    int
		AutoSent    int
	}
	err := repository.db.WithContext(ctx).Raw(`SELECT
		(SELECT MAX(created_at) FROM inbox_advice_inputs WHERE batch_id = @id) AS latest_input,
		(SELECT MAX(created_at) FROM (
			SELECT created_at FROM inbox_advice_messages WHERE advice_id = @id AND role = 'user'
			UNION ALL SELECT created_at FROM inbox_advice_outbound WHERE advice_id = @id AND origin = 'manual'
			UNION ALL SELECT owner_acted_at FROM inbox_advice_batches WHERE id = @id AND owner_acted_at IS NOT NULL)) AS latest_chat,
		(SELECT COUNT(*) FROM memories WHERE source_advice_id = @id) AS memories,
		(SELECT COUNT(*) FROM inbox_advice_outbound WHERE advice_id = @id AND origin = 'auto' AND status = 'sent') AS auto_sent`,
		sql.Named("id", batch.ID)).Scan(&row).Error
	if err != nil {
		return inbox.AutoAskFacts{}, fmt.Errorf("read the facts of advice %d: %w", batch.ID, err)
	}
	var inputs []int64
	if err := repository.db.WithContext(ctx).Raw(`SELECT source_message_id FROM inbox_advice_inputs WHERE batch_id = ? ORDER BY source_message_id`, batch.ID).Scan(&inputs).Error; err != nil {
		return inbox.AutoAskFacts{}, fmt.Errorf("read the inputs of advice %d: %w", batch.ID, err)
	}
	fact := inbox.AutoAskFacts{InputIDs: inputs, Batch: batch, ContentAt: batch.CreatedAt, HasMemory: row.Memories > 0, AutoSent: row.AutoSent}
	if batch.SentAt != nil {
		fact.ContentAt = *batch.SentAt
	}
	if row.LatestInput != nil && row.LatestInput.After(fact.ContentAt) {
		fact.ContentAt = row.LatestInput.Time
	}
	if row.LatestChat != nil {
		acted := row.LatestChat.Time
		fact.OwnerActedAt = &acted
	}
	return fact, nil
}

// MarkAutoAskAttempt implements inbox.AutoAskRepository. The advice itself is not touched: updated_at stays.
func (repository *InboxAdviceRepository) MarkAutoAskAttempt(ctx context.Context, id int64, fingerprint string) error {
	if err := repository.db.WithContext(ctx).Exec(`UPDATE inbox_advice_batches SET auto_ask_fingerprint = ? WHERE id = ?`, fingerprint, id).Error; err != nil {
		return fmt.Errorf("mark the automatic question of advice %d attempted: %w", id, err)
	}
	return nil
}
