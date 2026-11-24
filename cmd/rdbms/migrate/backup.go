package migrate

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"

	"gorm.io/gorm"
)

// backupBeforeApplying writes a copy of the database file with VACUUM INTO, outside any transaction, when some version
// of list is not recorded yet: the copy is <db>.bak-<newest pending version>, and an earlier copy of that name is
// replaced. A database that holds no data yet (a new installation) and an in-memory database are not copied. A
// failed copy is an error, so no version is applied without one.
func backupBeforeApplying(ctx context.Context, db *gorm.DB, list []Version) error {
	var recorded []int64
	if err := db.WithContext(ctx).Raw("SELECT id FROM schema_migrations").Scan(&recorded).Error; err != nil {
		return fmt.Errorf("read schema_migrations: %w", err)
	}
	newest := int64(-1)
	for _, version := range list {
		if !slices.Contains(recorded, version.ID) {
			newest = max(newest, version.ID)
		}
	}
	if newest < 0 {
		return nil
	}

	var tables []string
	if err := db.WithContext(ctx).Raw(`SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite\_%' ESCAPE '\' AND name != 'schema_migrations' LIMIT 1`).Scan(&tables).Error; err != nil {
		return fmt.Errorf("look for existing tables: %w", err)
	}
	var files []string
	if err := db.WithContext(ctx).Raw("SELECT file FROM pragma_database_list WHERE name = 'main'").Scan(&files).Error; err != nil {
		return fmt.Errorf("locate the database file: %w", err)
	}
	if len(tables) == 0 || len(files) != 1 || files[0] == "" {
		return nil
	}

	target := fmt.Sprintf("%s.bak-%d", files[0], newest)
	if err := os.Remove(target); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("replace the backup %s: %w", target, err)
	}
	if err := db.WithContext(ctx).Exec("VACUUM INTO ?", target).Error; err != nil {
		return fmt.Errorf("back up the database to %s: %w", target, err)
	}
	return nil
}
