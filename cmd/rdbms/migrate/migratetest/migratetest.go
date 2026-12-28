// Package migratetest gives tests a temporary database with every migration applied. The migrations run once per test
// binary; each database is a separate file with a copy of the result. Tests of the migrations themselves call
// migrate.Run instead.
package migratetest

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"telebrain/cmd/rdbms/migrate"

	"pkg/rdbms"

	"gorm.io/gorm"
)

const migrateTimeout = 2 * time.Minute

// migrated is the content of an empty database file with every migration applied. The database is closed before the
// file is read, so the content is complete without the WAL side files.
var migrated = sync.OnceValues(func() (content []byte, err error) {
	ctx, cancel := context.WithTimeout(context.Background(), migrateTimeout)
	defer cancel()
	directory, err := os.MkdirTemp("", "migratetest")
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(directory)) }()
	path := filepath.Join(directory, "migrated.db")
	db, err := rdbms.Open(ctx, path)
	if err != nil {
		return nil, err
	}
	if err := errors.Join(migrate.Run(ctx, db, io.Discard), rdbms.Close(db)); err != nil {
		return nil, err
	}
	return os.ReadFile(path)
})

// Write creates the file of a migrated database at path, without opening it.
func Write(t testing.TB, path string) {
	t.Helper()
	content, err := migrated()
	if err != nil {
		t.Fatalf("migrate the template database: %v", err)
	}
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatal(err)
	}
}

// Open creates a migrated database at path and opens it; it is closed when the test ends.
func Open(ctx context.Context, t testing.TB, path string) *gorm.DB {
	t.Helper()
	Write(t, path)
	db, err := rdbms.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rdbms.Close(db) })
	return db
}
