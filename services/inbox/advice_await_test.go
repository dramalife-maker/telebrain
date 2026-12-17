package inbox_test

import (
	"context"
	"strconv"
	"testing"
	"time"

	"telebrain/application/inbox/command"
	"telebrain/application/inbox/query"
	"telebrain/application/userclient/unit_test/fake"
	domain "telebrain/domain/inbox"
	"telebrain/domain/memory"
	settingsdomain "telebrain/domain/settings"
	"telebrain/services/inbox"
	"telebrain/services/telegram"
)

// holdRecord stops RecordDeliverySuccess until released: the notice has been sent and its delivery is not recorded yet.
type holdRecord struct {
	domain.AdviceRepository
	entered chan struct{}
	release chan struct{}
}

func (hold *holdRecord) RecordDeliverySuccess(ctx context.Context, id, sentMessageID int64, remindAt *time.Time, now time.Time) (bool, error) {
	close(hold.entered)
	<-hold.release
	return hold.AdviceRepository.RecordDeliverySuccess(ctx, id, sentMessageID, remindAt, now)
}

// awaitProbe tells a test that a reader reached the wait for the delivery in flight, then waits as the runner does.
type awaitProbe struct {
	inner   interface{ AwaitDelivery() }
	reached chan struct{}
}

func (probe *awaitProbe) AwaitDelivery() {
	probe.reached <- struct{}{}
	probe.inner.AwaitDelivery()
}

// inFlight is an advice whose notice reached the home chat while its delivery is not recorded yet.
type inFlight struct {
	fixture *adviceFixture
	readers domain.AdviceRepository
	hold    *holdRecord
	probe   *awaitProbe
	ticked  chan struct{}
}

// startInFlight sends one notice and returns once Telegram has it and the record is held back.
func startInFlight(t *testing.T) *inFlight {
	t.Helper()
	fixture := newAdviceFixture(t)
	hold := &holdRecord{AdviceRepository: fixture.repository, entered: make(chan struct{}), release: make(chan struct{})}
	fixture.runner.Repo = hold
	probe := &awaitProbe{inner: fixture.runner, reached: make(chan struct{}, 8)}
	waiting := &inbox.AwaitingAdvice{AdviceRepository: fixture.repository, Delivery: probe}
	fixture.capture(t, domain.In, 500, 30, "@alice 請確認活動名單範圍")
	ticked := make(chan struct{})
	go func() {
		defer close(ticked)
		_, _ = fixture.runner.Tick(t.Context(), fixture.config)
	}()
	select {
	case <-hold.entered:
	case <-time.After(10 * time.Second):
		t.Fatal("the notice was never sent")
	}
	if len(fixture.chat.notices()) != 1 {
		t.Fatalf("notices sent = %d, want 1 before the delivery is recorded", len(fixture.chat.notices()))
	}
	return &inFlight{fixture: fixture, readers: waiting, hold: hold, probe: probe, ticked: ticked}
}

// read runs a reader against the advice in flight. It must reach the wait for the delivery; the delivery is recorded
// only after it has, so what the reader returns is what it sees once the record is written.
func read[Result any](t *testing.T, flight *inFlight, reader func(ctx context.Context) Result) Result {
	t.Helper()
	done := make(chan Result, 1)
	go func() { done <- reader(t.Context()) }()
	select {
	case <-flight.probe.reached:
	case <-time.After(10 * time.Second):
		t.Fatal("the reader did not wait for the delivery in flight")
	}
	close(flight.hold.release)
	var result Result
	select {
	case result = <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("the reader never returned")
	}
	<-flight.ticked
	return result
}

type noCandidates struct{ domain.CandidateRepository }

func (noCandidates) ListPending(context.Context) ([]domain.Candidate, error) { return nil, nil }

func (noCandidates) FindByKey(context.Context, int64, string, int64) (domain.Candidate, error) {
	return domain.Candidate{}, domain.ErrCandidateNotFound
}

type noDigest struct{}

func (noDigest) LastEnd(context.Context) (*time.Time, error) { return nil, nil }

func (noDigest) ImportOnce(context.Context, *time.Time) (bool, error) { return false, nil }

type noMemories struct{}

func (noMemories) ListBySourceAdvice(context.Context, []int64) ([]memory.Memory, error) {
	return nil, nil
}

type noRecords struct{}

func (noRecords) Find(int64, *string, int64) (domain.Record, bool, error) {
	return domain.Record{}, false, nil
}

type idleBrain struct{}

func (idleBrain) Busy(int64) bool { return false }

func (idleBrain) WhileIdle(_ int64, act func() error) (bool, error) { return true, act() }

func (idleBrain) SendReply(context.Context, int64, *int64, int64, string) (int64, error) {
	return 0, domain.ErrDiscussionUnavailable
}

func (idleBrain) Enqueue(int64, *int64, int64, string) error { return domain.ErrDiscussionUnavailable }

