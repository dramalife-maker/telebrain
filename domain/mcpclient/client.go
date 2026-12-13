// Package mcpclient holds the clients of the external MCP gateway: outside AI agents, each with its own token, tool
// whitelist and readable memory tags.
package mcpclient

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"telebrain/domain/todo"
)

// TokenPrefix starts every token of an external client; no other token of telebrain does.
const TokenPrefix = "telebrain-ext-"

// AuthBearer is the authentication of a client that sends its token as a bearer header.
const AuthBearer = "bearer"

const (
	tokenBytes = 32
	hintChars  = 6
)

var (
	// ErrNotFound is a client that does not exist.
	ErrNotFound = errors.New("mcp client not found")
	// ErrNameTaken is a second client with the same name.
	ErrNameTaken = errors.New("mcp client name is taken")
	// ErrKeyReused is an idempotency key that was used before for different content.
	ErrKeyReused = errors.New("idempotency key used for different content")
)

// Client is a stored client. Tools and Tags are sorted.
type Client struct {
	ID         int64
	Name       string
	AuthMethod string
	// TokenHint is the first characters of the token after TokenPrefix; the token itself is not stored.
	TokenHint  string
	Enabled    bool
	Tools      []string
	Tags       []string
	CreatedAt  time.Time
	LastUsedAt *time.Time
	// LockdownAt is when a lockdown paused the client; nil unless it is paused by one.
	LockdownAt *time.Time
}

// NewClient is a client to store: an enabled bearer client. Repeated tools and tags are stored once.
type NewClient struct {
	Name        string
	TokenSHA256 string
	TokenHint   string
	Tools       []string
	Tags        []string
	CreatedAt   time.Time
}

// NewToken is a new random token.
func NewToken() (string, error) {
	random := make([]byte, tokenBytes)
	if _, err := rand.Read(random); err != nil {
		return "", fmt.Errorf("read random bytes: %w", err)
	}
	return TokenPrefix + hex.EncodeToString(random), nil
}

// HashOf is the SHA-256 of a token as lower case hex, the form a token is stored and looked up in.
func HashOf(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// HintOf is the part of a token that is kept to tell tokens apart.
func HintOf(token string) string {
	rest := strings.TrimPrefix(token, TokenPrefix)
	return rest[:min(len(rest), hintChars)]
}

// IdempotencyKeyMaxChars is the longest idempotency key a write may carry.
const IdempotencyKeyMaxChars = 128

// RequestHash identifies the content of a todo a client asked for: the SHA-256 of the normalized title, content and due
// as a JSON object.
func RequestHash(title, content, due string) string {
	// a struct of strings always marshals
	encoded, _ := json.Marshal(struct {
		Title   string `json:"title"`
		Content string `json:"content"`
		Due     string `json:"due_at"`
	}{title, content, due})
	return HashOf(string(encoded))
}

// Outcomes of a tool call of a client.
const (
	OutcomeOK            = "ok"
	OutcomeToolError     = "tool_error"
	OutcomeProtocolError = "protocol_error"
	// OutcomeDenied is a call of a name that is not among the tools of the client.
	OutcomeDenied = "denied"
)

// Call is the record of one tool call; it holds neither arguments nor results.
type Call struct {
	ClientID int64
	Tool     string
	Outcome  string
	Duration time.Duration
	At       time.Time
}

// How long the records are kept.
const (
	CallRetention = 90 * 24 * time.Hour
	KeyRetention  = 30 * 24 * time.Hour
)

// Change is what to replace of a client; a nil field stays as it is.
type Change struct {
	Enabled *bool
	Tools   *[]string
	Tags    *[]string
}

// Repository stores the clients and what is recorded about them.
type Repository interface {
	// Add stores a client with its tools and tags; ErrNameTaken when the name exists.
	Add(ctx context.Context, client NewClient) (int64, error)
	// List returns the clients by name.
	List(ctx context.Context) ([]Client, error)
	// FindByTokenHash returns the client with the token hash, enabled or not; found is false when there is none.
	FindByTokenHash(ctx context.Context, hash string) (client Client, found bool, err error)
	// Touch records that the client used its token at the time given.
	Touch(ctx context.Context, id int64, at time.Time) error
	// Update replaces what change gives, tools and tags as a whole, in one transaction; enabling clears the lockdown
	// mark. ErrNotFound when there is no client of the id.
	Update(ctx context.Context, id int64, change Change) error
	// Lockdown pauses every enabled client, marks each with the time given and returns how many it paused.
	Lockdown(ctx context.Context, at time.Time) (int64, error)
	// RestoreLockdown enables the clients a lockdown paused, clears their marks and returns how many there were.
	RestoreLockdown(ctx context.Context) (int64, error)
	// DismissLockdown clears every lockdown mark and enables nobody.
	DismissLockdown(ctx context.Context) error
	// Rotate replaces the token of a client, so the previous one is unknown at once; ErrNotFound when there is none.
	Rotate(ctx context.Context, id int64, tokenSHA256, tokenHint string) error
	// Remove deletes a client with its tools, tags, call records and idempotency records in one transaction;
	// ErrNotFound when there is none.
	Remove(ctx context.Context, id int64) error
	// RecordCall stores one call record.
	RecordCall(ctx context.Context, call Call) error
	// Purge deletes the call records made before callsBefore and the idempotency records made before keysBefore.
	Purge(ctx context.Context, callsBefore, keysBefore time.Time) error
	// CreateTodoOnce stores the todo of draft under key of the client and reports true. When the key is stored already
	// with the same request hash it stores nothing and reports the id of that todo; with another hash it is
	// ErrKeyReused. The lookup and the writes are one transaction.
	CreateTodoOnce(ctx context.Context, clientID int64, key, requestHash string, draft todo.Draft) (id int64, created bool, err error)
}
