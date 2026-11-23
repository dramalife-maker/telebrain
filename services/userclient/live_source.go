package userclient

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"

	"telebrain/domain/userclient"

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

// FetchDocument implements userclient.Live: it reads message messageID of the dialog and downloads its document to
// path. A download that fails leaves no file.
func (opened *source) FetchDocument(ctx context.Context, dialogID, messageID int64, path string) error {
	peer := opened.peers.peer(dialogID)
	id := []tg.InputMessageClass{&tg.InputMessageID{ID: int(messageID)}}
	var (
		response tg.MessagesMessagesClass
		err      error
	)
	if channel, isChannel := peer.(*tg.InputPeerChannel); isChannel {
		response, err = opened.client.API().ChannelsGetMessages(ctx, &tg.ChannelsGetMessagesRequest{
			Channel: &tg.InputChannel{ChannelID: channel.ChannelID, AccessHash: channel.AccessHash}, ID: id,
		})
	} else {
		response, err = opened.client.API().MessagesGetMessages(ctx, id)
	}
	if err != nil {
		return fmt.Errorf("get message %d: %w", messageID, err)
	}
	document, err := documentOf(response, int(messageID))
	if err != nil {
		return err
	}
	if _, err := downloader.NewDownloader().Download(opened.client.API(), document.AsInputDocumentFileLocation("")).ToPath(ctx, path); err != nil {
		_ = os.Remove(path)
		return fmt.Errorf("download message %d: %w", messageID, err)
	}
	return nil
}

// documentOf is the document of message id in response.
func documentOf(response tg.MessagesMessagesClass, id int) (*tg.Document, error) {
	modified, isModified := response.AsModified()
	if !isModified {
		return nil, errors.New("the user client got no messages")
	}
	for _, class := range modified.GetMessages() {
		message, isMessage := class.(*tg.Message)
		if !isMessage || message.ID != id {
			continue
		}
		media, isDocument := message.Media.(*tg.MessageMediaDocument)
		if !isDocument {
			break
		}
		if document, found := media.Document.(*tg.Document); found {
			return document, nil
		}
		break
	}
	return nil, fmt.Errorf("message %d does not exist or has no document", id)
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
