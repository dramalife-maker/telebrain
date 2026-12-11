// Package relay keeps the reply the agent queued with send_message until the brain collects it.
package relay

import (
	"strconv"
	"strings"
	"sync"
)

const (
	// MaxEntries is how many replies a Relay keeps before dropping the oldest.
	MaxEntries = 256
	// FilesOnlyReply is the text of a reply that carries only files.
	FilesOnlyReply = "已傳送檔案"

	formatPlain       = "plain"
	formatHTML        = "html"
	formatRichMessage = "richMessage"
	formatMarkdown    = "markdown"
)

// File is a local file queued for the reply.
type File struct {
	Path    string
	Caption string
}

// Reply is a queued reply; Format is "plain", "html" or "richMessage".
type Reply struct {
	Text   string
	Format string
	Files  []File
}

// NormalizeFormat returns the canonical send_message format: "markdown" is "richMessage" and an unknown value is not valid.
func NormalizeFormat(format string) (string, bool) {
	switch format {
	case formatPlain, formatHTML, formatRichMessage:
		return format, true
	case formatMarkdown:
		return formatRichMessage, true
	default:
		return "", false
	}
}

// adviceThreadPrefix starts the thread id an advice discussion turn replies under; no Telegram topic id has it.
const adviceThreadPrefix = "advice-"

// AdviceThread is the thread id the reply of the discussion turn of an advice is queued under: send_message writes it,
// and Pop reads exactly it, never another conversation's reply.
func AdviceThread(adviceID int64) string {
	return adviceThreadPrefix + strconv.FormatInt(adviceID, 10)
}

// HeartbeatThread is the thread id the reply of a heartbeat run is queued under; like the reply of an advice discussion
// it is only ever found under its own thread id.
const HeartbeatThread = "heartbeat"

// NormalizeThreadID turns blank, "none", "null" (any case) and the General topic "1" into nil, the main conversation.
func NormalizeThreadID(threadID *string) *string {
	if threadID == nil {
		return nil
	}
	text := strings.TrimSpace(*threadID)
	if text == "" || strings.EqualFold(text, "none") || strings.EqualFold(text, "null") || text == "1" {
		return nil
	}
	return &text
}

type key struct {
	chatID    string
	threadID  string
	hasThread bool
}

func newKey(chatID string, threadID *string) key {
	normalized := NormalizeThreadID(threadID)
	if normalized == nil {
		return key{chatID: chatID}
	}
	return key{chatID: chatID, threadID: *normalized, hasThread: true}
}

type entry struct {
	key   key
	reply Reply
}

// Relay is an in-memory queue of at most one reply per conversation.
type Relay struct {
	mutex    sync.Mutex
	capacity int
	entries  []entry
}

// New creates a relay with room for MaxEntries replies.
func New() *Relay { return NewWithCapacity(MaxEntries) }

// NewWithCapacity creates a relay with room for capacity replies.
func NewWithCapacity(capacity int) *Relay { return &Relay{capacity: capacity} }

// Put queues text for the conversation, replacing an earlier reply of it but keeping its files.
func (relay *Relay) Put(chatID string, threadID *string, text, format string) {
	target := newKey(chatID, threadID)
	relay.mutex.Lock()
	defer relay.mutex.Unlock()
	var files []File
	if position := relay.find(target); position >= 0 {
		files = relay.entries[position].reply.Files
		relay.entries = append(relay.entries[:position], relay.entries[position+1:]...)
	}
	relay.push(entry{key: target, reply: Reply{Text: text, Format: format, Files: files}})
}

// PutIfAbsent queues text for the conversation only when it has no queued reply, and reports whether it did.
func (relay *Relay) PutIfAbsent(chatID string, threadID *string, text, format string) bool {
	target := newKey(chatID, threadID)
	relay.mutex.Lock()
	defer relay.mutex.Unlock()
	if relay.find(target) >= 0 {
		return false
	}
	relay.push(entry{key: target, reply: Reply{Text: text, Format: format}})
	return true
}

// AppendFile queues a file for the conversation's reply.
func (relay *Relay) AppendFile(chatID string, threadID *string, path, caption string) {
	target := newKey(chatID, threadID)
	relay.mutex.Lock()
	defer relay.mutex.Unlock()
	file := File{Path: path, Caption: caption}
	if position := relay.find(target); position >= 0 {
		relay.entries[position].reply.Files = append(relay.entries[position].reply.Files, file)
		return
	}
	relay.push(entry{key: target, reply: Reply{Format: formatPlain, Files: []File{file}}})
}

// Pop removes and returns the conversation's reply; when it has none, the newest reply of the same chat that is not the
// reply of an advice discussion or of a heartbeat. Those are only ever found under their own thread id.
func (relay *Relay) Pop(chatID string, threadID *string) (Reply, bool) {
	target := newKey(chatID, threadID)
	relay.mutex.Lock()
	defer relay.mutex.Unlock()
	position := relay.find(target)
	if position < 0 && !isPrivateKey(target) {
		for index := len(relay.entries) - 1; index >= 0; index-- {
			if relay.entries[index].key.chatID == chatID && !isPrivateKey(relay.entries[index].key) {
				position = index
				break
			}
		}
	}
	if position < 0 {
		return Reply{}, false
	}
	reply := relay.entries[position].reply
	relay.entries = append(relay.entries[:position], relay.entries[position+1:]...)
	return reply, true
}

// isPrivateKey reports the key of a reply that no other conversation of the chat may take, and that takes no other.
func isPrivateKey(stored key) bool {
	return stored.hasThread && (strings.HasPrefix(stored.threadID, adviceThreadPrefix) || stored.threadID == HeartbeatThread)
}

func (relay *Relay) find(target key) int {
	for position, stored := range relay.entries {
		if stored.key == target {
			return position
		}
	}
	return -1
}

func (relay *Relay) push(stored entry) {
	if len(relay.entries) >= relay.capacity {
		relay.entries = relay.entries[1:]
	}
	relay.entries = append(relay.entries, stored)
}
