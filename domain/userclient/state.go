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

// topicRef names a forum topic of a dialog.
type topicRef struct {
	dialogID int64
	topicID  int
}

// Hub is the state the receive task shares with the settings page and the other parts of the program: its health, the
// recent dialogs, the live connection and the topic titles looked up through it.
type Hub struct {
	mutex   sync.Mutex
	dialogs []Dialog
	account *AccountDialogs
	health  Health
	live    Live
	topics  map[topicRef]string
	chats   map[int64]string
	// operator is the user of the latest connection; it outlives the connection.
	operator Operator
	// login is closed by the next completed login; nil while nobody waits for it.
	login chan struct{}
}

// NextLogin returns the channel that is closed by the first login completed after this call.
func (hub *Hub) NextLogin() <-chan struct{} {
	hub.mutex.Lock()
	defer hub.mutex.Unlock()
	if hub.login == nil {
		hub.login = make(chan struct{})
	}
	return hub.login
}

// NoteLogin records that a login of the user account was completed and saved.
func (hub *Hub) NoteLogin() {
	hub.mutex.Lock()
	defer hub.mutex.Unlock()
	if hub.login != nil {
		close(hub.login)
		hub.login = nil
	}
}

// NewHub creates an empty hub.
func NewHub() *Hub { return &Hub{} }

// SetDialogs replaces the recent dialogs.
func (hub *Hub) SetDialogs(dialogs []Dialog) {
	hub.mutex.Lock()
	defer hub.mutex.Unlock()
	hub.dialogs = append([]Dialog(nil), dialogs...)
}

// AccountDialogs is the account's whole dialog list as it was read through one connection.
type AccountDialogs struct {
	Dialogs []Dialog
	ReadAt  time.Time
}

// StoreAccountDialogs keeps the account's dialog list read through live; it is dropped when the connection is, and
// ignored when live is no longer the published connection.
func (hub *Hub) StoreAccountDialogs(live Live, dialogs []Dialog, readAt time.Time) {
	hub.mutex.Lock()
	defer hub.mutex.Unlock()
	if hub.live == nil || hub.live != live {
		return
	}
	hub.account = &AccountDialogs{Dialogs: append([]Dialog(nil), dialogs...), ReadAt: readAt}
}

// AccountDialogs returns the kept dialog list when it was read at or after notBefore.
func (hub *Hub) AccountDialogs(notBefore time.Time) ([]Dialog, bool) {
	hub.mutex.Lock()
	defer hub.mutex.Unlock()
	if hub.account == nil || hub.account.ReadAt.Before(notBefore) {
		return nil, false
	}
	return hub.account.Dialogs, true
}

// ClearDialogs forgets the recent dialogs, the account's dialog list, the topic titles and the chat titles.
func (hub *Hub) ClearDialogs() {
	hub.mutex.Lock()
	defer hub.mutex.Unlock()
	hub.dialogs = nil
	hub.account = nil
	hub.topics = nil
	hub.chats = nil
}

// SetOperator remembers the logged-in user.
func (hub *Hub) SetOperator(operator Operator) {
	hub.mutex.Lock()
	defer hub.mutex.Unlock()
	hub.operator = operator
}

// Operator is the remembered user; the zero value before any connection.
func (hub *Hub) Operator() Operator {
	hub.mutex.Lock()
	defer hub.mutex.Unlock()
	return hub.operator
}

// SetChatTitle remembers the title a chat showed in an observed message.
func (hub *Hub) SetChatTitle(chatID int64, title string) {
	hub.mutex.Lock()
	defer hub.mutex.Unlock()
	if hub.chats == nil {
		hub.chats = map[int64]string{}
	}
	hub.chats[chatID] = title
}

// ChatTitle is the remembered title of a chat.
func (hub *Hub) ChatTitle(chatID int64) (string, bool) {
	hub.mutex.Lock()
	defer hub.mutex.Unlock()
	title, found := hub.chats[chatID]
	return title, found
}

// SetLive publishes the connection of the receive task, or takes it back with nil.
func (hub *Hub) SetLive(live Live) {
	hub.mutex.Lock()
	defer hub.mutex.Unlock()
	hub.live = live
}

// Live is the published connection, or nil while the receive task has none.
func (hub *Hub) Live() Live {
	hub.mutex.Lock()
	defer hub.mutex.Unlock()
	return hub.live
}

// SetTopicTitle remembers the title of a forum topic.
func (hub *Hub) SetTopicTitle(dialogID int64, topicID int, title string) {
	hub.mutex.Lock()
	defer hub.mutex.Unlock()
	if hub.topics == nil {
		hub.topics = map[topicRef]string{}
	}
	hub.topics[topicRef{dialogID, topicID}] = title
}

// TopicTitle is the remembered title of a forum topic.
func (hub *Hub) TopicTitle(dialogID int64, topicID int) (string, bool) {
	hub.mutex.Lock()
	defer hub.mutex.Unlock()
	title, found := hub.topics[topicRef{dialogID, topicID}]
	return title, found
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
