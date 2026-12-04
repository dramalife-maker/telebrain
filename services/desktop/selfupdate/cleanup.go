package selfupdate

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
)

// CleanOldExecutables removes the files "<executable>.old.<digits>" beside the executable: the running executables the
// updater moved aside and could not delete then. Nothing else is touched; a file that cannot be removed does not stop
// the others.
func CleanOldExecutables(executable string) error {
	folder := filepath.Dir(executable)
	aside := regexp.MustCompile(`^` + regexp.QuoteMeta(filepath.Base(executable)) + `\.old\.[0-9]+$`)
	entries, err := os.ReadDir(folder)
	if err != nil {
		return fmt.Errorf("read the folder of the executable: %w", err)
	}
	var failures []error
	for _, entry := range entries {
		if !aside.MatchString(entry.Name()) || !entry.Type().IsRegular() {
			continue
		}
		if err := os.Remove(filepath.Join(folder, entry.Name())); err != nil {
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}
