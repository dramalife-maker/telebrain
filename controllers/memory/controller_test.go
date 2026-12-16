package memory_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"telebrain/application/memory/command"
	"telebrain/application/memory/query"
	"telebrain/application/memory/unit_test/fake"
	todofake "telebrain/application/todo/unit_test/fake"
	"telebrain/controllers/handler"
	memoryctrl "telebrain/controllers/memory"
	"telebrain/controllers/middleware"
	"telebrain/domain/memory"

	"github.com/gofiber/fiber/v3"
)

type fixedLabels map[string]string

func (labels fixedLabels) Handle(context.Context) (map[string]string, error) { return labels, nil }

type fixedHabitChats map[int64]string

func (titles fixedHabitChats) ChatTitles(context.Context, []int64) (map[int64]string, error) {
	return titles, nil
}

func newApp(t *testing.T) (*fiber.App, *fake.Memories, *todofake.Publisher) {
	t.Helper()
	repository, publisher := fake.NewMemories(), &todofake.Publisher{}
	controller := memoryctrl.NewController(
		query.NewListAllMemories(repository),
		fixedLabels{"1001": "工程群"},
		fixedHabitChats{-100: "客服群"},
		command.NewAddMemory(repository, publisher, time.Now),
		command.NewUpdateMemory(repository, publisher, time.Now),
		command.NewRemoveMemory(repository, publisher),
		query.NewListMemoryTags(repository),
		time.Now,
	)
	app := fiber.New(fiber.Config{ErrorHandler: middleware.ErrorHandler})
	app.Get("/api/memories", handler.ResponseHandler(controller.List))
	app.Get("/api/memories/tags", handler.ResponseHandler(controller.Tags))
	app.Post("/api/memories", handler.BodyHandler(controller.Create, handler.WithUnmarshalMessage("請求無法解析")))
	app.Put("/api/memories/:id", handler.BodyHandler(controller.Update, handler.WithUnmarshalMessage("請求無法解析")))
	app.Delete("/api/memories/:id", handler.ResponseHandler(controller.Delete))
	return app, repository, publisher
}

func send(t *testing.T, app *fiber.App, method, path, body string) (int, string) {
	t.Helper()
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	response, err := app.Test(request, fiber.TestConfig{Timeout: 5 * time.Second, FailOnTimeout: true})
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	content, _ := io.ReadAll(response.Body)
	return response.StatusCode, string(content)
}

// Feature: 控制台記憶 API
//
//	Scenario: 新增、列出（含全域旗標與聊天室標籤）、更新、刪除（go-commands-memory: Long-term memory parity）
//	  Given 空的記憶庫與標籤「1001 → 工程群」
//	  When 新增一筆全域與一筆聊天室 1001 話題 11 的記憶，列出，更新與刪除
//	  Then 新增回傳 {ok,id}；列出含 chat_id、message_thread_id、is_global 與 chat_label（全域為 null）；更新與刪除回 {ok:true}，並各發布 memory
func Test_Controller_MemoryLifecycle(t *testing.T) {
	app, _, publisher := newApp(t)

	_, globalBody := send(t, app, http.MethodPost, "/api/memories", `{"content":"全域規則"}`)
	_, scopedBody := send(t, app, http.MethodPost, "/api/memories", `{"content":" 話題的事 ","chat_id":"1001","message_thread_id":"11"}`)
	status, listBody := send(t, app, http.MethodGet, "/api/memories", "")
	updateStatus, updateBody := send(t, app, http.MethodPut, "/api/memories/2", `{"content":"改過"}`)
	deleteStatus, deleteBody := send(t, app, http.MethodDelete, "/api/memories/1", "")

	if globalBody != `{"ok":true,"id":1}` || scopedBody != `{"ok":true,"id":2}` {
		t.Fatalf("create bodies: %s %s", globalBody, scopedBody)
	}
	wantList := `{"ok":true,"memories":[` +
		`{"id":1,"content":"全域規則","chat_id":null,"message_thread_id":null,"is_global":true,"chat_label":null,` + bareDetails("全域規則") + `},` +
		`{"id":2,"content":"話題的事","chat_id":"1001","message_thread_id":"11","is_global":false,"chat_label":"工程群",` + bareDetails("話題的事") + `}]}`
	if status != http.StatusOK || listBody != wantList {
		t.Fatalf("list: %d %s", status, listBody)
	}
	if updateStatus != http.StatusOK || updateBody != `{"ok":true}` || deleteStatus != http.StatusOK || deleteBody != `{"ok":true}` {
		t.Fatalf("update %d %s, delete %d %s", updateStatus, updateBody, deleteStatus, deleteBody)
	}
	if len(publisher.Topics()) != 4 {
		t.Fatalf("published %v", publisher.Topics())
	}
}

