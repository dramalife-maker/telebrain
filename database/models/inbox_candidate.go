package models

// InboxCandidate is one row of the inbox_candidates table.
type InboxCandidate struct {
	ID          int64   `gorm:"primaryKey;autoIncrement"` // 主鍵
	ChatID      int64   // 來源聊天
	ThreadKey   string  // 來源 topic，非 topic 為空字串
	MessageID   int64   // 來源訊息
	Label       string  // 短標
	ChatTitle   *string // 聊天名稱
	ThreadTitle *string // topic 名稱
	Title       *string // 待辦短標題，沒有為 NULL
	MessageDate *Time   // 訊息時間
	Text        string  // 訊息文字，至多 500 字
	Status      string  // pending／captured／dismissed
	TodoRef     *string // 加入待辦後的 ref
	ClaimedAt   *Time   // 進行中的加入動作的認領時間
	CreatedAt   Time    // 建立時間
	UpdatedAt   Time    // 最近更新
}

// TableName returns the table name.
func (InboxCandidate) TableName() string { return "inbox_candidates" }
