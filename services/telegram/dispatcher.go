package telegram

import (
	"cmp"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf16"
	"unicode/utf8"

	"telebrain/domain/chat"
	"telebrain/domain/hometopic"
	"telebrain/domain/untrusted"
	"telebrain/services/richtext"
)

const (
	unknownOrigin = "未知來源"
	privateChat   = "private"
	mentionEntity = "mention"
	// photoName is the file name a photo is stored under, after its message id; Telegram photos are JPEG.
	photoName = "photo.jpg"
)

// Dispatcher turns updates of allowed senders into chat messages; every other update is dropped.
type Dispatcher struct {
	allowlist   *Allowlist
	botUsername string
	deliver     func(chat.IncomingMessage)
	callback    func(CallbackQuery)
	// coworker takes the messages of the coworker groups.
	coworker func(message chat.IncomingMessage, senderName string)
	// homeChatID is the chat whose topics recordTopic is told.
	homeChatID  int64
	recordTopic func(chatID int64, threadID *string, name string)
	// home, when set, says which topics belong to the main conversation.
	home HomeRouter

	// after times the wait for the rest of an album; albumMutex guards albums and closed.
	after      func(delay time.Duration, run func()) (stop func())
	albumMutex sync.Mutex
	albums     map[albumKey]*album
	closed     bool
}

// NewDispatcher creates the dispatcher; botUsername is the bot's username without "@".
func NewDispatcher(allowlist *Allowlist, botUsername string, deliver func(chat.IncomingMessage)) *Dispatcher {
	return &Dispatcher{allowlist: allowlist, botUsername: botUsername, deliver: deliver, after: startTimer, albums: map[albumKey]*album{}}
}

// OnCallback sets who takes the inline button presses; presses are dropped until it is set.
func (dispatcher *Dispatcher) OnCallback(handle func(CallbackQuery)) { dispatcher.callback = handle }

// OnCoworker sets who takes the messages of the listed users of coworker groups; they are dropped until it is set and
// never reach the deliver function. An album is not collected: each of its messages is passed on by itself.
func (dispatcher *Dispatcher) OnCoworker(handle func(message chat.IncomingMessage, senderName string)) {
	dispatcher.coworker = handle
}

// RecordTopics sets what is told the topic of every message an allowed user of homeChatID sends there, whatever the
// topic allowlist says; name is blank when the message does not carry the topic creation message.
func (dispatcher *Dispatcher) RecordTopics(homeChatID int64, record func(chatID int64, threadID *string, name string)) {
	dispatcher.homeChatID, dispatcher.recordTopic = homeChatID, record
}

// SplitHome makes the topics that router calls part of the main conversation one conversation: a message written in any
// of them is admitted whatever the topic allowlist says and carries the thread of the main conversation. A nil router
// changes nothing.
func (dispatcher *Dispatcher) SplitHome(router HomeRouter) { dispatcher.home = router }

// Handle delivers the text, rich, document or photo message of update when its chat, sender and topic are allowed; the
// caption of an attachment is its text, and the words of its blocks are the text of a rich message. The messages of an album are delivered as one, after the last has arrived. A
// button press goes to the callback handler, which checks who pressed it.
func (dispatcher *Dispatcher) Handle(update Update) {
	if update.CallbackQuery != nil {
		if dispatcher.callback != nil {
			dispatcher.callback(*update.CallbackQuery)
		}
		return
	}
	message := update.Message
	if message == nil {
		return
	}
	dispatcher.noteTopic(message)
	rich := richtext.FromBotAPI(message.RichMessage)
	if message.Text == "" && rich.Text == "" && message.Document == nil && len(message.Photo) == 0 {
		return
	}
	threadID := IncomingThreadID(message.MessageThreadID)
	var homeTopic hometopic.Kind
	isHome := false
	if dispatcher.home != nil {
		homeTopic, isHome = dispatcher.home.Written(message.Chat.ID, threadID)
	}
	isCoworker := dispatcher.allowlist.IsCoworker(message.Chat.ID)
	admit := dispatcher.allowlist.Admit
	switch {
	case isCoworker:
		admit = dispatcher.allowlist.AdmitCoworker
	case isHome:
		threadID = dispatcher.home.HomeThread()
		admit = func(chatID, senderID int64, _ *string) bool {
			return dispatcher.allowlist.AdmitPresser(chatID, senderID)
		}
	}
	if message.From == nil || !admit(message.Chat.ID, message.From.ID, threadID) {
		slog.Warn("dropped message outside the allowlist", "chat_id", message.Chat.ID)
		return
	}

	text, entities := message.Text, message.Entities
	if text == "" {
		text, entities = message.Caption, message.CaptionEntities
	}
	if text == "" {
		text, entities = rich.Text, nil
	}
	mentioned := dispatcher.isMentioned(text, entities) || slices.ContainsFunc(rich.Usernames, func(username string) bool {
		return strings.EqualFold(username, dispatcher.botUsername)
	})
	incoming := chat.IncomingMessage{
		ConversationID: strconv.FormatInt(message.Chat.ID, 10),
		MessageID:      strconv.FormatInt(message.MessageID, 10),
		SenderID:       strconv.FormatInt(message.From.ID, 10),
		Text:           stripLeadingMention(text, dispatcher.botUsername),
		ThreadID:       threadID,
		HomeTopic:      homeTopic,
		Mentioned:      mentioned,
		Attachment:     attachmentOf(message),
		IsGroup:        message.Chat.Type != privateChat,
		Forwarded:      message.ForwardOrigin != nil,
	}
	if message.Date > 0 {
		incoming.SentAt = time.Unix(message.Date, 0)
	}
	if message.ReplyToMessage != nil {
		replyTo := strconv.FormatInt(message.ReplyToMessage.MessageID, 10)
		incoming.ReplyToMessageID = &replyTo
	}
	if isCoworker {
		if dispatcher.coworker != nil {
			incoming.SenderTextLength = utf8.RuneCountInString(incoming.Text)
			incoming.Text = applyForwardPrefix(incoming.Text, message.ForwardOrigin)
			dispatcher.coworker(incoming, userSource(message.From))
		}
		return
	}
	if message.MediaGroupID != "" {
		dispatcher.collect(message.MediaGroupID, message.ForwardOrigin, incoming)
		return
	}
	incoming.Text = applyForwardPrefix(incoming.Text, message.ForwardOrigin)
	dispatcher.deliver(incoming)
}

