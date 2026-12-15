package repository

import (
	"context"
	"fmt"
	"time"

	"telebrain/database/models"
	"telebrain/domain/inbox"
	"telebrain/domain/memory"
	settingsdomain "telebrain/domain/settings"

	"gorm.io/gorm"
)

// InboxHabitRepository stores the decision records and the proposed habits, and reads the adopted habits from the
// global memories tagged memory.TagHabit.
type InboxHabitRepository struct {
	db *gorm.DB
}

var _ inbox.HabitRepository = (*InboxHabitRepository)(nil)

// NewInboxHabitRepository creates the repository on db.
func NewInboxHabitRepository(db *gorm.DB) *InboxHabitRepository {
	return &InboxHabitRepository{db: db}
}

const habitColumns = `SELECT id, run_date, slot, text, reason, chat_id, chat_title, replaces_memory_id, status, message_chat_id, message_id
	FROM inbox_habit_proposals `

// habitMemory selects the habits that have not expired on the day bound last; a memory of a bot chat scope is none.
const habitMemory = `tag = ? AND chat_id IS NULL AND ` + activeMemory

// RunDate implements inbox.HabitRepository.
func (repository *InboxHabitRepository) RunDate(ctx context.Context) (string, error) {
	var date string
	err := readStateValue(ctx, repository.db, settingsdomain.KeyHabitLastRunDate, &date)
	return date, err
}

// SetRunDate implements inbox.HabitRepository.
func (repository *InboxHabitRepository) SetRunDate(ctx context.Context, date string) error {
	return writeStateValue(ctx, repository.db, settingsdomain.KeyHabitLastRunDate, date)
}

// ExpirePending implements inbox.HabitRepository.
func (repository *InboxHabitRepository) ExpirePending(ctx context.Context) ([]inbox.HabitSuggestion, error) {
	var expired []inbox.HabitSuggestion
	err := repository.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Raw(habitColumns + `WHERE status = 'pending' ORDER BY id`).Scan(&expired).Error; err != nil {
			return err
		}
		return tx.Exec(`UPDATE inbox_habit_proposals SET status = 'expired' WHERE status = 'pending'`).Error
	})
	if err != nil {
		return nil, fmt.Errorf("expire habit proposals: %w", err)
	}
	return expired, nil
}

// DecisionsSince implements inbox.HabitRepository.
func (repository *InboxHabitRepository) DecisionsSince(ctx context.Context, since time.Time, limit int) ([]inbox.OwnerDecision, error) {
	var rows []struct {
		AdviceID        *int64
		SourceChatID    int64
		SourceChatTitle *string
		Action          inbox.DecisionAction
		Detail          *string
		CreatedAt       models.Time
		ResultJSON      *string `gorm:"column:result_json"`
	}
	err := repository.db.WithContext(ctx).Raw(`SELECT * FROM (
			SELECT d.id, d.advice_id, d.source_chat_id, d.source_chat_title, d.action, d.detail, d.created_at, b.result_json
			FROM inbox_owner_decisions d LEFT JOIN inbox_advice_batches b ON b.id = d.advice_id
			WHERE d.created_at >= ? AND (d.action NOT IN (?, ?) OR json_extract(d.detail, '$.reason') IS ?)
			ORDER BY d.created_at DESC, d.id DESC LIMIT ?
		) ORDER BY created_at, id`, stamp(since), inbox.DecisionDismiss, inbox.DecisionRestore, inbox.DismissNotNeeded, limit).Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("list owner decisions: %w", err)
	}
	decisions := make([]inbox.OwnerDecision, 0, len(rows))
	for _, row := range rows {
		decision := inbox.OwnerDecision{
			AdviceID: row.AdviceID, SourceChatID: row.SourceChatID, SourceChatTitle: row.SourceChatTitle, Action: row.Action,
			Detail: row.Detail, CreatedAt: row.CreatedAt.Time,
		}
		if row.ResultJSON != nil {
			decision.AdviceTitle = inbox.HeadingOf(inbox.AdviceBatch{ResultJSON: row.ResultJSON})
			decision.Kind = inbox.KindAction
			if isInformational(row.ResultJSON) {
				decision.Kind = inbox.KindFYI
			}
		}
		decisions = append(decisions, decision)
	}
	return decisions, nil
}

