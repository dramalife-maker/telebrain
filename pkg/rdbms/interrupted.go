package rdbms

import (
	"errors"

	driver "github.com/glebarez/go-sqlite"
)

// sqliteInterrupt is the SQLite result code of a statement stopped by sqlite3_interrupt. The driver calls it when the
// context of a running statement ends, and then reports this code instead of the error of the context.
const sqliteInterrupt = 9

// IsInterrupted reports whether err is a statement the database stopped while it ran.
func IsInterrupted(err error) bool {
	var failure *driver.Error
	return errors.As(err, &failure) && failure.Code() == sqliteInterrupt
}
