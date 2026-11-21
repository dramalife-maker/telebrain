package models

// DocDownload is one row of the doc_downloads table.
type DocDownload struct {
	ID           int64  `gorm:"primaryKey;autoIncrement"` // 主鍵
	ChatID       int64  // 聊天
	ThreadID     *int64 // 話題；NULL 為主聊天
	MessageID    string // 帶檔案的訊息 id
	FileName     string // 存檔檔名
	AbsolutePath string // 檔案絕對路徑
	TgFileID     string // Telegram file_id
	DownloadedAt Time   // 下載時間（台灣時間）
	Deleted      bool   // 檔案已清理
	DeletedAt    *Time  // 清理時間
}

// TableName returns the table name.
func (DocDownload) TableName() string { return "doc_downloads" }