// Adopted implements inbox.HabitRepository.
func (repository *InboxHabitRepository) Adopted(ctx context.Context, today string) ([]inbox.Habit, error) {
	var habits []inbox.Habit
	err := repository.db.WithContext(ctx).Raw(`SELECT id AS memory_id, content AS text, habit_chat_id AS chat_id FROM memories
		WHERE `+habitMemory+` ORDER BY id`, memory.TagHabit, today).Scan(&habits).Error
	if err != nil {
		return nil, fmt.Errorf("list adopted habits: %w", err)
	}
	return habits, nil
}

// RejectedSince implements inbox.HabitRepository.
func (repository *InboxHabitRepository) RejectedSince(ctx context.Context, since time.Time) ([]string, error) {
	var texts []string
	err := repository.db.WithContext(ctx).Raw(`SELECT text FROM inbox_habit_proposals WHERE status = 'rejected' AND decided_at >= ?
		ORDER BY decided_at, id`, stamp(since)).Scan(&texts).Error
	if err != nil {
		return nil, fmt.Errorf("list rejected habits: %w", err)
	}
	return texts, nil
}

// Propose implements inbox.HabitRepository.
func (repository *InboxHabitRepository) Propose(ctx context.Context, proposals []inbox.HabitSuggestion, now time.Time) ([]inbox.HabitSuggestion, error) {
	stored := make([]inbox.HabitSuggestion, 0, len(proposals))
	err := repository.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for _, proposal := range proposals {
			err := tx.Raw(`INSERT INTO inbox_habit_proposals (run_date, slot, text, reason, chat_id, chat_title, replaces_memory_id, created_at)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?) RETURNING id`, proposal.RunDate, proposal.Slot, proposal.Text, proposal.Reason, proposal.ChatID,
				proposal.ChatTitle, proposal.ReplacesMemoryID, stamp(now)).Scan(&proposal.ID).Error
			if err != nil {
				return err
			}
			proposal.Status = inbox.HabitPending
			stored = append(stored, proposal)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("store habit proposals: %w", err)
	}
	return stored, nil
}

// SetMessage implements inbox.HabitRepository.
func (repository *InboxHabitRepository) SetMessage(ctx context.Context, ids []int64, chatID, messageID int64) error {
	if err := repository.db.WithContext(ctx).Exec(`UPDATE inbox_habit_proposals SET message_chat_id = ?, message_id = ? WHERE id IN ?`,
		chatID, messageID, ids).Error; err != nil {
		return fmt.Errorf("record the message of habit proposals: %w", err)
	}
	return nil
}

// Unsent implements inbox.HabitRepository.
func (repository *InboxHabitRepository) Unsent(ctx context.Context) ([]inbox.UnsentHabit, error) {
	var rows []struct {
		inbox.HabitSuggestion
		CreatedAt models.Time
	}
	err := repository.db.WithContext(ctx).Raw(`SELECT id, run_date, slot, text, reason, chat_id, chat_title, replaces_memory_id, status,
		message_chat_id, message_id, created_at FROM inbox_habit_proposals WHERE status = 'pending' AND message_id IS NULL ORDER BY slot, id`).
		Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("list the unsent habit proposals: %w", err)
	}
	unsent := make([]inbox.UnsentHabit, 0, len(rows))
	for _, row := range rows {
		unsent = append(unsent, inbox.UnsentHabit{Suggestion: row.HabitSuggestion, ProposedAt: row.CreatedAt.Time})
	}
	return unsent, nil
}

// Suggestion implements inbox.HabitRepository.
func (repository *InboxHabitRepository) Suggestion(ctx context.Context, id int64) (inbox.HabitSuggestion, error) {
	return suggestionIn(repository.db.WithContext(ctx), id)
}

func suggestionIn(db *gorm.DB, id int64) (inbox.HabitSuggestion, error) {
	var rows []inbox.HabitSuggestion
	if err := db.Raw(habitColumns+`WHERE id = ?`, id).Scan(&rows).Error; err != nil {
		return inbox.HabitSuggestion{}, fmt.Errorf("read habit proposal %d: %w", id, err)
	}
	if len(rows) == 0 {
		return inbox.HabitSuggestion{}, inbox.ErrHabitNotFound
	}
	return rows[0], nil
}

// OfMessage implements inbox.HabitRepository.
func (repository *InboxHabitRepository) OfMessage(ctx context.Context, chatID, messageID int64) ([]inbox.HabitSuggestion, error) {
	var rows []inbox.HabitSuggestion
	if err := repository.db.WithContext(ctx).Raw(habitColumns+`WHERE message_chat_id = ? AND message_id = ? ORDER BY slot`, chatID, messageID).
		Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("list the habit proposals of a message: %w", err)
	}
	return rows, nil
}

