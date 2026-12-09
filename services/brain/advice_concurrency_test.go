package brain_test

import (
	"context"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"telebrain/domain/relay"
)

const concurrencyWait = 10 * time.Second

// turnLog records, in order, the turns of a scripted fake agent.
type turnLog struct {
	mutex  sync.Mutex
	events []string
}

func (log *turnLog) add(event string) {
	log.mutex.Lock()
	defer log.mutex.Unlock()
	log.events = append(log.events, event)
}

func (log *turnLog) snapshot() []string {
	log.mutex.Lock()
	defer log.mutex.Unlock()
	return append([]string(nil), log.events...)
}

func waitFor(t *testing.T, signal <-chan struct{}, what string) {
	t.Helper()
	select {
	case <-signal:
	case <-time.After(concurrencyWait):
		t.Fatalf("timed out waiting for %s", what)
	}
}

func edited(fixture *fixture, text string) bool {
	for _, operation := range fixture.messenger.operations() {
		if operation.kind == "edit" && strings.Contains(operation.text, text) {
			return true
		}
	}
	return false
}

// Feature: 建議討論
//
//	Scenario: 一則建議的回合卡住時，另一則建議與主對話照常回答；同一則建議的訊息依序回答；忙碌只屬於回答中的建議（advice-discussion-session: Advice sessions answer concurrently）
//	  Given 建議 A-7 的第一輪被卡住（agent 在回合中等待放行）
//	  When 此時回覆建議 A-8、送主對話的一般訊息、再送 A-7 的第二則訊息，最後放行 A-7
//	  Then A-7 回答中 A-7 busy、A-8 不 busy；A-8 與主對話在放行前就回答完；A-7 的第二輪在第一輪結束後才開始；全部結束後都不 busy
//
// spectra-scenario: advice-discussion-session / Two advice at once
// spectra-scenario: advice-discussion-session / Home conversation is not blocked
// spectra-scenario: advice-discussion-session / Same advice in order
func Test_Brain_Discussion_AnswersConcurrentlyAndInOrderPerAdvice(t *testing.T) {
	discussion := discussed(7, 8)
	fixture := discussionFixture(t, discussion)
	log := &turnLog{}
	entered, release := make(chan struct{}), make(chan struct{})
	fixture.backend.script = func(_ context.Context, _ *fakeSession, prompt string) error {
		switch {
		case strings.Contains(prompt, "thread=advice-7]") && strings.HasSuffix(prompt, "第一句"):
			log.add("start 7 第一句")
			close(entered)
			<-release
			log.add("end 7 第一句")
		case strings.Contains(prompt, "thread=advice-7]"):
			log.add("start 7 第二句")
		case strings.Contains(prompt, "thread=advice-8]"):
			log.add("answered 8")
		case strings.Contains(prompt, "[chat_id=1001 thread=]"):
			log.add("answered home")
			fixture.relay.Put("1001", nil, "主對話答覆", "plain")
		}
		return nil
	}
	firstDone, secondDone := make(chan error, 1), make(chan error, 1)

	go func() { firstDone <- fixture.brain.Handle(t.Context(), replyMessageTo(7, "第一句")) }()
	waitFor(t, entered, "the first turn of A-7")
	busySeven, busyEight, busyHome := fixture.brain.AdviceBusy(7), fixture.brain.AdviceBusy(8), fixture.brain.Busy("1001", nil)
	eightErr := fixture.brain.Handle(t.Context(), replyMessageTo(8, "八號的話"))
	homeErr := fixture.brain.Handle(t.Context(), message("主對話的話"))
	go func() { secondDone <- fixture.brain.Handle(t.Context(), replyMessageTo(7, "第二句")) }()
	time.Sleep(100 * time.Millisecond)
	beforeRelease := log.snapshot()
	close(release)
	waitFor(t, doneSignal(firstDone), "the first turn of A-7 to end")
	waitFor(t, doneSignal(secondDone), "the second turn of A-7 to end")

	if !busySeven || busyEight || busyHome {
		t.Fatalf("busy while A-7 answers: A-7 %v, A-8 %v, home %v", busySeven, busyEight, busyHome)
	}
	if eightErr != nil || homeErr != nil || !slices.Equal(beforeRelease, []string{"start 7 第一句", "answered 8", "answered home"}) {
		t.Fatalf("errors %v %v, turns before the release: %q", eightErr, homeErr, beforeRelease)
	}
	if want := []string{"start 7 第一句", "answered 8", "answered home", "end 7 第一句", "start 7 第二句"}; !slices.Equal(log.snapshot(), want) {
		t.Fatalf("turns = %q, want %q", log.snapshot(), want)
	}
	if fixture.brain.AdviceBusy(7) || fixture.brain.AdviceBusy(8) {
		t.Fatal("an advice is still busy")
	}
}

