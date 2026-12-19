package brain_test

import (
	"context"
	"strings"
	"sync"
	"testing"

	"telebrain/domain/chat"
	"telebrain/domain/homemessage"
	"telebrain/services/brain"
)

// fakeHomeMessages keeps the recorded messages and numbers them from 1.
type fakeHomeMessages struct {
	mutex    sync.Mutex
	recorded []homemessage.Message
}

func (home *fakeHomeMessages) Record(_ context.Context, message homemessage.Message) (homemessage.Message, error) {
	home.mutex.Lock()
	defer home.mutex.Unlock()
	message.ID = int64(len(home.recorded) + 1)
	home.recorded = append(home.recorded, message)
	return message, nil
}

func (home *fakeHomeMessages) all() []homemessage.Message {
	home.mutex.Lock()
	defer home.mutex.Unlock()
	return append([]homemessage.Message(nil), home.recorded...)
}

// Feature: 主場訊息編號
//
//	Scenario: 擁有者在主場自己寫的訊息存下來、前綴帶 msg=H-<編號>、開場說明提到編號；那個回合是擁有者的回合；別人的、轉寄的、話題裡的訊息沒有編號，也不是擁有者的回合
//	  Given 擁有者是 7，主場是 chat 1001
//	  When 7 傳「交給整理」、8 傳「我也要」、7 轉寄一則、7 在話題 42 傳一則
//	  Then 第一則存成 H-1，前綴「[chat_id=1001 thread= msg=H-1]」，那個回合 OwnerTurn 為真；其餘只有原本的前綴、沒存、OwnerTurn 為假；回合結束後 OwnerTurn 為假
//
// spectra-scenario: home-message-ids / Owner's message gets an id
// spectra-scenario: home-message-ids / Origin line carries the id
// spectra-scenario: home-message-ids / Forwarded message gets no id
// spectra-scenario: home-message-ids / Another allowed user's message gets no id
func Test_Brain_Handle_GivesTheOwnersMessagesIDs(t *testing.T) {
	home := &fakeHomeMessages{}
	fixture := newFixture(t, func(options *brain.Options) {
		options.HomeMessages, options.AdminID = home, "7"
	})
	owner := map[string]bool{}
	var mutex sync.Mutex
	fixture.backend.script = func(_ context.Context, _ *fakeSession, prompt string) error {
		if strings.Contains(prompt, "[chat_id=") {
			mutex.Lock()
			owner[prompt] = fixture.brain.OwnerTurn()
			mutex.Unlock()
			fixture.relay.Put("1001", nil, "好", "plain")
		}
		return nil
	}
	topic := "42"
	other := message("我也要")
	other.SenderID = "8"
	forwarded := message("[FYR | 來自 小明]\n別人的話")
	forwarded.Forwarded, forwarded.MessageID = true, "6"
	inTopic := message("話題裡")
	inTopic.ThreadID, inTopic.MessageID = &topic, "9"

	for _, incoming := range []chat.IncomingMessage{message("交給整理"), other, forwarded, inTopic} {
		if err := fixture.brain.Handle(t.Context(), incoming); err != nil {
			t.Fatal(err)
		}
	}

	recorded := home.all()
	if len(recorded) != 1 || recorded[0].Body != "交給整理" || recorded[0].PlatformMessageID != "5" || recorded[0].ChatID != "1001" {
		t.Fatalf("recorded %+v", recorded)
	}
	prompts := fixture.backend.snapshotPrompts()
	if !strings.Contains(prompts[0], "msg=H-<編號>") {
		t.Errorf("the briefing does not tell the ids: %q", prompts[0])
	}
	want := map[string]bool{
		"[chat_id=1001 thread= msg=H-1]\n交給整理": true, "[chat_id=1001 thread=]\n我也要": false,
		"[chat_id=1001 thread=]\n[FYR | 來自 小明]\n別人的話": false, "[chat_id=1001 thread=42]\n話題裡": false,
	}
	mutex.Lock()
	defer mutex.Unlock()
	for prompt, isOwner := range want {
		got, seen := owner[prompt]
		if !seen || got != isOwner {
			t.Errorf("prompt %q seen %v owner %v, want %v", prompt, seen, got, isOwner)
		}
	}
	if fixture.brain.OwnerTurn() {
		t.Errorf("OwnerTurn is true after the turns ended")
	}
}
