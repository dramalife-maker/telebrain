package inbox_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	domain "telebrain/domain/inbox"
	"telebrain/services/inbox"
	"telebrain/services/telegram"
)

// Feature: 收件匣背景任務
//
//	Scenario: 每一步先看 digest 是否到期，再依間隔套用保留期；間隔內不重複套用（go-inbox-candidates: Digest and inbox API parity）
//	  Given 注入的時鐘、一則 40 天前的列（raw 保留 30 天）與保留間隔 1 小時
//	  When 第一步、加一則同樣舊的列後 10 分鐘再一步、2 小時後再一步
//	  Then 第一步刪除舊列；10 分鐘後那步不套用保留期（新加的舊列還在）；2 小時後那步才刪除
func Test_Service_Step_AppliesRetentionOnItsInterval(t *testing.T) {
	fixture := newDigest(t)
	fixture.settings.Result.Config.Inbox.RawRetentionDays = 30
	fixture.capture(t, domain.In, 111, nil, 1, "2026-10-13T10:00:00+08:00", "舊的一")
	service := &inbox.Service{Digest: fixture.digest, Root: fixture.root, State: fixture.repository, RetentionEvery: time.Hour}

	service.Step(t.Context())
	afterFirst, _ := fixture.store.Read(111)
	fixture.capture(t, domain.In, 111, nil, 2, "2026-10-13T10:00:00+08:00", "舊的二")
	fixture.now = fixture.now.Add(10 * time.Minute)
	service.Step(t.Context())
	afterSecond, _ := fixture.store.Read(111)
	fixture.now = fixture.now.Add(2 * time.Hour)
	service.Step(t.Context())
	afterThird, _ := fixture.store.Read(111)

	if len(afterFirst) != 0 || len(afterSecond) != 1 || len(afterThird) != 0 {
		t.Fatalf("rows after the steps: %d, %d, %d", len(afterFirst), len(afterSecond), len(afterThird))
	}
}

// Feature: 收件匣背景任務
//
//	Scenario: 啟動時把 Rust 的 watermark 匯入一次、確認清單送到設定的主場（聊天與 topic）並帶按鈕，停止後不再送（go-inbox-candidates: Candidates are persisted before confirmation is sent）
//	  Given 內容為 UTC 04:30 的 last_digest_end.utc、主場為 chat 1001 topic 9、一則視窗內的請求
//	  When 啟動服務、跑一次 digest、停止、再跑一次 digest
//	  Then 啟動後 watermark 為 12:30+08:00；Bot API 收到一則 sendMessage：chat 1001、topic 9、文字含「Inbox 待確認」、第一顆按鈕資料為 inbox:add:-100777:42:1、第二顆為 inbox:dismiss；停止後的第二次 digest 沒有再送
func Test_Service_Start_ImportsTheWatermarkAndSendsToTheHome(t *testing.T) {
	fixture := newDigest(t)
	if err := os.MkdirAll(string(fixture.root), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(string(fixture.root), "last_digest_end.utc"), []byte("2026-11-22 04:30:00"), 0o600); err != nil {
		t.Fatal(err)
	}
	fixture.capture(t, domain.In, -100777, str("42"), 1, "2026-11-22T13:00:00+08:00", "請安排下週簡報")
	var mutex sync.Mutex
	var sent []map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		content, _ := io.ReadAll(request.Body)
		var body map[string]any
		_ = json.Unmarshal(content, &body)
		if strings.HasSuffix(request.URL.Path, "/sendMessage") {
			mutex.Lock()
			sent = append(sent, body)
			mutex.Unlock()
		}
		writer.Header().Set("Content-Type", "application/json")
		_, _ = writer.Write([]byte(`{"ok":true,"result":{"message_id":5}}`))
	}))
	t.Cleanup(server.Close)
	fixture.settings.Result.Config.Chat.GroupID = 1001
	home := int64(9)
	fixture.settings.Result.Config.Chat.HomeThreadID = &home
	service := &inbox.Service{Digest: fixture.digest, Root: fixture.root, State: fixture.repository, Poll: time.Hour}

	stop := service.Start(t.Context(), fixture.settings.Result.Config, telegram.NewClient(server.URL, "123:token"))
	watermark, _ := fixture.repository.LastEnd(t.Context())
	result := fixture.digest.RunNow(t.Context())
	stop()
	fixture.now = fixture.now.Add(time.Hour)
	_ = fixture.digest.RunNow(t.Context())

	mutex.Lock()
	defer mutex.Unlock()
	if watermark == nil || !watermark.Equal(at("2026-11-22 12:30:00")) || result != "Ran period_id=20261122-1230-1420" {
		t.Fatalf("watermark after start %v, result %q", watermark, result)
	}
	if len(sent) != 1 || sent[0]["chat_id"] != float64(1001) || sent[0]["message_thread_id"] != float64(9) || !strings.Contains(sent[0]["text"].(string), "Inbox 待確認") {
		t.Fatalf("sent %v", sent)
	}
	rows := sent[0]["reply_markup"].(map[string]any)["inline_keyboard"].([]any)
	buttons := rows[0].([]any)
	if buttons[0].(map[string]any)["callback_data"] != "inbox:add:-100777:42:1" || buttons[1].(map[string]any)["callback_data"] != "inbox:dismiss:-100777:42:1" {
		t.Fatalf("buttons %v", rows)
	}
}
