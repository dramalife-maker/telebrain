package servercmd

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"telebrain/cmd/rdbms/migrate"
	"telebrain/database/repository"
	settingsdomain "telebrain/domain/settings"
	"telebrain/environment"

	"pkg/rdbms"
)

const startupWait = 20 * time.Second

// errSignal is the cause a signal context is canceled with: it is not context.Canceled.
var errSignal = errors.New("interrupt signal received")

// heldBot is a Bot API that never answers one method of the startup; with rejectToken it refuses the token instead.
type heldBot struct {
	held        string
	rejectToken bool
	reached     chan struct{}
	once        sync.Once
}

func (bot *heldBot) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	method := request.URL.Path[strings.LastIndex(request.URL.Path, "/")+1:]
	_, _ = io.Copy(io.Discard, request.Body)
	if method == bot.held {
		bot.once.Do(func() { close(bot.reached) })
		select {
		case <-request.Context().Done():
		case <-time.After(startupWait):
		}
		return
	}
	writer.Header().Set("Content-Type", "application/json")
	switch {
	case method == "getMe" && bot.rejectToken:
		_, _ = writer.Write([]byte(`{"ok":false,"error_code":401,"description":"Unauthorized"}`))
	case method == "getMe":
		_, _ = writer.Write([]byte(`{"ok":true,"result":{"id":900001,"is_bot":true,"first_name":"B","username":"startup_bot"}}`))
	case method == "getUpdates":
		time.Sleep(100 * time.Millisecond)
		_, _ = writer.Write([]byte(`{"ok":true,"result":[]}`))
	default:
		_, _ = writer.Write([]byte(`{"ok":true,"result":{"message_id":1}}`))
	}
}

func (bot *heldBot) waitReached(t *testing.T) {
	t.Helper()
	select {
	case <-bot.reached:
	case <-time.After(startupWait):
		t.Fatalf("startup never called %s", bot.held)
	}
}

// startBot serves bot and points the server under test at it.
func startBot(t *testing.T, bot *heldBot) *heldBot {
	t.Helper()
	bot.reached = make(chan struct{})
	server := httptest.NewServer(bot)
	t.Cleanup(server.Close)
	t.Setenv("TELEBRAIN_TELEGRAM_API_URL", server.URL)
	return bot
}

// storedSettingsDatabase is a temporary database with complete settings, so the server starts in running mode.
func storedSettingsDatabase(t *testing.T) string {
	t.Helper()
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "startup.db")
	db, err := rdbms.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rdbms.Close(db) }()
	if err := migrate.Run(ctx, db, io.Discard); err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	_ = listener.Close()
	config := settingsdomain.NewFirstRunConfig()
	config.Chat.Token = "123456:STARTUP"
	config.Chat.Allowed = map[int64]settingsdomain.ChatAccess{1001: {UserIDs: []int64{1001}}}
	config.Chat.GroupID, config.Chat.AdminID = 1001, 1001
	config.MCP.Port, config.MCP.Token = uint16(port), "startup-mcp-token"
	if err := repository.NewSettingsRepository(db).Save(ctx, config); err != nil {
		t.Fatal(err)
	}
	return path
}

type syncBuffer struct {
	mutex   sync.Mutex
	content bytes.Buffer
}

func (buffer *syncBuffer) Write(data []byte) (int, error) {
	buffer.mutex.Lock()
	defer buffer.mutex.Unlock()
	return buffer.content.Write(data)
}

func (buffer *syncBuffer) String() string {
	buffer.mutex.Lock()
	defer buffer.mutex.Unlock()
	return buffer.content.String()
}

// recordedTray is a started tray whose dialogs and quits are recorded instead of shown.
type recordedTray struct {
	*tray
	mutex   sync.Mutex
	dialogs []string
	quits   int
}

func startRecordedTray(ctx context.Context, t *testing.T) *recordedTray {
	t.Helper()
	app, cleanup, err := assemble(ctx, environment.Options{DBPath: storedSettingsDatabase(t)})
	if err != nil {
		t.Fatal(err)
	}
	recorded := &recordedTray{tray: &tray{}}
	recorded.report = func(message string) {
		recorded.mutex.Lock()
		defer recorded.mutex.Unlock()
		recorded.dialogs = append(recorded.dialogs, message)
	}
	recorded.quit = func() {
		recorded.mutex.Lock()
		defer recorded.mutex.Unlock()
		recorded.quits++
	}
	recorded.start(ctx, app, cleanup)
	t.Cleanup(func() { _ = recorded.shutdown() })
	return recorded
}

func (recorded *recordedTray) waitWatched(t *testing.T) {
	t.Helper()
	select {
	case <-recorded.watched:
	case <-time.After(startupWait):
		t.Fatal("the tray never saw the server end")
	}
}

func (recorded *recordedTray) seen() ([]string, int) {
	recorded.mutex.Lock()
	defer recorded.mutex.Unlock()
	return append([]string(nil), recorded.dialogs...), recorded.quits
}

