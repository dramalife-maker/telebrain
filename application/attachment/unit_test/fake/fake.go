// Package fake holds in-memory attachment collaborators for tests.
package fake

import (
	"context"
	"os"
	"sync"
	"time"

	"telebrain/domain/attachment"
)

// Downloads is an in-memory attachment.Repository.
type Downloads struct {
	mutex  sync.Mutex
	rows   []attachment.Download
	lastID int64
	// FailAdd makes Add fail with this error when set.
	FailAdd error
	// FailExpired makes Expired fail with this error when set.
	FailExpired error
}

var _ attachment.Repository = (*Downloads)(nil)

// NewDownloads creates an empty repository.
func NewDownloads() *Downloads { return &Downloads{} }

// Add implements attachment.Repository.
func (downloads *Downloads) Add(_ context.Context, download attachment.Download) error {
	if downloads.FailAdd != nil {
		return downloads.FailAdd
	}
	downloads.mutex.Lock()
	defer downloads.mutex.Unlock()
	downloads.lastID++
	download.ID, download.Deleted, download.DeletedAt = downloads.lastID, false, nil
	downloads.rows = append(downloads.rows, download)
	return nil
}

// Expired implements attachment.Repository.
func (downloads *Downloads) Expired(_ context.Context, cutoff time.Time) ([]attachment.Download, error) {
	if downloads.FailExpired != nil {
		return nil, downloads.FailExpired
	}
	downloads.mutex.Lock()
	defer downloads.mutex.Unlock()
	var expired []attachment.Download
	for _, row := range downloads.rows {
		if !row.Deleted && row.DownloadedAt.Before(cutoff) {
			expired = append(expired, row)
		}
	}
	return expired, nil
}

// MarkDeleted implements attachment.Repository.
func (downloads *Downloads) MarkDeleted(_ context.Context, id int64, at time.Time) error {
	downloads.mutex.Lock()
	defer downloads.mutex.Unlock()
	for index := range downloads.rows {
		if downloads.rows[index].ID == id {
			downloads.rows[index].Deleted, downloads.rows[index].DeletedAt = true, &at
		}
	}
	return nil
}

// Rows lists every record, in the order they were added.
func (downloads *Downloads) Rows() []attachment.Download {
	downloads.mutex.Lock()
	defer downloads.mutex.Unlock()
	return append([]attachment.Download(nil), downloads.rows...)
}

// Fetcher is an attachment.Fetcher that writes canned content.
type Fetcher struct {
	mutex sync.Mutex
	// Content is what Fetch writes for a file id; a file id without an entry is an unknown file.
	Content map[string]string
	// FailWith makes every Fetch fail with this error when set.
	FailWith error
	fetched  []string
}

var _ attachment.Fetcher = (*Fetcher)(nil)

// NewFetcher creates a fetcher that serves content by file id.
func NewFetcher(content map[string]string) *Fetcher { return &Fetcher{Content: content} }

// Fetch implements attachment.Fetcher.
func (fetcher *Fetcher) Fetch(_ context.Context, fileID, path string) error {
	fetcher.mutex.Lock()
	fetcher.fetched = append(fetcher.fetched, fileID)
	fetcher.mutex.Unlock()
	if fetcher.FailWith != nil {
		return fetcher.FailWith
	}
	content, known := fetcher.Content[fileID]
	if !known {
		return os.ErrNotExist
	}
	return os.WriteFile(path, []byte(content), 0o600)
}

// Fetched lists the file ids Fetch was called with.
func (fetcher *Fetcher) Fetched() []string {
	fetcher.mutex.Lock()
	defer fetcher.mutex.Unlock()
	return append([]string(nil), fetcher.fetched...)
}

// Fallback is an attachment.Fallback that writes canned content.
type Fallback struct {
	mutex sync.Mutex
	// Content is what FetchMessage writes.
	Content string
	// FailWith makes every FetchMessage fail with this error when set.
	FailWith error
	calls    []FallbackCall
}

// FallbackCall is one FetchMessage call.
type FallbackCall struct {
	ChatID    int64
	IsGroup   bool
	MessageID int64
	Path      string
}

var _ attachment.Fallback = (*Fallback)(nil)

// FetchMessage implements attachment.Fallback.
func (fallback *Fallback) FetchMessage(_ context.Context, chatID int64, isGroup bool, messageID int64, path string) error {
	fallback.mutex.Lock()
	fallback.calls = append(fallback.calls, FallbackCall{ChatID: chatID, IsGroup: isGroup, MessageID: messageID, Path: path})
	fallback.mutex.Unlock()
	if fallback.FailWith != nil {
		return fallback.FailWith
	}
	return os.WriteFile(path, []byte(fallback.Content), 0o600)
}

// Calls lists the FetchMessage calls.
func (fallback *Fallback) Calls() []FallbackCall {
	fallback.mutex.Lock()
	defer fallback.mutex.Unlock()
	return append([]FallbackCall(nil), fallback.calls...)
}
