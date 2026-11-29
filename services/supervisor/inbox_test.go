package supervisor_test

import (
	"context"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	settingsdomain "telebrain/domain/settings"
	"telebrain/services/telegram"
)

// recordingInbox is an InboxStarter that records its starts and stops and the home it was given.
type recordingInbox struct {
	mutex  sync.Mutex
	events []string
	groups []int64
	client *telegram.Client
	// startDelay is how long Start takes to return after the start is recorded.
	startDelay time.Duration
}

func (starter *recordingInbox) Start(_ context.Context, config settingsdomain.Config, client *telegram.Client) func() {
	defer time.Sleep(starter.startDelay)
	starter.mutex.Lock()
	defer starter.mutex.Unlock()
	starter.events = append(starter.events, "start")
	starter.groups = append(starter.groups, config.Chat.GroupID)
	starter.client = client
	return func() {
		starter.mutex.Lock()
		defer starter.mutex.Unlock()
		starter.events = append(starter.events, "stop")
	}
}

func (starter *recordingInbox) snapshot() string {
	starter.mutex.Lock()
	defer starter.mutex.Unlock()
	return strings.Join(starter.events, ",")
}

func (starter *recordingInbox) waitFor(t *testing.T, want string) {
	t.Helper()
	deadline := time.Now().Add(waitTimeout)
	for time.Now().Before(deadline) {
		if starter.snapshot() == want {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("inbox events %q, want %q", starter.snapshot(), want)
}

// waitForRunningLoop returns once running mode waits for apply requests, which is after its greeting was sent. It
// asks for an apply that is rejected, because only that loop answers one: the stored settings name a port that is
// taken before the apply. The stored port stays changed.
func waitForRunningLoop(t *testing.T, instance *harness, base string) {
	t.Helper()
	port := reservePort(t)
	requestJSON[okBody](t, instance, http.MethodPut, base+"/settings/api/config", buildSettingsConfig(port))
	taken, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	if err != nil {
		t.Fatal(err)
	}
	defer taken.Close()
	if applied := requestJSON[okBody](t, instance, http.MethodPost, base+"/settings/api/apply", nil); applied.OK {
		t.Fatal("an apply to a taken port was accepted")
	}
}

// Feature: 收件匣 digest 由 supervisor 管理
//
//	Scenario: Telegram 連上後啟動 digest 並帶著 bot client 與目前設定，套用設定時先停再啟，取消時停止；Telegram 連不上時不啟動（go-inbox-candidates: Digest and inbox API parity）
//	  Given 執行中的 supervisor 與 inbox 啟動器；另一個 getMe 失敗的 supervisor
//	  When 進入 running、再 apply 一次、取消；另一個設定並 apply
//	  Then 事件依序為 start、stop、start、stop，啟動時拿到 bot client 與設定的主場群組；getMe 失敗的那個從未啟動
func Test_Supervisor_StartsTheInboxAfterTelegram(t *testing.T) {
	starter := &recordingInbox{}
	// a slow greeting: the inbox has started long before running mode is ready
	slow := newFakeTelegram(t, true)
	slow.sendDelay = 300 * time.Millisecond
	instance := startSupervisorFull(t, slow.server.URL, nil, nil, nil, starter)
	base := startRunning(t, instance)
	starter.waitFor(t, "start")

	requestJSON[okBody](t, instance, http.MethodPost, base+"/settings/api/apply", nil)
	starter.waitFor(t, "start,stop,start")
	waitForRunningLoop(t, instance, base)
	instance.cancel()
	select {
	case err := <-instance.runResult:
		if err != nil {
			t.Fatalf("Run returned %v", err)
		}
	case <-time.After(waitTimeout):
		t.Fatal("Run did not stop")
	}
	starter.waitFor(t, "start,stop,start,stop")

	failing := &recordingInbox{}
	rejected := startSupervisorFull(t, newFakeTelegram(t, false).server.URL, nil, nil, nil, failing)
	setupBase := rejected.waitSetupBase(t)
	requestJSON[okBody](t, rejected, http.MethodPut, setupBase+"/settings/api/config", buildSettingsConfig(reservePort(t)))
	requestJSON[okBody](t, rejected, http.MethodPost, setupBase+"/settings/api/apply", nil)
	select {
	case <-rejected.runResult:
	case <-time.After(waitTimeout):
		t.Fatal("Run did not stop after getMe failed")
	}

	starter.mutex.Lock()
	defer starter.mutex.Unlock()
	if starter.client == nil || len(starter.groups) != 2 || failing.snapshot() != "" {
		t.Fatalf("client %v, groups %v, failing starter events %q", starter.client, starter.groups, failing.snapshot())
	}
}

// Feature: 啟動預檢
//
//	Scenario: forum 群組裡 bot 不是管理員時啟動中止：不問候、不啟動 digest、Run 結束；非 forum 群組只警告、照常啟動（go-remaining-parity: Group id preflight and browser launch parity）
//	  Given group_id 是 forum 而 bot 只是一般成員的 Telegram；另一個 group_id 是非 forum 群組的 Telegram
//	  When 進入 running
//	  Then 前者 Run 結束、沒有 sendMessage、digest 從未啟動；後者照常啟動並送出問候
func Test_Supervisor_Preflight_AbortsOnAForumWithoutRights(t *testing.T) {
	denied := newFakeTelegram(t, true)
	denied.getChat = `{"ok":true,"result":{"id":-1001,"type":"supergroup","is_forum":true}}`
	denied.getChatMember = `{"ok":true,"result":{"status":"member"}}`
	blockedInbox := &recordingInbox{}
	rejected := startSupervisorFull(t, denied.server.URL, nil, nil, nil, blockedInbox)
	setupBase := rejected.waitSetupBase(t)
	requestJSON[okBody](t, rejected, http.MethodPut, setupBase+"/settings/api/config", buildSettingsConfig(reservePort(t)))
	requestJSON[okBody](t, rejected, http.MethodPost, setupBase+"/settings/api/apply", nil)
	select {
	case <-rejected.runResult:
	case <-time.After(waitTimeout):
		t.Fatal("Run did not stop after the preflight failed")
	}

	plain := newFakeTelegram(t, true)
	plain.getChat = `{"ok":true,"result":{"id":-100,"type":"supergroup"}}`
	plain.getChatMember = `{"ok":true,"result":{"status":"member"}}`
	// a slow inbox start: its start is seen long before the greeting is sent
	startedInbox := &recordingInbox{startDelay: 300 * time.Millisecond}
	running := startSupervisorFull(t, plain.server.URL, nil, nil, nil, startedInbox)
	startRunning(t, running)
	startedInbox.waitFor(t, "start")
	for deadline := time.Now().Add(waitTimeout); plain.countMethod("sendMessage") == 0 && time.Now().Before(deadline); {
		time.Sleep(20 * time.Millisecond)
	}

	if denied.countMethod("sendMessage") != 0 || blockedInbox.snapshot() != "" || plain.countMethod("sendMessage") == 0 {
		t.Fatalf("denied sends %d, blocked inbox %q, plain sends %d", denied.countMethod("sendMessage"), blockedInbox.snapshot(), plain.countMethod("sendMessage"))
	}
}