// doneSignal turns the result channel of a goroutine into a signal, keeping the result for the caller to check.
func doneSignal(result chan error) <-chan struct{} {
	signal := make(chan struct{})
	go func() {
		err := <-result
		result <- err
		close(signal)
	}()
	return signal
}

// Feature: 建議討論
//
//	Scenario: 主對話回答中時，建議不是 busy（inbox-advice-thread: Busy belongs to one advice）
//	  Given 主對話的回合被卡住
//	  When 查建議 A-7 的 busy 與主對話的 Busy
//	  Then A-7 不 busy、主對話 busy
//
// spectra-scenario: inbox-advice-thread / Busy belongs to one advice
func Test_Brain_AdviceBusy_IgnoresTheHomeConversation(t *testing.T) {
	fixture := discussionFixture(t, discussed(7))
	entered, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	fixture.backend.script = func(_ context.Context, _ *fakeSession, prompt string) error {
		if strings.HasSuffix(prompt, "主對話的話") {
			once.Do(func() {
				close(entered)
				<-release
			})
		}
		return nil
	}
	done := make(chan error, 1)

	go func() { done <- fixture.brain.Handle(t.Context(), message("主對話的話")) }()
	waitFor(t, entered, "the home turn")
	adviceBusy, homeBusy := fixture.brain.AdviceBusy(7), fixture.brain.Busy("1001", nil)
	close(release)
	err := <-done

	if err != nil || adviceBusy || !homeBusy {
		t.Fatalf("err %v, advice busy %v, home busy %v", err, adviceBusy, homeBusy)
	}
}

// Feature: 建議討論
//
//	Scenario: 建議回合與主對話回合同時用 send_message 排入回覆時，各自拿到自己的（advice-discussion-session: Advice sessions answer concurrently）
//	  Given 建議 A-7 的回合與主對話的回合同時進行，兩邊都已排入回覆之後才有一邊結束
//	  When 兩個回合結束
//	  Then A-7 的回覆記進 A-7 的討論，主對話的回覆改寫主對話的佔位訊息；兩者沒有互換
//
// spectra-scenario: advice-discussion-session / Replies do not cross
func Test_Brain_Discussion_RepliesQueuedAtTheSameTimeDoNotCross(t *testing.T) {
	discussion := discussed()
	fixture := discussionFixture(t, discussion)
	advicePut, homePut := make(chan struct{}), make(chan struct{})
	fixture.backend.script = func(ctx context.Context, _ *fakeSession, prompt string) error {
		thread := relay.AdviceThread(7)
		switch {
		case strings.Contains(prompt, "thread="+thread+"]"):
			fixture.relay.Put("1001", &thread, "答覆給建議 7", "plain")
			close(advicePut)
			select {
			case <-homePut:
			case <-time.After(concurrencyWait):
			}
		case strings.Contains(prompt, "[chat_id=1001 thread=]"):
			select {
			case <-advicePut:
			case <-time.After(concurrencyWait):
			}
			fixture.relay.Put("1001", nil, "答覆給主對話", "plain")
			close(homePut)
		}
		return nil
	}
	adviceDone, homeDone := make(chan error, 1), make(chan error, 1)

	go func() { adviceDone <- fixture.brain.Handle(t.Context(), replyMessage("補一句")) }()
	go func() { homeDone <- fixture.brain.Handle(t.Context(), message("主對話的話")) }()
	adviceErr, homeErr := <-adviceDone, <-homeDone

	replies := discussion.repliesOf(7)
	if adviceErr != nil || homeErr != nil || len(replies) != 1 || replies[0] != "答覆給建議 7" {
		t.Fatalf("errors %v %v, discussion replies %q", adviceErr, homeErr, replies)
	}
	if !edited(fixture, "答覆給建議 7") || !edited(fixture, "答覆給主對話") {
		t.Fatalf("operations %+v", fixture.messenger.operations())
	}
	for _, operation := range fixture.messenger.operations() {
		if operation.kind == "edit" && strings.Contains(operation.text, "答覆給建議 7") && operation.messageID != "" && strings.Contains(operation.text, "答覆給主對話") {
			t.Fatalf("a message holds both replies: %+v", operation)
		}
	}
}

