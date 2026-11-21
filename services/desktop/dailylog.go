package desktop

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"telebrain/environment"

	"pkg/taipei"
)

const (
	logDirectoryMode = 0o755
	logFileMode      = 0o600
	dayLayout        = "2006-01-02"
	hoursPerDay      = 24
)

// DailyLog is an io.Writer that appends to the log file of the current Taiwan date and starts the next file at midnight.
type DailyLog struct {
	directory string
	now       func() time.Time

	mutex sync.Mutex
	file  *os.File
	name  string
}

// OpenDailyLog creates directory when it does not exist and returns the writer; now is time.Now in production.
func OpenDailyLog(directory string, now func() time.Time) (*DailyLog, error) {
	if err := os.MkdirAll(directory, logDirectoryMode); err != nil {
		return nil, fmt.Errorf("create log directory %s: %w", directory, err)
	}
	return &DailyLog{directory: directory, now: now}, nil
}

// Write implements io.Writer.
func (log *DailyLog) Write(content []byte) (int, error) {
	log.mutex.Lock()
	defer log.mutex.Unlock()
	name := environment.LogFileName(log.now())
	if log.file == nil || name != log.name {
		if log.file != nil {
			_ = log.file.Close()
			log.file = nil
		}
		file, err := os.OpenFile(filepath.Join(log.directory, name), os.O_APPEND|os.O_CREATE|os.O_WRONLY, logFileMode)
		if err != nil {
			return 0, fmt.Errorf("open log file %s: %w", name, err)
		}
		log.file, log.name = file, name
	}
	return log.file.Write(content)
}

// Close closes the current file.
func (log *DailyLog) Close() error {
	log.mutex.Lock()
	defer log.mutex.Unlock()
	if log.file == nil {
		return nil
	}
	err := log.file.Close()
	log.file = nil
	return err
}

// PurgeOldLogs deletes the daily log files of directory that are retainDays or more days older than today and returns
// how many it deleted; files whose names are not a daily log are left alone.
func PurgeOldLogs(directory string, today time.Time, retainDays int) (int, error) {
	entries, err := os.ReadDir(directory)
	if err != nil {
		return 0, err
	}
	todayDate := dateOf(taipei.In(today))
	deleted := 0
	for _, entry := range entries {
		day, isLog := logDay(entry.Name())
		if !isLog || int(todayDate.Sub(day).Hours()/hoursPerDay) < retainDays {
			continue
		}
		if err := os.Remove(filepath.Join(directory, entry.Name())); err != nil && !os.IsNotExist(err) {
			return deleted, err
		}
		deleted++
	}
	return deleted, nil
}

// dateOf is midnight UTC of the calendar date of instant.
func dateOf(instant time.Time) time.Time {
	year, month, day := instant.Date()
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}

// logDay reads the date out of a daily log file name.
func logDay(name string) (time.Time, bool) {
	prefix := environment.LogFilePrefix
	if len(name) != len(prefix)+len(dayLayout) || name[:len(prefix)] != prefix {
		return time.Time{}, false
	}
	day, err := time.Parse(dayLayout, name[len(prefix):])
	return day, err == nil
}
