package telegram

import (
	"strings"
	"time"

	"telebrain/domain/chat"
)

// albumWait is how long after the last message of an album the album is delivered; Telegram sends one update per member
// and never says which one is the last.
const albumWait = 2 * time.Second

type albumKey struct {
	chatID string
	// threadID is blank for the main conversation.
	threadID string
	groupID  string
}

// album is an album that is still being collected.
type album struct {
	// members are in arrival order; their texts carry no forward prefix.
	members []chat.IncomingMessage
	origin  *MessageOrigin
	// arrivals numbers the arrivals, so that the timer of an earlier one does nothing.
	arrivals int
	stop     func()
}

// merged is the one message of the album: the first member with the captions of all of them, mentioned when any member
// mentions the bot, replying to what the first member that replies does, and the other members in Album.
func (pending *album) merged() chat.IncomingMessage {
	turn := pending.members[0]
	var captions []string
	for _, member := range pending.members {
		if member.Text != "" {
			captions = append(captions, member.Text)
		}
		turn.Mentioned = turn.Mentioned || member.Mentioned
		if turn.ReplyToMessageID == nil {
			turn.ReplyToMessageID = member.ReplyToMessageID
		}
	}
	turn.Text = applyForwardPrefix(strings.Join(captions, "\n"), pending.origin)
	turn.Album = pending.members[1:]
	return turn
}

func startTimer(delay time.Duration, run func()) (stop func()) {
	timer := time.AfterFunc(delay, run)
	return func() { timer.Stop() }
}

// UseTimer sets how the wait for the rest of an album is timed; call it before the first Handle.
func (dispatcher *Dispatcher) UseTimer(after func(delay time.Duration, run func()) (stop func())) {
	dispatcher.after = after
}

// collect adds member to its album and starts the wait over.
func (dispatcher *Dispatcher) collect(groupID string, origin *MessageOrigin, member chat.IncomingMessage) {
	dispatcher.albumMutex.Lock()
	defer dispatcher.albumMutex.Unlock()
	if dispatcher.closed {
		return
	}
	key := albumKey{chatID: member.ConversationID, groupID: groupID}
	if member.ThreadID != nil {
		key.threadID = *member.ThreadID
	}
	pending := dispatcher.albums[key]
	if pending == nil {
		pending = &album{}
		dispatcher.albums[key] = pending
	} else {
		pending.stop()
	}
	pending.members = append(pending.members, member)
	if pending.origin == nil {
		pending.origin = origin
	}
	pending.arrivals++
	arrival := pending.arrivals
	pending.stop = dispatcher.after(albumWait, func() { dispatcher.flush(key, pending, arrival) })
}

// flush delivers the album when nothing has arrived for it since the timer of arrival was started. The lock is held
// while delivering, so that Close returns only after every album has been delivered.
func (dispatcher *Dispatcher) flush(key albumKey, pending *album, arrival int) {
	dispatcher.albumMutex.Lock()
	defer dispatcher.albumMutex.Unlock()
	if dispatcher.albums[key] != pending || pending.arrivals != arrival {
		return
	}
	delete(dispatcher.albums, key)
	dispatcher.deliver(pending.merged())
}

// Close delivers the albums still being collected and drops the album messages that arrive later; once it returns the
// dispatcher delivers nothing from a timer. deliver must not block.
func (dispatcher *Dispatcher) Close() {
	dispatcher.albumMutex.Lock()
	defer dispatcher.albumMutex.Unlock()
	dispatcher.closed = true
	for key, pending := range dispatcher.albums {
		pending.stop()
		delete(dispatcher.albums, key)
		dispatcher.deliver(pending.merged())
	}
}
