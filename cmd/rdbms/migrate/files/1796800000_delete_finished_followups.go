package files

import (
	"fmt"

	"gorm.io/gorm"
)

// Migrate1796800000 of the cleanup of finished followups
type Migrate1796800000 struct {
}

// GetDescription of Migrate
func (*Migrate1796800000) GetDescription() string {
	return "刪除已結束的 followups：已放棄、已交付結果與舊的取消"
}

// deleteFinishedFollowups removes every abandoned followup and every done followup except one whose result the brain has
// not been given (brain_notified = 0 with a result_summary). Active followups stay. A done followup without a result is
// a cancelled one of the earlier versions.
const deleteFinishedFollowups = `DELETE FROM followups
	WHERE status = 'abandoned'
	   OR (status = 'done' AND NOT (brain_notified = 0 AND result_summary IS NOT NULL))`

// Up deletes the finished followups in one statement. Nothing references followups, and a second run matches no row.
func (*Migrate1796800000) Up(db *gorm.DB) error {
	if err := db.Exec(deleteFinishedFollowups).Error; err != nil {
		return fmt.Errorf("delete finished followups: %w", err)
	}
	return nil
}
