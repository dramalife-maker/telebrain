package rdbms

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"slices"
	"sync"
	"sync/atomic"

	"gorm.io/gorm"
)

// Observer is told which tables a committed write changed a row of; tables is sorted and has no duplicates.
// It runs on the writing goroutine after the write is committed, so it must not block or touch the database.
type Observer func(tables []string)

// writtenTable matches the first statement keyword and the table of a write; reads and schema changes do not match.
var writtenTable = regexp.MustCompile("(?is)^\\s*(?:insert(?:\\s+or\\s+\\w+)?\\s+into|replace\\s+into|update(?:\\s+or\\s+\\w+)?|delete\\s+from)\\s+[`\"\\[]?(\\w+)")

// tableOfWrite returns the table a write statement changes, or "" when the statement is not a write.
func tableOfWrite(statement string) string {
	if match := writtenTable.FindStringSubmatch(statement); match != nil {
		return match[1]
	}
	return ""
}

// changedRows reports whether the statement changed a row; a result that cannot tell counts as changed.
func changedRows(result sql.Result) bool {
	affected, err := result.RowsAffected()
	return err != nil || affected > 0
}

// Observe sets the observer of every write made through db, replacing the previous one; nil removes it.
// A statement outside a transaction is reported once it has succeeded; the statements of a transaction are
// reported together once it has committed, and not at all when it is rolled back.
func Observe(db *gorm.DB, observer Observer) error {
	pool, isObserved := db.ConnPool.(*observedPool)
	if !isObserved {
		return errors.New("rdbms: the database was not opened by rdbms.Open")
	}
	if observer == nil {
		pool.observer.Store(nil)
		return nil
	}
	pool.observer.Store(&observer)
	return nil
}

// observedPool is the connection pool of the database; it reports the tables its writes changed.
type observedPool struct {
	*sql.DB
	observer atomic.Pointer[Observer]
}

var (
	_ gorm.ConnPool         = (*observedPool)(nil)
	_ gorm.ConnPoolBeginner = (*observedPool)(nil)
	_ gorm.GetDBConnector   = (*observedPool)(nil)
	_ gorm.Tx               = (*observedTx)(nil)
)

// GetDBConn returns the pool the observed pool wraps.
func (pool *observedPool) GetDBConn() (*sql.DB, error) { return pool.DB, nil }

func (pool *observedPool) notify(tables []string) {
	if observer := pool.observer.Load(); observer != nil && len(tables) > 0 {
		(*observer)(tables)
	}
}

// ExecContext runs the statement and reports its table when it succeeded.
func (pool *observedPool) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	result, err := pool.DB.ExecContext(ctx, query, args...)
	if err == nil && changedRows(result) {
		if table := tableOfWrite(query); table != "" {
			pool.notify([]string{table})
		}
	}
	return result, err
}

// QueryContext runs the statement; an INSERT, UPDATE or DELETE with a RETURNING clause is a write and is
// reported when it succeeded.
func (pool *observedPool) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	rows, err := pool.DB.QueryContext(ctx, query, args...)
	if err == nil {
		if table := tableOfWrite(query); table != "" {
			pool.notify([]string{table})
		}
	}
	return rows, err
}

// BeginTx starts a transaction whose writes are reported when it commits.
func (pool *observedPool) BeginTx(ctx context.Context, opts *sql.TxOptions) (gorm.ConnPool, error) {
	tx, err := pool.DB.BeginTx(ctx, opts)
	if err != nil {
		return nil, err
	}
	return &observedTx{Tx: tx, pool: pool}, nil
}

// observedTx is a transaction that remembers the tables it wrote until it commits.
type observedTx struct {
	*sql.Tx
	pool *observedPool

	mutex   sync.Mutex
	written []string
}

// ExecContext runs the statement and remembers its table when it succeeded.
func (tx *observedTx) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	result, err := tx.Tx.ExecContext(ctx, query, args...)
	if err == nil && changedRows(result) {
		if table := tableOfWrite(query); table != "" {
			tx.remember(table)
		}
	}
	return result, err
}

// QueryContext runs the statement and remembers the table of a write with a RETURNING clause when it succeeded.
func (tx *observedTx) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	rows, err := tx.Tx.QueryContext(ctx, query, args...)
	if err == nil {
		if table := tableOfWrite(query); table != "" {
			tx.remember(table)
		}
	}
	return rows, err
}

func (tx *observedTx) remember(table string) {
	tx.mutex.Lock()
	tx.written = append(tx.written, table)
	tx.mutex.Unlock()
}

// Commit commits and, when that succeeded, reports the tables the transaction wrote.
func (tx *observedTx) Commit() error {
	if err := tx.Tx.Commit(); err != nil {
		return err
	}
	tx.mutex.Lock()
	tables := slices.Clone(tx.written)
	tx.written = nil
	tx.mutex.Unlock()
	slices.Sort(tables)
	tx.pool.notify(slices.Compact(tables))
	return nil
}
