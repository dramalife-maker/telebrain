package harness

import (
	"database/sql"
	"fmt"
	"strconv"
	"strings"
	"time"

	_ "github.com/glebarez/go-sqlite" // registers the "sqlite" driver, the pure-Go SQLite the executable uses
)

// sqliteBusyTimeoutMillis is how long a statement waits for the lock the running instance holds on its WAL database.
const sqliteBusyTimeoutMillis = 5000

// RunSQL runs script against the SQLite database at dbPath and returns the rows of its last statement in the list
// format of the sqlite3 shell: columns joined by "|", NULL as "". Statements before the last run in order without
// their rows. The connection is its own, waits busy_timeout for locks and is closed before RunSQL returns, so the
// running instance is not blocked; defensive mode is off, so PRAGMA writable_schema can rewrite sqlite_master.
func RunSQL(dbPath, script string) ([]string, error) {
	db, err := sql.Open("sqlite", fmt.Sprintf("%s?_pragma=busy_timeout(%d)", dbPath, sqliteBusyTimeoutMillis))
	if err != nil {
		return nil, err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)

	// the script ends at its last statement: the driver prepares any text after the last ";" as the statement for the rows
	rows, err := db.Query(strings.TrimSpace(script))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	var lines []string
	values := make([]any, len(columns))
	targets := make([]any, len(columns))
	for i := range values {
		targets[i] = &values[i]
	}
	for rows.Next() {
		if err := rows.Scan(targets...); err != nil {
			return nil, err
		}
		fields := make([]string, len(values))
		for i, value := range values {
			fields[i] = shellText(value)
		}
		lines = append(lines, strings.Join(fields, "|"))
	}
	return lines, rows.Err()
}

// shellText formats one column value as the sqlite3 shell prints it in list mode.
func shellText(value any) string {
	switch typed := value.(type) {
	case nil:
		return ""
	case int64:
		return strconv.FormatInt(typed, 10)
	case float64:
		text := strconv.FormatFloat(typed, 'g', 15, 64)
		if !strings.ContainsAny(text, ".eEnN") {
			text += ".0"
		}
		return text
	case []byte:
		return string(typed)
	case string:
		return typed
	case time.Time:
		return typed.Format("2006-01-02 15:04:05.999999999-07:00")
	default:
		return fmt.Sprint(typed)
	}
}
