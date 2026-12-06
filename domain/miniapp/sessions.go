package miniapp

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"sync"
	"time"
)

const tokenBytes = 32

// ErrToken is the refusal of a token that is unknown, expired or past the maximum age of its login.
var ErrToken = errors.New("token refused")

// Policy is how long tokens live.
type Policy struct {
	// TTL is the lifetime of one token.
	TTL time.Duration
	// MaxAge is the longest a chain of refreshed tokens lives from the login that started it.
	MaxAge time.Duration
	// Capacity is the most tokens held at once; the oldest is dropped beyond it.
	Capacity int
}

// DefaultPolicy is one hour per token, eight hours per login and twenty tokens.
func DefaultPolicy() Policy {
	return Policy{TTL: time.Hour, MaxAge: 8 * time.Hour, Capacity: 20}
}

// Token is a granted token; Value is shown once and never stored.
type Token struct {
	Value     string
	ExpiresAt time.Time
}

type entry struct {
	sessionID string
	loginAt   time.Time
	expiresAt time.Time
	// sequence orders the entries by when they were granted.
	sequence uint64
}

// Gateway verifies init data of one bot and owner and holds the tokens it grants, keeping only the SHA-256 of each.
// Closing it drops every token; a change of bot token or owner takes a new Gateway.
type Gateway struct {
	botToken string
	ownerID  int64
	policy   Policy

	mutex    sync.Mutex
	isClosed bool
	granted  uint64
	entries  map[[sha256.Size]byte]entry
}

// NewGateway creates a Gateway for the bot token and owner; a capacity below one holds one token.
func NewGateway(botToken string, ownerID int64, policy Policy) *Gateway {
	policy.Capacity = max(policy.Capacity, 1)
	return &Gateway{botToken: botToken, ownerID: ownerID, policy: policy, entries: map[[sha256.Size]byte]entry{}}
}

// Login verifies init data as of now and, when it is the owner's, grants a token.
func (gateway *Gateway) Login(initData string, now time.Time) (Token, error) {
	if err := VerifyInitData(initData, gateway.botToken, gateway.ownerID, now); err != nil {
		return Token{}, err
	}
	return gateway.IssueFor(now)
}

// IssueFor grants a token for a login that happened at loginAt; the token never outlives loginAt plus the maximum age.
func (gateway *Gateway) IssueFor(loginAt time.Time) (Token, error) {
	sessionID, err := randomText(8)
	if err != nil {
		return Token{}, err
	}
	gateway.mutex.Lock()
	defer gateway.mutex.Unlock()
	return gateway.grant(sessionID, loginAt)
}

// Refresh grants a new token for the login of token and revokes token. A token that is unknown, expired or whose login
// is older than the maximum age is refused.
func (gateway *Gateway) Refresh(token string) (Token, error) {
	gateway.mutex.Lock()
	defer gateway.mutex.Unlock()
	key := tokenKey(token)
	current, isKnown := gateway.live(key)
	if !isKnown {
		return Token{}, ErrToken
	}
	delete(gateway.entries, key)
	return gateway.grant(current.sessionID, current.loginAt)
}

// Authorize reports whether token is a live token and returns the identity of its login, which a refresh keeps.
func (gateway *Gateway) Authorize(token string) (sessionID string, isValid bool) {
	gateway.mutex.Lock()
	defer gateway.mutex.Unlock()
	current, isKnown := gateway.live(tokenKey(token))
	return current.sessionID, isKnown
}

// Close drops every token and refuses every later login.
func (gateway *Gateway) Close() {
	gateway.mutex.Lock()
	defer gateway.mutex.Unlock()
	gateway.isClosed = true
	clear(gateway.entries)
}

// live is the entry of key unless it is missing, expired or past the maximum age; the caller holds the mutex.
func (gateway *Gateway) live(key [sha256.Size]byte) (entry, bool) {
	current, isKnown := gateway.entries[key]
	if !isKnown {
		return entry{}, false
	}
	now := time.Now()
	if !now.Before(current.expiresAt) || now.Sub(current.loginAt) > gateway.policy.MaxAge {
		delete(gateway.entries, key)
		return entry{}, false
	}
	return current, true
}

// grant stores and returns a token of the login; the caller holds the mutex.
func (gateway *Gateway) grant(sessionID string, loginAt time.Time) (Token, error) {
	if gateway.isClosed {
		return Token{}, errors.New("gateway is closed")
	}
	value, err := randomText(tokenBytes)
	if err != nil {
		return Token{}, err
	}
	now := time.Now()
	expiresAt := now.Add(gateway.policy.TTL)
	if limit := loginAt.Add(gateway.policy.MaxAge); expiresAt.After(limit) {
		expiresAt = limit
	}
	for len(gateway.entries) >= gateway.policy.Capacity {
		gateway.dropOldest()
	}
	gateway.granted++
	gateway.entries[tokenKey(value)] = entry{sessionID: sessionID, loginAt: loginAt, expiresAt: expiresAt, sequence: gateway.granted}
	return Token{Value: value, ExpiresAt: expiresAt}, nil
}

func (gateway *Gateway) dropOldest() {
	var oldestKey [sha256.Size]byte
	var oldest uint64
	isFirst := true
	for key, current := range gateway.entries {
		if isFirst || current.sequence < oldest {
			oldestKey, oldest, isFirst = key, current.sequence, false
		}
	}
	delete(gateway.entries, oldestKey)
}

// storedKeys are the hex keys the tokens are kept under.
func (gateway *Gateway) storedKeys() []string {
	gateway.mutex.Lock()
	defer gateway.mutex.Unlock()
	keys := make([]string, 0, len(gateway.entries))
	for key := range gateway.entries {
		keys = append(keys, hex.EncodeToString(key[:]))
	}
	return keys
}

func tokenKey(token string) [sha256.Size]byte { return sha256.Sum256([]byte(token)) }

// randomText is count random bytes as unpadded base64url.
func randomText(count int) (string, error) {
	buffer := make([]byte, count)
	if _, err := rand.Read(buffer); err != nil {
		return "", fmt.Errorf("generate a random token: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(buffer), nil
}
