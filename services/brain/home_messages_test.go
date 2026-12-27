package brain_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"telebrain/domain/chat"
	"telebrain/domain/homemessage"
	"telebrain/domain/studio"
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
			owner[prompt] = fixture.brain.OwnerTurn() != 0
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
	if fixture.brain.OwnerTurn() != 0 {
		t.Errorf("OwnerTurn is true after the turns ended")
	}
}

// Feature: 主場訊息編號
//
//	Scenario: 轉交綁在擁有者這則訊息開的回合：要附上這則的編號、一個回合最多轉交 2 次；回合結束或回合 panic 後都不能再轉交
//	  Given 擁有者是 7，主場是 chat 1001
//	  When 擁有者傳「交給整理」（H-1），回合裡依序：只附 H-9、附 H-1 兩次、再附 H-1；之後擁有者傳「會壞掉」（H-2），回合 panic
//	  Then 只附 H-9 被拒（要附這個回合的訊息）；附 H-1 兩次通過；第三次被拒（2 次上限）；回合結束後與 panic 後都沒有擁有者的回合
//
// spectra-scenario: studios / Third handover of one owner turn is refused
// spectra-scenario: studios / Handover must cite the owner message of the turn
func Test_Brain_ClaimHandover_IsBoundToTheOwnersTurn(t *testing.T) {
	home := &fakeHomeMessages{}
	fixture := newFixture(t, func(options *brain.Options) {
		options.HomeMessages, options.AdminID = home, "7"
	})
	var claims []error
	fixture.backend.script = func(_ context.Context, _ *fakeSession, prompt string) error {
		switch {
		case strings.Contains(prompt, "交給整理"):
			claims = append(claims, fixture.brain.ClaimHandover([]int64{9}), fixture.brain.ClaimHandover([]int64{1}),
				fixture.brain.ClaimHandover([]int64{9, 1}), fixture.brain.ClaimHandover([]int64{1}))
			fixture.relay.Put("1001", nil, "好", "plain")
		case strings.Contains(prompt, "會壞掉"):
			panic("the turn broke")
		}
		return nil
	}

	if err := fixture.brain.Handle(t.Context(), message("交給整理")); err != nil {
		t.Fatal(err)
	}
	after := fixture.brain.ClaimHandover([]int64{1})
	broken := message("會壞掉")
	broken.MessageID = "6"
	func() {
		defer func() { _ = recover() }()
		_ = fixture.brain.Handle(t.Context(), broken)
	}()

	if len(claims) != 4 || !errors.Is(claims[0], studio.ErrHandoverNotThisTurn) || !strings.Contains(claims[0].Error(), "H-1") ||
		claims[1] != nil || claims[2] != nil || !errors.Is(claims[3], studio.ErrHandoverTurnLimit) {
		t.Fatalf("claims %v", claims)
	}
	if !errors.Is(after, studio.ErrNoOwnerTurn) {
		t.Errorf("after the turn: %v", after)
	}
	if fixture.brain.OwnerTurn() != 0 || !errors.Is(fixture.brain.ClaimHandover([]int64{2}), studio.ErrNoOwnerTurn) {
		t.Errorf("the owner turn outlived a turn that panicked: %d", fixture.brain.OwnerTurn())
	}
}