// Feature: 建議討論
//
//	Scenario: 一則建議沒有回覆時不會取走別的對話排入的回覆（advice-discussion-session: Advice sessions answer concurrently）
//	  Given 主對話已排入回覆，建議 A-7 的回合沒有排入任何回覆
//	  When A-7 的回合結束
//	  Then A-7 的回覆是它串流的文字，主對話的回覆還在
func Test_Brain_Discussion_NeverTakesTheReplyOfTheHomeConversation(t *testing.T) {
	discussion := discussed()
	fixture := discussionFixture(t, discussion)
	fixture.relay.Put("1001", nil, "主對話的回覆", "plain")

	err := fixture.brain.Handle(t.Context(), replyMessage("補一句"))

	left, found := fixture.relay.Pop("1001", nil)
	replies := discussion.repliesOf(7)
	if err != nil || !found || left.Text != "主對話的回覆" || len(replies) != 1 || strings.Contains(replies[0], "主對話的回覆") {
		t.Fatalf("err %v, left %+v (%v), discussion replies %q", err, left, found, replies)
	}
}

// Feature: 重開建議討論 session
//
//	Scenario: 回答中的建議不執行清除，其他建議照常執行（inbox-advice-thread: Reset an advice discussion session from the panel）
//	  Given 建議 A-7 的回合被卡住
//	  When 對 A-7 與 A-8 要求閒置時執行
//	  Then A-7 回不閒置且沒執行，A-8 有執行
//
// spectra-scenario: inbox-advice-thread / Reset while answering
func Test_Brain_WhileAdviceIdle_RefusesAnAnsweringAdvice(t *testing.T) {
	fixture := discussionFixture(t, discussed(7, 8))
	entered, release := make(chan struct{}), make(chan struct{})
	fixture.backend.script = func(_ context.Context, _ *fakeSession, _ string) error {
		close(entered)
		<-release
		return nil
	}
	done := make(chan error, 1)
	go func() { done <- fixture.brain.Handle(t.Context(), replyMessageTo(7, "第一句")) }()
	waitFor(t, entered, "the turn of A-7")
	var ran []int64
	act := func(id int64) (bool, error) {
		return fixture.brain.WhileAdviceIdle(id, func() error {
			ran = append(ran, id)
			return nil
		})
	}

	seven, sevenErr := act(7)
	eight, eightErr := act(8)
	close(release)
	waitFor(t, doneSignal(done), "the turn of A-7 to end")

	if seven || !eight || sevenErr != nil || eightErr != nil || !slices.Equal(ran, []int64{8}) {
		t.Fatalf("idle %v %v, errors %v %v, ran %v", seven, eight, sevenErr, eightErr, ran)
	}
}
