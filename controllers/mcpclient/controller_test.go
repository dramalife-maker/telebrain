package mcpclient_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"telebrain/application/mcpclient/command"
	"telebrain/application/mcpclient/query"
	memoryquery "telebrain/application/memory/query"
	"telebrain/cmd/rdbms/migrate"
	mcpclientctrl "telebrain/controllers/mcpclient"
	"telebrain/controllers/mcpclient/dto"
	"telebrain/controllers/middleware"
	"telebrain/database/repository"
	"telebrain/routers"
	"telebrain/services/mcp"
	"telebrain/services/mcpgateway"

	"pkg/rdbms"

	"github.com/gofiber/fiber/v3"
	"gorm.io/gorm"
)

const base = "http://127.0.0.1:8765/settings/api/mcp-clients"

type fixture struct {
	app     *fiber.App
	db      *gorm.DB
	clients *repository.MCPClientRepository
}

// newFixture serves the console routes over a temporary database, with no bot running.
func newFixture(t *testing.T) fixture {
	t.Helper()
	ctx := context.Background()
	db, err := rdbms.Open(ctx, filepath.Join(t.TempDir(), "console.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rdbms.Close(db) })
	if err := migrate.Run(ctx, db, io.Discard); err != nil {
		t.Fatal(err)
	}
	clients := repository.NewMCPClientRepository(db)
	controller := mcpclientctrl.NewController(query.NewListClients(clients), command.NewManageClients(clients, mcp.ExternalTools(), time.Now),
		query.NewListShareableTags(memoryquery.NewListActiveMemories(repository.NewMemoryRepository(db), time.Now)))
	app := fiber.New(fiber.Config{ErrorHandler: middleware.ErrorHandler})
	routers.NewConsole(nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, routers.Extras{MCPClients: controller}, nil).Register(app)
	return fixture{app: app, db: db, clients: clients}
}

// call sends a console request and returns the status and the body.
func (f fixture) call(t *testing.T, method, url, body string) (int, string) {
	t.Helper()
	request := httptest.NewRequest(method, url, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	response, err := f.app.Test(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	content, _ := io.ReadAll(response.Body)
	return response.StatusCode, string(content)
}

// create adds a client and returns its id and token.
func (f fixture) create(t *testing.T, body string) dto.TokenResponse {
	t.Helper()
	status, content := f.call(t, http.MethodPost, base, body)
	var created dto.TokenResponse
	if status != http.StatusOK || json.Unmarshal([]byte(content), &created) != nil || created.Token == "" {
		t.Fatalf("create %s: %d %s", body, status, content)
	}
	return created
}

func (f fixture) list(t *testing.T) (dto.ListResponse, string) {
	t.Helper()
	status, content := f.call(t, http.MethodGet, base, "")
	var listed dto.ListResponse
	if status != http.StatusOK || json.Unmarshal([]byte(content), &listed) != nil {
		t.Fatalf("list: %d %s", status, content)
	}
	return listed, content
}

// Feature: 外部 AI 連線的管理
//
//	Scenario: token 只在建立的回應出現，清單只有前 6 碼（external-mcp-gateway: Clients are managed from the console）
//	  Given 沒有任何 client、bot 沒有在執行
//	  When 建立 claude 後重新讀清單
//	  Then 建立回應有 telebrain-ext- 開頭的 token；清單有 hint 與可選工具，沒有 token 與雜湊
//
// spectra-scenario: external-mcp-gateway / Token is shown once
func Test_Controller_ShowsTheTokenOnce(t *testing.T) {
	f := newFixture(t)

	created := f.create(t, `{"name":" claude ","tools":["memory_list","datetime_now"],"tags":[" 共享 ","共享"]}`)
	listed, content := f.list(t)

	secret := strings.TrimPrefix(created.Token, "telebrain-ext-")
	if !listed.OK || secret == created.Token || len(listed.Clients) != 1 || strings.Contains(content, secret) || strings.Contains(content, "sha256") {
		t.Fatalf("token %q, list %s", created.Token, content)
	}
	client := listed.Clients[0]
	if client.ID != created.ID || client.Name != "claude" || !client.Enabled || client.TokenHint != secret[:6] || client.LastUsedAt != nil || client.CreatedAt.IsZero() ||
		!slices.Equal(client.Tools, []string{"datetime_now", "memory_list"}) || !slices.Equal(client.Tags, []string{"共享"}) || !slices.Equal(listed.AvailableTools, mcp.ExternalTools()) {
		t.Fatalf("client %+v, available %v", client, listed.AvailableTools)
	}
}

// Feature: 外部 AI 連線的管理
//
//	Scenario: 清單附現有可分享的記憶標籤（external-mcp-gateway: Clients are managed from the console）
//	  Given 全域記憶帶標籤 共享（兩筆）、工作、習慣、已過期的 舊，一筆沒標籤，一筆聊天記憶帶標籤 聊天
//	  When 讀清單
//	  Then available_tags 只有 共享、工作
func Test_Controller_ListsTheShareableMemoryTags(t *testing.T) {
	f := newFixture(t)
	empty, _ := f.list(t)
	for _, row := range []string{`'共享', NULL, NULL`, `'共享', NULL, NULL`, `'工作', NULL, '2999-01-01'`, `'習慣', NULL, NULL`, `'舊', NULL, '2000-01-01'`, `NULL, NULL, NULL`, `'聊天', 42, NULL`} {
		if err := f.db.Exec(`INSERT INTO memories (content, tag, chat_id, expires_at, created_at, updated_at) VALUES ('x', ` + row + `, '2026-12-12 10:00:00+08:00', '2026-12-12 10:00:00+08:00')`).Error; err != nil {
			t.Fatal(err)
		}
	}

	listed, content := f.list(t)

	if empty.AvailableTags == nil || len(empty.AvailableTags) != 0 || !slices.Equal(listed.AvailableTags, []string{"共享", "工作"}) {
		t.Fatalf("empty %v, listed %s", empty.AvailableTags, content)
	}
}

// Feature: 外部 AI 連線的管理
//
//	Scenario: 不合規則的新增回 400 並指出問題，什麼都不寫（external-mcp-gateway: Clients are managed from the console）
//	  Given 已有 client muse
//	  When 以各種不合規則的內容新增
//	  Then 400、訊息指出問題、清單仍只有 muse
//
// spectra-scenario: external-mcp-gateway / Unknown tool is refused
func Test_Controller_RefusesInvalidClients_Table(t *testing.T) {
	f := newFixture(t)
	f.create(t, `{"name":"muse"}`)
	tags := func(count int) string {
		values := make([]string, count)
		for index := range values {
			values[index] = `"t` + strconv.Itoa(index) + `"`
		}
		return strings.Join(values, ",")
	}
	tests := []struct{ name, body, problem string }{
		{"unknown tool", `{"name":"claude","tools":["memory_list","send_message"]}`, "send_message"},
		{"blank name", `{"name":"  "}`, "名稱"},
		{"long name", `{"name":"` + strings.Repeat("長", 41) + `"}`, "40"},
		{"duplicate name", `{"name":" muse "}`, "同名"},
		{"blank tag", `{"name":"claude","tags":[" "]}`, "標籤"},
		{"long tag", `{"name":"claude","tags":["` + strings.Repeat("長", 31) + `"]}`, "30"},
		{"habit tag", `{"name":"claude","tags":["習慣"]}`, "習慣"},
		{"too many tags", `{"name":"claude","tags":[` + tags(11) + `]}`, "10"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			status, content := f.call(t, http.MethodPost, base, test.body)

			listed, _ := f.list(t)
			if status != http.StatusBadRequest || !strings.Contains(content, test.problem) || len(listed.Clients) != 1 {
				t.Fatalf("%d %s, %d clients", status, content, len(listed.Clients))
			}
		})
	}
	f.create(t, `{"name":"`+strings.Repeat("長", 40)+`","tags":[`+tags(10)+`]}`)
}

// Feature: 外部 AI 連線的管理
//
//	Scenario: 編輯整組取代工具與標籤，沒給的欄位不動（external-mcp-gateway: Clients are managed from the console）
//	  Given client claude
//	  When 停用、換工具、清空標籤、給不在清單的工具、改不存在的編號
//	  Then 依序只改該欄位；不合規則回 400 且不動；不存在回 404
func Test_Controller_UpdatesOnlyWhatIsGiven(t *testing.T) {
	f := newFixture(t)
	created := f.create(t, `{"name":"claude","tools":["memory_list"],"tags":["共享"]}`)
	url := base + "/" + strconv.FormatInt(created.ID, 10)

	disabled, _ := f.call(t, http.MethodPatch, url, `{"enabled":false}`)
	afterDisable, _ := f.list(t)
	replaced, _ := f.call(t, http.MethodPatch, url, `{"tools":["mytodo_list","datetime_now"],"tags":[]}`)
	refused, _ := f.call(t, http.MethodPatch, url, `{"enabled":true,"tools":["send_message"]}`)
	missing, _ := f.call(t, http.MethodPatch, base+"/999", `{"enabled":true}`)
	listed, _ := f.list(t)

	if disabled != http.StatusOK || replaced != http.StatusOK || refused != http.StatusBadRequest || missing != http.StatusNotFound {
		t.Fatalf("statuses %d %d %d %d", disabled, replaced, refused, missing)
	}
	if first := afterDisable.Clients[0]; first.Enabled || !slices.Equal(first.Tools, []string{"memory_list"}) || !slices.Equal(first.Tags, []string{"共享"}) {
		t.Fatalf("after disabling %+v", first)
	}
	if last := listed.Clients[0]; last.Enabled || !slices.Equal(last.Tools, []string{"datetime_now", "mytodo_list"}) || len(last.Tags) != 0 {
		t.Fatalf("after replacing %+v", last)
	}
}

// Feature: 外部 AI 連線的管理
//
//	Scenario: 換 token 後舊的立即失效（external-mcp-gateway: Clients are managed from the console）
//	  Given client claude 與開著的外部入口
//	  When 換 token 後分別用舊的與新的呼叫
//	  Then 舊的 401，新的被服務
//
// spectra-scenario: external-mcp-gateway / Rotating revokes the old token
func Test_Controller_RotatingRevokesTheOldToken(t *testing.T) {
	f := newFixture(t)
	created := f.create(t, `{"name":"claude"}`)
	gateway := mcpgateway.NewGateway(f.clients, []string{"box.tail1.ts.net"}, http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) { response.WriteHeader(http.StatusOK) }), time.Now)
	use := func(token string) int {
		request := httptest.NewRequest(http.MethodPost, "http://box.tail1.ts.net/mcp", strings.NewReader("{}"))
		request.Header.Set("Authorization", "Bearer "+token)
		recorder := httptest.NewRecorder()
		gateway.ServeHTTP(recorder, request)
		return recorder.Code
	}

	status, content := f.call(t, http.MethodPost, base+"/"+strconv.FormatInt(created.ID, 10)+"/rotate", "")
	var rotated dto.TokenResponse
	if status != http.StatusOK || json.Unmarshal([]byte(content), &rotated) != nil {
		t.Fatalf("rotate %d %s", status, content)
	}
	missing, _ := f.call(t, http.MethodPost, base+"/999/rotate", "")

	listed, _ := f.list(t)
	if old, renewed := use(created.Token), use(rotated.Token); old != http.StatusUnauthorized || renewed != http.StatusOK || rotated.Token == created.Token || missing != http.StatusNotFound ||
		listed.Clients[0].TokenHint != strings.TrimPrefix(rotated.Token, "telebrain-ext-")[:6] {
		t.Fatalf("old %d, new %d, missing %d, %+v", old, renewed, missing, listed.Clients[0])
	}
}

// Feature: 外部 AI 連線的管理
//
//	Scenario: 刪除 client 連同呼叫與冪等紀錄（external-mcp-gateway: Clients are managed from the console）
//	  Given 兩個各有呼叫與冪等紀錄的 client
//	  When 刪除其中一個
//	  Then 它的列全部不在，另一個的都在；再刪一次回 404
//
// spectra-scenario: external-mcp-gateway / Remove clears the client's records
func Test_Controller_DeleteTakesTheRecordsOfThatClient(t *testing.T) {
	f := newFixture(t)
	claude, muse := f.create(t, `{"name":"claude","tools":["memory_list"],"tags":["共享"]}`), f.create(t, `{"name":"muse","tools":["memory_list"],"tags":["共享"]}`)
	for _, id := range []int64{claude.ID, muse.ID} {
		for _, statement := range []string{
			`INSERT INTO mcp_client_calls (client_id, tool_name, outcome, duration_ms, called_at) VALUES (?, 'memory_list', 'ok', 1, '2026-12-12 10:00:00+08:00')`,
			`INSERT INTO mcp_client_idempotency (client_id, idempotency_key, request_sha256, todo_id, created_at) VALUES (?, 'k1', 'h', 1, '2026-12-12 10:00:00+08:00')`,
		} {
			if err := f.db.Exec(statement, id).Error; err != nil {
				t.Fatal(err)
			}
		}
	}
	url := base + "/" + strconv.FormatInt(claude.ID, 10)

	deleted, _ := f.call(t, http.MethodDelete, url, "")
	again, _ := f.call(t, http.MethodDelete, url, "")

	if deleted != http.StatusOK || again != http.StatusNotFound {
		t.Fatalf("delete %d, again %d", deleted, again)
	}
	for _, table := range []string{"mcp_client_tools", "mcp_client_memory_tags", "mcp_client_calls", "mcp_client_idempotency"} {
		var owners []int64
		if err := f.db.Raw(`SELECT DISTINCT client_id FROM ` + table).Scan(&owners).Error; err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(owners, []int64{muse.ID}) {
			t.Errorf("%s holds rows of %v", table, owners)
		}
	}
}

// Feature: 外部 AI 的緊急暫停
//
//	Scenario: 清單帶暫停時間；恢復只開被緊急暫停的且重按回 0；知道了只清標記（external-ai-lockdown: Access is restored only from the settings page）
//	  Given claude 使用中、muse 已暫停
//	  When lockdown 後讀清單、恢復兩次；再 lockdown 後按知道了
//	  Then 清單與 claude 帶時間、muse 沒有；恢復回 1 再回 0，muse 仍暫停；知道了之後沒有時間、沒人被開啟
//
// spectra-scenario: external-ai-lockdown / Restore enables only locked-down clients
func Test_Controller_RestoresAndDismissesALockdown(t *testing.T) {
	f := newFixture(t)
	f.create(t, `{"name":"claude"}`)
	muse := f.create(t, `{"name":"muse"}`)
	f.call(t, http.MethodPatch, base+"/"+strconv.FormatInt(muse.ID, 10), `{"enabled":false}`)
	lockdown := func() {
		if _, err := f.clients.Lockdown(context.Background(), time.Date(2026, 12, 13, 10, 0, 0, 0, time.FixedZone("+08", 8*3600))); err != nil {
			t.Fatal(err)
		}
	}
	lockdown()

	locked, lockedContent := f.list(t)
	restoreStatus, restored := f.call(t, http.MethodPost, base+"/lockdown/restore", "")
	_, again := f.call(t, http.MethodPost, base+"/lockdown/restore", "")
	after, _ := f.list(t)
	lockdown()
	dismissStatus, dismissed := f.call(t, http.MethodPost, base+"/lockdown/dismiss", "")
	final, finalContent := f.list(t)

	if locked.LockdownAt == nil || locked.Clients[0].LockdownAt == nil || locked.Clients[1].LockdownAt != nil || !strings.Contains(lockedContent, `"lockdown_at":"2026-12-13T10:00:00+08:00"`) {
		t.Fatalf("locked list %s", lockedContent)
	}
	if restoreStatus != http.StatusOK || restored != `{"ok":true,"restored":1}` || again != `{"ok":true,"restored":0}` || after.LockdownAt != nil || !after.Clients[0].Enabled || after.Clients[1].Enabled {
		t.Fatalf("restore %d %s, again %s, clients %+v", restoreStatus, restored, again, after.Clients)
	}
	if dismissStatus != http.StatusOK || dismissed != `{"ok":true}` || final.LockdownAt != nil || final.Clients[0].Enabled || !strings.Contains(finalContent, `"lockdown_at":null`) {
		t.Fatalf("dismiss %d %s, list %s", dismissStatus, dismissed, finalContent)
	}
}

// Feature: 外部 AI 連線的管理
//
//	Scenario: 其他來源的網頁不能管理（external-mcp-gateway: Clients are managed from the console）
//	  Given 主控台路由
//	  When 帶別的網站的 Origin 建立 client
//	  Then 403，沒有建立
func Test_Controller_RefusesAnotherOrigin(t *testing.T) {
	f := newFixture(t)
	request := httptest.NewRequest(http.MethodPost, base, strings.NewReader(`{"name":"claude"}`))
	request.Header.Set("Origin", "https://evil.example.com")

	response, err := f.app.Test(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()

	if listed, _ := f.list(t); response.StatusCode != http.StatusForbidden || len(listed.Clients) != 0 {
		t.Fatalf("status %d, %d clients", response.StatusCode, len(listed.Clients))
	}
}
