package coworker

import (
	"sync"
	"time"
)

const (
	// perChatLimit messages of a group are admitted in perChatWindow, and perDayLimit of all groups in a day.
	perChatLimit  = 20
	perChatWindow = time.Hour
	perDayLimit   = 200
	perDayWindow  = 24 * time.Hour
	// noticeLimit home notices of a group are sent in perChatWindow.
	noticeLimit = 10
)

// window counts what happened per chat in a rolling length of time; it is kept in memory only.
type window struct {
	length time.Duration
	limit  int
	times  map[int64][]time.Time
}

func newWindow(length time.Duration, limit int) *window {
	return &window{length: length, limit: limit, times: map[int64][]time.Time{}}
}

// recent drops what left the window and returns the rest.
func (counted *window) recent(key int64, now time.Time) []time.Time {
	kept := counted.times[key]
	for len(kept) > 0 && now.Sub(kept[0]) >= counted.length {
		kept = kept[1:]
	}
	counted.times[key] = kept
	return kept
}

func (counted *window) full(key int64, now time.Time) bool {
	return len(counted.recent(key, now)) >= counted.limit
}

func (counted *window) add(key int64, now time.Time) {
	counted.times[key] = append(counted.times[key], now)
}

// admission decides which messages are taken, counting and deciding in one step. Safe for concurrent use.
type admission struct {
	mutex   sync.Mutex
	chats   *window
	day     *window
	warned  *window
	notices *window
}

func newAdmission() *admission {
	return &admission{
		chats: newWindow(perChatWindow, perChatLimit), day: newWindow(perDayWindow, perDayLimit),
		warned: newWindow(perChatWindow, 1), notices: newWindow(perChatWindow, noticeLimit),
	}
}

// admit takes one message of chatID. When it is not taken, warn says whether the group is to be told: once per window.
func (limits *admission) admit(chatID int64, now time.Time) (ok, warn bool) {
	limits.mutex.Lock()
	defer limits.mutex.Unlock()
	if limits.chats.full(chatID, now) || limits.day.full(0, now) {
		if limits.warned.full(chatID, now) {
			return false, false
		}
		limits.warned.add(chatID, now)
		return false, true
	}
	limits.chats.add(chatID, now)
	limits.day.add(0, now)
	return true, false
}

// notice takes one home notice of chatID.
func (limits *admission) notice(chatID int64, now time.Time) bool {
	limits.mutex.Lock()
	defer limits.mutex.Unlock()
	if limits.notices.full(chatID, now) {
		return false
	}
	limits.notices.add(chatID, now)
	return true
}
