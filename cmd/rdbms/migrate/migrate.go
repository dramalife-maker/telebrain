// Package migrate runs the versioned migrations and seeders of the SQLite database.
package migrate

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"

	"gorm.io/gorm"
)

// Migrator is one versioned migration or seeder.
type Migrator interface {
	GetDescription() string
	Up(db *gorm.DB) error
}

// Version is one entry of the schema_migrations table and the migration it records.
type Version struct {
	ID          int64    `gorm:"type:bigint;not null;primaryKey"`
	Dirty       bool     `gorm:"not null"`
	Description string   `gorm:"type:varchar(255)"`
	DependsOn   []int64  `gorm:"type:text;serializer:json"`
	Log         string   `gorm:"type:text"`
	Func        Migrator `gorm:"-"`
}

// TableName of Version
func (Version) TableName() string { return "schema_migrations" }

// Migrated returns the stored record of v and whether it exists.
func (version Version) Migrated(db *gorm.DB) (Version, bool, error) {
	var stored Version
	err := db.Model(&Version{}).Where("id = ?", version.ID).First(&stored).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return Version{}, false, nil
	}
	if err != nil {
		return Version{}, false, fmt.Errorf("read migration record %d: %w", version.ID, err)
	}
	return stored, true, nil
}

// Run applies every version in versions that is not recorded as migrated yet and reports each
// one on out. A version runs only after the versions it depends on; a failed version stays
// recorded as dirty and stops the run, and a dirty record found later needs a manual fix.
func Run(ctx context.Context, db *gorm.DB, out io.Writer) error {
	return runVersions(ctx, db, out, versions)
}

func runVersions(ctx context.Context, db *gorm.DB, out io.Writer, list []Version) error {
	session := db.WithContext(ctx)

	// 1. 建立紀錄表
	if err := session.AutoMigrate(&Version{}); err != nil {
		return fmt.Errorf("create schema_migrations: %w", err)
	}

	// 2. 依相依順序逐輪執行
	var (
		pending = slices.Clone(list)
		done    = make(map[int64]bool, len(list))
	)
	for len(pending) > 0 {
		var (
			deferred []Version
			resolved int
		)
		for _, version := range pending {
			if !isReady(version, done) {
				deferred = append(deferred, version)
				continue
			}
			if err := applyVersion(session, out, version); err != nil {
				return err
			}
			done[version.ID] = true
			resolved++
		}
		if resolved == 0 {
			return fmt.Errorf("migrations with unresolved dependencies: %v", versionIDs(deferred))
		}
		pending = deferred
	}
	return nil
}

func isReady(version Version, done map[int64]bool) bool {
	for _, dependency := range version.DependsOn {
		if !done[dependency] {
			return false
		}
	}
	return true
}

func versionIDs(list []Version) []int64 {
	ids := make([]int64, 0, len(list))
	for _, version := range list {
		ids = append(ids, version.ID)
	}
	return ids
}

// applyVersion runs one version unless it is already recorded as migrated.
func applyVersion(db *gorm.DB, out io.Writer, version Version) error {
	version.Description = strconv.FormatInt(version.ID, 10)
	if version.Func != nil && version.Func.GetDescription() != "" {
		version.Description = version.Func.GetDescription()
	}

	// 1. 已執行過就略過；留有失敗紀錄要人工處理
	stored, isStored, err := version.Migrated(db)
	if err != nil {
		return err
	}
	if isStored {
		if stored.Dirty {
			return fmt.Errorf("%d: '%s' migrate failed earlier, fix it manually: %s", version.ID, version.Description, stored.Log)
		}
		fmt.Fprintf(out, "%d: '%s' already migrated\n", version.ID, version.Description)
		return nil
	}

	// 2. 先記為失敗，執行成功再更新
	version.Dirty = true
	if err := db.Create(&version).Error; err != nil {
		return fmt.Errorf("%d: '%s' record migration: %w", version.ID, version.Description, err)
	}
	upErr := version.Func.Up(db)
	update := Version{Dirty: upErr != nil}
	if upErr != nil {
		update.Log = upErr.Error()
	}
	if err := db.Model(&Version{}).Select("Dirty", "Log").Where("id = ?", version.ID).Updates(&update).Error; err != nil {
		return fmt.Errorf("%d: '%s' update migration record: %w", version.ID, version.Description, err)
	}
	if upErr != nil {
		return fmt.Errorf("%d: '%s' migrate failed: %w", version.ID, version.Description, upErr)
	}
	fmt.Fprintf(out, "%d: '%s' migrated\n", version.ID, version.Description)
	return nil
}
