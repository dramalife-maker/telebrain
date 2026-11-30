package brain_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"telebrain/domain/agent"
	"telebrain/domain/chat"
	"telebrain/domain/inbox"
	"telebrain/services/brain"
)

// sessionSeen is what a session looked like when the brain was done with the test.
type sessionSeen struct {
	asksEveryTool bool
	closed        bool
	prompts       []string
}

func (backend *fakeBackend) seen() []sessionSeen {
	backend.mutex.Lock()
	defer backend.mutex.Unlock()
	var all []sessionSeen
	for _, session := range backend.sessions {
		all = append(all, sessionSeen{session.options.AskBeforeEveryTool, session.closed, append([]string(nil), backend.perSession[session]...)})
	}
	return all
}

// ranOn is the session that was prompted with a text containing marker, and whether that session had been closed.
type ranOn struct {
	asksEveryTool bool
	closed        bool
}

// recordTurns makes the fake agent note on which kind of session each marked prompt ran; onPrompt, when set, runs
// during the turn.
func recordTurns(target *fixture, onPrompt func(text string), markers ...string) func(marker string) (ranOn, bool) {
	var mutex sync.Mutex
	ran := map[string]ranOn{}
	target.backend.script = func(_ context.Context, active *fakeSession, text string) error {
		for _, marker := range markers {
			if strings.Contains(text, marker) {
				active.backend.mutex.Lock()
				state := ranOn{active.options.AskBeforeEveryTool, active.closed}
				active.backend.mutex.Unlock()
				mutex.Lock()
				ran[marker] = state
				mutex.Unlock()
			}
		}
		if onPrompt != nil {
			onPrompt(text)
		}
		return nil
	}
	return func(marker string) (ranOn, bool) {
		mutex.Lock()
		defer mutex.Unlock()
		state, found := ran[marker]
		return state, found
	}
}

// ordinaryMessage is a message that discusses no advice.
const ordinaryText = "ordinary-marker"

// Feature: 討論回合的 session
//
//	Scenario: 討論回合在用同一個 session id 恢復、每個工具都徵詢的 session 上跑，跑完換回一般 session（go-inbox-advice: Discussion turns use the read-only gate in every session）
//	  Given 已有一般 session 的對話
//	  When 使用者回覆建議通知，之後再傳一般訊息
//	  Then 依序有一般、徵詢、一般三個 session，後兩個以同一個 id 恢復；前兩個已關閉；討論 prompt 只在徵詢的 session 上；之後的訊息沿用最後的一般 session
//
// spectra-scenario: go-inbox-advice / Unasked read is not possible
func Test_Brain_Discussion_RunsInASessionThatAsksBeforeEveryTool(t *testing.T) {
	target := newGatedFixture(t, discussed(), t.TempDir(), nil)
	if err := target.brain.Handle(t.Context(), message("first-message")); err != nil {
		t.Fatal(err)
	}

	discussErr := target.brain.Handle(t.Context(), replyMessage("discussion-marker"))
	afterErr := target.brain.Handle(t.Context(), message(ordinaryText))

	sessions := target.backend.seen()
	if discussErr != nil || afterErr != nil || len(sessions) != 3 || target.backend.opened != 1 || !slices.Equal(target.backend.resumed, []string{"acp-1", "acp-1"}) {
		t.Fatalf("errors %v %v, opened %d, resumed %v, sessions %+v", discussErr, afterErr, target.backend.opened, target.backend.resumed, sessions)
	}
	holds := func(index int, marker string) bool {
		return slices.ContainsFunc(sessions[index].prompts, func(prompt string) bool { return strings.Contains(prompt, marker) })
	}
	if sessions[0].asksEveryTool || !sessions[1].asksEveryTool || sessions[2].asksEveryTool || !sessions[0].closed || !sessions[1].closed || sessions[2].closed {
		t.Fatalf("sessions %+v", sessions)
	}
	if holds(0, "discussion-marker") || !holds(1, "discussion-marker") || len(sessions[1].prompts) != 1 || !holds(2, ordinaryText) {
		t.Fatalf("prompts %+v", sessions)
	}
}

