package environment

import (
	"path/filepath"
	"time"

	"pkg/taipei"
)

// LogFilePrefix starts the name of every daily log file; the date in Taiwan time follows.
const LogFilePrefix = "telebrain.log."

// LogsDirectory is the directory of the log files: logs beside the database file.
func LogsDirectory(dbPath string) string {
	return filepath.Join(filepath.Dir(dbPath), "logs")
}

// LogFileName is the name of the log file of the day that holds instant.
func LogFileName(instant time.Time) string {
	return LogFilePrefix + taipei.In(instant).Format("2006-01-02")
}