// Feature: 主場訊息編號
//
//	Scenario: 停止也綁在擁有者這則訊息開的回合：要附上這則的編號、一個回合最多停 5 件；沒停成的還回來；跟轉交各算各的；回合結束後不能停，上個回合還回來的也不算進下個回合
//	  Given 擁有者是 7，主場是 chat 1001
//	  When 擁有者傳「都停掉」（H-1），回合裡依序：只附 H-9、附 H-1 五次、第六次、還回一次後再一次、再一次，然後轉交；回合結束後再停
//	  Then 只附 H-9 被拒並點名 H-1；五次通過；第六次被拒；還回後通過一次又滿；轉交照樣可以；回合結束後沒有擁有者的回合
//
// spectra-scenario: studios / Sixth stop of one owner turn is refused
// spectra-scenario: studios / Stop without the owner's words of this turn is refused
// spectra-scenario: studios / A studio notice turn cannot stop a task
func Test_Brain_ClaimStop_IsBoundToTheOwnersTurn(t *testing.T) {
	fixture := newFixture(t, func(options *brain.Options) {
		options.HomeMessages, options.AdminID = &fakeHomeMessages{}, "7"
	})
	var claims []error
	var giveBack func()
	claim := func() {
		back, err := fixture.brain.ClaimStop([]int64{1})
		if err == nil {
			giveBack = back
		}
		claims = append(claims, err)
	}
	fixture.backend.script = func(_ context.Context, _ *fakeSession, prompt string) error {
		if strings.Contains(prompt, "都停掉") {
			_, other := fixture.brain.ClaimStop([]int64{9})
			claims = append(claims, other)
			for range studio.MaxStopsPerTurn + 1 {
				claim()
			}
			giveBack()
			claim()
			claim()
			claims = append(claims, fixture.brain.ClaimHandover([]int64{1}))
		}
		return nil
	}

	if err := fixture.brain.Handle(t.Context(), message("都停掉")); err != nil {
		t.Fatal(err)
	}
	giveBack()
	_, after := fixture.brain.ClaimStop([]int64{1})

	if len(claims) != 10 || !errors.Is(claims[0], studio.ErrStopNotThisTurn) || !strings.Contains(claims[0].Error(), "H-1") {
		t.Fatalf("claims %v", claims)
	}
	for index, want := range []error{nil, nil, nil, nil, nil, studio.ErrStopTurnLimit, nil, studio.ErrStopTurnLimit, nil} {
		if !errors.Is(claims[index+1], want) {
			t.Errorf("claim %d: %v, want %v", index+1, claims[index+1], want)
		}
	}
	if !errors.Is(after, studio.ErrStopNoOwnerTurn) {
		t.Errorf("after the turn: %v", after)
	}
}

// Feature: 主場訊息編號
//
//	Scenario: 只有主場（群組本身或它的主場話題）算主場：另一個群組裡擁有者的訊息沒有編號、不是擁有者的回合，工作室通知也不送進那個群組
//	  Given 主場是 chat 1001；一則未送達的工作室通知
//	  When 擁有者在另一個群組 2002 傳「另一個群組」
//	  Then 沒有存成主場訊息、前綴沒有 msg=、開場不提主場訊息編號；那個回合不是擁有者的回合；那個 session 沒收到工作室通知，通知還沒送達
//
// spectra-scenario: home-message-ids / Message in another group gets no id
func Test_Brain_OtherGroupIsNotTheHome(t *testing.T) {
	home := &fakeHomeMessages{}
	notices := &studioNotices{}
	fixture := newFixture(t, func(options *brain.Options) {
		options.HomeMessages, options.AdminID = home, "7"
		options.Studios = brain.StudioNotices{Pending: notices, Marker: notices}
	})
	notices.add(41, 3, "整理", "第一份")
	owner := int64(-1)
	fixture.backend.script = func(_ context.Context, _ *fakeSession, prompt string) error {
		if strings.Contains(prompt, "另一個群組") {
			owner = fixture.brain.OwnerTurn()
		}
		return nil
	}
	other := message("另一個群組")
	other.ConversationID = "2002"

	if err := fixture.brain.Handle(t.Context(), other); err != nil {
		t.Fatal(err)
	}

	if recorded := home.all(); len(recorded) != 0 {
		t.Errorf("recorded %+v", recorded)
	}
	if owner != 0 {
		t.Errorf("the turn in another group is the owner's: %d", owner)
	}
	for _, prompt := range fixture.backend.snapshotPrompts() {
		if strings.Contains(prompt, "msg=H-") || strings.Contains(prompt, "studio_send") {
			t.Errorf("prompt %q has an id", prompt)
		}
	}
	if prompts := fixture.studioPrompts(); len(prompts) != 0 || len(notices.marked) != 0 {
		t.Errorf("another group got the studio notices: %q, marked %v", prompts, notices.marked)
	}
}