// Feature: 討論回合的 session
//
//	Scenario: 討論回合進行中收到的訊息等它結束，在一般 session 上回答（go-inbox-advice: Discussion turns use the read-only gate in every session）
//	  Given 卡在回合中的討論
//	  When 同一對話收到一般訊息後放行討論
//	  Then 一般訊息在沒有「每個工具都徵詢」且未關閉的 session 上回答
func Test_Brain_Discussion_AMessageArrivingDuringItRunsAfterwards(t *testing.T) {
	target := newGatedFixture(t, discussed(), t.TempDir(), nil)
	entered, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	ran := recordTurns(target, func(text string) {
		if strings.Contains(text, "discussion-marker") {
			once.Do(func() { close(entered) })
			<-release
		}
	}, "discussion-marker", ordinaryText)
	done := make(chan error, 2)
	go func() { done <- target.brain.Handle(t.Context(), replyMessage("discussion-marker")) }()
	<-entered

	go func() { done <- target.brain.Handle(t.Context(), message(ordinaryText)) }()
	// long enough for the second message to be waiting for the turn
	time.Sleep(200 * time.Millisecond)
	_, ranEarly := ran(ordinaryText)
	close(release)
	first, second := <-done, <-done

	discussion, _ := ran("discussion-marker")
	ordinary, found := ran(ordinaryText)
	if first != nil || second != nil || ranEarly || !discussion.asksEveryTool || !found || ordinary.asksEveryTool || ordinary.closed {
		t.Fatalf("errors %v %v, early %v, discussion %+v, ordinary %+v (found %v)", first, second, ranEarly, discussion, ordinary, found)
	}
}

// Feature: 討論回合的 session
//
//	Scenario: 討論回合等進行中的一般回合結束，不取消它（go-inbox-advice: Discussion turns use the read-only gate in every session）
//	  Given 卡在回合中的一般訊息
//	  When 同一對話收到回覆建議的訊息後放行一般回合
//	  Then 一般回合沒有被取消、在它結束前沒有開徵詢的 session，之後討論回合在徵詢的 session 上跑
func Test_Brain_Discussion_WaitsForTheRunningTurn(t *testing.T) {
	target := newGatedFixture(t, discussed(), t.TempDir(), nil)
	entered, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	cancels := 0
	target.backend.onCancel = func() { cancels++ }
	ran := recordTurns(target, func(text string) {
		if strings.Contains(text, ordinaryText) {
			once.Do(func() { close(entered) })
			<-release
		}
	}, "discussion-marker", ordinaryText, "queued-marker")
	done := make(chan error, 3)
	go func() { done <- target.brain.Handle(t.Context(), message(ordinaryText)) }()
	<-entered

	go func() { done <- target.brain.Handle(t.Context(), replyMessage("discussion-marker")) }()
	time.Sleep(200 * time.Millisecond)
	// a further message queues for the turn behind the discussion
	go func() { done <- target.brain.Handle(t.Context(), message("queued-marker")) }()
	time.Sleep(200 * time.Millisecond)
	during := target.backend.seen()
	close(release)
	first, second, third := <-done, <-done, <-done

	discussion, found := ran("discussion-marker")
	queued, queuedFound := ran("queued-marker")
	if first != nil || second != nil || third != nil || cancels != 0 || len(during) != 1 || during[0].closed || !found || !discussion.asksEveryTool || discussion.closed {
		t.Fatalf("errors %v %v %v, cancels %d, sessions meanwhile %+v, discussion %+v", first, second, third, cancels, during, discussion)
	}
	if !queuedFound || queued.closed || queued.asksEveryTool {
		t.Fatalf("the queued message ran on %+v (found %v), sessions %+v", queued, queuedFound, target.backend.seen())
	}
}