// Adopt implements inbox.HabitRepository.
func (repository *InboxHabitRepository) Adopt(ctx context.Context, id int64, now time.Time) error {
	return repository.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := decideHabit(tx, id, inbox.HabitAdopted, now); err != nil {
			return err
		}
		suggestion, err := suggestionIn(tx, id)
		if err != nil {
			return err
		}
		content := suggestion.Text
		if suggestion.Reason != "" {
			content += "（理由：" + suggestion.Reason + "）"
		}
		if suggestion.ReplacesMemoryID != nil {
			// memory ids are reused: a memory made after the proposal is not the habit it named
			result := tx.Exec(`UPDATE memories SET title = ?, content = ?, habit_chat_id = ?, updated_at = ?
				WHERE id = ? AND tag = ? AND chat_id IS NULL
				AND julianday(created_at) <= (SELECT julianday(created_at) FROM inbox_habit_proposals WHERE id = ?)`, suggestion.Text, content, suggestion.ChatID, models.Time{Time: now},
				*suggestion.ReplacesMemoryID, memory.TagHabit, id)
			if result.Error != nil {
				return fmt.Errorf("replace habit %d: %w", *suggestion.ReplacesMemoryID, result.Error)
			}
			if result.RowsAffected == 1 {
				return nil
			}
			if err := tx.Exec(`UPDATE inbox_habit_proposals SET replaces_memory_id = NULL WHERE id = ?`, id).Error; err != nil {
				return fmt.Errorf("forget the replaced habit of proposal %d: %w", id, err)
			}
		}
		var count int64
		if err := tx.Raw("SELECT COUNT(*) FROM memories WHERE chat_id IS NULL").Scan(&count).Error; err != nil {
			return fmt.Errorf("count memories: %w", err)
		}
		if count >= memory.MaxCount {
			return memory.ErrAtLimit
		}
		_, err = insertMemory(tx, memory.Memory{Title: suggestion.Text, Content: content, Tag: memory.TagHabit, HabitChatID: suggestion.ChatID}, now)
		return err
	})
}

// Reject implements inbox.HabitRepository.
func (repository *InboxHabitRepository) Reject(ctx context.Context, id int64, now time.Time) error {
	return decideHabit(repository.db.WithContext(ctx), id, inbox.HabitRejected, now)
}

// decideHabit moves a pending proposal to status; inbox.ErrHabitHandled when it is not pending.
func decideHabit(db *gorm.DB, id int64, status inbox.HabitStatus, now time.Time) error {
	result := db.Exec(`UPDATE inbox_habit_proposals SET status = ?, decided_at = ? WHERE id = ? AND status = 'pending'`, status, stamp(now), id)
	if result.Error != nil {
		return fmt.Errorf("decide habit proposal %d: %w", id, result.Error)
	}
	if result.RowsAffected != 1 {
		return inbox.ErrHabitHandled
	}
	return nil
}

// ChatTitles names inbox source chats: the whitelist label, else the title a habit proposal or a kept advice recorded.
// A chat without any of them is absent.
func (repository *InboxHabitRepository) ChatTitles(ctx context.Context, ids []int64) (map[int64]string, error) {
	titles := map[int64]string{}
	if len(ids) == 0 {
		return titles, nil
	}
	var rows []struct {
		ChatID int64
		Title  string
	}
	// a later row of a chat wins
	err := repository.db.WithContext(ctx).Raw(`SELECT chat_id, title FROM (
			SELECT chat_id, label AS title, 1 AS preference, 0 AS id FROM inbox_whitelist WHERE chat_id IN ? AND trim(ifnull(label, '')) <> ''
			UNION ALL SELECT chat_id, chat_title, 2, id FROM inbox_habit_proposals WHERE chat_id IN ? AND trim(ifnull(chat_title, '')) <> ''
			UNION ALL SELECT source_chat_id, source_chat_title, 3, id FROM inbox_advice_batches WHERE source_chat_id IN ? AND trim(ifnull(source_chat_title, '')) <> ''
		) ORDER BY preference DESC, id`, ids, ids, ids).Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("name habit chats: %w", err)
	}
	for _, row := range rows {
		titles[row.ChatID] = row.Title
	}
	return titles, nil
}
