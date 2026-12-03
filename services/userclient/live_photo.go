package userclient

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"

	"telebrain/domain/userclient"

	"github.com/gotd/td/telegram/downloader"
	"github.com/gotd/td/tg"
)

var _ userclient.PhotoLive = (*source)(nil)

// photoAPI is what the photo fetch needs of the user account.
type photoAPI interface {
	channelMessage(ctx context.Context, channel *tg.InputChannel, id int) (tg.MessagesMessagesClass, error)
	// message reads message id of a private chat or a basic group; those ids are unique within the account.
	message(ctx context.Context, id int) (tg.MessagesMessagesClass, error)
	downloadFile(ctx context.Context, location tg.InputFileLocationClass, path string) error
}

// photoFetcher downloads the photo of a message the user account has observed.
type photoFetcher struct {
	api   photoAPI
	peers *peerBook
}

// fetch writes the largest size of the photo of message messageID of the dialog to path. messageID is the id the user
// account gave the message. A size over limit bytes is not downloaded; a failed download leaves no file.
func (fetcher photoFetcher) fetch(ctx context.Context, dialogID, messageID, limit int64, path string) error {
	photo, err := fetcher.find(ctx, dialogID, int(messageID))
	if err != nil {
		return err
	}
	kind, size, found := largestSize(photo.Sizes)
	if !found {
		return fmt.Errorf("the photo of message %d has no downloadable size", messageID)
	}
	if size > limit {
		return fmt.Errorf("the photo of message %d has %d bytes, over the limit of %d", messageID, size, limit)
	}
	location := &tg.InputPhotoFileLocation{ID: photo.ID, AccessHash: photo.AccessHash, FileReference: photo.FileReference, ThumbSize: kind}
	if err := fetcher.api.downloadFile(ctx, location, path); err != nil {
		_ = os.Remove(path)
		return fmt.Errorf("download the photo: %w", err)
	}
	return nil
}

func (fetcher photoFetcher) find(ctx context.Context, dialogID int64, messageID int) (*tg.Photo, error) {
	var response tg.MessagesMessagesClass
	var err error
	if channel, isChannel := fetcher.peers.peer(dialogID).(*tg.InputPeerChannel); isChannel {
		response, err = fetcher.api.channelMessage(ctx, &tg.InputChannel{ChannelID: channel.ChannelID, AccessHash: channel.AccessHash}, messageID)
	} else {
		response, err = fetcher.api.message(ctx, messageID)
	}
	if err != nil {
		return nil, fmt.Errorf("get message %d: %w", messageID, err)
	}
	for _, message := range messagesIn(response) {
		if message.ID != messageID || !inDialog(message.PeerID, dialogID) {
			continue
		}
		if media, isPhoto := message.Media.(*tg.MessageMediaPhoto); isPhoto {
			if photo, found := media.Photo.(*tg.Photo); found {
				return photo, nil
			}
		}
	}
	return nil, errors.New("the message is not a photo of the dialog")
}

// largestSize is the type and byte count of the size with the most pixels among those that can be downloaded.
func largestSize(sizes []tg.PhotoSizeClass) (kind string, bytes int64, found bool) {
	area := 0
	for _, class := range sizes {
		switch size := class.(type) {
		case *tg.PhotoSize:
			if size.W*size.H > area {
				area, kind, bytes, found = size.W*size.H, size.Type, int64(size.Size), true
			}
		case *tg.PhotoSizeProgressive:
			if size.W*size.H > area && len(size.Sizes) > 0 {
				area, kind, bytes, found = size.W*size.H, size.Type, int64(slices.Max(size.Sizes)), true
			}
		}
	}
	return kind, bytes, found
}

// FetchPhoto implements userclient.PhotoLive.
func (opened *source) FetchPhoto(ctx context.Context, dialogID, messageID, limit int64, path string) error {
	return photoFetcher{api: gotdMessages{client: opened.client}, peers: &opened.peers}.fetch(ctx, dialogID, messageID, limit, path)
}

func (api gotdMessages) message(ctx context.Context, id int) (tg.MessagesMessagesClass, error) {
	return api.client.API().MessagesGetMessages(ctx, []tg.InputMessageClass{&tg.InputMessageID{ID: id}})
}

func (api gotdMessages) downloadFile(ctx context.Context, location tg.InputFileLocationClass, path string) error {
	_, err := downloader.NewDownloader().Download(api.client.API(), location).ToPath(ctx, path)
	return err
}
