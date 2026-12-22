package inbox

import (
	"strconv"
	"strings"

	"telebrain/domain/userclient"
)

// Direction says whether a message came in or the operator sent it.
type Direction string

// Directions of a captured message.
const (
	In  Direction = "in"
	Out Direction = "out"
)

// Media is the metadata of the media of a message; the content is never stored.
type Media struct {
	Kind     string  `json:"kind"`
	FileName *string `json:"file_name,omitempty"`
}

// Record is one line of a chat JSONL file. It never carries a processing status: that lives in the database.
type Record struct {
	MessageID int64 `json:"message_id"`
	ChatID    int64 `json:"chat_id"`
	// ThreadID is the forum topic as a decimal string; null for a direct chat, a group without topics and the General topic.
	ThreadID  *string   `json:"thread_id"`
	Direction Direction `json:"direction"`
	From      *string   `json:"from,omitempty"`
	// FromID is the Telegram user id of the sender; absent on records captured without it.
	FromID      int64   `json:"from_id,omitempty"`
	Date        string  `json:"date"`
	ChatTitle   *string `json:"chat_title,omitempty"`
	ThreadTitle *string `json:"thread_title,omitempty"`
	Text        *string `json:"text,omitempty"`
	Media       *Media  `json:"media,omitempty"`
	ReplyTo     *int64  `json:"reply_to,omitempty"`
	// ToOwner is how a message of someone else is addressed to the owner; nil when it is not.
	ToOwner *ToOwner `json:"to_owner,omitempty"`
	// Group is true for a message of a group chat; absent on direct messages and on records captured without it.
	Group bool `json:"group,omitempty"`
}

// Unaddressed reports whether the record is a group message of someone else that is not addressed to the owner.
// Records captured without Group are never unaddressed.
func (r Record) Unaddressed() bool {
	return r.Direction == In && r.Group && r.ToOwner == nil
}

// Addressed is the way a message is addressed to the owner.
type Addressed string

// The ways, strongest first: Telegram confirms a mention and a reply, an alias is a match of the text.
const (
	AddressedByMention Addressed = "mention"
	AddressedByReply   Addressed = "reply"
	AddressedByAlias   Addressed = "alias"
	// AddressedByLeadIn marks, in memory only, a message an addressed message takes in (see WithLeadIns); it is never
	// stored.
	AddressedByLeadIn Addressed = "lead_in"
)

// ToOwner is the strongest way a message is addressed to the owner; Alias is the matched alias of AddressedByAlias.
type ToOwner struct {
	Kind  Addressed `json:"kind"`
	Alias string    `json:"alias,omitempty"`
}

// generalThread is the message_thread_id of the General topic of a forum.
const generalThread = 1

// NormalizeThreadID is the thread id of a record: none for a missing id and for the General topic.
func NormalizeThreadID(thread *int32) *string {
	if thread == nil || *thread == generalThread {
		return nil
	}
	id := strconv.FormatInt(int64(*thread), 10)
	return &id
}

// FromObserved turns an observed message into a record. A message without a positive message id, without a chat, or
// with neither text nor media does not form one.
func FromObserved(message userclient.Observed) (Record, bool) {
	if message.MessageID <= 0 || message.ChatID == 0 {
		return Record{}, false
	}
	var text *string
	if message.Text != nil {
		if trimmed := strings.TrimSpace(*message.Text); trimmed != "" {
			text = &trimmed
		}
	}
	var media *Media
	if message.MediaKind != nil {
		media = &Media{Kind: *message.MediaKind, FileName: message.MediaFileName}
	}
	if text == nil && media == nil {
		return Record{}, false
	}
	direction := In
	if message.Outgoing {
		direction = Out
	}
	return Record{
		MessageID: message.MessageID, ChatID: message.ChatID, ThreadID: NormalizeThreadID(message.ThreadID), Direction: direction,
		From: message.From, FromID: message.FromID, Date: message.Date, ChatTitle: message.ChatTitle, ThreadTitle: message.ThreadTitle, Text: text, Media: media,
		ReplyTo: message.ReplyTo, Group: message.IsGroup,
	}, true
}
