package command

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"time"

	"telebrain/domain/attachment"
)

// CleanupDownloads deletes the downloaded files that are older than the retention period.
type CleanupDownloads struct {
	repository attachment.Repository
	now        func() time.Time
}

// NewCleanupDownloads creates the command; now is time.Now in production.
func NewCleanupDownloads(repository attachment.Repository, now func() time.Time) *CleanupDownloads {
	return &CleanupDownloads{repository: repository, now: now}
}

// Handle deletes the file of every record downloaded more than retention ago and marks the record deleted; the
// records stay. A file that is already gone counts as cleaned. A file that cannot be deleted is left for the next
// call. The result is how many records were marked deleted.
func (command *CleanupDownloads) Handle(ctx context.Context, retention time.Duration) (int, error) {
	now := command.now()
	expired, err := command.repository.Expired(ctx, now.Add(-retention))
	if err != nil {
		return 0, fmt.Errorf("list expired downloads: %w", err)
	}
	cleaned := 0
	for _, download := range expired {
		if err := os.Remove(download.AbsolutePath); err != nil && !errors.Is(err, fs.ErrNotExist) {
			slog.WarnContext(ctx, "could not delete a downloaded file, skipped until the next sweep", "id", download.ID, "path", download.AbsolutePath, "error", err)
			continue
		}
		if err := command.repository.MarkDeleted(ctx, download.ID, now); err != nil {
			return cleaned, fmt.Errorf("mark download %d deleted: %w", download.ID, err)
		}
		cleaned++
	}
	return cleaned, nil
}