// Feature: 討論回合的 session
//
//	Scenario: 討論回合不讓 session 的使用時間重算（go-inbox-advice: Discussion turns use the read-only gate in every session）
//	  Given 重置時間 6 小時，對話在 t0 開 session
//	  When t0+5 小時討論一次，t0+7 小時傳一般訊息
//	  Then 該訊息照到期處理：先要延續摘要再重開 session
func Test_Brain_Discussion_KeepsTheAgeOfTheSession(t *testing.T) {
	target := newGatedFixture(t, discussed(), t.TempDir(), nil)
	started := target.now
	_ = target.brain.Handle(t.Context(), message("first-message"))
	target.now = started.Add(5 * time.Hour)
	_ = target.brain.Handle(t.Context(), replyMessage("discussion-marker"))
	summaries := func() int {
		count := 0
		for _, prompt := range target.backend.snapshotPrompts() {
			if strings.HasPrefix(prompt, "[telebrain-session-summary]") {
				count++
			}
		}
		return count
	}
	before := summaries()

	target.now = started.Add(7 * time.Hour)
	err := target.brain.Handle(t.Context(), message(ordinaryText))

	if err != nil || before != 0 || summaries() != 1 {
		t.Fatalf("err %v, summary requests %d then %d", err, before, summaries())
	}
}

// Feature: 討論回合的 session
//
//	Scenario: 討論回合進行中重載大腦，摘要與重開落在換回的一般 session 上（go-inbox-advice: Discussion turns use the read-only gate in every session）
//	  Given 卡在回合中的討論
//	  When 重載同一對話，取消讓討論回合結束
//	  Then 延續摘要向一般 session 要，之後是一個新的一般 session
func Test_Brain_Discussion_ReloadDuringItSummarizesTheRestoredSession(t *testing.T) {
	target := newGatedFixture(t, discussed(), t.TempDir(), nil)
	entered, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	target.backend.onCancel = func() { once.Do(func() { close(release) }) }
	ran := recordTurns(target, func(text string) {
		if strings.Contains(text, "discussion-marker") {
			close(entered)
			<-release
		}
	}, "[telebrain-session-summary]")
	done := make(chan error, 1)
	go func() { done <- target.brain.Handle(t.Context(), replyMessage("discussion-marker")) }()
	<-entered

	reply := target.brain.Reload(t.Context(), "1001", nil)
	err := <-done

	summary, found := ran("[telebrain-session-summary]")
	sessions := target.backend.seen()
	last := sessions[len(sessions)-1]
	if err != nil || reply != "大腦 session 已重載。" || !found || summary.asksEveryTool || summary.closed || last.asksEveryTool || last.closed || target.backend.opened != 2 {
		t.Fatalf("err %v, reply %q, summary %+v (found %v), opened %d, sessions %+v", err, reply, summary, found, target.backend.opened, sessions)
	}
}

