package repository

import (
	"errors"
	"strings"
)

const (
	// foreignKeyViolationCode is the extended result code of SQLITE_CONSTRAINT_FOREIGNKEY.
	foreignKeyViolationCode = 787
	foreignKeyViolationText = "FOREIGN KEY constraint failed"
)

// translateForeignKey returns missing for a foreign key violation (SQLite extended code 787) and err otherwise.
func translateForeignKey(err error, missing error) error {
	if err == nil {
		return nil
	}
	var coded interface{ Code() int }
	if errors.As(err, &coded) && coded.Code() == foreignKeyViolationCode {
		return missing
	}
	if strings.Contains(err.Error(), foreignKeyViolationText) {
		return missing
	}
	return err
}