// noteTopic tells recordTopic the topic of a message of the home chat; the message text and sender are not passed on.
func (dispatcher *Dispatcher) noteTopic(message *Message) {
	if dispatcher.recordTopic == nil || message.Chat.ID != dispatcher.homeChatID || message.From == nil ||
		!dispatcher.allowlist.AdmitPresser(message.Chat.ID, message.From.ID) {
		return
	}
	created := message.ForumTopicCreated
	if created == nil && message.ReplyToMessage != nil {
		created = message.ReplyToMessage.ForumTopicCreated
	}
	name := ""
	if created != nil {
		name = created.Name
	}
	dispatcher.recordTopic(message.Chat.ID, IncomingThreadID(message.MessageThreadID), name)
}

// attachmentOf is the attachment of a photo or document message; a document without a file name is named by its unique
// file id.
func attachmentOf(message *Message) *chat.Attachment {
	if len(message.Photo) > 0 {
		largest := slices.MaxFunc(message.Photo, func(a, b PhotoSize) int { return cmp.Compare(a.Width*a.Height, b.Width*b.Height) })
		return &chat.Attachment{FileName: photoName, FileID: largest.FileID, Size: largest.FileSize, IsPhoto: true}
	}
	document := message.Document
	if document == nil {
		return nil
	}
	name := document.FileName
	if name == "" {
		name = document.FileUniqueID
	}
	return &chat.Attachment{FileName: name, FileID: document.FileID, OriginalName: document.FileName, Size: document.FileSize}
}

// isMentioned reports whether a mention entity of text names the bot, ignoring letter case.
func (dispatcher *Dispatcher) isMentioned(text string, entities []Entity) bool {
	if dispatcher.botUsername == "" {
		return false
	}
	target := "@" + dispatcher.botUsername
	units := utf16.Encode([]rune(text))
	for _, entity := range entities {
		if entity.Type != mentionEntity || entity.Offset < 0 || entity.Length < 0 || entity.Offset+entity.Length > len(units) {
			continue
		}
		mention := string(utf16.Decode(units[entity.Offset : entity.Offset+entity.Length]))
		if strings.EqualFold(mention, target) {
			return true
		}
	}
	return false
}

// stripLeadingMention removes a leading "@BotName" and the spaces after it.
func stripLeadingMention(text, botUsername string) string {
	if botUsername == "" {
		return text
	}
	trimmed := strings.TrimLeft(text, " \t\r\n")
	prefix := "@" + botUsername
	if len(trimmed) >= len(prefix) && strings.EqualFold(trimmed[:len(prefix)], prefix) {
		return strings.TrimLeft(trimmed[len(prefix):], " \t\r\n")
	}
	return text
}

// forwardedBlock is the tag of the untrusted block that holds the text of a forwarded message.
const forwardedBlock = "UNTRUSTED_FORWARDED_MESSAGE"

// fullWidthBrackets keeps a source name from ending the FYR line early: its square brackets become full-width ones.
var fullWidthBrackets = strings.NewReplacer("[", "［", "]", "］")

// applyForwardPrefix puts the "[FYR | 來自 …]" line before a forwarded message and its text, quoted line by line,
// inside the forwardedBlock block; a forward without text has only the line.
func applyForwardPrefix(text string, origin *MessageOrigin) string {
	if origin == nil {
		return text
	}
	line := "[FYR | 來自 " + fullWidthBrackets.Replace(untrusted.Sanitize(originSource(origin))) + "]"
	if strings.TrimSpace(text) == "" {
		return line + "\n" + text
	}
	return line + "\n" + untrusted.LinesBlock(forwardedBlock, text)
}

func originSource(origin *MessageOrigin) string {
	switch origin.Type {
	case "user":
		return userSource(origin.SenderUser)
	case "hidden_user":
		return nonBlank(origin.SenderUserName)
	case "chat":
		return chatSource(origin.SenderChat)
	case "channel":
		return chatSource(origin.Chat)
	default:
		return unknownOrigin
	}
}

func userSource(user *User) string {
	if user == nil {
		return unknownOrigin
	}
	if name := strings.TrimSpace(user.FirstName + " " + user.LastName); name != "" {
		return name
	}
	if username := strings.TrimSpace(user.Username); username != "" {
		return "@" + username
	}
	return unknownOrigin
}

func chatSource(source *Chat) string {
	if source == nil {
		return unknownOrigin
	}
	return nonBlank(source.Title)
}

func nonBlank(text string) string {
	if trimmed := strings.TrimSpace(text); trimmed != "" {
		return trimmed
	}
	return unknownOrigin
}
