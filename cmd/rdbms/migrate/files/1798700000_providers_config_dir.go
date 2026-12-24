package files

import "gorm.io/gorm"

// Migrate1798700000 of the account folder of a Claude Code provider
type Migrate1798700000 struct {
}

// GetDescription of Migrate
func (*Migrate1798700000) GetDescription() string {
	return "providers 加 config_dir：claude-code 的帳號資料夾（CLAUDE_CONFIG_DIR），空白是這台電腦預設的登入"
}

// Up adds providers.config_dir unless it exists. Only a claude-code provider can have a folder; the folders of two
// providers differing is checked where the settings are saved, not here.
func (*Migrate1798700000) Up(db *gorm.DB) error {
	return db.Transaction(func(tx *gorm.DB) error {
		return ensureColumns(tx, []columnDefinition{{
			table: "providers", column: "config_dir",
			definition: "TEXT NOT NULL DEFAULT '' CHECK (config_dir = '' OR kind = 'claude-code')",
		}})
	})
}
