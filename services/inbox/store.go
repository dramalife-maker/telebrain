package inbox

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	domain "telebrain/domain/inbox"
)

// AppendOutcome says whether Append wrote a line or the message was already in the file.
type AppendOutcome int

// Outcomes of Append.
const (
	Written AppendOutcome = iota
	Skipped
)

// identity is what makes a message unique within one chat file.
type identity struct {
	thread    string
	hasThread bool
	messageID int64
}

func identityOf(record domain.Record) identity {
	key := identity{messageID: record.MessageID}
	if record.ThreadID != nil {
		key.thread, key.hasThread = *record.ThreadID, true
	}
	return key
}

// chatFile is the state of one chat file: its lock and the identities known to be in it.
type chatFile struct {
	mutex  sync.Mutex
	loaded bool
	seen   map[identity]struct{}
}

// Store keeps the captured messages of each chat in <root>/chats/<chat_id>.jsonl. Every operation on a file holds that
// file's lock.
type Store struct {
	root  string
	mutex sync.Mutex
	files map[string]*chatFile
	// beforeRename, when set, runs after the temporary file of a prune is synced and before it replaces the original.
	beforeRename func()
}

// Root is the inbox root directory.
type Root string

// NewStore creates the store under the inbox root directory.
func NewStore(root Root) *Store {
	return &Store{root: string(root), files: map[string]*chatFile{}}
}

// Path is the JSONL file of a chat.
func (store *Store) Path(chatID int64) string {
	return filepath.Join(store.root, "chats", strconv.FormatInt(chatID, 10)+".jsonl")
}

// file returns the state of the file at path.
func (store *Store) file(path string) *chatFile {
	store.mutex.Lock()
	defer store.mutex.Unlock()
	state, found := store.files[path]
	if !found {
		state = &chatFile{}
		store.files[path] = state
	}
	return state
}

// Append writes the record as one line unless the file already holds that message. The file is closed again before
// Append returns.
func (store *Store) Append(record domain.Record) (AppendOutcome, error) {
	path := store.Path(record.ChatID)
	state := store.file(path)
	state.mutex.Lock()
	defer state.mutex.Unlock()

	state.load(path)
	key := identityOf(record)
	if _, known := state.seen[key]; known {
		return Skipped, nil
	}
	line, err := json.Marshal(record)
	if err != nil {
		return Skipped, fmt.Errorf("encode inbox record: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return Skipped, fmt.Errorf("create inbox directory: %w", err)
	}
	if err := appendLine(path, line); err != nil {
		return Skipped, err
	}
	state.seen[key] = struct{}{}
	return Written, nil
}

// appendLine adds line and its newline to the file at path and closes the file again. A file that does not end with a
// newline, left by an interrupted write, first gets one, so the line never joins a partial one.
func appendLine(path string, line []byte) error {
	file, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return fmt.Errorf("open %s: %w", path, err)
	}
	var buffer []byte
	if info, statErr := file.Stat(); statErr == nil && info.Size() > 0 {
		last := make([]byte, 1)
		if _, readErr := file.ReadAt(last, info.Size()-1); readErr == nil && last[0] != '\n' {
			buffer = append(buffer, '\n')
		}
	}
	buffer = append(append(buffer, line...), '\n')
	_, writeErr := file.Write(buffer)
	if err := errors.Join(writeErr, file.Close()); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}

// load reads the identities already in the file the first time it is needed; the caller holds the lock.
func (state *chatFile) load(path string) {
	if state.loaded {
		return
	}
	state.seen = map[identity]struct{}{}
	records, err := readRecords(path)
	if err != nil {
		return
	}
	for _, record := range records {
		state.seen[identityOf(record)] = struct{}{}
	}
	state.loaded = true
}

// Prune drops the rows of a chat file that are older than rawCutoff, or older than processedCutoff when the message is in
// processed, and returns how many it dropped. A row whose date cannot be read and a malformed line are kept. The kept
// lines go to a temporary file that is synced and renamed over the original while the file lock is held, so an Append
// waits for the rename; a file with nothing to drop is not touched.
func (store *Store) Prune(chatID int64, rawCutoff, processedCutoff time.Time, processed domain.ProcessedSet) (int, error) {
	path := store.Path(chatID)
	state := store.file(path)
	state.mutex.Lock()
	defer state.mutex.Unlock()

	content, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("read %s: %w", path, err)
	}
	var kept [][]byte
	removed := 0
	for _, line := range bytes.Split(content, []byte("\n")) {
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		var record domain.Record
		date, parseErr := time.Parse(time.RFC3339, "")
		if json.Unmarshal(line, &record) == nil {
			date, parseErr = time.Parse(time.RFC3339, record.Date)
		}
		cutoff := rawCutoff
		if processed.Has(record) {
			cutoff = processedCutoff
		}
		if parseErr == nil && date.Before(cutoff) {
			removed++
			continue
		}
		kept = append(kept, line)
	}
	if removed == 0 {
		return 0, nil
	}
	if err := store.replace(path, kept); err != nil {
		return 0, err
	}
	return removed, nil
}

