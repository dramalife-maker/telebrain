package selfupdate

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// ErrBackup is a restart refused because the running executable could not be copied.
var ErrBackup = errors.New("selfupdate: could not keep a copy of the running executable")

// previousName is "<name>.prev<extension>" beside the executable.
func previousName(executable string) string {
	extension := filepath.Ext(executable)
	return strings.TrimSuffix(executable, extension) + ".prev" + extension
}

// keepPrevious copies executable to its previous name, replacing an earlier copy only once the new one is complete.
func keepPrevious(executable string) error {
	source, err := os.Open(executable)
	if err != nil {
		return fmt.Errorf("open the running executable: %w", err)
	}
	defer func() { _ = source.Close() }()
	target := previousName(executable)
	partial := target + ".tmp"
	copied, err := os.OpenFile(partial, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o700)
	if err != nil {
		return fmt.Errorf("create the copy: %w", err)
	}
	_, err = io.Copy(copied, source)
	err = errors.Join(err, copied.Close())
	if err == nil {
		err = os.Rename(partial, target)
	}
	if err != nil {
		_ = os.Remove(partial)
		return fmt.Errorf("write the copy: %w", err)
	}
	return nil
}

// previousOf is the copy kept of an earlier version of executable, blank when there is none.
func previousOf(executable string) string {
	if executable == "" {
		return ""
	}
	path := previousName(executable)
	if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
		return ""
	}
	return path
}
