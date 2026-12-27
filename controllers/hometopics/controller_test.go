package hometopics_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	settingsquery "telebrain/application/settings/query"
	"telebrain/cmd/rdbms/migrate"
	"telebrain/controllers/handler"
	"telebrain/controllers/hometopics"
	"telebrain/controllers/middleware"
	"telebrain/database/repository"
	"telebrain/domain/chat"
	"telebrain/domain/hometopic"
	"telebrain/domain/session"
	settingsdomain "telebrain/domain/settings"

	"pkg/rdbms"

	"github.com/gofiber/fiber/v3"
)

type fixture struct {
	app      *fiber.App
	settings *repository.SettingsRepository
	sessions *repository.SessionRepository
	record   *chat.TopicRecord
	topics   *repository.HomeTopicRepository
}

// newFixture is the route over a temporary database; the record reads a fixed clock.
func newFixture(t *testing.T) fixture {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	db, err := rdbms.Open(ctx, filepath.Join(t.TempDir(), "topics.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rdbms.Close(db) })
	if err := migrate.Run(ctx, db, io.Discard); err != nil {
		t.Fatal(err)
	}
	settings, sessions := repository.NewSettingsRepository(db), repository.NewSessionRepository(db)
	topics := repository.NewHomeTopicRepository(db)
	record := chat.NewTopicRecord(func() time.Time { return time.Date(2026, 12, 3, 1, 30, 0, 0, time.UTC) })
	controller := hometopics.NewController(settingsquery.NewListHomeTopics(settings, record, sessions, topics))
	app := fiber.New(fiber.Config{ErrorHandler: middleware.ErrorHandler})
	app.Get("/settings/api/chat/home-threads", handler.ResponseHandler(controller.List))
	return fixture{app: app, settings: settings, sessions: sessions, record: record, topics: topics}
}

func (f fixture) storeGroup(t *testing.T, group int64) {
	t.Helper()
	config := settingsdomain.NewFirstRunConfig()
	config.Chat.Token, config.Chat.GroupID, config.Chat.AdminID = "123456:TOKEN", group, 7
	config.MCP.Token = "mcp-secret"
	config.Chat.Allowed = map[int64]settingsdomain.ChatAccess{7: {UserIDs: []int64{7}}, -100: {UserIDs: []int64{7}}}
	if err := f.settings.Save(t.Context(), config); err != nil {
		t.Fatal(err)
	}
	if stored, err := f.settings.Load(t.Context()); err != nil || stored.State != settingsdomain.LoadStateLoaded {
		t.Fatalf("settings not usable: %v %q %v", stored.State, stored.Reason, err)
	}
}

func (f fixture) addSession(t *testing.T, chatID string, threadID *string) {
	t.Helper()
	if err := f.sessions.Upsert(t.Context(), session.Record{ChatID: chatID, ThreadID: threadID, AgentSessionID: "acp-1"}, time.Now()); err != nil {
		t.Fatal(err)
	}
}

func (f fixture) list(t *testing.T) (int, string) {
	t.Helper()
	response, err := f.app.Test(httptest.NewRequest(http.MethodGet, "/settings/api/chat/home-threads", nil), fiber.TestConfig{Timeout: 5 * time.Second, FailOnTimeout: true})
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	body, _ := io.ReadAll(response.Body)
	return response.StatusCode, string(body)
}

func text(value string) *string { return &value }

// Feature: 家用群組話題清單
//
//	Scenario: 偵測到的話題在前、再接 sessions 有紀錄而沒偵測到的家用群組話題；重複的只列一次，其他聊天不列（home-thread-picker: Recorded and session topics）
//	  Given 家用群組 -100；記下話題 99「報價」；sessions 有 -100 的話題 42 與 99、其他聊天的話題 5
//	  When 取清單
//	  Then 依序是 99（報價、台灣時間的最後看到）、42（名稱與時間為 null）
//
// spectra-scenario: home-thread-picker / Recorded and session topics
func Test_Controller_List_RecordedThenSessionTopics(t *testing.T) {
	f := newFixture(t)
	f.storeGroup(t, -100)
	f.record.Record(-100, text("99"), "報價")
	f.record.Record(-200, text("8"), "別的群組")
	f.addSession(t, "-100", text("42"))
	f.addSession(t, "-100", text("99"))
	f.addSession(t, "-200", text("5"))

	status, body := f.list(t)

	want := `{"ok":true,"threads":[{"thread_id":99,"name":"報價","last_seen_at":"2026-12-03T09:30:00+08:00"},{"thread_id":42,"name":null,"last_seen_at":null}]}`
	if status != http.StatusOK || body != want {
		t.Fatalf("%d %s", status, body)
	}
}

// Feature: 家用群組話題清單
//
//	Scenario: General 以 thread_id null 表示；沒有可用設定（含沒設定 group_id）時回空清單（home-thread-picker: Home topic list API）
//	  Given 沒有任何設定；之後存家用群組 -100；兩次之前都記下了 General
//	  When 各取一次清單
//	  Then 沒有設定時是空陣列；存好後是一筆 thread_id null
func Test_Controller_List_EmptyWithoutAHomeGroupAndNullForGeneral(t *testing.T) {
	f := newFixture(t)
	f.record.Record(-100, nil, "")

	_, unsaved := f.list(t)
	f.storeGroup(t, -100)
	_, general := f.list(t)

	empty := `{"ok":true,"threads":[]}`
	if unsaved != empty || general != `{"ok":true,"threads":[{"thread_id":null,"name":null,"last_seen_at":"2026-12-03T09:30:00+08:00"}]}` {
		t.Fatalf("%s / %s", unsaved, general)
	}
}

// Feature: 家用群組話題清單
//
//	Scenario: telebrain 自己建的主題不列，換掉的也不列；擁有者開的照列
//	  Given 私聊 7 有使用中的「工作室回報」312 與換掉的 311；擁有者在 312、99 寫過；sessions 有 311 與 88
//	  When 取清單
//	  Then 只有 99 與 88
//
// spectra-scenario: home-thread-picker / Home topics are not offered
func Test_Controller_List_LeavesOutTheTopicsTelebrainMade(t *testing.T) {
	f := newFixture(t)
	f.storeGroup(t, 7)
	for _, thread := range []int64{311, 312} {
		if err := f.topics.Activate(t.Context(), 7, hometopic.Studio, thread, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	f.record.Record(7, text("99"), "報價")
	f.record.Record(7, text("312"), "工作室回報")
	f.addSession(t, "7", text("311"))
	f.addSession(t, "7", text("88"))

	_, body := f.list(t)

	want := `{"ok":true,"threads":[{"thread_id":99,"name":"報價","last_seen_at":"2026-12-03T09:30:00+08:00"},{"thread_id":88,"name":null,"last_seen_at":null}]}`
	if body != want {
		t.Fatalf("%s", body)
	}
}
