package userclient

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"telebrain/domain/userclient"

	"github.com/gotd/td/telegram"
	"github.com/gotd/td/telegram/downloader"
	"github.com/gotd/td/tg"
)

var _ userclient.Live = (*source)(nil)

// peerBook remembers the peers the connection has seen, by Bot API dialog id: a channel or a user can only be addressed
// with the access hash that came with it.
type peerBook struct {
	mutex sync.Mutex
	peers map[int64]tg.InputPeerClass
}

// remember adds the users, groups and channels of entities.
func (book *peerBook) remember(entities tg.Entities) {
	book.mutex.Lock()
	defer book.mutex.Unlock()
	if book.peers == nil {
		book.peers = map[int64]tg.InputPeerClass{}
	}
	for id, user := range entities.Users {
		book.peers[id] = &tg.InputPeerUser{UserID: id, AccessHash: user.AccessHash}
	}
	for id, channel := range entities.Channels {
		book.peers[-(channelIDOffset + id)] = &tg.InputPeerChannel{ChannelID: id, AccessHash: channel.AccessHash}
	}
	for id := range entities.Chats {
		book.peers[-id] = &tg.InputPeerChat{ChatID: id}
	}
}

// inputUser is the user as it can be asked for, when its access hash has been seen.
func (book *peerBook) inputUser(id int64) (*tg.InputUser, bool) {
	book.mutex.Lock()
	defer book.mutex.Unlock()
	user, isUser := book.peers[id].(*tg.InputPeerUser)
	if !isUser {
		return nil, false
	}
	return &tg.InputUser{UserID: user.UserID, AccessHash: user.AccessHash}, true
}

// peer is the peer of a dialog; one never seen is addressed without an access hash.
func (book *peerBook) peer(dialogID int64) tg.InputPeerClass {
	book.mutex.Lock()
	known, found := book.peers[dialogID]
	book.mutex.Unlock()
	switch {
	case found:
		return known
	case dialogID <= -channelIDOffset:
		return &tg.InputPeerChannel{ChannelID: -dialogID - channelIDOffset}
	case dialogID < 0:
		return &tg.InputPeerChat{ChatID: -dialogID}
	default:
		return &tg.InputPeerUser{UserID: dialogID}
	}
}

const (
	// matchTolerance is how far apart the bot API and the user account may date the same message.
	matchTolerance = 2 * time.Second
	// historyLimit is how many messages of a dialog are read to find a document that cannot be fetched by id.
	historyLimit = 30
)

// messageAPI is what the document fetch needs of the user account.
type messageAPI interface {
	// channelMessage reads message id of a channel or supergroup.
	channelMessage(ctx context.Context, channel *tg.InputChannel, id int) (tg.MessagesMessagesClass, error)
	// history reads the messages of a peer sent before offsetDate, newest first.
	history(ctx context.Context, peer tg.InputPeerClass, offsetDate, limit int) (tg.MessagesMessagesClass, error)
	// download writes the document to path.
	download(ctx context.Context, document *tg.Document, path string) error
}

// documentFetcher finds the document a DocumentRef describes and downloads it, only when it can show the message to be
// the one of that dialog.
type documentFetcher struct {
	api   messageAPI
	peers *peerBook
	// selfID is the user id of the account itself, 0 while unknown.
	selfID func() int64
}

// fetch downloads the document of ref to path. A channel or supergroup is read by the message id, which all accounts
// share. A private chat and a basic group number their messages per account, so the document is looked for among the
// latest messages of the dialog, by sender, time, file name and size; no match is an error.
func (fetcher documentFetcher) fetch(ctx context.Context, ref userclient.DocumentRef, path string) error {
	document, err := fetcher.find(ctx, ref)
	if err != nil {
		return err
	}
	if err := fetcher.api.download(ctx, document, path); err != nil {
		_ = os.Remove(path)
		return fmt.Errorf("download the document: %w", err)
	}
	return nil
}

func (fetcher documentFetcher) find(ctx context.Context, ref userclient.DocumentRef) (*tg.Document, error) {
	peer := fetcher.peers.peer(ref.DialogID)
	if channel, isChannel := peer.(*tg.InputPeerChannel); isChannel {
		response, err := fetcher.api.channelMessage(ctx, &tg.InputChannel{ChannelID: channel.ChannelID, AccessHash: channel.AccessHash}, int(ref.MessageID))
		if err != nil {
			return nil, fmt.Errorf("get message %d: %w", ref.MessageID, err)
		}
		for _, message := range messagesIn(response) {
			if message.ID != int(ref.MessageID) || !inDialog(message.PeerID, ref.DialogID) {
				continue
			}
			if document, found := documentIn(message); found {
				return document, nil
			}
		}
		return nil, fmt.Errorf("message %d is not a document of dialog %d", ref.MessageID, ref.DialogID)
	}
	if ref.SentAt.IsZero() || ref.FileName == "" || ref.Size <= 0 {
		return nil, errors.New("the message cannot be recognized without its time, file name and size")
	}
	offset := int(ref.SentAt.Add(matchTolerance + time.Second).Unix())
	response, err := fetcher.api.history(ctx, peer, offset, historyLimit)
	if err != nil {
		return nil, fmt.Errorf("read the messages of dialog %d: %w", ref.DialogID, err)
	}
	var (
		best     *tg.Document
		bestDiff time.Duration
	)
	for _, message := range messagesIn(response) {
		if !inDialog(message.PeerID, ref.DialogID) {
			continue
		}
		document, found := documentIn(message)
		if !found || !fetcher.sentBy(message, ref.SenderID) || fileNameOf(document) != ref.FileName || document.Size != ref.Size {
			continue
		}
		diff := time.Unix(int64(message.Date), 0).Sub(ref.SentAt).Abs()
		if diff > matchTolerance {
			continue
		}
		if best == nil || diff < bestDiff {
			best, bestDiff = document, diff
		}
	}
	if best == nil {
		return nil, fmt.Errorf("no message of dialog %d matches the document", ref.DialogID)
	}
	return best, nil
}

