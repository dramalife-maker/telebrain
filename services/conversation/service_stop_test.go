package conversation

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"telebrain/application/session/command"
	"telebrain/application/session/query"
	sessionfake "telebrain/application/session/unit_test/fake"
	todofake "telebrain/application/todo/unit_test/fake"
	"telebrain/domain/agent"
	"telebrain/domain/agenthome"
	"telebrain/domain/relay"
	settingsdomain "telebrain/domain/settings"
	"telebrain/services/telegram"
)

// stuckSession is an agent session whose turn never ends until it is closed.
type stuckSession struct {
	started chan struct{}
	closed  chan struct{}
	once    sync.Once
}

func (session *stuckSession) ID() string { return "stuck-1" }

func (session *stuckSession) Prompt(ctx context.Context, _ string) (agent.Finished, error) {
	session.once.Do(func() { close(session.started) })
	select {
	case <-session.closed:
		return agent.Finished{}, context.Canceled
	case <-ctx.Done():
		return agent.Finished{}, ctx.Err()
	}
}

func (session *stuckSession) Cancel(context.Context) error { return nil }

func (session *stuckSession) Close(context.Context) error {
	select {
	case <-session.closed:
	default:
		close(session.closed)
	}
	return nil
}

type stuckBackend struct{ session *stuckSession }

func (backend *stuckBackend) Open(context.Context, agent.OpenOptions) (agent.Session, error) {
	return backend.session, nil
}

func (backend *stuckBackend) Resume(context.Context, string, agent.OpenOptions) (agent.Session, error) {
	return backend.session, nil
}

type stuckResolver struct{ backend *stuckBackend }

func (resolver stuckResolver) Resolve(context.Context, string) (agent.Resolved, error) {
	return agent.Resolved{Backend: resolver.backend}, nil
}

// fakeBotAPI answers getUpdates with one message from the admin, then with nothing.
func fakeBotAPI(t *testing.T) *httptest.Server {
	t.Helper()
	var once sync.Once
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		method := request.URL.Path[strings.LastIndex(request.URL.Path, "/")+1:]
		switch method {
		case "getUpdates":
			updates := []map[string]any{}
			once.Do(func() {
				updates = append(updates, map[string]any{"update_id": 1, "message": map[string]any{
					"message_id": 10, "chat": map[string]any{"id": 7, "type": "private"}, "from": map[string]any{"id": 7}, "text": "ping",
				}})
			})
			if len(updates) == 0 {
				select {
				case <-request.Context().Done():
				case <-time.After(300 * time.Millisecond):
				}
			}
			_ = json.NewEncoder(writer).Encode(map[string]any{"ok": true, "result": updates})
		case "sendMessage":
			_, _ = writer.Write([]byte(`{"ok":true,"result":{"message_id":55}}`))
		default:
			_, _ = writer.Write([]byte(`{"ok":true,"result":true}`))
		}
	}))
	t.Cleanup(server.Close)
	return server
}

// Feature: 結束時收工
//
//	Scenario: 結束時有回合進行中，不等一分鐘就關閉 session 並返回（go-desktop-shell: Graceful shutdown from tray）
//	  Given 運行中的對話服務，管理員的一則訊息讓 agent 回合卡住
//	  When 取消服務的 context（行程要結束）並呼叫停止函式
//	  Then 停止函式在遠短於 drain 上限的時間內返回，卡住的 agent session 被關閉
func Test_Service_Stop_WhileATurnIsRunning_ClosesSessionsPromptly(t *testing.T) {
	session := &stuckSession{started: make(chan struct{}), closed: make(chan struct{})}
	repository := sessionfake.NewSessions()
	service := NewService(stuckResolver{&stuckBackend{session}},
		query.NewGetSession(repository), command.NewUpsertSession(repository, &todofake.Publisher{}, time.Now),
		relay.New(), nil, nil, MemoryCommands{}, ProjectCommands{}, nil, nil, nil, Downloads{}, NewMemoryNotifier(), Workdir(t.TempDir()), nil, nil, HeartbeatSetup{}, FollowupSetup{}, agenthome.Homes{DatabasePath: filepath.Join(t.TempDir(), "telebrain.db")})
	config := settingsdomain.NewFirstRunConfig()
	config.Chat.AdminID = 7
	config.Chat.Allowed = map[int64]settingsdomain.ChatAccess{7: {UserIDs: []int64{7}}}
	config.Brain.Agent = "stuck"
	stuckID := int64(1)
	config.Agents = map[string]settingsdomain.AgentConfig{"stuck": {ID: &stuckID, ProviderID: 1, Enabled: true}}
	server := fakeBotAPI(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	stop := service.Start(ctx, config, telegram.NewClient(server.URL, "123:token"), "bot")
	select {
	case <-session.started:
	case <-time.After(10 * time.Second):
		t.Fatal("the turn did not start")
	}

	cancel()
	begun := time.Now()
	stop()

	if elapsed := time.Since(begun); elapsed > 15*time.Second {
		t.Fatalf("stop took %v", elapsed)
	}
	select {
	case <-session.closed:
	default:
		t.Fatal("the stuck session was not closed")
	}
}
