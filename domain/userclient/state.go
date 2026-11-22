package userclient

import (
	"sync"
	"time"
)

// FinishError is a login that the account accepted but that could not be saved; the settings API answers it with a
// server error, a LoginError with a client error.
type FinishError struct{ Message string }

// Error implements error.
func (err *FinishError) Error() string { return err.Message }

// Attempt is the login in progress: the MTProto side and the credentials it was started with.
type Attempt struct {
	Login   Login
	APIID   int32
	APIHash string
}

// Pending holds the one login attempt in progress.
type Pending struct {
	mutex   sync.Mutex
	attempt *Attempt
}

// NewPending creates an empty holder.
func NewPending() *Pending { return &Pending{} }

// Put makes attempt the login in progress and closes the one it replaces.
func (pending *Pending) Put(attempt Attempt) {
	pending.mutex.Lock()
	replaced := pending.attempt
	pending.attempt = &attempt
	pending.mutex.Unlock()
	if replaced != nil {
		replaced.Login.Close()
	}
}

// Take removes and returns the login in progress.
func (pending *Pending) Take() (Attempt, bool) {
	pending.mutex.Lock()
	defer pending.mutex.Unlock()
	if pending.attempt == nil {
		return Attempt{}, false
	}
	attempt := *pending.attempt
	pending.attempt = nil
	return attempt, true
}

// Active reports whether a login is in progress.
func (pending *Pending) Active() bool {
	pending.mutex.Lock()
	defer pending.mutex.Unlock()
	return pending.attempt != nil
}

// Health is what the settings page shows of the receive task.
type Health struct {
	ReceiveActive       bool
	LastUpdateAt        *time.Time
	StallReconnectCount int64
}

// Hub is the state the receive task shares with the settings page: its health, and the recent dialogs.
type Hub struct {
	mutex   sync.Mutex
	dialogs []Dialog
	health  Health
}

// NewHub creates an empty hub.
func NewHub() *Hub { return &Hub{} }

// SetDialogs replaces the recent dialogs.
func (hub *Hub) SetDialogs(dialogs []Dialog) {
	hub.mutex.Lock()
	defer hub.mutex.Unlock()
	hub.dialogs = append([]Dialog(nil), dialogs...)
}

// ClearDialogs forgets the recent dialogs.
func (hub *Hub) ClearDialogs() {
	hub.mutex.Lock()
	defer hub.mutex.Unlock()
	hub.dialogs = nil
}

// Dialogs returns the recent dialogs.
func (hub *Hub) Dialogs() []Dialog {
	hub.mutex.Lock()
	defer hub.mutex.Unlock()
	return append([]Dialog(nil), hub.dialogs...)
}

// SetReceiveActive marks the receive task as running or not.
func (hub *Hub) SetReceiveActive(active bool) {
	hub.mutex.Lock()
	defer hub.mutex.Unlock()
	hub.health.ReceiveActive = active
}

// NoteProgress records that the update stream made progress at now.
func (hub *Hub) NoteProgress(now time.Time) {
	hub.mutex.Lock()
	defer hub.mutex.Unlock()
	hub.health.LastUpdateAt = &now
}

// NoteStallReconnect counts a reconnect after an idle stall.
func (hub *Hub) NoteStallReconnect() {
	hub.mutex.Lock()
	defer hub.mutex.Unlock()
	hub.health.StallReconnectCount++
}

// Health returns the receive health.
func (hub *Hub) Health() Health {
	hub.mutex.Lock()
	defer hub.mutex.Unlock()
	return hub.health
}
