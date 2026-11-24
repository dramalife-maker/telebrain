package inbox

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	domain "telebrain/domain/inbox"
)

// watermarkFile is the file the Rust implementation kept the end of the last digest in, relative to the inbox root.
const watermarkFile = "last_digest_end.utc"

// watermarkLayout is the text of that file: UTC without an offset.
const watermarkLayout = "2006-01-02 15:04:05"

// ImportWatermark stores the end of the last digest of the Rust implementation in the database the first time it runs
// and does nothing afterwards. A missing or unreadable file imports "no digest yet".
func ImportWatermark(ctx context.Context, root Root, state domain.DigestStateRepository) error {
	var lastEnd *time.Time
	content, err := os.ReadFile(filepath.Join(string(root), watermarkFile))
	switch {
	case err == nil:
		if parsed, parseErr := time.ParseInLocation(watermarkLayout, strings.TrimSpace(string(content)), time.UTC); parseErr == nil {
			lastEnd = &parsed
		}
	case !errors.Is(err, fs.ErrNotExist):
		return fmt.Errorf("read %s: %w", watermarkFile, err)
	}
	if _, err := state.ImportOnce(ctx, lastEnd); err != nil {
		return err
	}
	return nil
}
