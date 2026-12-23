package conversation

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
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

// buttonsFake records the presses it is given and what the allowlist said about their presser.
type buttonsFake struct {
	mutex    sync.Mutex
	queries  []telegram.CallbackQuery
	admitted []bool
	received chan struct{}
}

func (fake *buttonsFake) HandleButtonPress(_ context.Context, _ *telegram.Client, allowlist *telegram.Allowlist, query telegram.CallbackQuery) {
	fake.mutex.Lock()
	fake.queries = append(fake.queries, query)
	fake.admitted = append(fake.admitted, allowlist.AdmitPresser(query.Message.Chat.ID, query.From.ID))
	fake.mutex.Unlock()
	fake.received <- struct{}{}
}

// Feature: 行內按鈕交給收件匣處理
//
//	Scenario: bot 輪詢到的 callback_query 交給按鈕處理，附上目前設定的允許名單；沒有按鈕處理時被丟棄（go-inbox-candidates: Digest and inbox API parity）
//	  Given 輪詢到一個按鈕按壓的 update，與一個有、一個沒有按鈕處理的對話服務
//	  When 啟動服務
//	  Then 有處理者的服務收到那次按壓（data、按的人、所在訊息），且允許名單認得按的人；沒有處理者的服務不報錯
func Test_Service_RoutesButtonPresses(t *testing.T) {
	var delivered atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		method := request.URL.Path[strings.LastIndex(request.URL.Path, "/")+1:]
		if method != "getUpdates" {
			_, _ = writer.Write([]byte(`{"ok":true,"result":true}`))
			return
		}
		updates := []map[string]any{}
		if delivered.CompareAndSwap(false, true) {
			updates = append(updates, map[string]any{"update_id": 1, "callback_query": map[string]any{
				"id": "cb-1", "from": map[string]any{"id": 7}, "data": "inbox:add:7:_:9",
				"message": map[string]any{"message_id": 55, "chat": map[string]any{"id": 7, "type": "private"}},
			}})
		}
		if len(updates) == 0 {
			select {
			case <-request.Context().Done():
			case <-time.After(200 * time.Millisecond):
			}
		}
		_ = json.NewEncoder(writer).Encode(map[string]any{"ok": true, "result": updates})
	}))
	t.Cleanup(server.Close)
	config := settingsdomain.NewFirstRunConfig()
	config.Chat.AdminID = 7
	config.Chat.Allowed = map[int64]settingsdomain.ChatAccess{7: {UserIDs: []int64{7}}}
	build := func(buttons ButtonHandler) *Service {
		repository := sessionfake.NewSessions()
		return NewService(nil, query.NewGetSession(repository), command.NewUpsertSession(repository, &todofake.Publisher{}, time.Now),
			relay.New(), nil, nil, MemoryCommands{}, ProjectCommands{}, nil, nil, nil, Downloads{}, NewMemoryNotifier(), Workdir(t.TempDir()), buttons, nil, HeartbeatSetup{}, FollowupSetup{}, agenthome.Homes{})
	}
	handler := &buttonsFake{received: make(chan struct{}, 2)}

	stop := build(handler).Start(t.Context(), config, telegram.NewClient(server.URL, "123:token"), "bot")
	select {
	case <-handler.received:
	case <-time.After(10 * time.Second):
		t.Fatal("the press did not arrive")
	}
	stop()
	delivered.Store(false)
	build(nil).Start(t.Context(), config, telegram.NewClient(server.URL, "123:token"), "bot")()

	if len(handler.queries) != 1 || handler.queries[0].Data != "inbox:add:7:_:9" || handler.queries[0].From.ID != 7 || handler.queries[0].Message.MessageID != 55 || !handler.admitted[0] {
		t.Fatalf("presses %+v, admitted %v", handler.queries, handler.admitted)
	}
}
