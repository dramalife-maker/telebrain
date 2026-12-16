package mcpgateway_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"telebrain/cmd/rdbms/migrate"
	"telebrain/database/repository"
	"telebrain/domain/mcpclient"
	"telebrain/services/mcp"
	"telebrain/services/mcpgateway"

	"pkg/rdbms"

	"gorm.io/gorm"
)

const (
	allowedHost = "box.tail1.ts.net"
	initialize  = `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"t","version":"1"}}}`
)

type fixture struct {
	clients *repository.MCPClientRepository
	server  *httptest.Server
	db      *gorm.DB
	now     time.Time
}

// newFixture serves a gateway on a loopback listener, as in production, over a temporary database.
func newFixture(t *testing.T) *fixture {
	t.Helper()
	ctx := context.Background()
	db, err := rdbms.Open(ctx, filepath.Join(t.TempDir(), "gateway.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rdbms.Close(db) })
	if err := migrate.Run(ctx, db, io.Discard); err != nil {
		t.Fatal(err)
	}
	f := &fixture{clients: repository.NewMCPClientRepository(db), db: db, now: time.Date(2026, 12, 12, 10, 0, 0, 0, time.FixedZone("+08", 8*3600))}
	tools := mcp.NewExternalHandler(nil, nil, nil, f.clients, "", func() time.Time { return f.now })
	gateway := mcpgateway.NewGateway(f.clients, []string{allowedHost}, tools, func() time.Time { return f.now })
	f.server = httptest.NewServer(gateway)
	t.Cleanup(f.server.Close)
	return f
}

// disable switches the client of the name off.
func (f *fixture) disable(t *testing.T, name string) {
	t.Helper()
	clients, err := f.clients.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	off := false
	for _, client := range clients {
		if client.Name != name {
			continue
		}
		if err := f.clients.Update(context.Background(), client.ID, mcpclient.Change{Enabled: &off}); err != nil {
			t.Fatal(err)
		}
		return
	}
	t.Fatalf("no client %q", name)
}

// client adds a client and returns its token.
func (f *fixture) client(t *testing.T, name string) string {
	t.Helper()
	token, err := mcpclient.NewToken()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.clients.Add(context.Background(), mcpclient.NewClient{Name: name, TokenSHA256: mcpclient.HashOf(token), TokenHint: mcpclient.HintOf(token), CreatedAt: f.now}); err != nil {
		t.Fatal(err)
	}
	return token
}

// status sends body to path with the Host header and the bearer token given; an empty token sends no header.
func (f *fixture) status(t *testing.T, path, host, token, body string) int {
	t.Helper()
	return f.statusFrom(t, "", path, host, token, body)
}

// statusFrom is status with an Origin header, as a browser sends it; an empty origin sends none.
func (f *fixture) statusFrom(t *testing.T, origin, path, host, token, body string) int {
	t.Helper()
	request, err := http.NewRequestWithContext(context.Background(), http.MethodPost, f.server.URL+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	request.Host = host
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json, text/event-stream")
	if origin != "" {
		request.Header.Set("Origin", origin)
	}
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	response, err := client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	_, _ = io.ReadAll(response.Body)
	return response.StatusCode
}

// Feature: 外部 MCP 入口的檢查
//
//	Scenario: 路徑、Host、Origin、token 依序檢查，帶 Origin 的回 403，通過的 initialize 回 200 且 /mcp/ 不轉址（external-mcp-gateway: Gateway checks path, host, token, rate and size）
//	  Given 一個啟用與一個停用的 client，允許 box.tail1.ts.net
//	  When 依表中各列送出請求
//	  Then 狀態碼如表
//
// spectra-scenario: external-mcp-gateway / Gateway responses by request
// spectra-scenario: external-mcp-gateway / Gateway responses by request / request outcomes
func Test_Gateway_Table(t *testing.T) {
	f := newFixture(t)
	valid, disabled := f.client(t, "claude"), f.client(t, "muse")
	f.disable(t, "muse")
	const page = "https://claude.ai"
	tests := []struct {
		name, origin, path, host, token string
		want                            int
	}{
		{"root", "", "/", allowedHost, valid, 404},
		{"console api", "", "/api/status", allowedHost, valid, 404},
		{"other host", "", "/mcp", "other.example", valid, 421},
		{"other host from a page", page, "/mcp", "other.example", valid, 421},
		{"from a page", page, "/mcp", allowedHost, valid, 403},
		{"from a page without token", page, "/mcp", allowedHost, "", 403},
		{"from a null origin", "null", "/mcp", allowedHost, valid, 403},
		{"no token", "", "/mcp", allowedHost, "", 401},
		{"wrong token", "", "/mcp", allowedHost, mcpclient.TokenPrefix + "wrong", 401},
		{"main mcp token", "", "/mcp", allowedHost, "mcp-token", 401},
		{"run token", "", "/mcp", allowedHost, "telebrain-run-abc", 401},
		{"disabled client", "", "/mcp", allowedHost, disabled, 401},
		{"valid", "", "/mcp", allowedHost, valid, 200},
		{"trailing slash", "", "/mcp/", allowedHost, valid, 200},
		{"host case", "", "/mcp", "BOX.Tail1.TS.net", valid, 200},
	}
	for _, testCase := range tests {
		if got := f.statusFrom(t, testCase.origin, testCase.path, testCase.host, testCase.token, initialize); got != testCase.want {
			t.Errorf("%s: %d, want %d", testCase.name, got, testCase.want)
		}
	}
	listed, err := f.clients.List(context.Background())
	if err != nil || listed[0].LastUsedAt == nil || !listed[0].LastUsedAt.Equal(f.now) || listed[1].LastUsedAt != nil {
		t.Fatalf("clients %+v, err %v", listed, err)
	}
}

// Feature: 外部 MCP 入口的停用
//
//	Scenario: 停用後下一個請求就被拒（external-mcp-gateway: Gateway checks path, host, token, rate and size）
//	  Given 一個成功呼叫過的 client
//	  When 停用後用同一 token 再呼叫
//	  Then 401
//
// spectra-scenario: external-mcp-gateway / Disabling takes effect on the next request
func Test_Gateway_DisablingTakesEffectAtOnce(t *testing.T) {
	f := newFixture(t)
	token := f.client(t, "claude")

	before := f.status(t, "/mcp", allowedHost, token, initialize)
	f.disable(t, "claude")
	after := f.status(t, "/mcp", allowedHost, token, initialize)

	if before != 200 || after != 401 {
		t.Fatalf("before %d, after %d", before, after)
	}
}

// Feature: 外部 MCP 入口的限流與大小
//
//	Scenario: 每個 client 60 秒內第 61 次回 429、別的 client 不受影響、視窗過後恢復；超過 64 KiB 回 413（external-mcp-gateway: Gateway checks path, host, token, rate and size）
//	  Given 兩個 client
//	  When 一個在同一分鐘送 61 次，另一個送一次，60 秒後再送；另送一個超過 64 KiB 的本文
//	  Then 第 61 次 429、另一個 200、之後 200；大本文 413
//
// spectra-scenario: external-mcp-gateway / Rate limit per client
func Test_Gateway_LimitsRateAndSize(t *testing.T) {
	f := newFixture(t)
	busy, quiet := f.client(t, "claude"), f.client(t, "muse")

	for index := range 60 {
		if got := f.status(t, "/mcp", allowedHost, busy, initialize); got != 200 {
			t.Fatalf("request %d: %d", index+1, got)
		}
		f.now = f.now.Add(500 * time.Millisecond)
	}
	limited := f.status(t, "/mcp", allowedHost, busy, initialize)
	other := f.status(t, "/mcp", allowedHost, quiet, initialize)
	f.now = f.now.Add(31 * time.Second)
	recovered := f.status(t, "/mcp", allowedHost, busy, initialize)
	large := f.status(t, "/mcp", allowedHost, quiet, `{"jsonrpc":"2.0","id":1,"method":"ping","params":{"pad":"`+strings.Repeat("a", 64<<10)+`"}}`)

	if limited != 429 || other != 200 || recovered != 200 || large != 413 {
		t.Fatalf("limited %d, other %d, recovered %d, large %d", limited, other, recovered, large)
	}
}

// Feature: 外部 MCP 入口的檢查
//
//	Scenario: 瀏覽器網頁發出的請求被拒（external-mcp-gateway: Gateway checks path, host, token, rate and size）
//	  Given 一個啟用的 client
//	  When 用它的 token 送出帶 Origin 的 initialize
//	  Then 403，client 的 last_used_at 沒有更新
//
// spectra-scenario: external-mcp-gateway / Request from a browser page is refused
func Test_Gateway_RefusesARequestFromABrowserPage(t *testing.T) {
	f := newFixture(t)
	token := f.client(t, "claude")

	status := f.statusFrom(t, "https://example.com", "/mcp", allowedHost, token, initialize)

	listed, err := f.clients.List(context.Background())
	if status != http.StatusForbidden || err != nil || listed[0].LastUsedAt != nil {
		t.Fatalf("status %d, clients %+v, err %v", status, listed, err)
	}
}
