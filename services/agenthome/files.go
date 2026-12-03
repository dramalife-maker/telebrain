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

// ReadMemory implements agenthome.Files.
func (Files) ReadMemory(home string) (string, error) {
	content, err := os.ReadFile(filepath.Join(home, memoryFolder, memoryName))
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
	folder := filepath.Join(home, memoryFolder)
	if err := os.MkdirAll(folder, 0o750); err != nil {
		return fmt.Errorf("create the memory folder: %w", err)
	}
	if err := os.WriteFile(filepath.Join(folder, memoryName), []byte(content), 0o600); err != nil {
		return fmt.Errorf("write the memory file: %w", err)
	}
	return nil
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
