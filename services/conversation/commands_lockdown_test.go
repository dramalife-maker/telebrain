package conversation

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	mcpclientcommand "telebrain/application/mcpclient/command"
	"telebrain/cmd/rdbms/migrate"
	"telebrain/database/repository"
	"telebrain/domain/mcpclient"
	"telebrain/services/mcpgateway"

	"pkg/rdbms"
)

// fakeLockdown answers Lockdown with a fixed result and counts the calls.
type fakeLockdown struct {
	paused int64
	err    error
	calls  int
}

func (lockdown *fakeLockdown) Lockdown(context.Context) (int64, error) {
	lockdown.calls++
	return lockdown.paused, lockdown.err
}

// Feature: /lockdown 指令執行
//
//	Scenario: 回覆暫停筆數、沒有可暫停的、或失敗原因；帶參數回用法且不執行（external-ai-lockdown: Lockdown command pauses every active external AI）
//	  Given 三種暫停結果
//	  When 送 /lockdown 與 /lockdown now
//	  Then 各回對應文字；帶參數的不呼叫暫停
//
// spectra-scenario: external-ai-lockdown / Nothing to pause
func Test_Commands_Lockdown_Table(t *testing.T) {
	tests := []struct {
		name, text, want string
		paused           int64
		err              error
		calls            int
	}{
		{"paused", "/lockdown", "已暫停 2 個外部 AI，它們的鑰匙立刻失效。要恢復請到電腦上的設定頁「外部 AI 連線」。", 2, nil, 1},
		{"nothing", "/lockdown", "目前沒有使用中的外部 AI。", 0, nil, 1},
		{"failure", "/lockdown", "緊急暫停失敗：database is locked。請到電腦上的設定頁手動暫停。", 0, errors.New("database is locked"), 1},
		{"argument", "/lockdown now", "用法：/lockdown", 2, nil, 0},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			runner, _ := newTopicRunner(t)
			lockdown := &fakeLockdown{paused: test.paused, err: test.err}

			got := runner.WithLockdown(lockdown).Run(t.Context(), topicMessage(test.text, ""))

			if got != test.want || lockdown.calls != test.calls {
				t.Fatalf("reply %q, calls %d", got, lockdown.calls)
			}
		})
	}
}

// Feature: /lockdown 指令執行
//
//	Scenario: 暫停使用中的 AI，下一個閘道請求就被拒（external-ai-lockdown: Lockdown command pauses every active external AI）
//	  Given 使用中的 claude 與已暫停的 muse
//	  When 管理員送 /lockdown
//	  Then 回覆暫停 1 個；claude 停用並有時間，muse 沒有；claude 的 token 在閘道得到 401
//
// spectra-scenario: external-ai-lockdown / Lockdown pauses active clients
func Test_Commands_Lockdown_PausesTheClientsOfTheGateway(t *testing.T) {
	ctx := context.Background()
	db, err := rdbms.Open(ctx, filepath.Join(t.TempDir(), "lockdown.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rdbms.Close(db) })
	if err := migrate.Run(ctx, db, io.Discard); err != nil {
		t.Fatal(err)
	}
	clients := repository.NewMCPClientRepository(db)
	manage := mcpclientcommand.NewManageClients(clients, nil, time.Now)
	_, token, err := manage.Create(ctx, "claude", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	muse, _, err := manage.Create(ctx, "muse", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	off := false
	if err := manage.Update(ctx, muse, mcpclient.Change{Enabled: &off}); err != nil {
		t.Fatal(err)
	}
	gateway := mcpgateway.NewGateway(clients, []string{"box.tail1.ts.net"}, http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}), time.Now)
	use := func() int {
		request := httptest.NewRequest(http.MethodPost, "http://box.tail1.ts.net/mcp", strings.NewReader("{}"))
		request.Header.Set("Authorization", "Bearer "+token)
		recorder := httptest.NewRecorder()
		gateway.ServeHTTP(recorder, request)
		return recorder.Code
	}
	runner, _ := newTopicRunner(t)
	before := use()

	reply := runner.WithLockdown(manage).Run(ctx, topicMessage("/lockdown", ""))

	listed, err := clients.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if before != http.StatusOK || use() != http.StatusUnauthorized || !strings.HasPrefix(reply, "已暫停 1 個外部 AI") {
		t.Fatalf("before %d, reply %q", before, reply)
	}
	if claude, other := listed[0], listed[1]; claude.Enabled || claude.LockdownAt == nil || other.Enabled || other.LockdownAt != nil {
		t.Fatalf("clients %+v", listed)
	}
}
