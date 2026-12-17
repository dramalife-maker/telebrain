package models

// InboxAdviceBatch is one row of the inbox_advice_batches table.
type InboxAdviceBatch struct {
	ID                  int64   `gorm:"primaryKey;autoIncrement"` // 主鍵
	SourceChatID        int64   // 來源聊天
	SourceThreadKey     string  // 來源 topic，非 topic 為空字串
	SourceChatTitle     *string // 來源聊天名稱
	SourceThreadTitle   *string // 來源 topic 名稱
	InputSnapshot       string  // 分析輸入快照
	ResultJSON          *string // 結構化建議
	Status              string  // pending_analysis／ignored／ready／sent／failed／expired
	AnalysisAttempts    int     // 分析已佔用次數
	DeliveryAttempts    int     // 送達已佔用次數
	NextAttemptAt       Time    // 下次可嘗試時間
	LastError           *string // 最近一次失敗或預約註記
	HomeChatID          int64   // 主場聊天
	HomeThreadID        *int64  // 主場 topic
	SentMessageID       *int64  // 主場通知的訊息 id
	SentAt              *Time   // 送達時間
	DismissedAt         *Time   // 略過時間
	ResolvedAt          *Time   // 結案時間
	ResolvedBy          *string // 結案來源：reeval 或 todo，和 resolved_at 成對
	ReevalWatermark     *int64  // 重新評估已納入的最大來源訊息 id
	ReevalAttempts      int     // 重新評估已佔用次數
	ReevalNextAttemptAt *Time   // 重新評估下次可嘗試時間
	ProposalJSON        *string // 討論提案
	AnswersJSON         *string // 討論答覆
	TodoRef             *string // 加入待辦後的 ref
	AutoAskFingerprint  *string // 最近一次自動詢問嘗試時的內容指紋
	OwnerActedAt        *Time   // 擁有者最近一次改種類、採用或保留提議的時間
	TrackNextRemindAt   *Time   // 追蹤中的建議下一次提醒的時間；其他建議為空
	CreatedAt           Time    // 建立時間
	UpdatedAt           Time    // 最近更新
}

// TableName returns the table name.
func (InboxAdviceBatch) TableName() string { return "inbox_advice_batches" }
