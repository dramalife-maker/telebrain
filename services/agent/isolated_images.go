package agent

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	domain "telebrain/domain/agent"
)

// readKind is the tool kind an agent reports for reading a file.
const readKind = "read"

// imagesOnly is the permission gate of an isolated turn with images: it allows a tool that only reads some of these
// files and refuses everything else.
type imagesOnly []string

// Allow implements domain.PermissionGate.
func (images imagesOnly) Allow(_ context.Context, ask domain.PermissionAsk) bool {
	if ask.Kind != readKind || ask.PathsUnsafe || ask.Command != "" || ask.Glob != "" || len(ask.Paths) == 0 {
		return false
	}
	for _, path := range ask.Paths {
		if !images.holds(path) {
			return false
		}
	}
	return true
}

// holds reports whether path, once cleaned, names one of the images, and neither the image nor its folder is a link.
func (images imagesOnly) holds(path string) bool {
	asked := filepath.Clean(path)
	for _, image := range images {
		if samePath(asked, filepath.Clean(image)) {
			folder, folderErr := os.Lstat(filepath.Dir(image))
			file, fileErr := os.Lstat(image)
			return folderErr == nil && fileErr == nil && folder.IsDir() && file.Mode().IsRegular()
		}
	}
	return false
}

func samePath(left, right string) bool {
	if runtime.GOOS == "windows" {
		return strings.EqualFold(left, right)
	}
	return left == right
}

// copyImages copies the images into directory and returns the copies; one that cannot be copied is left out.
func copyImages(ctx context.Context, directory string, images []string) []string {
	var copies []string
	for index, image := range images {
		content, err := os.ReadFile(image)
		target := filepath.Join(directory, strconv.Itoa(index)+"_"+filepath.Base(image))
		if err == nil {
			err = os.WriteFile(target, content, 0o600)
		}
		if err != nil {
			slog.WarnContext(ctx, "could not attach an image to the turn", "image", image, "error", err)
			continue
		}
		copies = append(copies, target)
	}
	return copies
}

// promptTurn sends the prompt of the turn; a session that attaches images gets copies of them in its directory, the
// others read the files the prompt names.
func (turn IsolatedTurn) promptTurn(ctx context.Context, session domain.Session, directory, prompt string) error {
	if attaching, ok := session.(domain.ImageSession); ok && len(turn.Images) > 0 {
		_, err := attaching.PromptWithImages(ctx, prompt, copyImages(ctx, directory, turn.Images))
		return err
	}
	_, err := session.Prompt(ctx, prompt)
	return err
}

// gate is the permission gate of the turn.
func (turn IsolatedTurn) gate() domain.PermissionGate {
	if len(turn.Images) == 0 {
		return refuseAll{}
	}
	return imagesOnly(turn.Images)
}