// replace writes lines to a temporary file next to path, syncs it and renames it over path; the caller holds the lock.
func (store *Store) replace(path string, lines [][]byte) error {
	staging := path + ".tmp"
	file, err := os.OpenFile(staging, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return fmt.Errorf("create %s: %w", staging, err)
	}
	var writeErr error
	for _, line := range lines {
		if _, writeErr = file.Write(append(line, '\n')); writeErr != nil {
			break
		}
	}
	syncErr := file.Sync()
	if err := errors.Join(writeErr, syncErr, file.Close()); err != nil {
		_ = os.Remove(staging)
		return fmt.Errorf("write %s: %w", staging, err)
	}
	if store.beforeRename != nil {
		store.beforeRename()
	}
	if err := os.Rename(staging, path); err != nil {
		_ = os.Remove(staging)
		return fmt.Errorf("replace %s: %w", path, err)
	}
	return nil
}

// Read returns the records of a chat in file order; a chat without a file has none.
func (store *Store) Read(chatID int64) ([]domain.Record, error) {
	path := store.Path(chatID)
	state := store.file(path)
	state.mutex.Lock()
	defer state.mutex.Unlock()
	return readRecords(path)
}

// Chats lists the chats that have a file, in ascending id order.
func (store *Store) Chats() ([]int64, error) {
	entries, err := os.ReadDir(filepath.Join(store.root, "chats"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("list the chat files: %w", err)
	}
	var chats []int64
	for _, entry := range entries {
		name, isJSONL := strings.CutSuffix(entry.Name(), ".jsonl")
		if entry.IsDir() || !isJSONL {
			continue
		}
		if id, parseErr := strconv.ParseInt(name, 10, 64); parseErr == nil {
			chats = append(chats, id)
		}
	}
	slices.Sort(chats)
	return chats, nil
}

// Window returns the records of every chat dated in (start, end], oldest first; a record whose date cannot be read is
// left out.
func (store *Store) Window(start, end time.Time) ([]domain.Record, error) {
	chats, err := store.Chats()
	if err != nil {
		return nil, err
	}
	type dated struct {
		record domain.Record
		at     time.Time
	}
	var found []dated
	for _, chat := range chats {
		records, err := store.Read(chat)
		if err != nil {
			return nil, err
		}
		for _, record := range records {
			at, parseErr := time.Parse(time.RFC3339, record.Date)
			if parseErr == nil && at.After(start) && !at.After(end) {
				found = append(found, dated{record: record, at: at})
			}
		}
	}
	slices.SortStableFunc(found, func(left, right dated) int { return left.at.Compare(right.at) })
	window := make([]domain.Record, 0, len(found))
	for _, entry := range found {
		window = append(window, entry.record)
	}
	return window, nil
}

// Find returns the record of a message of a chat; found is false when the file has no such record.
func (store *Store) Find(chatID int64, threadID *string, messageID int64) (domain.Record, bool, error) {
	records, err := store.Read(chatID)
	if err != nil {
		return domain.Record{}, false, err
	}
	want := identityOf(domain.Record{ThreadID: threadID, MessageID: messageID})
	for _, record := range records {
		if identityOf(record) == want {
			return record, true, nil
		}
	}
	return domain.Record{}, false, nil
}

// readRecords reads every well-formed line of the file at path; blank and malformed lines are skipped.
func readRecords(path string) ([]domain.Record, error) {
	file, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	defer file.Close()
	var records []domain.Record
	reader := bufio.NewReader(file)
	for {
		line, readErr := reader.ReadBytes('\n')
		var record domain.Record
		if len(line) > 0 && json.Unmarshal(line, &record) == nil {
			records = append(records, record)
		}
		if readErr != nil {
			break
		}
	}
	return records, nil
}
