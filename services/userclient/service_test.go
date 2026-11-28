package userclient_test

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"telebrain/application/userclient/unit_test/fake"
	settingsdomain "telebrain/domain/settings"
	"telebrain/domain/userclient"
	service "telebrain/services/userclient"
)

type disabler struct{ calls int }

func (disabled *disabler) Handle(context.Context) error { disabled.calls++; return nil }

func configured(valid bool) (*fake.Settings, fake.Sessions) {
	config := settingsdomain.NewFirstRunConfig()
	config.Inbox.UserClientConfigured = true
	return &fake.Settings{Result: settingsdomain.LoadResult{State: settingsdomain.LoadStateLoaded, Config: config}}, fake.Sessions{IsValid: valid}
}

func newService(settings *fake.Settings, sessions fake.Sessions, list *connections, record *recorder, disabled *disabler) *service.Service {
	return &service.Service{
		Connect: list.connect, Consumer: record, Hub: userclient.NewHub(), Settings: settings, Sessions: sessions, SessionPath: "x.session", Disabler: disabled,
		Options: service.Options{Idle: time.Second, ReconnectBackoff: time.Millisecond, FailureBackoff: time.Millisecond},
	}
}

// Feature: 使用者帳號收訊服務
//
//	Scenario: 已設定且有有效 session 時收訊並把訊息交給下游；stop 結束任務並放掉連線（go-user-client: Long-lived receive produces observed messages）
//	  Given 已設定、session 有效、給一則訊息的連線
//	  When Start、等下游收到、stop
//	  Then 下游收到訊息；stop 返回後來源已關閉；沒有停用與告警
func Test_Service_ReceivesWhenConfigured_StopsOnDemand(t *testing.T) {
	settings, sessions := configured(true)
	source := &fakeSource{script: []step{message(1)}}
	record, disabled := &recorder{}, &disabler{}
	running := newService(settings, sessions, &connections{results: []any{source}}, record, disabled)
	alerts := 0

	stop := running.Start(t.Context(), func(context.Context) { alerts++ })
	waitUntil(t, "the message", func() bool { return len(record.seen()) == 1 })
	stop()

	if !source.closed.Load() || disabled.calls != 0 || alerts != 0 {
		t.Fatalf("closed %v, disabled %d, alerts %d", source.closed.Load(), disabled.calls, alerts)
	}
}

// Feature: 使用者帳號收訊服務
//
//	Scenario: 未設定、session 無效或設定讀不到時不連線（go-user-client: Long-lived receive produces observed messages）
//	  Given 未設定；session 無效；設定讀取失敗
//	  When Start 後 stop
//	  Then 都沒有連線
func Test_Service_DoesNotConnectWithoutAValidConfiguration(t *testing.T) {
	unconfigured, valid := configured(true)
	unconfigured.Result.Config.Inbox.UserClientConfigured = false
	invalidSession, sessionless := configured(false)
	broken, working := configured(true)
	broken.LoadError = errors.New("database is locked")
	cases := map[string]struct {
		settings *fake.Settings
		sessions fake.Sessions
	}{"not configured": {unconfigured, valid}, "no session": {invalidSession, sessionless}, "settings unreadable": {broken, working}}

	for name, testCase := range cases {
		list := &connections{}
		running := newService(testCase.settings, testCase.sessions, list, &recorder{}, &disabler{})

		running.Start(t.Context(), func(context.Context) {})()

		if list.count() != 0 {
			t.Errorf("%s: connected %d times", name, list.count())
		}
	}
}

// Feature: 使用者帳號收訊服務
//
//	Scenario: 預算用盡時透過 Disabler 停用並告警一次（go-user-client: Long-lived receive produces observed messages）
//	  Given 連線一直失敗
//	  When Start
//	  Then Disabler 被呼叫一次、告警一次
func Test_Service_DisablesAndAlertsWhenTheSessionIsLost(t *testing.T) {
	settings, sessions := configured(true)
	disabled := &disabler{}
	list := &connections{results: []any{errors.New("down"), errors.New("down"), errors.New("down")}}
	alerts := make(chan struct{}, 4)
	running := newService(settings, sessions, list, &recorder{}, disabled)

	stop := running.Start(t.Context(), func(context.Context) { alerts <- struct{}{} })
	select {
	case <-alerts:
	case <-time.After(10 * time.Second):
		t.Fatal("no alert")
	}
	stop()

	if disabled.calls != 1 || len(alerts) != 0 {
		t.Fatalf("disabled %d, extra alerts %d", disabled.calls, len(alerts))
	}
}

// Feature: 使用者帳號收訊服務
//
//	Scenario: 憑證取自已存的設定；缺少時回錯誤（go-user-client: Long-lived receive produces observed messages）
//	  Given 有 api_id 與 api_hash 的設定；沒有的設定
//	  When 讀憑證
//	  Then 前者回傳兩者；後者回錯誤
func Test_SettingsCredentials(t *testing.T) {
	settings, _ := configured(true)
	apiID := int32(777)
	settings.Result.Config.Inbox.UserClientAPIID, settings.Result.Config.Inbox.UserClientAPIHash = &apiID, "hash"
	empty, _ := configured(true)

	id, hash, err := service.SettingsCredentials(settings)(t.Context())
	_, _, missing := service.SettingsCredentials(empty)(t.Context())

	if err != nil || id != 777 || hash != "hash" || missing == nil {
		t.Fatalf("credentials %d %q %v, missing %v", id, hash, err, missing)
	}
}

