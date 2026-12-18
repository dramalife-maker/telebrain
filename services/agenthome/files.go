// Package agenthome reads and writes what the home folder of an agent holds.
package agenthome

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	domain "telebrain/domain/agenthome"
	"telebrain/services/agent/proc"
)

const (
	memoryFolder = ".brain"
	memoryName   = "MEMORY.md"
	gitTimeout   = 5 * time.Second
	// notIgnored is the exit status of git check-ignore for a path of a working tree that no rule ignores.
	notIgnored = 1
)

// Files implements agenthome.Files on the file system and the git command.
type Files struct{}

var _ domain.Files = Files{}

// memoryPaths are the memory folder and file of home; a link that leads either out of home is ErrMemoryOutside.
func memoryPaths(home string) (folder, path string, err error) {
	folder = filepath.Join(home, memoryFolder)
	path = filepath.Join(folder, memoryName)
	for _, entry := range []string{folder, path} {
		if _, missing := os.Lstat(entry); missing == nil && !isWithin(home, entry) {
			return "", "", domain.ErrMemoryOutside
		}
	}
	return folder, path, nil
}

// ReadMemory implements agenthome.Files.
func (Files) ReadMemory(home string) (string, error) {
	_, path, err := memoryPaths(home)
	if err != nil {
		return "", err
	}
	content, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("read the memory file: %w", err)
	}
	return string(content), nil
}

// WriteMemory implements agenthome.Files.
func (Files) WriteMemory(home, content string) error {
	folder, path, err := memoryPaths(home)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(folder, 0o750); err != nil {
		return fmt.Errorf("create the memory folder: %w", err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		return fmt.Errorf("write the memory file: %w", err)
	}
	return nil
}

// CreateStudioFolder implements agenthome.Files.
func (Files) CreateStudioFolder(home string, studioID int64) (string, error) {
	if studioID <= 0 {
		return "", fmt.Errorf("create the studio folder: studio id %d is not positive", studioID)
	}
	folder := domain.StudioFolder(home, studioID)
	if err := os.MkdirAll(folder, 0o750); err != nil {
		return "", fmt.Errorf("create the studio folder: %w", err)
	}
	return folder, nil
}

// IsMemoryUnignored implements agenthome.Files. A home outside a working tree, or no git, is false.
func (Files) IsMemoryUnignored(ctx context.Context, home string) bool {
	if !domain.IsFolder(home) {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, gitTimeout)
	defer cancel()
	command := exec.CommandContext(ctx, "git", "-C", home, "check-ignore", "-q", memoryFolder+"/"+memoryName)
	proc.Configure(command)
	var exit *exec.ExitError
	return errors.As(command.Run(), &exit) && exit.ExitCode() == notIgnored
}
