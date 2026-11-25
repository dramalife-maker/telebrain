// Package userclient runs the Telegram user account (MTProto): the login, the session file, the long-lived receive of
// messages and the retry budget around it.
package userclient

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"telebrain/domain/userclient"

	"github.com/gotd/td/session"
)

// authKeyLength is the length of an MTProto authorization key.
const authKeyLength = 256

// SessionPath is the session file under the directory that holds the database.
func SessionPath(databasePath string) string {
	return filepath.Join(filepath.Dir(databasePath), userclient.SessionFileName)
}

// FormerSessionPath is the session file under the name used before SessionFileName.
func FormerSessionPath(databasePath string) string {
	return filepath.Join(filepath.Dir(databasePath), userclient.FormerSessionFileName)
}

// AdoptFormerSession renames the file under the former session name to the session name when the session name does not
// exist yet and the former file is a gotd session; adopted says it did. A former file in another format (the session
// of the Rust implementation), an existing session file and a missing former file leave both files as they are.
func AdoptFormerSession(databasePath string) (adopted bool, err error) {
	current, former := SessionPath(databasePath), FormerSessionPath(databasePath)
	if _, statErr := os.Stat(current); statErr == nil || !errors.Is(statErr, fs.ErrNotExist) {
		return false, statErr
	}
	loader := session.Loader{Storage: &session.FileStorage{Path: former}}
	if _, loadErr := loader.Load(context.Background()); loadErr != nil {
		return false, nil
	}
	if err := os.Rename(former, current); err != nil {
		return false, fmt.Errorf("rename the former session file: %w", err)
	}
	return true, nil
}

// SessionFiles checks session files written by this package.
type SessionFiles struct{}

// Valid reports whether path holds a session that can be reopened: a gotd session file with an authorization key. A
// missing or unreadable file, another format (the session of the Rust implementation included) and a session without a
// key are not valid.
func (SessionFiles) Valid(path string) bool {
	loader := session.Loader{Storage: &session.FileStorage{Path: path}}
	data, err := loader.Load(context.Background())
	return err == nil && len(data.AuthKey) == authKeyLength
}

// restrict limits the session file to the current user.
func restrict(path string) error { return os.Chmod(path, 0o600) }
