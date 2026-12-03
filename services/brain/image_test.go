package brain_test

import (
	"context"
	"slices"
	"testing"

	"telebrain/domain/agent"
	"telebrain/domain/chat"
	"telebrain/services/brain"
)

// PromptWithImages records the images of a turn and runs it as Prompt does.
func (fake *fakeSession) PromptWithImages(ctx context.Context, text string, images []string) (agent.Finished, error) {
	fake.backend.mutex.Lock()
	fake.backend.images = append(fake.backend.images, images)
	fake.backend.mutex.Unlock()
	return fake.Prompt(ctx, text)
}

// Feature: 照片附件通知
//
//	Scenario: 該輪存好的圖片交給能帶圖的 session，其他回合不帶（telegram-document-upload: Attachment Notice in Agent Prompt）
//	  Given 帶另一則的照片訊息
//	  When 大腦處理，之後再處理一則純文字
//	  Then 只有照片那一輪帶圖，路徑依到達順序
//
// spectra-scenario: telegram-document-upload / Codex receives the image
func Test_Brain_Handle_Photos_PassImagesToTheTurn(t *testing.T) {
	fixture := newFixture(t, func(options *brain.Options) { options.Attachments = albumReceiver{} })
	fixture.queueReply("看過了", "plain")
	incoming := message("")
	incoming.MessageID = "1"
	incoming.Attachment = &chat.Attachment{FileName: "photo.jpg", FileID: "P1", IsPhoto: true}
	incoming.Album = []chat.IncomingMessage{{MessageID: "2", Attachment: &chat.Attachment{FileName: "photo.jpg", FileID: "P2", IsPhoto: true}}}

	first := fixture.brain.Handle(t.Context(), incoming)
	second := fixture.brain.Handle(t.Context(), message("謝謝"))

	fixture.backend.mutex.Lock()
	defer fixture.backend.mutex.Unlock()
	if first != nil || second != nil || len(fixture.backend.images) != 1 || !slices.Equal(fixture.backend.images[0], []string{"1_photo.jpg", "2_photo.jpg"}) {
		t.Fatalf("errors %v %v, images %q", first, second, fixture.backend.images)
	}
}
