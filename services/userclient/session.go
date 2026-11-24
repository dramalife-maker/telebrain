// Package userclient runs the Telegram user account (MTProto): the login, the session file, the long-lived receive of
// messages and the retry budget around it.
package userclient

import (
	"context"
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
