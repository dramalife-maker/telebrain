package userclient

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"telebrain/domain/userclient"

	"github.com/gotd/td/tg"
)

// fakePhotos is the photo part of the messages API: it answers every lookup with response and records the downloads.
type fakePhotos struct {
	response  tg.MessagesMessagesClass
	byChannel int
	byID      int
	locations []tg.InputFileLocationClass
	// downloadErr makes downloadFile write a partial file and fail.
	downloadErr error
}

func (api *fakePhotos) channelMessage(context.Context, *tg.InputChannel, int) (tg.MessagesMessagesClass, error) {
	api.byChannel++
	return api.response, nil
}

func (api *fakePhotos) message(context.Context, int) (tg.MessagesMessagesClass, error) {
	api.byID++
	return api.response, nil
}

func (api *fakePhotos) downloadFile(_ context.Context, location tg.InputFileLocationClass, path string) error {
	api.locations = append(api.locations, location)
	if err := os.WriteFile(path, []byte("jpeg"), 0o600); err != nil {
		return err
	}
	return api.downloadErr
}

// photoMessage is message id of peer carrying a photo with the sizes.
func photoMessage(id int, peer tg.PeerClass, sizes ...tg.PhotoSizeClass) *tg.Message {
	return &tg.Message{ID: id, PeerID: peer, Media: &tg.MessageMediaPhoto{Photo: &tg.Photo{ID: 5, AccessHash: 6, Sizes: sizes}}}
}

var threeSizes = []tg.PhotoSizeClass{
	&tg.PhotoSize{Type: "m", W: 320, H: 240, Size: 1000},
	&tg.PhotoSizeProgressive{Type: "y", W: 1280, H: 960, Sizes: []int{100, 9000, 5000}},
	&tg.PhotoSize{Type: "x", W: 800, H: 600, Size: 4000},
}

const tenMegabytes = int64(10 << 20)

// Feature: 經使用者帳號下載照片
//
//	Scenario: 依對話種類用訊息 id 取回訊息，下載最大尺寸（inbox-advice-images: Photos of an advice batch are downloaded within bounds）
//	  Given 超級群組與私訊各有一則三種尺寸的照片訊息
//	  When 下載
//	  Then 超級群組走 channels.getMessages、私訊走 messages.getMessages；下載位置是最大尺寸 y
func Test_FetchPhoto_LargestSizeByMessageID_Table(t *testing.T) {
	tests := []struct {
		name              string
		dialogID          int64
		peer              tg.PeerClass
		byChannel, byBare int
	}{
		{name: "supergroup", dialogID: superGroup, peer: &tg.PeerChannel{ChannelID: 5}, byChannel: 1},
		{name: "private chat", dialogID: botDialog, peer: &tg.PeerUser{UserID: botDialog}, byBare: 1},
		{name: "basic group", dialogID: basicGroup, peer: &tg.PeerChat{ChatID: 3}, byBare: 1},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			api := &fakePhotos{response: messagesOf(photoMessage(9, testCase.peer, threeSizes...))}
			path := filepath.Join(t.TempDir(), "9.jpg")

			err := photoFetcher{api: api, peers: &peerBook{}}.fetch(t.Context(), testCase.dialogID, 9, tenMegabytes, path)

			if err != nil || api.byChannel != testCase.byChannel || api.byID != testCase.byBare || len(api.locations) != 1 {
				t.Fatalf("err %v, channel %d, by id %d, downloads %d", err, api.byChannel, api.byID, len(api.locations))
			}
			location, ok := api.locations[0].(*tg.InputPhotoFileLocation)
			if !ok || location.ID != 5 || location.AccessHash != 6 || location.ThumbSize != "y" {
				t.Fatalf("location = %+v", api.locations[0])
			}
		})
	}
}

// Feature: 經使用者帳號下載照片
//
//	Scenario: 超過上限、別的對話、沒有照片或下載失敗都不留檔（inbox-advice-images: Photos of an advice batch are downloaded within bounds）
//	  Given 超過 10 MB 的照片、別的私訊的訊息、沒有照片的訊息、下載到一半失敗
//	  When 下載
//	  Then 都回錯誤、沒有檔案；前三者沒有發起下載
func Test_FetchPhoto_Refusals_Table(t *testing.T) {
	huge := &tg.PhotoSize{Type: "w", W: 4000, H: 3000, Size: int(tenMegabytes) + 1}
	own := &tg.PeerUser{UserID: botDialog}
	tests := []struct {
		name      string
		message   *tg.Message
		failure   error
		downloads int
	}{
		{name: "over the limit", message: photoMessage(9, own, huge)},
		{name: "another dialog", message: photoMessage(9, &tg.PeerUser{UserID: 7}, threeSizes...)},
		{name: "no photo", message: &tg.Message{ID: 9, PeerID: own}},
		{name: "failed download", message: photoMessage(9, own, threeSizes...), failure: errors.New("boom"), downloads: 1},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			api := &fakePhotos{response: messagesOf(testCase.message), downloadErr: testCase.failure}
			path := filepath.Join(t.TempDir(), "9.jpg")

			err := photoFetcher{api: api, peers: &peerBook{}}.fetch(t.Context(), botDialog, 9, tenMegabytes, path)

			_, statErr := os.Stat(path)
			if err == nil || !os.IsNotExist(statErr) || len(api.locations) != testCase.downloads {
				t.Fatalf("err %v, stat %v, downloads %d", err, statErr, len(api.locations))
			}
		})
	}
}

