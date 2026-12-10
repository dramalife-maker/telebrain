package userclient

import (
	"context"
	"errors"
	"strings"
	"time"

	"telebrain/domain/attachment"
	"telebrain/domain/userclient"
)

// DefaultTopicLookupTimeout is how long one topic lookup may take.
const DefaultTopicLookupTimeout = 5 * time.Second

var (
	errNoLive      = userclient.ErrNotConnected
	errNoBotUserID = errors.New("the bot account is not known yet")
	errNoPhotos    = errors.New("the connected user client downloads no photos")
)

// DocumentFallback fetches the documents the bot API refused through the live connection of the user account.
type DocumentFallback struct {
	Hub *userclient.Hub
}

// For is the attachment.Fallback of a bot account; botUserID gives the account id, 0 while it is unknown.
func (fallback DocumentFallback) For(botUserID func() int64) attachment.Fallback {
	return botFallback{hub: fallback.Hub, botUserID: botUserID}
}

type botFallback struct {
	hub       *userclient.Hub
	botUserID func() int64
}

// FetchMessage implements attachment.Fallback. A group message is read from the chat itself; the user account sees a
// private chat of the bot as its dialog with the bot account, not as the chat id of the other person.
func (fallback botFallback) FetchMessage(ctx context.Context, source attachment.Source, path string) error {
	live := fallback.hub.Live()
	if live == nil {
		return errNoLive
	}
	dialogID := source.ChatID
	if !source.IsGroup {
		dialogID = fallback.botUserID()
		if dialogID == 0 {
			return errNoBotUserID
		}
	}
	return live.FetchDocument(ctx, userclient.DocumentRef{
		DialogID: dialogID, MessageID: source.MessageID, SenderID: source.SenderID, SentAt: source.SentAt, FileName: source.FileName, Size: source.Size,
	}, path)
}

// PhotoDownloads downloads message photos through the live connection of the user account.
type PhotoDownloads struct {
	Hub *userclient.Hub
}

// DownloadPhoto writes the photo of a message of a chat to path; it fails while the user account is not connected.
func (downloads PhotoDownloads) DownloadPhoto(ctx context.Context, chatID, messageID, limit int64, path string) error {
	live := downloads.Hub.Live()
	if live == nil {
		return errNoLive
	}
	photos, ok := live.(userclient.PhotoLive)
	if !ok {
		return errNoPhotos
	}
	return photos.FetchPhoto(ctx, chatID, messageID, limit, path)
}

// TopicTitles looks up forum topic titles through the live connection of the user account and remembers the ones it
// finds in the hub.
type TopicTitles struct {
	Hub *userclient.Hub
	// Timeout bounds one lookup; zero is DefaultTopicLookupTimeout.
	Timeout time.Duration
}

// TopicTitle is the title of topic topicID of chat chatID: the remembered one, or the one the user account reports. A
// topic the account cannot name, a missing connection and a failed lookup are all found == false.
func (titles TopicTitles) TopicTitle(ctx context.Context, chatID int64, topicID int) (string, bool) {
	if topicID <= 0 {
		return "", false
	}
	if title, found := titles.Hub.TopicTitle(chatID, topicID); found {
		return title, true
	}
	live := titles.Hub.Live()
	if live == nil {
		return "", false
	}
	timeout := titles.Timeout
	if timeout <= 0 {
		timeout = DefaultTopicLookupTimeout
	}
	lookupCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	title, found, err := live.TopicTitle(lookupCtx, chatID, topicID)
	title = strings.TrimSpace(title)
	if err != nil || !found || title == "" {
		return "", false
	}
	titles.Hub.SetTopicTitle(chatID, topicID, title)
	return title, true
}