// Feature: 使用者帳號收訊服務
//
//	Scenario: 一則觀測訊息依序交給每個下游（go-inbox-capture: Inbox capture parity）
//	  Given 兩個記錄用的下游
//	  When 觀測一則訊息
//	  Then 兩個下游各收到一次，且順序與清單一致
func Test_Consumers_HandEveryMessageToEachConsumerInOrder(t *testing.T) {
	var order []string
	named := func(name string) userclient.Consumer {
		return consumerFunc(func(context.Context, userclient.Observed) { order = append(order, name) })
	}

	service.Consumers{named("log"), named("capture")}.Observe(t.Context(), userclient.Observed{MessageID: 1})

	if len(order) != 2 || order[0] != "log" || order[1] != "capture" {
		t.Fatalf("order %v", order)
	}
}

type consumerFunc func(context.Context, userclient.Observed)

func (handle consumerFunc) Observe(ctx context.Context, message userclient.Observed) {
	handle(ctx, message)
}

// Feature: 使用者帳號收訊服務
//
//	Scenario: 測試 feed 模式下沒有 session 也收訊，但 user_client_configured 為假時不收訊（go-inbox-capture: Inbox test feed parity）
//	  Given feed 覆寫；已設定但沒有有效 session；未設定
//	  When Start
//	  Then 前者收到訊息；後者不連線
func Test_Service_FeedOverride_NeedsNoSession(t *testing.T) {
	settings, sessions := configured(false)
	record := &recorder{}
	running := newService(settings, sessions, &connections{results: []any{&fakeSource{script: []step{message(1)}}}}, record, &disabler{})
	running.FeedOverride = true
	stop := running.Start(t.Context(), func(context.Context) {})
	waitUntil(t, "the message", func() bool { return len(record.seen()) == 1 })
	stop()

	off, offSessions := configured(false)
	off.Result.Config.Inbox.UserClientConfigured = false
	list := &connections{}
	disabledRunning := newService(off, offSessions, list, &recorder{}, &disabler{})
	disabledRunning.FeedOverride = true
	disabledRunning.Start(t.Context(), func(context.Context) {})()

	if list.count() != 0 {
		t.Fatalf("connected %d times while not configured", list.count())
	}
}

// observedSettings counts the loads that have returned.
type observedSettings struct {
	*fake.Settings
	loads atomic.Int32
}

func (settings *observedSettings) Load(ctx context.Context) (settingsdomain.LoadResult, error) {
	result, err := settings.Settings.Load(ctx)
	settings.loads.Add(1)
	return result, err
}

// Feature: 使用者帳號收訊服務
//
//	Scenario: 啟動時還沒登入，登入完成後不重啟就開始收訊（setup-wizard: Inbox wizard step）
//	  Given 啟動時 user client 未設定，收訊任務已讀過這份設定
//	  When 設定改為已設定並通知登入完成
//	  Then 開始連線並收到訊息
func Test_Service_StartsReceiving_AfterALogin(t *testing.T) {
	stored, sessions := configured(true)
	loggedIn := stored.Result.Config
	stored.Result.Config.Inbox.UserClientConfigured = false
	settings := &observedSettings{Settings: stored}
	record, list := &recorder{}, &connections{results: []any{&fakeSource{script: []step{message(1)}}}}
	running := newService(stored, sessions, list, record, &disabler{})
	running.Settings = settings
	stop := running.Start(t.Context(), func(context.Context) {})
	defer stop()
	waitUntil(t, "the first look at the settings", func() bool { return settings.loads.Load() >= 1 })
	connectedBeforeLogin := list.count()

	_ = stored.Save(t.Context(), loggedIn)
	running.Hub.NoteLogin()

	waitUntil(t, "the message", func() bool { return len(record.seen()) == 1 })
	if connectedBeforeLogin != 0 {
		t.Fatalf("connected %d times before the login", connectedBeforeLogin)
	}
}

// Feature: 使用者帳號收訊服務
//
//	Scenario: 收訊中重新登入時換用新的連線
//	  Given 收訊中
//	  When 通知登入完成
//	  Then 舊連線關閉、開新連線並收到新連線的訊息；stop 後新連線也關閉
func Test_Service_ReconnectsOnANewSession_AfterARelogin(t *testing.T) {
	settings, sessions := configured(true)
	first, second := &fakeSource{script: []step{message(1)}}, &fakeSource{script: []step{message(2)}}
	record, list := &recorder{}, &connections{results: []any{first, second}}
	running := newService(settings, sessions, list, record, &disabler{})
	stop := running.Start(t.Context(), func(context.Context) {})
	waitUntil(t, "the first message", func() bool { return len(record.seen()) == 1 })

	running.Hub.NoteLogin()
	waitUntil(t, "the second message", func() bool { return len(record.seen()) == 2 })
	closedBeforeStop := first.closed.Load()
	stop()

	if !closedBeforeStop || !second.closed.Load() || list.count() != 2 {
		t.Fatalf("first closed %v, second closed %v, connections %d", closedBeforeStop, second.closed.Load(), list.count())
	}
}

// Feature: 使用者帳號收訊服務
//
//	Scenario: 登入通知只喚醒之後才開始等的那一次
//	  Given 一個 hub
//	  When 取得下一次登入的 channel 後通知一次
//	  Then 先前取得的 channel 已關閉；通知後新取得的 channel 仍開著；沒有人等時通知不會卡住
func Test_Hub_NextLogin_ClosesOnTheFollowingLogin(t *testing.T) {
	hub := userclient.NewHub()
	hub.NoteLogin()
	before := hub.NextLogin()

	hub.NoteLogin()
	after := hub.NextLogin()

	closed := func(channel <-chan struct{}) bool {
		select {
		case <-channel:
			return true
		default:
			return false
		}
	}
	if !closed(before) || closed(after) {
		t.Fatalf("before closed %v, after closed %v", closed(before), closed(after))
	}
}
