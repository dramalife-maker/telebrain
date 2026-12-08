package userclient_test

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"telebrain/domain/userclient"
	service "telebrain/services/userclient"
)

// step is one answer of a fake source to Next.
type step struct {
	item userclient.Item
	err  error
}

func message(id int64) step {
	text := "m"
	return step{item: userclient.Item{Message: &userclient.Observed{MessageID: id, ChatID: 1, Text: &text}}}
}

var (
	heartbeat = step{}
	stalled   = step{err: &userclient.StallError{Idle: time.Second}}
	ended     = step{err: userclient.ErrStreamEnded}
	failed    = step{err: errors.New("connection reset")}
)

// fakeSource answers Next from a script and then waits for the context.
type fakeSource struct {
	script      []step
	operatorErr error
	dialogs     []userclient.Dialog
	// holdDialogs makes Dialogs wait for the context.
	holdDialogs bool
	// pollAfterScript makes Next return a heartbeat every few milliseconds once the script is used up.
	pollAfterScript bool
	nextCalls       atomic.Int32
	closed          atomic.Bool
}

func (source *fakeSource) Operator(context.Context) (userclient.Operator, error) {
	return userclient.Operator{UserID: 42}, source.operatorErr
}

func (source *fakeSource) Dialogs(ctx context.Context) ([]userclient.Dialog, error) {
	if source.holdDialogs {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	return source.dialogs, nil
}

func (source *fakeSource) Next(ctx context.Context, _ time.Duration) (userclient.Item, error) {
	index := int(source.nextCalls.Add(1)) - 1
	if index < len(source.script) {
		return source.script[index].item, source.script[index].err
	}
	if source.pollAfterScript {
		select {
		case <-ctx.Done():
			return userclient.Item{}, ctx.Err()
		case <-time.After(5 * time.Millisecond):
			return userclient.Item{}, nil
		}
	}
	<-ctx.Done()
	return userclient.Item{}, ctx.Err()
}

func (source *fakeSource) Close() { source.closed.Store(true) }

// connections hands out the scripted connections in order, then keeps handing out idle sources.
type connections struct {
	mutex   sync.Mutex
	results []any
	calls   int
}

func (list *connections) connect(context.Context) (userclient.Source, error) {
	list.mutex.Lock()
	defer list.mutex.Unlock()
	index := list.calls
	list.calls++
	if index >= len(list.results) {
		return &fakeSource{}, nil
	}
	switch typed := list.results[index].(type) {
	case error:
		return nil, typed
	case *fakeSource:
		return typed, nil
	default:
		return nil, errors.New("bad script")
	}
}

func (list *connections) count() int {
	list.mutex.Lock()
	defer list.mutex.Unlock()
	return list.calls
}

// recorder is the consumer, the disable callback and the alert of a receiver.
type recorder struct {
	mutex    sync.Mutex
	messages []int64
	disabled int
	alerts   int
	ready    atomic.Bool
	// gate, when set, blocks the consumer until it is closed.
	gate chan struct{}
}

func (record *recorder) Observe(_ context.Context, observed userclient.Observed) {
	if record.gate != nil {
		<-record.gate
	}
	record.mutex.Lock()
	defer record.mutex.Unlock()
	record.messages = append(record.messages, observed.MessageID)
}

func (record *recorder) seen() []int64 {
	record.mutex.Lock()
	defer record.mutex.Unlock()
	return append([]int64(nil), record.messages...)
}

func (record *recorder) counts() (disabled, alerts int) {
	record.mutex.Lock()
	defer record.mutex.Unlock()
	return record.disabled, record.alerts
}

func newReceiver(list *connections, record *recorder, hub *userclient.Hub) *service.Receiver {
	record.ready.Store(true)
	return &service.Receiver{
		Connect: list.connect, Consumer: record, Hub: hub,
		Ready:   func(context.Context) bool { return record.ready.Load() },
		Disable: func(context.Context) error { record.mutex.Lock(); record.disabled++; record.mutex.Unlock(); return nil },
		Alert:   func(context.Context) { record.mutex.Lock(); record.alerts++; record.mutex.Unlock() },
		Options: service.Options{Idle: time.Second, ReconnectBackoff: time.Millisecond, FailureBackoff: time.Millisecond, QueueCapacity: 100},
	}
}

// runInBackground starts the receiver and returns a function that waits for it to return.
func runInBackground(t *testing.T, receiver *service.Receiver) (cancel context.CancelFunc, done func()) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		receiver.Run(ctx)
	}()
	return cancel, func() {
		select {
		case <-finished:
		case <-time.After(10 * time.Second):
			t.Fatal("the receiver did not stop")
		}
	}
}