// Feature: 主動建議
//
//	Scenario: GET /api/inbox 在通知已送出、送達尚未記錄時，等記錄完成才回應，並列出該建議（go-console-apis: Readers wait for in-flight advice delivery）
//	  Given 通知已送到 Telegram，但記錄送達的寫入被卡住
//	  When 清單讀取走到「等送達」之後才放行記錄
//	  Then 清單回應包含該建議，狀態為 sent
func Test_AdviceReaders_ListWaitsForTheDeliveryInFlight(t *testing.T) {
	flight := startInFlight(t)
	var settings settingsdomain.Repository = &fake.Settings{Result: settingsdomain.LoadResult{State: settingsdomain.LoadStateLoaded, Config: flight.fixture.config}}
	list := query.NewListInbox(settings, noCandidates{}, noDigest{}, flight.readers, noMemories{}, func() time.Time { return flight.fixture.now })

	listing := read(t, flight, func(ctx context.Context) query.Listing {
		listing, err := list.Handle(ctx)
		if err != nil {
			t.Error(err)
		}
		return listing
	})

	if len(listing.Advice) != 1 || listing.Advice[0].Status != domain.AdviceSent {
		t.Fatalf("advice listed = %+v", listing.Advice)
	}
}

// Feature: 主動建議
//
//	Scenario: 使用者在通知送出、送達尚未記錄時按下按鈕，等記錄完成才回應，看得到該建議而不是回「已失效」（go-console-apis: Readers wait for in-flight advice delivery）
//	  Given 通知已送到主場，但記錄送達的寫入被卡住
//	  When 按鈕回呼走到「等送達」之後才放行記錄（advice:done）
//	  Then 回答是「尚未加入待辦」，不是「這個按鈕已失效」
func Test_AdviceReaders_ButtonWaitsForTheDeliveryInFlight(t *testing.T) {
	flight := startInFlight(t)
	notice := flight.fixture.chat.notices()[0]
	pressed := telegram.CallbackQuery{ID: "cb", From: telegram.User{ID: 42}, Data: "advice:done:1", Message: &telegram.Message{MessageID: notice.id, Chat: telegram.Chat{ID: homeChatID}}}
	allowlist := telegram.NewAllowlist(settingsdomain.ChatConfig{Allowed: map[int64]settingsdomain.ChatAccess{homeChatID: {UserIDs: []int64{42}}}})
	buttons := &inbox.Buttons{Advice: flight.readers, AdviceAccept: &adviceAcceptFake{}}
	bot := &botFake{}

	answers := read(t, flight, func(ctx context.Context) []string {
		buttons.Handle(ctx, bot, allowlist, pressed)
		return bot.answers
	})

	if len(answers) != 1 || answers[0] != "尚未加入待辦" {
		t.Fatalf("answers = %q", answers)
	}
}

// Feature: 主動建議
//
//	Scenario: 控制台把建議加入待辦時，若送達尚未記錄就等記錄完成，不回「狀態不符」（go-console-apis: Readers wait for in-flight advice delivery）
//	  Given 通知已送出但送達尚未記錄；來源訊息已不在聊天檔裡
//	  When 加入待辦走到「等送達」之後才放行記錄
//	  Then 結果是來源遺失（AdviceSourceMissing），不是狀態不符（AdviceInvalidState）
func Test_AdviceReaders_AcceptWaitsForTheDeliveryInFlight(t *testing.T) {
	flight := startInFlight(t)
	accept := command.NewAcceptAdvice(flight.readers, noCandidates{}, noRecords{}, nil, func() time.Time { return flight.fixture.now })

	accepted := read(t, flight, func(ctx context.Context) command.AdviceAccepted {
		accepted, err := accept.Handle(ctx, 1)
		if err != nil {
			t.Error(err)
		}
		return accepted
	})

	if accepted.Outcome != command.AdviceSourceMissing {
		t.Fatalf("outcome = %v, want source missing", accepted.Outcome)
	}
}

// Feature: 主動建議
//
//	Scenario: 控制台讀討論串時，若送達尚未記錄就等記錄完成再讀（go-console-apis: Readers wait for in-flight advice delivery）
//	  Given 通知已送出但送達尚未記錄
//	  When 讀討論串走到「等送達」之後才放行記錄
//	  Then 讀到該建議的討論串，沒有錯誤
func Test_AdviceReaders_ThreadWaitsForTheDeliveryInFlight(t *testing.T) {
	flight := startInFlight(t)
	thread := command.NewGetAdviceThread(flight.readers, idleBrain{})

	err := read(t, flight, func(ctx context.Context) error {
		_, err := thread.Handle(ctx, 1)
		return err
	})

	if err != nil {
		t.Fatalf("thread: %v", err)
	}
}

// Feature: 主動建議
//
//	Scenario: 回覆通知時解析回覆目標，等送達記錄完成才找建議（go-console-apis: Readers wait for in-flight advice delivery）
//	  Given 通知已送出但送達尚未記錄
//	  When 使用者回覆通知，走到「等送達」之後才放行記錄
//	  Then 找得到建議，且建議已是 sent
func Test_AdviceReaders_ReplyTargetWaitsForTheDeliveryInFlight(t *testing.T) {
	flight := startInFlight(t)
	notice := flight.fixture.chat.notices()[0]
	discussion := &inbox.Discussion{Repo: flight.readers, Delivery: flight.probe, Now: func() time.Time { return flight.fixture.now }}

	type outcome struct {
		advice domain.AdviceBatch
		found  bool
	}
	got := read(t, flight, func(ctx context.Context) outcome {
		advice, found := discussion.Resolve(ctx, replyTo(strconv.FormatInt(notice.id, 10), nil, "5000", "補一句"))
		return outcome{advice, found}
	})

	if !got.found || got.advice.Status != domain.AdviceSent {
		t.Fatalf("found %v, advice %+v", got.found, got.advice)
	}
}
