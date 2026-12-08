package telegram

import (
	"strconv"

	settingsdomain "telebrain/domain/settings"
)

// generalThreadID is the message_thread_id Telegram reports for the General topic of a forum.
const generalThreadID = 1

// IncomingThreadID turns a message_thread_id into the internal thread id; an absent id and the
// General topic (1) are nil.
func IncomingThreadID(messageThreadID *int64) *string {
	if messageThreadID == nil || *messageThreadID == generalThreadID {
		return nil
	}
	threadID := strconv.FormatInt(*messageThreadID, 10)
	return &threadID
}

// Allowlist decides which chats, senders and topics may talk to the brain. A coworker group is not among them: its
// senders and topics are admitted only by AdmitCoworker.
type Allowlist struct {
	chats     map[int64]chatAccess
	coworkers map[int64]chatAccess
}

type chatAccess struct {
	users map[int64]struct{}
	// threads is nil when every topic is allowed; its keys are internal thread ids and "" is General.
	threads map[string]struct{}
}

// NewAllowlist builds the allowlist from the saved chat settings.
func NewAllowlist(config settingsdomain.ChatConfig) *Allowlist {
	allowlist := &Allowlist{chats: make(map[int64]chatAccess, len(config.Allowed)), coworkers: map[int64]chatAccess{}}
	for chatID, access := range config.Allowed {
		entry := chatAccess{users: make(map[int64]struct{}, len(access.UserIDs))}
		for _, userID := range access.UserIDs {
			entry.users[userID] = struct{}{}
		}
		if len(access.ThreadIDs) > 0 {
			entry.threads = make(map[string]struct{}, len(access.ThreadIDs))
			for _, threadID := range access.ThreadIDs {
				entry.threads[threadKey(IncomingThreadID(threadID))] = struct{}{}
			}
		}
		// a coworker group is not a trusted chat: nothing of it reaches the brain or its buttons
		if access.IsCoworker() {
			allowlist.coworkers[chatID] = entry
			continue
		}
		allowlist.chats[chatID] = entry
	}
	return allowlist
}

// Admit reports whether senderID may write in chatID on the topic with the internal threadID (nil is General).
func (allowlist *Allowlist) Admit(chatID, senderID int64, threadID *string) bool {
	access, isAllowedChat := allowlist.chats[chatID]
	return isAllowedChat && access.admits(senderID, threadID)
}

// IsCoworker reports whether chatID is a coworker group.
func (allowlist *Allowlist) IsCoworker(chatID int64) bool {
	_, isCoworker := allowlist.coworkers[chatID]
	return isCoworker
}

// AdmitCoworker reports whether senderID is a listed user of the coworker group chatID writing in an allowed topic.
func (allowlist *Allowlist) AdmitCoworker(chatID, senderID int64, threadID *string) bool {
	access, isCoworker := allowlist.coworkers[chatID]
	return isCoworker && access.admits(senderID, threadID)
}

func (access chatAccess) admits(senderID int64, threadID *string) bool {
	if _, isAllowedUser := access.users[senderID]; !isAllowedUser {
		return false
	}
	if access.threads == nil {
		return true
	}
	_, isAllowedThread := access.threads[threadKey(threadID)]
	return isAllowedThread
}

// AdmitPresser reports whether userID is an allowed user of the allowed chat chatID, whatever the topic: who may press
// the buttons of its messages, and whose messages tell the topics of the home chat.
func (allowlist *Allowlist) AdmitPresser(chatID, userID int64) bool {
	access, isAllowedChat := allowlist.chats[chatID]
	if !isAllowedChat {
		return false
	}
	_, isAllowedUser := access.users[userID]
	return isAllowedUser
}

func threadKey(threadID *string) string {
	if threadID == nil {
		return ""
	}
	return *threadID
}
