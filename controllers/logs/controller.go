// Package logs serves GET /api/logs: the tail of today's log file.
package logs

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"telebrain/controllers/handler"
	"telebrain/environment"
)

// tailBytes is how much of the end of the log file is returned.
const tailBytes = 64 * 1024

const (
	sourceFile = "file"
	sourceNone = "none"

	noticeNoDirectory = "目前沒有紀錄檔；前景模式的紀錄會顯示在終端機"
	noticeNoFile      = "尚無今日紀錄"
	noticeUnreadable  = "紀錄讀取失敗"
)

// Controller reads the log directory beside the database.
type Controller struct {
	directory string
	now       func() time.Time
}

// NewController creates the controller; now is time.Now in production.
func NewController(directory string, now func() time.Time) *Controller {
	return &Controller{directory: directory, now: now}
}

// Response is the body of GET /api/logs.
type Response struct {
	OK     bool    `json:"ok"`
	Source string  `json:"source"`
	Notice *string `json:"notice"`
	Text   string  `json:"text"`
}

// Get answers with the tail of today's log file, or with a notice when there is none.
func (controller *Controller) Get(*handler.EmptyRequest) (Response, error) {
	info, err := os.Stat(controller.directory)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return none(noticeNoDirectory), nil
	case err != nil || !info.IsDir():
		return none(noticeUnreadable), nil
	}
	text, err := readTail(filepath.Join(controller.directory, environment.LogFileName(controller.now())))
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return none(noticeNoFile), nil
	case err != nil:
		return none(noticeUnreadable), nil
	}
	return Response{OK: true, Source: sourceFile, Text: text}, nil
}

func none(notice string) Response {
	return Response{OK: true, Source: sourceNone, Notice: &notice}
}

// readTail returns the last tailBytes of the file as text.
func readTail(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return "", err
	}
	if info.Size() > tailBytes {
		if _, err := file.Seek(info.Size()-tailBytes, io.SeekStart); err != nil {
			return "", err
		}
	}
	content, err := io.ReadAll(file)
	return string(content), err
}
