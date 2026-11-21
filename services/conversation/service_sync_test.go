package conversation

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"telebrain/application/session/command"
	"telebrain/application/session/query"
	sessionfake "telebrain/application/session/unit_test/fake"
	todofake "telebrain/application/todo/unit_test/fake"
	"telebrain/domain/relay"
	settingsdomain "telebrain/domain/settings"
	"telebrain/services/telegram"
	todosyncservice "telebrain/services/todosync"
)

// recordingSync is a SyncStarter that counts starts and stops.
type recordingSync struct {
	started, stopped atomic.Int32
}

func (starter *recordingSync) Start(context.Context, todosyncservice.Options) func() {
	starter.started.Add(1)
	return func() { starter.stopped.Add(1) }
}

// Feature: 待辦同步背景任務
//
//	Scenario: 同步服務隨對話服務啟動，並在共用的停止流程裡收掉（go-todo-sync: Sync engine parity）
//	  Given 帶有同步啟動器的對話服務
//	  When 啟動再停止
//	  Then 同步啟動器被啟動一次、停止一次
func Test_Service_StartsAndStopsTheTodoSync(t *testing.T) {
	repository := sessionfake.NewSessions()
	starter := &recordingSync{}
	service := NewService(stuckResolver{&stuckBackend{&stuckSession{started: make(chan struct{}), closed: make(chan struct{})}}},
		query.NewGetSession(repository), command.NewUpsertSession(repository, &todofake.Publisher{}, time.Now),
		relay.New(), nil, nil, MemoryCommands{}, ProjectCommands{}, nil, nil, nil, Downloads{}, starter, NewMemoryNotifier(), Workdir(t.TempDir()))
	config := settingsdomain.NewFirstRunConfig()
	config.Chat.AdminID = 7
	config.Chat.Allowed = map[int64]settingsdomain.ChatAccess{7: {UserIDs: []int64{7}}}
	config.Brain.Agent = "stuck"
	server := fakeBotAPI(t)

	stop := service.Start(t.Context(), config, telegram.NewClient(server.URL, "123:token"), "bot")
	startedBeforeStop := starter.started.Load()
	stop()

	if startedBeforeStop != 1 || starter.started.Load() != 1 || starter.stopped.Load() != 1 {
		t.Fatalf("started %d, stopped %d", starter.started.Load(), starter.stopped.Load())
	}
}
