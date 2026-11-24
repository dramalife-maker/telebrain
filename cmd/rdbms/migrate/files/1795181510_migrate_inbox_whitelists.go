package files

import (
	"fmt"

	"gorm.io/gorm"
)

// Migrate1795181510 of inbox_whitelist
type Migrate1795181510 struct {
}

// TableName of Migrate
func (*Migrate1795181510) TableName() string { return "inbox_whitelist" }

// GetDescription of Migrate
func (*Migrate1795181510) GetDescription() string {
	return "把舊 inbox_dm_whitelist／inbox_group_whitelist 搬進 inbox_whitelist 並刪除舊表"
}

// Up moves the rows of the legacy tables into inbox_whitelist and drops them in one transaction.
// A chat in both legacy tables fails the migration and leaves them in place.
func (*Migrate1795181510) Up(db *gorm.DB) error {
	// 1. 找出仍存在的舊表
	hasDM, err := tableExists(db, "inbox_dm_whitelist")
	if err != nil {
		return err
	}
	hasGroup, err := tableExists(db, "inbox_group_whitelist")
	if err != nil {
		return err
	}
	if !hasDM && !hasGroup {
		return nil
	}

	// 2. 讀出舊資料並檢查衝突
	var dmIDs, groupIDs []int64
	if hasDM {
		if err := db.Raw("SELECT chat_id FROM inbox_dm_whitelist ORDER BY chat_id").Scan(&dmIDs).Error; err != nil {
			return fmt.Errorf("read inbox_dm_whitelist: %w", err)
		}
	}
	if hasGroup {
		if err := db.Raw("SELECT chat_id FROM inbox_group_whitelist ORDER BY chat_id").Scan(&groupIDs).Error; err != nil {
			return fmt.Errorf("read inbox_group_whitelist: %w", err)
		}
	}
	inGroup := make(map[int64]bool, len(groupIDs))
	for _, chatID := range groupIDs {
		inGroup[chatID] = true
	}
	for _, chatID := range dmIDs {
		if inGroup[chatID] {
			return fmt.Errorf("inbox whitelist 遷移失敗：chat_id %d 同時出現在 inbox_dm_whitelist 與 inbox_group_whitelist", chatID)
		}
	}

	// 3. 在同一個交易內搬資料並刪舊表
	return db.Transaction(func(tx *gorm.DB) error {
		for _, chatID := range dmIDs {
			if err := tx.Exec("INSERT OR IGNORE INTO inbox_whitelist (chat_id, kind) VALUES (?, 'dm')", chatID).Error; err != nil {
				return fmt.Errorf("move dm whitelist %d: %w", chatID, err)
			}
		}
		for _, chatID := range groupIDs {
			if err := tx.Exec("INSERT OR IGNORE INTO inbox_whitelist (chat_id, kind) VALUES (?, 'group')", chatID).Error; err != nil {
				return fmt.Errorf("move group whitelist %d: %w", chatID, err)
			}
		}
		if hasDM {
			if err := tx.Exec("DROP TABLE inbox_dm_whitelist").Error; err != nil {
				return fmt.Errorf("drop inbox_dm_whitelist: %w", err)
			}
		}
		if hasGroup {
			if err := tx.Exec("DROP TABLE inbox_group_whitelist").Error; err != nil {
				return fmt.Errorf("drop inbox_group_whitelist: %w", err)
			}
		}
		return nil
	})
}