// Feature: 控制台記憶 API
//
//	Scenario: 寫入被拒時的狀態碼與文字（go-commands-memory: Long-term memory parity）
//	  Given 全域範圍已滿 100 筆、一筆話題記憶
//	  When 新增空白、過長、滿額的全域記憶，更新成空白與過長，更新與刪除不存在的 id
//	  Then 新增與更新回 400 與固定文字；不存在的 id 回 404「找不到該記憶」
func Test_Controller_MemoryWrites_Reject_Table(t *testing.T) {
	tests := []struct {
		name       string
		method     string
		path       string
		body       string
		wantStatus int
		wantBody   string
	}{
		{name: "blank content", method: http.MethodPost, path: "/api/memories", body: `{"content":" "}`, wantStatus: 400, wantBody: `{"ok":false,"error":"記憶內容不可為空"}`},
		{name: "content too long", method: http.MethodPost, path: "/api/memories", body: `{"content":"` + strings.Repeat("字", memory.MaxChars+1) + `"}`, wantStatus: 400, wantBody: `{"ok":false,"error":"記憶內容超過字數上限"}`},
		{name: "scope full", method: http.MethodPost, path: "/api/memories", body: `{"content":"第 101 筆"}`, wantStatus: 400, wantBody: `{"ok":false,"error":"此範圍記憶筆數已達上限"}`},
		{name: "update to blank", method: http.MethodPut, path: "/api/memories/1", body: `{"content":""}`, wantStatus: 400, wantBody: `{"ok":false,"error":"記憶內容不可為空"}`},
		{name: "update too long", method: http.MethodPut, path: "/api/memories/1", body: `{"content":"` + strings.Repeat("字", memory.MaxChars+1) + `"}`, wantStatus: 400, wantBody: `{"ok":false,"error":"記憶內容超過字數上限"}`},
		{name: "update unknown", method: http.MethodPut, path: "/api/memories/999", body: `{"content":"x"}`, wantStatus: 404, wantBody: `{"ok":false,"error":"找不到該記憶"}`},
		{name: "delete unknown", method: http.MethodDelete, path: "/api/memories/999", wantStatus: 404, wantBody: `{"ok":false,"error":"找不到該記憶"}`},
		{name: "id must be an integer", method: http.MethodDelete, path: "/api/memories/abc", wantStatus: 400},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			app, repository, _ := newApp(t)
			for range memory.MaxCount {
				_, _ = repository.Insert(context.Background(), memory.Memory{Content: "全域", Scope: memory.Scope{}}, time.Now())
			}

			status, body := send(t, app, testCase.method, testCase.path, testCase.body)

			if status != testCase.wantStatus || (testCase.wantBody != "" && body != testCase.wantBody) {
				t.Fatalf("status = %d body = %s", status, body)
			}
		})
	}
}

// bareDetails is the JSON of the detail fields of a memory that has none.
func bareDetails(displayTitle string) string {
	return `"title":null,"display_title":"` + displayTitle + `","tag":null,"expires_at":null,"expired":false,"source_advice_id":null,"habit_chat_id":null,"habit_chat_label":null`
}

// Feature: 控制台記憶 API
//
//	Scenario: 新增帶新欄位、列出含顯示標題與過期、省略不變與空字串清除、標籤清單
//	  Given 空的記憶庫
//	  When 新增帶標題、標籤、有效期的記憶與兩筆其他標籤（一筆已過期、帶來源建議），只清除標籤，再取標籤清單
//	  Then 清單帶出六個欄位；清除後標籤是 null 而內容、標題、有效期不變；標籤清單去重依字典序
//
// spectra-scenario: explicit-long-term-memory / Clearing a tag through the API
func Test_Controller_MemoryDetailsAndTags(t *testing.T) {
	app, repository, _ := newApp(t)
	advice := int64(212)

	_, created := send(t, app, http.MethodPost, "/api/memories", `{"content":"週五部署","title":" 部署時間 ","tag":"部門","expires_at":"2999-01-01"}`)
	_, _ = repository.Insert(context.Background(), memory.Memory{Content: "舊的", Tag: "ProjectX", ExpiresAt: "2000-01-01", SourceAdviceID: &advice}, time.Now())
	_, _ = repository.Insert(context.Background(), memory.Memory{Content: "另一筆", Tag: "ProjectX"}, time.Now())
	_, tagsBefore := send(t, app, http.MethodGet, "/api/memories/tags", "")
	status, updated := send(t, app, http.MethodPut, "/api/memories/1", `{"tag":""}`)
	_, list := send(t, app, http.MethodGet, "/api/memories", "")

	if created != `{"ok":true,"id":1}` || status != http.StatusOK || updated != `{"ok":true}` {
		t.Fatalf("created %s, update %d %s", created, status, updated)
	}
	if tagsBefore != `{"ok":true,"tags":["ProjectX","部門"]}` {
		t.Fatalf("tags = %s", tagsBefore)
	}
	for _, want := range []string{
		`"content":"週五部署","chat_id":null,"message_thread_id":null,"is_global":true,"chat_label":null,"title":"部署時間","display_title":"部署時間","tag":null,"expires_at":"2999-01-01","expired":false,"source_advice_id":null`,
		`"title":null,"display_title":"舊的","tag":"ProjectX","expires_at":"2000-01-01","expired":true,"source_advice_id":212`,
	} {
		if !strings.Contains(list, want) {
			t.Fatalf("list lacks %s:\n%s", want, list)
		}
	}
}

