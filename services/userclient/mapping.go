package userclient

import (
	"slices"
	"strings"
	"time"
	"unicode"

	"telebrain/domain/userclient"
	"telebrain/services/richtext"

	"github.com/gotd/td/tg"
)

// dateLayout is RFC 3339 with a numeric offset, "+00:00" for UTC.
const dateLayout = "2006-01-02T15:04:05-07:00"

// channelIDOffset turns a channel id into its Bot API dialog id: -100 followed by the id.
const channelIDOffset = 1_000_000_000_000

// peer is who or where a message belongs to.
type peer struct {
	// id is the Bot API dialog id: the user id, minus the chat id, or minus 100 followed by the channel id.
	id      int64
	isGroup bool
	name    string
}

func (entities entityNames) peerOf(class tg.PeerClass) (peer, bool) {
	switch typed := class.(type) {
	case *tg.PeerUser:
		return peer{id: typed.UserID, name: entities.userName(typed.UserID)}, true
	case *tg.PeerChat:
		return peer{id: -typed.ChatID, isGroup: true, name: entities.chatTitle(typed.ChatID)}, true
	case *tg.PeerChannel:
		return peer{id: -(channelIDOffset + typed.ChannelID), isGroup: true, name: entities.channelTitle(typed.ChannelID)}, true
	default:
		return peer{}, false
	}
}

// entityNames resolves the names a message update carries along.
type entityNames tg.Entities

func (entities entityNames) userName(id int64) string {
	user, found := entities.Users[id]
	if !found {
		return ""
	}
	if name := strings.TrimSpace(user.FirstName + " " + user.LastName); name != "" {
		return name
	}
	return user.Username
}

func (entities entityNames) chatTitle(id int64) string {
	if chat, found := entities.Chats[id]; found {
		return chat.Title
	}
	return ""
}

func (entities entityNames) channelTitle(id int64) string {
	if channel, found := entities.Channels[id]; found {
		return channel.Title
	}
	return ""
}

func optional(text string) *string {
	if text == "" {
		return nil
	}
	return &text
}

// observe turns a message update into the message the inbox sees. A message without a usable peer is not observed.
func observe(message *tg.Message, entities tg.Entities, operator userclient.Operator) (userclient.Observed, bool) {
	names := entityNames(entities)
	where, found := names.peerOf(message.PeerID)
	if !found {
		return userclient.Observed{}, false
	}
	sender, hasSender := message.GetFromID()
	if !hasSender && !message.Out {
		sender, hasSender = message.PeerID, true
	}
	var senderID int64
	var senderName string
	if hasSender {
		if who, isPeer := names.peerOf(sender); isPeer {
			senderID, senderName = who.id, who.name
		}
	}
	outgoing := message.Out || (senderID != 0 && senderID == operator.UserID)

	observed := userclient.Observed{
		MessageID: int64(message.ID), ChatID: where.id, IsGroup: where.isGroup, Outgoing: outgoing,
		Date: time.Unix(int64(message.Date), 0).UTC().Format(dateLayout), ChatTitle: optional(where.name),
	}
	if outgoing {
		observed.From = operator.Username
		if observed.From == nil {
			observed.From = optional(senderName)
		}
	} else {
		observed.From = optional(senderName)
		if senderID > 0 {
			observed.FromID = senderID
		}
	}
	said, rich, isRich := textOf(message)
	if text := strings.TrimSpace(said); text != "" {
		observed.Text = &text
	}
	observed.Rich = isRich
	observed.HasAt, observed.EntityKinds = strings.Contains(said, "@") || strings.Contains(rich.Text, "@"), entityKindsOf(message)
	observed.MediaKind, observed.MediaFileName = mediaOf(message.Media)
	observed.MediaTTLSeconds = mediaTTLOf(message.Media)
	if header, hasHeader := message.GetReplyTo(); hasHeader {
		observed.ReplyTo, observed.ThreadID = repliesOf(header)
	}
	if !outgoing {
		// Telegram flags a mention and a reply to the user alike
		observed.Mentioned = message.Mentioned
		named := namesOperator(message, operator)
		observed.RepliesToOperator = !named && message.Mentioned && repliesToMessage(message)
		observed.MentionsOperator = named || (message.Mentioned && !observed.RepliesToOperator)
	}
	return observed, true
}

// textOf is what a message says: its text, or the text of its blocks when it is a rich message without one. isRich
// reports a rich message, whose content is rich.
func textOf(message *tg.Message) (said string, rich richtext.Content, isRich bool) {
	blocks, isRich := message.GetRichMessage()
	if isRich {
		rich = richtext.FromMTProto(blocks)
	}
	if strings.TrimSpace(message.Message) != "" {
		return message.Message, rich, isRich
	}
	return rich.Text, rich, isRich
}