// sentBy reports whether message was sent by user senderID: by its from id, else by the account itself for an outgoing
// message, else by the other side of a private chat.
func (fetcher documentFetcher) sentBy(message *tg.Message, senderID int64) bool {
	if message.FromID != nil {
		user, isUser := message.FromID.(*tg.PeerUser)
		return isUser && user.UserID == senderID
	}
	if message.Out {
		return fetcher.selfID() != 0 && fetcher.selfID() == senderID
	}
	user, isUser := message.PeerID.(*tg.PeerUser)
	return isUser && user.UserID == senderID
}

// inDialog reports whether peer is the conversation of the Bot API dialog id.
func inDialog(peer tg.PeerClass, dialogID int64) bool {
	switch typed := peer.(type) {
	case *tg.PeerUser:
		return typed.UserID == dialogID
	case *tg.PeerChat:
		return -typed.ChatID == dialogID
	case *tg.PeerChannel:
		return -(channelIDOffset + typed.ChannelID) == dialogID
	default:
		return false
	}
}

// messagesIn lists the messages of a response; a response without messages has none.
func messagesIn(response tg.MessagesMessagesClass) []*tg.Message {
	modified, isModified := response.AsModified()
	if !isModified {
		return nil
	}
	var messages []*tg.Message
	for _, class := range modified.GetMessages() {
		if message, isMessage := class.(*tg.Message); isMessage {
			messages = append(messages, message)
		}
	}
	return messages
}

// documentIn is the document a message carries.
func documentIn(message *tg.Message) (*tg.Document, bool) {
	media, isDocument := message.Media.(*tg.MessageMediaDocument)
	if !isDocument {
		return nil, false
	}
	document, found := media.Document.(*tg.Document)
	return document, found
}

// fileNameOf is the file name a document declares, empty when it declares none.
func fileNameOf(document *tg.Document) string {
	for _, attribute := range document.Attributes {
		if name, isName := attribute.(*tg.DocumentAttributeFilename); isName {
			return name.FileName
		}
	}
	return ""
}

// FetchDocument implements userclient.Live.
func (opened *source) FetchDocument(ctx context.Context, ref userclient.DocumentRef, path string) error {
	return documentFetcher{api: gotdMessages{client: opened.client}, peers: &opened.peers, selfID: opened.selfID}.fetch(ctx, ref, path)
}

// selfID is the user id of the account, 0 before it is known.
func (opened *source) selfID() int64 {
	if operator := opened.operator.Load(); operator != nil {
		return operator.UserID
	}
	return 0
}

// gotdMessages is the messageAPI over a gotd client.
type gotdMessages struct{ client *telegram.Client }

func (api gotdMessages) channelMessage(ctx context.Context, channel *tg.InputChannel, id int) (tg.MessagesMessagesClass, error) {
	return api.client.API().ChannelsGetMessages(ctx, &tg.ChannelsGetMessagesRequest{Channel: channel, ID: []tg.InputMessageClass{&tg.InputMessageID{ID: id}}})
}

func (api gotdMessages) history(ctx context.Context, peer tg.InputPeerClass, offsetDate, limit int) (tg.MessagesMessagesClass, error) {
	return api.client.API().MessagesGetHistory(ctx, &tg.MessagesGetHistoryRequest{Peer: peer, OffsetDate: offsetDate, Limit: limit})
}

func (api gotdMessages) download(ctx context.Context, document *tg.Document, path string) error {
	_, err := downloader.NewDownloader().Download(api.client.API(), document.AsInputDocumentFileLocation("")).ToPath(ctx, path)
	return err
}

// TopicTitle implements userclient.Live with messages.getForumTopicsById for the one topic.
func (opened *source) TopicTitle(ctx context.Context, dialogID int64, topicID int) (string, bool, error) {
	response, err := opened.client.API().MessagesGetForumTopicsByID(ctx, &tg.MessagesGetForumTopicsByIDRequest{
		Peer: opened.peers.peer(dialogID), Topics: []int{topicID},
	})
	if err != nil {
		return "", false, err
	}
	title, found := forumTopicTitle(response.Topics, topicID)
	return title, found, nil
}

// forumTopicTitle is the title of topic id among topics: only a topic with that id, a title of its own and a title that
// is not blank counts.
func forumTopicTitle(topics []tg.ForumTopicClass, id int) (string, bool) {
	for _, class := range topics {
		topic, isTopic := class.(*tg.ForumTopic)
		if !isTopic || topic.ID != id || topic.TitleMissing {
			continue
		}
		if title := strings.TrimSpace(topic.Title); title != "" {
			return title, true
		}
	}
	return "", false
}