// Feature: 討論回合的 session
//
//	Scenario: 恢復失敗時討論回合仍只在徵詢的 session 上跑；開不起來就不送出討論 prompt（go-inbox-advice: Discussion turns use the read-only gate in every session）
//	  Given 已有一般 session，恢復會失敗；另一次連開新也失敗
//	  When 回覆建議通知
//	  Then 前者在新開的徵詢 session 上跑；後者回錯誤、沒有任何 session 收到討論 prompt，之後的一般訊息可以照常回答
func Test_Brain_Discussion_NeverRunsOnAnOrdinarySession(t *testing.T) {
	t.Run("the session cannot be resumed", func(t *testing.T) {
		target := newGatedFixture(t, discussed(), t.TempDir(), nil)
		_ = target.brain.Handle(t.Context(), message("first-message"))
		ran := recordTurns(target, nil, "discussion-marker")
		target.backend.resumeErr = errors.New("cannot resume")

		err := target.brain.Handle(t.Context(), replyMessage("discussion-marker"))

		discussion, found := ran("discussion-marker")
		if err != nil || !found || !discussion.asksEveryTool || discussion.closed {
			t.Fatalf("err %v, discussion %+v (found %v), sessions %+v", err, discussion, found, target.backend.seen())
		}
	})
	t.Run("no session can be opened", func(t *testing.T) {
		target := newGatedFixture(t, discussed(), t.TempDir(), nil)
		_ = target.brain.Handle(t.Context(), message("first-message"))
		ran := recordTurns(target, nil, "discussion-marker", ordinaryText)
		target.backend.resumeErr, target.backend.openErr = errors.New("cannot resume"), errors.New("cannot open")

		err := target.brain.Handle(t.Context(), replyMessage("discussion-marker"))
		target.backend.resumeErr, target.backend.openErr = nil, nil
		later := target.brain.Handle(t.Context(), message(ordinaryText))

		_, discussed := ran("discussion-marker")
		ordinary, found := ran(ordinaryText)
		if err == nil || discussed || later != nil || !found || ordinary.asksEveryTool || ordinary.closed {
			t.Fatalf("err %v, discussed %v, later %v, ordinary %+v (found %v)", err, discussed, later, ordinary, found)
		}
	})
	t.Run("the ordinary session cannot be restored", func(t *testing.T) {
		target := newGatedFixture(t, discussed(), t.TempDir(), nil)
		_ = target.brain.Handle(t.Context(), message("first-message"))
		ran := recordTurns(target, func(text string) {
			if strings.Contains(text, "discussion-marker") {
				target.backend.mutex.Lock()
				target.backend.resumeErr, target.backend.openErr = errors.New("cannot resume"), errors.New("cannot open")
				target.backend.mutex.Unlock()
			}
		}, ordinaryText)

		err := target.brain.Handle(t.Context(), replyMessage("discussion-marker"))
		target.backend.resumeErr, target.backend.openErr = nil, nil
		later := target.brain.Handle(t.Context(), message(ordinaryText))

		ordinary, found := ran(ordinaryText)
		if err != nil || later != nil || !found || ordinary.asksEveryTool || ordinary.closed {
			t.Fatalf("err %v, later %v, ordinary %+v (found %v), sessions %+v", err, later, ordinary, found, target.backend.seen())
		}
	})
}

// agentChange discusses like discussionFake and changes the agent once the advice has been found.
type agentChange struct {
	*discussionFake
	change func()
}

func (fake agentChange) Resolve(ctx context.Context, message chat.IncomingMessage) (inbox.AdviceBatch, bool) {
	fake.change()
	return fake.discussionFake.Resolve(ctx, message)
}

// changingResolver resolves to a backend that enforces the permission gate until ungated is set.
type changingResolver struct {
	backend *fakeBackend
	ungated *bool
}

func (resolver changingResolver) Resolve(context.Context, string) (agent.Resolved, error) {
	if *resolver.ungated {
		return agent.Resolved{Backend: resolver.backend}, nil
	}
	return agent.Resolved{Backend: gatedBackend{resolver.backend}}, nil
}

// Feature: 討論回合的 session
//
//	Scenario: 換成徵詢的 session 時 agent 已不尊重閘門，不送出討論 prompt（go-inbox-advice: Discussion turns use the read-only gate in every session）
//	  Given 開著的 session 尊重閘門，找到建議之後 agent 被換成沒有宣告的
//	  When 回覆建議通知
//	  Then 回 ErrUngatedAgent，沒有任何 session 收到討論 prompt
func Test_Brain_Discussion_RefusesAnAgentThatStoppedBeingGated(t *testing.T) {
	ungated := false
	backend := &fakeBackend{}
	target := newFixture(t, func(options *brain.Options) {
		options.Resolver = changingResolver{backend: backend, ungated: &ungated}
		options.Advice = agentChange{discussionFake: discussed(), change: func() { ungated = true }}
	})
	_ = target.brain.Handle(t.Context(), message("first-message"))
	ungated = false

	err := target.brain.Handle(t.Context(), replyMessage("discussion-marker"))

	for _, prompt := range backend.snapshotPrompts() {
		if strings.Contains(prompt, "discussion-marker") {
			t.Fatalf("the discussion prompt reached the agent: %s", prompt)
		}
	}
	if !errors.Is(err, agent.ErrUngatedAgent) {
		t.Fatalf("err %v", err)
	}
}
