package userclient

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"math"

	"telebrain/domain/userclient"

	"github.com/gotd/td/telegram"
	"github.com/gotd/td/tg"
	"github.com/gotd/td/tgerr"
)

var (
	_ userclient.Sender = (*source)(nil)
	_ userclient.Sender = Sender{}
)

// errNoSentID is a send that Telegram accepted without telling the id of the new message.
var errNoSentID = errors.New("the sent message came back without an id")

// Sender sends from the account of the live connection the receive task published.
type Sender struct {
	Hub *userclient.Hub
}

// SendText implements userclient.Sender; userclient.ErrNotConnected while the account is not connected.
func (sender Sender) SendText(ctx context.Context, chatID int64, topicID *int, replyTo int64, text string) (int64, error) {
	live, ok := sender.Hub.Live().(userclient.Sender)
	if !ok {
		return 0, userclient.ErrNotConnected
	}
	return live.SendText(ctx, chatID, topicID, replyTo, text)
}

// sendAPI is what sending needs of the user account.
type sendAPI interface {
	sendMessage(ctx context.Context, request *tg.MessagesSendMessageRequest) (tg.UpdatesClass, error)
}

// messageSender builds the send request and reads the outcome.
type messageSender struct {
	api   sendAPI
	peers *peerBook
}

// send sends text once; it never retries.
func (sender messageSender) send(ctx context.Context, chatID int64, topicID *int, replyTo int64, text string) (int64, error) {
	var random [8]byte
	if _, err := rand.Read(random[:]); err != nil {
		return 0, fmt.Errorf("draw a random id: %w", err)
	}
	request := &tg.MessagesSendMessageRequest{
		Peer: sender.peers.peer(chatID), Message: text, RandomID: int64(binary.LittleEndian.Uint64(random[:])),
	}
	switch {
	case replyTo != 0:
		reply := &tg.InputReplyToMessage{ReplyToMsgID: int(replyTo)}
		if topicID != nil {
			reply.SetTopMsgID(*topicID)
		}
		request.ReplyTo = reply
	case topicID != nil:
		request.ReplyTo = &tg.InputReplyToMessage{ReplyToMsgID: *topicID}
	}
	response, err := sender.api.sendMessage(ctx, request)
	if err != nil {
		return 0, sendFailure(err)
	}
	if id, found := sentMessageID(response, request.RandomID); found {
		return id, nil
	}
	return 0, errNoSentID
}

// sendFailure names the Telegram errors that call for waiting; any other error is returned as it is.
func sendFailure(err error) error {
	if wait, isWait := tgerr.AsFloodWait(err); isWait {
		return &userclient.FloodWaitError{Seconds: int(math.Ceil(wait.Seconds()))}
	}
	if tgerr.Is(err, "PEER_FLOOD") {
		return &userclient.PeerFloodError{}
	}
	return err
}

// sentMessageID is the id Telegram gave the message sent with randomID.
func sentMessageID(response tg.UpdatesClass, randomID int64) (int64, bool) {
	switch typed := response.(type) {
	case *tg.UpdateShortSentMessage:
		return int64(typed.ID), true
	case *tg.Updates:
		return idAmong(typed.Updates, randomID)
	case *tg.UpdatesCombined:
		return idAmong(typed.Updates, randomID)
	default:
		return 0, false
	}
}

// idAmong prefers the id mapped to randomID, else the id of the outgoing message the updates carry.
func idAmong(updates []tg.UpdateClass, randomID int64) (int64, bool) {
	var outgoing int64
	for _, class := range updates {
		switch update := class.(type) {
		case *tg.UpdateMessageID:
			if update.RandomID == randomID {
				return int64(update.ID), true
			}
		case *tg.UpdateNewMessage:
			outgoing = outgoingID(update.Message, outgoing)
		case *tg.UpdateNewChannelMessage:
			outgoing = outgoingID(update.Message, outgoing)
		}
	}
	return outgoing, outgoing != 0
}

func outgoingID(class tg.MessageClass, current int64) int64 {
	if message, isMessage := class.(*tg.Message); isMessage && message.Out {
		return int64(message.ID)
	}
	return current
}

// gotdSender is the sendAPI over a gotd client.
type gotdSender struct{ client *telegram.Client }

func (api gotdSender) sendMessage(ctx context.Context, request *tg.MessagesSendMessageRequest) (tg.UpdatesClass, error) {
	return api.client.API().MessagesSendMessage(ctx, request)
}

// SendText implements userclient.Sender.
func (opened *source) SendText(ctx context.Context, chatID int64, topicID *int, replyTo int64, text string) (int64, error) {
	return messageSender{api: gotdSender{client: opened.client}, peers: &opened.peers}.send(ctx, chatID, topicID, replyTo, text)
}