func waitUntil(t *testing.T, what string, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if condition() {
			return
		}
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

// Feature: 使用者帳號收訊
//
//	Scenario: 觀測訊息依序交給下游，心跳只更新進度；收訊期間 receive_active 為真、對話清單可讀，結束後兩者清空，關閉時來源被關掉（go-user-client: Long-lived receive produces observed messages）
//	  Given 依序給訊息 1、心跳、訊息 2 的來源，對話清單有一筆
//	  When 收訊、等下游收到兩則、取消
//	  Then 下游依序收到 1、2；收訊中 receive_active 為真、last_update_at 有值、對話清單有一筆；取消後 Run 返回、來源已關閉、receive_active 為假、對話清單清空；沒有停用也沒有告警
func Test_Receiver_DeliversMessagesInOrder_AndCleansUpOnShutdown(t *testing.T) {
	source := &fakeSource{script: []step{message(1), heartbeat, message(2)}, dialogs: []userclient.Dialog{{ChatID: -100}}}
	record, hub := &recorder{}, userclient.NewHub()
	receiver := newReceiver(&connections{results: []any{source}}, record, hub)

	cancel, done := runInBackground(t, receiver)
	waitUntil(t, "two messages", func() bool { return len(record.seen()) == 2 })
	waitUntil(t, "the dialogs", func() bool { return len(hub.Dialogs()) == 1 })
	active, progress := hub.Health().ReceiveActive, hub.Health().LastUpdateAt
	cancel()
	done()

	disabled, alerts := record.counts()
	seen := record.seen()
	if seen[0] != 1 || seen[1] != 2 || !active || progress == nil || !source.closed.Load() || hub.Health().ReceiveActive || len(hub.Dialogs()) != 0 || disabled != 0 || alerts != 0 {
		t.Fatalf("seen %v, active %v, progress %v, closed %v, hub %+v, dialogs %v, disabled %d, alerts %d", seen, active, progress, source.closed.Load(), hub.Health(), hub.Dialogs(), disabled, alerts)
	}
}

// Feature: 使用者帳號收訊
//
//	Scenario: 下游很慢也不擋 update pump，對話清單很慢也不擋 pump（go-user-client: Long-lived receive produces observed messages）
//	  Given 一個卡住的下游、一個永遠不回的對話清單，來源給 10 則訊息
//	  When 收訊
//	  Then 下游還卡住時，來源的 Next 已被呼叫 11 次以上（10 則加一次等待）；放行後下游依序收到 10 則
func Test_Receiver_PumpIsNotBlockedByTheConsumerOrTheDialogs(t *testing.T) {
	var script []step
	for id := int64(1); id <= 10; id++ {
		script = append(script, message(id))
	}
	source := &fakeSource{script: script, holdDialogs: true}
	record, hub := &recorder{gate: make(chan struct{})}, userclient.NewHub()
	receiver := newReceiver(&connections{results: []any{source}}, record, hub)

	cancel, done := runInBackground(t, receiver)
	waitUntil(t, "the pump to take every update", func() bool { return source.nextCalls.Load() >= 11 })
	seenWhileBlocked := len(record.seen())
	close(record.gate)
	waitUntil(t, "ten messages", func() bool { return len(record.seen()) == 10 })
	cancel()
	done()

	if seenWhileBlocked != 0 {
		t.Fatalf("the blocked consumer saw %d messages", seenWhileBlocked)
	}
	for index, id := range record.seen() {
		if id != int64(index+1) {
			t.Fatalf("order %v", record.seen())
		}
	}
}

// Feature: 使用者帳號收訊
//
//	Scenario: idle stall 會重連並計數、不停用也不告警；串流正常結束也重連但不算 stall（go-user-client: Long-lived receive produces observed messages）
//	  Given 第一個來源給訊息後 stall、第二個給訊息後正常結束、第三個給訊息
//	  When 收訊
//	  Then 連線 3 次、下游收到三則、stall 重連計數為 1；沒有停用、沒有告警
func Test_Receiver_ReconnectsAfterAStallAndAfterTheStreamEnds(t *testing.T) {
	list := &connections{results: []any{
		&fakeSource{script: []step{message(1), stalled}},
		&fakeSource{script: []step{message(2), ended}},
		&fakeSource{script: []step{message(3)}},
	}}
	record, hub := &recorder{}, userclient.NewHub()
	receiver := newReceiver(list, record, hub)

	cancel, done := runInBackground(t, receiver)
	waitUntil(t, "three messages", func() bool { return len(record.seen()) == 3 })
	cancel()
	done()

	disabled, alerts := record.counts()
	if list.count() != 3 || hub.Health().StallReconnectCount != 1 || disabled != 0 || alerts != 0 {
		t.Fatalf("connections %d, stalls %d, disabled %d, alerts %d", list.count(), hub.Health().StallReconnectCount, disabled, alerts)
	}
}

// Feature: 使用者帳號收訊
//
//	Scenario: 預算內的連線失敗會恢復、不告警；連續失敗用盡預算才停用、告警一次並停止，之後不再連線（go-user-client: Long-lived receive produces observed messages）
//	  Given 兩次連線失敗後成功的連線；另一組連續三次失敗
//	  When 各自收訊
//	  Then 前者收到訊息、沒有停用與告警；後者連線 3 次後 Run 返回，停用 1 次、告警 1 次
func Test_Receiver_RetryBudget_OnConnectionFailures(t *testing.T) {
	recovering := &connections{results: []any{errors.New("down"), errors.New("down"), &fakeSource{script: []step{message(1)}}}}
	record, hub := &recorder{}, userclient.NewHub()
	cancel, done := runInBackground(t, newReceiver(recovering, record, hub))
	waitUntil(t, "the message after the retries", func() bool { return len(record.seen()) == 1 })
	cancel()
	done()
	disabled, alerts := record.counts()
	if disabled != 0 || alerts != 0 {
		t.Fatalf("a recovered session was disabled %d / alerted %d", disabled, alerts)
	}

	hopeless := &connections{results: []any{errors.New("down"), errors.New("down"), errors.New("down"), &fakeSource{script: []step{message(9)}}}}
	exhausted := &recorder{}
	_, doneExhausted := runInBackground(t, newReceiver(hopeless, exhausted, userclient.NewHub()))
	doneExhausted()

	disabled, alerts = exhausted.counts()
	if hopeless.count() != 3 || disabled != 1 || alerts != 1 || len(exhausted.seen()) != 0 {
		t.Fatalf("connections %d, disabled %d, alerts %d, seen %v", hopeless.count(), disabled, alerts, exhausted.seen())
	}
}

// Feature: 使用者帳號收訊
//
//	Scenario: 串流中的連續失敗用盡預算只告警一次；中間有成功就歸零；取不到登入使用者立即視為預算用盡（go-user-client: Long-lived receive produces observed messages）
//	  Given 失敗、失敗、訊息、失敗、失敗的串流；失敗三次的串流；取不到使用者身份的來源
//	  When 各自收訊
//	  Then 第一個沒有停用與告警；第二個停用 1 次、告警 1 次且 Run 返回；第三個停用 1 次、告警 1 次且 Run 返回
func Test_Receiver_RetryBudget_OnStreamFailures_AndOperatorFailure(t *testing.T) {
	steady := &fakeSource{script: []step{failed, failed, message(1), failed, failed, message(2)}}
	record := &recorder{}
	cancel, done := runInBackground(t, newReceiver(&connections{results: []any{steady}}, record, userclient.NewHub()))
	waitUntil(t, "both messages", func() bool { return len(record.seen()) == 2 })
	cancel()
	done()
	steadyDisabled, steadyAlerts := record.counts()

	failing := &recorder{}
	_, doneFailing := runInBackground(t, newReceiver(&connections{results: []any{&fakeSource{script: []step{failed, failed, failed, message(5)}}}}, failing, userclient.NewHub()))
	doneFailing()
	failingDisabled, failingAlerts := failing.counts()

	unknown := &recorder{}
	_, doneUnknown := runInBackground(t, newReceiver(&connections{results: []any{&fakeSource{operatorErr: errors.New("auth key unregistered")}}}, unknown, userclient.NewHub()))
	doneUnknown()
	unknownDisabled, unknownAlerts := unknown.counts()

	if steadyDisabled != 0 || steadyAlerts != 0 || failingDisabled != 1 || failingAlerts != 1 || len(failing.seen()) != 0 || unknownDisabled != 1 || unknownAlerts != 1 {
		t.Fatalf("steady %d/%d, failing %d/%d seen %v, unknown %d/%d", steadyDisabled, steadyAlerts, failingDisabled, failingAlerts, failing.seen(), unknownDisabled, unknownAlerts)
	}
}

// Feature: 使用者帳號收訊
//
//	Scenario: 條件不成立就不啟動，執行中旗標被關掉就停止且不告警（go-user-client: Long-lived receive produces observed messages）
//	  Given 一開始 user client 未就緒；另一個執行中被停用
//	  When 收訊
//	  Then 前者不連線就返回；後者在下一次檢查時停止、來源被關閉、沒有告警
func Test_Receiver_StopsWhenTheUserClientIsNotReady(t *testing.T) {
	list := &connections{}
	record := &recorder{}
	notReady := newReceiver(list, record, userclient.NewHub())
	notReady.Ready = func(context.Context) bool { return false }
	_, doneNotReady := runInBackground(t, notReady)
	doneNotReady()

	source := &fakeSource{script: []step{message(1), message(2)}, pollAfterScript: true}
	running := &recorder{}
	receiver := newReceiver(&connections{results: []any{source}}, running, userclient.NewHub())
	_, doneRunning := runInBackground(t, receiver)
	waitUntil(t, "a message", func() bool { return len(running.seen()) >= 1 })
	running.ready.Store(false)
	doneRunning()

	disabled, alerts := running.counts()
	if list.count() != 0 || !source.closed.Load() || disabled != 0 || alerts != 0 {
		t.Fatalf("connections %d, closed %v, disabled %d, alerts %d", list.count(), source.closed.Load(), disabled, alerts)
	}
}

// Feature: 使用者帳號收訊
//
//	Scenario: 觀察到的訊息帶聊天名稱時，hub 記下該聊天的名稱，沒有名稱的不記（go-inbox-private-chat-names: Missing chat title is resolved before Advice delivery）
//	  Given 一則聊天 555 名稱「小美」的訊息、一則聊天 556 沒有名稱的訊息
//	  When 收訊
//	  Then hub 查得到 555 叫「小美」，查不到 556
func Test_Receiver_RemembersTheChatTitlesItObserves(t *testing.T) {
	title := "小美"
	named := step{item: userclient.Item{Message: &userclient.Observed{MessageID: 1, ChatID: 555, ChatTitle: &title}}}
	unnamed := step{item: userclient.Item{Message: &userclient.Observed{MessageID: 2, ChatID: 556}}}
	source := &fakeSource{script: []step{named, unnamed}}
	record, hub := &recorder{}, userclient.NewHub()
	receiver := newReceiver(&connections{results: []any{source}}, record, hub)

	cancel, done := runInBackground(t, receiver)
	waitUntil(t, "both messages", func() bool { return len(record.seen()) == 2 })
	got, found := hub.ChatTitle(555)
	_, unnamedFound := hub.ChatTitle(556)
	cancel()
	done()

	if !found || got != "小美" || unnamedFound {
		t.Fatalf("title %q %v, unnamed %v", got, found, unnamedFound)
	}
}

// Feature: 使用者帳號收訊
//
//	Scenario: 連上後記住登入者，斷線後仍保留
//	  Given 來源回報登入者 42
//	  When 收訊啟動後停止
//	  Then Hub 仍回得出該登入者
func Test_Receiver_RemembersTheOperator(t *testing.T) {
	source := &fakeSource{script: []step{message(1)}}
	record, hub := &recorder{}, userclient.NewHub()

	cancel, done := runInBackground(t, newReceiver(&connections{results: []any{source}}, record, hub))
	waitUntil(t, "the message", func() bool { return len(record.seen()) == 1 })
	cancel()
	done()

	if operator := hub.Operator(); operator.UserID != 42 {
		t.Fatalf("operator %+v", operator)
	}
}