// Feature: 經使用者帳號下載照片
//
//	Scenario: 拿不到照片時，錯誤訊息說出是哪一種情形（inbox-advice-images: Photos of an advice batch are downloaded within bounds）
//	  Given 訊息已刪除、回應裡沒有這則、是服務訊息、屬於別的對話、已改成檔案、限時照片已失效（兩種空照片），與沒有限時的空照片
//	  When 下載
//	  Then 錯誤各自說明原因，沒有發起下載
func Test_FetchPhoto_SaysWhyThereIsNoPhoto_Table(t *testing.T) {
	own := &tg.PeerUser{UserID: botDialog}
	media := func(media tg.MessageMediaClass) tg.MessageClass { return &tg.Message{ID: 9, PeerID: own, Media: media} }
	expiring := func(photo tg.PhotoClass, ttl int) tg.MessageClass {
		carried := &tg.MessageMediaPhoto{TTLSeconds: ttl}
		if photo != nil {
			carried.SetPhoto(photo)
		}
		carried.TTLSeconds = ttl
		return media(carried)
	}
	tests := []struct {
		name    string
		message tg.MessageClass
		want    string
	}{
		{"deleted", &tg.MessageEmpty{ID: 9}, "message 9 no longer exists"},
		{"not returned", &tg.MessageEmpty{ID: 8}, "message 9 was not returned (*tg.MessagesMessages)"},
		{"service message", &tg.MessageService{ID: 9, PeerID: own}, "message 9 is a service message"},
		{"another dialog", photoMessage(9, &tg.PeerUser{UserID: 7}, threeSizes...), "message 9 belongs to another dialog (PeerUser{UserID:7})"},
		{"replaced by a file", media(&tg.MessageMediaDocument{}), "message 9 carries no photo (*tg.MessageMediaDocument)"},
		{"self-destructed, no photo", expiring(nil, 10), "message 9: the photo is self-destructing (ttl 10s)"},
		{"self-destructed, empty photo", expiring(&tg.PhotoEmpty{ID: 5}, 10), "message 9: the photo is self-destructing (ttl 10s)"},
		{"self-destructing, still there", expiring(&tg.Photo{ID: 5, Sizes: threeSizes}, 10), "message 9: the photo is self-destructing (ttl 10s)"},
		{"empty photo", expiring(&tg.PhotoEmpty{ID: 5}, 0), "the photo of message 9 is no longer available"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			api := &fakePhotos{response: &tg.MessagesMessages{Messages: []tg.MessageClass{testCase.message}}}

			err := photoFetcher{api: api, peers: &peerBook{}}.fetch(t.Context(), botDialog, 9, tenMegabytes, filepath.Join(t.TempDir(), "9.jpg"))

			if err == nil || err.Error() != testCase.want || len(api.locations) != 0 {
				t.Fatalf("err %v, downloads %d", err, len(api.locations))
			}
		})
	}
}

// Feature: 經使用者帳號下載照片
//
//	Scenario: messages.getMessages 以分頁或頻道型別回應時一樣取得照片（inbox-advice-images: Photos of an advice batch are downloaded within bounds）
//	  Given 同一則私訊照片分別包在 MessagesSlice 與 ChannelMessages 裡
//	  When 下載
//	  Then 都下載成功
func Test_FetchPhoto_ReadsEveryResponseShape_Table(t *testing.T) {
	message := photoMessage(9, &tg.PeerUser{UserID: botDialog}, threeSizes...)
	for name, response := range map[string]tg.MessagesMessagesClass{
		"slice":   &tg.MessagesMessagesSlice{Count: 1, Messages: []tg.MessageClass{message}},
		"channel": &tg.MessagesChannelMessages{Count: 1, Messages: []tg.MessageClass{message}},
	} {
		api := &fakePhotos{response: response}

		err := photoFetcher{api: api, peers: &peerBook{}}.fetch(t.Context(), botDialog, 9, tenMegabytes, filepath.Join(t.TempDir(), "9.jpg"))

		if err != nil || len(api.locations) != 1 {
			t.Fatalf("%s: err %v, downloads %d", name, err, len(api.locations))
		}
	}
}

// Feature: 限時照片不下載
//
//	Scenario: 照片還拿得到時，限時訊息一樣不下載，錯誤可被辨認（inbox-advice-images: Self-destructing photos are not downloaded）
//	  Given 一則 ttl 10 秒、照片還在的訊息
//	  When 下載
//	  Then 回 ErrSelfDestructingPhoto，沒有發起下載、沒有檔案
//
// spectra-scenario: inbox-advice-images / Timed photo is skipped
func Test_FetchPhoto_NeverDownloadsASelfDestructingPhoto(t *testing.T) {
	message := photoMessage(9, &tg.PeerUser{UserID: botDialog}, threeSizes...)
	message.Media.(*tg.MessageMediaPhoto).TTLSeconds = 10
	api := &fakePhotos{response: messagesOf(message)}
	path := filepath.Join(t.TempDir(), "9.jpg")

	err := photoFetcher{api: api, peers: &peerBook{}}.fetch(t.Context(), botDialog, 9, tenMegabytes, path)

	_, statErr := os.Stat(path)
	if !errors.Is(err, userclient.ErrSelfDestructingPhoto) || len(api.locations) != 0 || !os.IsNotExist(statErr) {
		t.Fatalf("err %v, downloads %d, stat %v", err, len(api.locations), statErr)
	}
}
