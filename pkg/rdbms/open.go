// Package rdbms opens the SQLite database through GORM with a pure Go driver.
package rdbms

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// connectionPragmas is applied to every pooled connection: transactions begin with BEGIN IMMEDIATE so a transaction
// that reads before it writes waits for a concurrent writer within busy_timeout instead of failing with SQLITE_BUSY.
const connectionPragmas = "?_txlock=immediate&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=foreign_keys(1)"

// maxOpenConnections bounds the pool; code inside a transaction must use the transaction handle, never the pool.
const maxOpenConnections = 4

// GORM builds the logged statement of a Scan through this package-wide filter, not through the logger of the session.
func init() {
	logger.RecorderParamsFilter = func(_ context.Context, statement string, _ ...any) (string, []any) { return statement, nil }
}

// sqlLog writes the lines of GORM's logger to the default slog logger.
type sqlLog struct{}

// Printf implements logger.Writer.
func (sqlLog) Printf(format string, args ...any) { slog.Info(fmt.Sprintf(format, args...)) }

// newSQLLogger is silent until a session raises its level, and never writes the bound values of a statement: some
// of them are secrets.
func newSQLLogger() logger.Interface {
	return logger.New(sqlLog{}, logger.Config{LogLevel: logger.Silent, ParameterizedQueries: true})
}

// Open opens (creating when missing) the SQLite file at path.
func Open(ctx context.Context, path string) (*gorm.DB, error) {
	pool, err := sql.Open(sqlite.DriverName, path+connectionPragmas)
	if err != nil {
		return nil, fmt.Errorf("open sqlite %s: %w", path, err)
	}
	pool.SetMaxOpenConns(maxOpenConnections)
	db, err := gorm.Open(&sqlite.Dialector{Conn: &observedPool{DB: pool}}, &gorm.Config{
		Logger: newSQLLogger(),
	})
	if err != nil {
		_ = pool.Close()
		return nil, fmt.Errorf("open sqlite %s: %w", path, err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("get sql.DB: %w", err)
	}
	if err := sqlDB.PingContext(ctx); err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("ping sqlite %s: %w", path, err)
	}
	return db, nil
}

// Close closes the underlying connection pool.
func Close(db *gorm.DB) error {
	sqlDB, err := db.DB()
	if err != nil {
		return fmt.Errorf("get sql.DB: %w", err)
	}
	return sqlDB.Close()
}