// Feature: 控制台記憶 API
//
//	Scenario: 新欄位的驗證訊息
//	  Given 一筆記憶
//	  When 新增與更新帶超長標題、超長標籤、非法有效期，或更新不帶任何欄位
//	  Then 回 400 與固定訊息，記憶不變
//
// spectra-scenario: explicit-long-term-memory / Malformed expiry is rejected
func Test_Controller_MemoryDetails_Reject_Table(t *testing.T) {
	longTitle, longTag := strings.Repeat("字", memory.MaxTitleChars+1), strings.Repeat("字", memory.MaxTagChars+1)
	tests := []struct {
		name, method, path, body, wantError string
	}{
		{name: "title on create", method: http.MethodPost, path: "/api/memories", body: `{"content":"x","title":"` + longTitle + `"}`, wantError: "標題最多 60 字"},
		{name: "tag on create", method: http.MethodPost, path: "/api/memories", body: `{"content":"x","tag":"` + longTag + `"}`, wantError: "標籤最多 30 字"},
		{name: "expiry on create", method: http.MethodPost, path: "/api/memories", body: `{"content":"x","expires_at":"2026/12/12"}`, wantError: "有效期格式錯誤"},
		{name: "title on update", method: http.MethodPut, path: "/api/memories/1", body: `{"title":"` + longTitle + `"}`, wantError: "標題最多 60 字"},
		{name: "expiry on update", method: http.MethodPut, path: "/api/memories/1", body: `{"expires_at":"2026-02-30"}`, wantError: "有效期格式錯誤"},
		{name: "update of nothing", method: http.MethodPut, path: "/api/memories/1", body: `{}`, wantError: "沒有要更新的欄位"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			app, repository, publisher := newApp(t)
			_, _ = repository.Insert(context.Background(), memory.Memory{Content: "原內容"}, time.Now())

			status, body := send(t, app, testCase.method, testCase.path, testCase.body)

			stored, _ := repository.ListAll(context.Background())
			if status != http.StatusBadRequest || body != `{"ok":false,"error":"`+testCase.wantError+`"}` {
				t.Fatalf("status = %d body = %s", status, body)
			}
			if len(stored) != 1 || stored[0] != (memory.Memory{ID: 1, Content: "原內容"}) || len(publisher.Topics()) != 0 {
				t.Fatalf("a rejected write changed rows: %+v %v", stored, publisher.Topics())
			}
		})
	}
}

// Feature: 控制台記憶 API
//
//	Scenario: 習慣記憶帶適用聊天與名稱；clear_habit_chat 改成全部適用；改掉「習慣」標籤也清掉範圍
//	  Given 兩筆限聊天 -100 的習慣
//	  When 列出、清除第一筆的範圍、改掉第二筆的標籤
//	  Then 列出時帶 habit_chat_id 與名稱「客服群」；之後兩筆都沒有範圍
//
// spectra-scenario: habit-learning / Scoped habit applies only to its chat
func Test_Controller_HabitScope(t *testing.T) {
	app, repository, _ := newApp(t)
	chat := int64(-100)
	for _, content := range []string{"一", "二"} {
		_, _ = repository.Insert(context.Background(), memory.Memory{Content: content, Tag: memory.TagHabit, HabitChatID: &chat}, time.Now())
	}

	_, before := send(t, app, http.MethodGet, "/api/memories", "")
	clearStatus, _ := send(t, app, http.MethodPut, "/api/memories/1", `{"clear_habit_chat":true}`)
	retagStatus, _ := send(t, app, http.MethodPut, "/api/memories/2", `{"tag":"ProjectX"}`)

	stored, _ := repository.ListAll(context.Background())
	if clearStatus != http.StatusOK || retagStatus != http.StatusOK || strings.Count(before, `"habit_chat_id":-100,"habit_chat_label":"客服群"`) != 2 ||
		stored[0].HabitChatID != nil || stored[0].Tag != memory.TagHabit || stored[1].HabitChatID != nil {
		t.Fatalf("statuses %d %d, before %s, after %+v", clearStatus, retagStatus, before, stored)
	}
}