// entityKindsOf names the kinds of the entities of a message ("mention", "mention_name", "url"), each once, in order of
// appearance.
func entityKindsOf(message *tg.Message) []string {
	var kinds []string
	for _, entity := range message.Entities {
		kind := entityKind(entity)
		if !slices.Contains(kinds, kind) {
			kinds = append(kinds, kind)
		}
	}
	return kinds
}

// entityKind is the type name of an entity without its "messageEntity" prefix, in snake case.
func entityKind(entity tg.MessageEntityClass) string {
	var snake strings.Builder
	for index, character := range strings.TrimPrefix(entity.TypeName(), "messageEntity") {
		if unicode.IsUpper(character) {
			if index > 0 {
				snake.WriteByte('_')
			}
			character = unicode.ToLower(character)
		}
		snake.WriteRune(character)
	}
	return snake.String()
}

// namesOperator reports whether the message, in its text or its rich blocks, holds the @username of the operator or a
// mention of their account.
func namesOperator(message *tg.Message, operator userclient.Operator) bool {
	_, rich, _ := textOf(message)
	if rich.MentionsID(operator.UserID) {
		return true
	}
	if operator.Username != nil && *operator.Username != "" {
		name := strings.ToLower("@" + *operator.Username)
		if strings.Contains(strings.ToLower(message.Message), name) || strings.Contains(strings.ToLower(rich.Text), name) {
			return true
		}
	}
	return slices.ContainsFunc(message.Entities, func(entity tg.MessageEntityClass) bool {
		named, isName := entity.(*tg.MessageEntityMentionName)
		return isName && named.UserID == operator.UserID
	})
}

// repliesToMessage reports whether the message answers a message; the header of a plain message of a forum topic only
// names the topic.
func repliesToMessage(message *tg.Message) bool {
	class, hasReply := message.GetReplyTo()
	header, isHeader := class.(*tg.MessageReplyHeader)
	if !hasReply || !isHeader {
		return false
	}
	_, hasTarget := header.GetReplyToMsgID()
	_, hasTop := header.GetReplyToTopID()
	return hasTarget && (!header.ForumTopic || hasTop)
}

// repliesOf reads the reply target and the forum topic from a reply header: a topic message names its topic by the top
// message of the thread, or by the replied message of a first-level reply.
func repliesOf(class tg.MessageReplyHeaderClass) (replyTo *int64, thread *int32) {
	header, isHeader := class.(*tg.MessageReplyHeader)
	if !isHeader {
		return nil, nil
	}
	target, hasTarget := header.GetReplyToMsgID()
	top, hasTop := header.GetReplyToTopID()
	if hasTarget {
		id := int64(target)
		replyTo = &id
	}
	if header.ForumTopic || hasTop {
		topic := int32(top)
		if !hasTop {
			topic = int32(target)
		}
		if hasTop || hasTarget {
			thread = &topic
		}
	}
	return replyTo, thread
}

// mediaTTLOf is how long the media of a self-destructing message stays, 0 for any other media.
func mediaTTLOf(media tg.MessageMediaClass) int {
	switch typed := media.(type) {
	case *tg.MessageMediaPhoto:
		return typed.TTLSeconds
	case *tg.MessageMediaDocument:
		return typed.TTLSeconds
	default:
		return 0
	}
}

// mediaOf names the kind of media of a message and the file name of a document.
func mediaOf(media tg.MessageMediaClass) (kind, fileName *string) {
	named := func(text string) *string { return &text }
	switch typed := media.(type) {
	case nil, *tg.MessageMediaEmpty:
		return nil, nil
	case *tg.MessageMediaPhoto:
		return named("photo"), nil
	case *tg.MessageMediaDocument:
		document, isDocument := typed.Document.(*tg.Document)
		if !isDocument {
			return named("document"), nil
		}
		for _, attribute := range document.Attributes {
			if _, isSticker := attribute.(*tg.DocumentAttributeSticker); isSticker {
				return named("sticker"), nil
			}
		}
		for _, attribute := range document.Attributes {
			if filename, hasName := attribute.(*tg.DocumentAttributeFilename); hasName {
				return named("document"), optional(filename.FileName)
			}
		}
		return named("document"), nil
	case *tg.MessageMediaContact:
		return named("contact"), nil
	case *tg.MessageMediaPoll:
		return named("poll"), nil
	case *tg.MessageMediaGeo, *tg.MessageMediaGeoLive:
		return named("geo"), nil
	case *tg.MessageMediaDice:
		return named("dice"), nil
	case *tg.MessageMediaVenue:
		return named("venue"), nil
	case *tg.MessageMediaWebPage:
		return named("webpage"), nil
	default:
		return named("other"), nil
	}
}