func captureLog(t *testing.T) *syncBuffer {
	t.Helper()
	logged := &syncBuffer{}
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(logged, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	return logged
}

// stopFailures are the messages with which the tray reports that the server or its shutdown failed. Other parts of
// the server may log the reads a shutdown cuts off.
func stopFailures(log string) []string {
	var found []string
	for _, line := range strings.Split(log, "\n") {
		for _, message := range []string{`msg="the server stopped" `, `msg="shutdown did not finish cleanly"`, `msg="tray mode cannot start"`} {
			if strings.Contains(line, message) {
				found = append(found, line)
			}
		}
	}
	return found
}

// Feature: 啟動途中結束
//
//	Scenario: 啟動途中從系統匣按結束是正常結束（go-desktop-shell: Shutdown during startup is a clean exit）
//	  Given 系統匣啟動的伺服器卡在 getMe 或問候訊息
//	  When 選「結束」，介面關閉後做收尾
//	  Then 沒有錯誤視窗；收尾沒有錯誤（行程以 0 結束）；log 記為依要求停止，沒有伺服器或收尾失敗的訊息
//
// spectra-scenario: go-desktop-shell / Exit while the greeting is being sent
func Test_Tray_ExitDuringStartup_IsClean(t *testing.T) {
	for _, held := range []string{"getMe", "sendMessage"} {
		t.Run(held, func(t *testing.T) {
			bot := startBot(t, &heldBot{held: held})
			logged := captureLog(t)
			recorded := startRecordedTray(t.Context(), t)
			bot.waitReached(t)

			recorded.exit()
			result := recorded.finish(nil)

			recorded.waitWatched(t)
			dialogs, quits := recorded.seen()
			if result != nil || len(dialogs) != 0 || quits != 1 {
				t.Fatalf("result %v dialogs %v quits %d", result, dialogs, quits)
			}
			if text := logged.String(); len(stopFailures(text)) != 0 || !strings.Contains(text, "stopped as asked") {
				t.Fatalf("log: %s", text)
			}
		})
	}
}

// Feature: 啟動途中結束
//
//	Scenario: 啟動途中由結束訊號取消是正常結束（go-desktop-shell: Shutdown during startup is a clean exit）
//	  Given 系統匣啟動的伺服器卡在問候訊息
//	  When 外層 context 以訊號的原因被取消（沒有按「結束」）
//	  Then 沒有錯誤視窗；介面被要求關閉；收尾沒有錯誤；log 記為依要求停止
func Test_Tray_SignalDuringStartup_IsClean(t *testing.T) {
	bot := startBot(t, &heldBot{held: "sendMessage"})
	logged := captureLog(t)
	ctx, signal := context.WithCancelCause(t.Context())
	recorded := startRecordedTray(ctx, t)
	bot.waitReached(t)

	signal(errSignal)

	recorded.waitWatched(t)
	result := recorded.finish(nil)
	dialogs, quits := recorded.seen()
	if result != nil || len(dialogs) != 0 || quits != 1 || len(stopFailures(logged.String())) != 0 || !strings.Contains(logged.String(), "stopped as asked") {
		t.Fatalf("result %v dialogs %v quits %d log %s", result, dialogs, quits, logged.String())
	}
}

// Feature: 啟動途中結束
//
//	Scenario: 沒有結束要求的啟動失敗照舊回報（go-desktop-shell: Shutdown during startup is a clean exit）
//	  Given Telegram 拒絕 bot token
//	  When 系統匣啟動伺服器
//	  Then 跳一個含原因的錯誤視窗、介面關閉；收尾回傳該錯誤（行程以非 0 結束）
//
// spectra-scenario: go-desktop-shell / Real startup failure still reported
func Test_Tray_StartupFailure_IsReported(t *testing.T) {
	startBot(t, &heldBot{rejectToken: true})
	logged := captureLog(t)
	recorded := startRecordedTray(t.Context(), t)

	recorded.waitWatched(t)
	result := recorded.finish(nil)

	dialogs, quits := recorded.seen()
	if len(stopFailures(logged.String())) != 1 {
		t.Fatalf("log: %s", logged.String())
	}
	if len(dialogs) != 1 || !strings.Contains(dialogs[0], "Unauthorized") || quits != 1 || result == nil || !strings.Contains(result.Error(), "Unauthorized") {
		t.Fatalf("result %v dialogs %v quits %d", result, dialogs, quits)
	}
}

// Feature: 啟動途中結束
//
//	Scenario: 前景模式啟動途中按 Ctrl+C 是正常結束，啟動失敗仍回傳錯誤（go-desktop-shell: Shutdown during startup is a clean exit）
//	  Given 前景模式的伺服器卡在 getMe 或問候訊息；另一個 token 被拒
//	  When 外層 context 以訊號的原因被取消
//	  Then 前者回傳 nil（行程以 0 結束）；後者回傳錯誤
//
// spectra-scenario: go-desktop-shell / Real startup failure still reported
func Test_Foreground_InterruptDuringStartup_IsClean(t *testing.T) {
	previous := slog.Default()
	t.Cleanup(func() { slog.SetDefault(previous) })
	for _, held := range []string{"getMe", "sendMessage"} {
		t.Run(held, func(t *testing.T) {
			bot := startBot(t, &heldBot{held: held})
			ctx, signal := context.WithCancelCause(t.Context())
			ended := make(chan error, 1)
			options := environment.Options{DBPath: storedSettingsDatabase(t)}
			go func() { ended <- runForeground(ctx, options) }()
			bot.waitReached(t)

			signal(errSignal)

			select {
			case err := <-ended:
				if err != nil {
					t.Fatalf("runForeground returned %v", err)
				}
			case <-time.After(startupWait):
				t.Fatal("runForeground did not return")
			}
		})
	}
	t.Run("rejected token", func(t *testing.T) {
		startBot(t, &heldBot{rejectToken: true})

		err := runForeground(t.Context(), environment.Options{DBPath: storedSettingsDatabase(t)})

		if err == nil || !strings.Contains(err.Error(), "Unauthorized") {
			t.Fatalf("runForeground returned %v", err)
		}
	})
}
