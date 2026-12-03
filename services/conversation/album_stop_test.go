package conversation

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"telebrain/application/session/command"
	"telebrain/application/session/query"
	sessionfake "telebrain/application/session/unit_test/fake"
	todofake "telebrain/application/todo/unit_test/fake"
	"telebrain/domain/agenthome"
	"telebrain/domain/relay"
	settingsdomain "telebrain/domain/settings"
	"telebrain/services/telegram"
)

// albumBotAPI answers the first getUpdates with one album photo from the admin; polledAgain is closed by the second
// call, when that update has been handled.
func albumBotAPI(t *testing.T, polledAgain chan struct{}) *httptest.Server {
	t.Helper()
	var polls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		switch request.URL.Path[strings.LastIndex(request.URL.Path, "/")+1:] {
		case "getUpdates":
			updates := []map[string]any{}
			switch polls.Add(1) {
			case 1:
				updates = append(updates, map[string]any{"update_id": 1, "message": map[string]any{
					"message_id": 10, "chat": map[string]any{"id": 7, "type": "private"}, "from": map[string]any{"id": 7},
					"media_group_id": "A", "photo": []any{map[string]any{"file_id": "P", "file_unique_id": "U", "width": 1, "height": 1}},
				}})
			case 2:
				close(polledAgain)
				fallthrough
			default:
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
//	Scenario: 停止時還在收集的相簿交給大腦（telegram-document-upload: Document Attachment Ingestion）
//	  Given 運行中的對話服務剛收到一則相簿照片，約 2 秒的等待還沒到
//	  When 呼叫停止函式
//	  Then 停止函式返回時，該相簿的回合已經開了 agent session
func Test_Service_Stop_DeliversThePendingAlbum(t *testing.T) {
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
	polledAgain := make(chan struct{})
	server := albumBotAPI(t, polledAgain)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	stop := service.Start(ctx, config, telegram.NewClient(server.URL, "123:token"), "bot")
	select {
	case <-polledAgain:
	case <-time.After(10 * time.Second):
		t.Fatal("the album update was not polled")
	}

	cancel()
	stop()

	select {
	case <-session.started:
	default:
		t.Fatal("the pending album was not delivered before stop returned")
	}
}
