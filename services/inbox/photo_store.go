package inbox

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	domain "telebrain/domain/inbox"
)

const (
	photoExtension = ".jpg"
	// stagingPrefix starts the name of a folder that holds the photos of a re-evaluation in flight.
	stagingPrefix = ".staging-"
	// downloadTimeout bounds the download of one photo.
	downloadTimeout = time.Minute
)

// PhotoStore keeps the photos of the advice as <root>/<advice id>/<message id>.jpg.
type PhotoStore struct {
	// root is an absolute path.
	root string
}

var _ domain.PhotoReader = (*PhotoStore)(nil)

// NewPhotoStore creates the store in root; the directory is created with the first photo.
func NewPhotoStore(root string) *PhotoStore {
	if absolute, err := filepath.Abs(root); err == nil {
		root = absolute
	}
	return &PhotoStore{root: root}
}

func (store *PhotoStore) folder(adviceID int64) string {
	return filepath.Join(store.root, strconv.FormatInt(adviceID, 10))
}

func photoFile(folder string, messageID int64) string {
	return filepath.Join(folder, strconv.FormatInt(messageID, 10)+photoExtension)
}

// List implements domain.PhotoReader; only the regular files named after a message id are photos.
func (store *PhotoStore) List(adviceID int64) ([]domain.StoredPhoto, error) {
	folder := store.folder(adviceID)
	entries, err := os.ReadDir(folder)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("list the photos of advice %d: %w", adviceID, err)
	}
	var photos []domain.StoredPhoto
	for _, entry := range entries {
		name, isPhoto := strings.CutSuffix(entry.Name(), photoExtension)
		messageID, err := strconv.ParseInt(name, 10, 64)
		if !isPhoto || err != nil || messageID <= 0 || !entry.Type().IsRegular() {
			continue
		}
		photos = append(photos, domain.StoredPhoto{MessageID: messageID, Path: photoFile(folder, messageID)})
	}
	slices.SortFunc(photos, func(left, right domain.StoredPhoto) int { return int(left.MessageID - right.MessageID) })
	return photos, nil
}

// download writes the photo of a message into folder and returns its path; a failure or a file over the size limit
// leaves nothing.
func download(ctx context.Context, account domain.PhotoDownloader, chatID, messageID int64, folder string) (string, error) {
	if account == nil {
		return "", errors.New("no user account downloads photos")
	}
	if err := os.MkdirAll(folder, 0o750); err != nil {
		return "", fmt.Errorf("create the photo folder: %w", err)
	}
	path := photoFile(folder, messageID)
	partial := path + ".part"
	defer func() { _ = os.Remove(partial) }()
	bounded, cancel := context.WithTimeout(ctx, downloadTimeout)
	defer cancel()
	if err := account.DownloadPhoto(bounded, chatID, messageID, domain.MaxPhotoBytes, partial); err != nil {
		return "", err
	}
	written, err := os.Stat(partial)
	if err != nil {
		return "", fmt.Errorf("check the downloaded photo: %w", err)
	}
	if written.Size() > domain.MaxPhotoBytes {
		return "", fmt.Errorf("the photo has %d bytes, over the limit", written.Size())
	}
	if err := os.Rename(partial, path); err != nil {
		return "", fmt.Errorf("keep the downloaded photo: %w", err)
	}
	return path, nil
}

// prune removes the folders of the advice exists says are gone, and the staging folders left behind; it must not run
// beside a re-evaluation. Other entries of the root stay.
func (store *PhotoStore) prune(exists func(adviceID int64) (bool, error)) error {
	entries, err := os.ReadDir(store.root)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("list the photo root: %w", err)
	}
	var failures []error
	for _, entry := range entries {
		if !strings.HasPrefix(entry.Name(), stagingPrefix) {
			adviceID, err := strconv.ParseInt(entry.Name(), 10, 64)
			if err != nil || !entry.IsDir() {
				continue
			}
			kept, err := exists(adviceID)
			if err != nil || kept {
				failures = append(failures, err)
				continue
			}
		}
		failures = append(failures, os.RemoveAll(filepath.Join(store.root, entry.Name())))
	}
	return errors.Join(failures...)
}

// staging creates an empty folder for the photos of a re-evaluation; the returned function removes it.
func (store *PhotoStore) staging() (folder string, remove func(), err error) {
	if err := os.MkdirAll(store.root, 0o750); err != nil {
		return "", nil, fmt.Errorf("create the photo root: %w", err)
	}
	folder, err = os.MkdirTemp(store.root, stagingPrefix+"*")
	if err != nil {
		return "", nil, fmt.Errorf("create the staging folder: %w", err)
	}
	return folder, func() { _ = os.RemoveAll(folder) }, nil
}

// adopt moves a staged photo into the folder of an advice that holds less than MaxAdvicePhotos.
func (store *PhotoStore) adopt(ctx context.Context, adviceID, messageID int64, staged string) {
	photos, err := store.List(adviceID)
	if err == nil && len(photos) >= domain.MaxAdvicePhotos {
		return
	}
	folder := store.folder(adviceID)
	if err == nil {
		err = os.MkdirAll(folder, 0o750)
	}
	if err == nil {
		err = os.Rename(staged, photoFile(folder, messageID))
	}
	if err != nil {
		slog.WarnContext(ctx, "could not keep a photo of an advice", "advice", adviceID, "message", messageID, "error", err)
	}
}
