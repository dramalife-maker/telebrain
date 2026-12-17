package inbox_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"telebrain/application/inbox/command"
	"telebrain/application/inbox/query"
	todofake "telebrain/application/todo/unit_test/fake"
	"telebrain/application/userclient/unit_test/fake"
	"telebrain/cmd/rdbms/migrate"
	"telebrain/controllers/handler"
	controller "telebrain/controllers/inbox"
	"telebrain/controllers/middleware"
	"telebrain/database/repository"
	domain "telebrain/domain/inbox"
	"telebrain/domain/memory"
	runtimedomain "telebrain/domain/runtime"
	settingsdomain "telebrain/domain/settings"
	"telebrain/domain/todo"
	"telebrain/entity"
	services "telebrain/services/inbox"

	"github.com/gofiber/fiber/v3"
	"gorm.io/gorm"
	"pkg/rdbms"
)

var taipei = time.FixedZone("+08", 8*3600)

type modeFake struct{ mode entity.Mode }

func (provider *modeFake) Snapshot() runtimedomain.Snapshot {
	return runtimedomain.Snapshot{Mode: provider.mode}
}

// sinkFake answers adds from a script, optionally waiting for release.
type sinkFake struct {
	reference string
	failure   error
	release   chan struct{}
	calls     int
	// title and content are of the last add.
	title   string
	content string
}

func (sink *sinkFake) Add(ctx context.Context, _ domain.Record, title, content string) (string, error) {
	sink.calls++
	sink.title, sink.content = title, content
	if sink.release != nil {
		select {
		case <-sink.release:
		case <-ctx.Done():
			return "", ctx.Err()
		}
	}
	return sink.reference, sink.failure
}

type recordsFake struct{}

func (recordsFake) Find(chatID int64, threadID *string, messageID int64) (domain.Record, bool, error) {
	text := "請安排簡報"
	return domain.Record{MessageID: messageID, ChatID: chatID, ThreadID: threadID, Direction: domain.In, Text: &text}, true, nil
}

type fixture struct {
	app        *fiber.App
	advice     *repository.InboxAdviceRepository
	repository *repository.InboxCandidateRepository
	memories   *repository.MemoryRepository
	db         *gorm.DB
	settings   *fake.Settings
	runtime    *modeFake
	sink       *sinkFake
	port       *portFake
	controller *controller.Controller
	thread     *command.GetAdviceThread
	now        time.Time
	// media is the photo folder of the advice.
	media string
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	t.Cleanup(cancel)
	db, err := rdbms.Open(ctx, filepath.Join(t.TempDir(), "inbox.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rdbms.Close(db) })
	if err := migrate.Run(ctx, db, io.Discard); err != nil {
		t.Fatal(err)
	}
	// the todo sink answers todo 12, which has to exist to be linked
	for range 12 {
		if _, err := repository.NewTodoRepository(db).Create(ctx, todo.Draft{Title: "待辦", At: time.Now()}); err != nil {
			t.Fatal(err)
		}
	}
	config := settingsdomain.NewFirstRunConfig()
	config.Inbox.UserClientConfigured = true
	f := &fixture{
		advice:     repository.NewInboxAdviceRepository(db),
		repository: repository.NewInboxCandidateRepository(db),
		memories:   repository.NewMemoryRepository(db),
		db:         db,
		settings:   &fake.Settings{Result: settingsdomain.LoadResult{State: settingsdomain.LoadStateLoaded, Config: config}},
		runtime:    &modeFake{mode: entity.ModeRunning},
		sink:       &sinkFake{reference: "12"},
		port:       &portFake{},
		now:        time.Date(2026, 11, 22, 14, 20, 0, 0, taipei),
		media:      filepath.Join(t.TempDir(), "inbox-media"),
	}
	clock := func() time.Time { return f.now }
	f.thread = command.NewGetAdviceThread(f.advice, f.port)
	add := command.NewAddCandidate(f.repository, recordsFake{}, f.sink, clock)
	f.controller = controller.NewController(
		query.NewListInbox(f.settings, f.repository, f.repository, f.advice, f.memories, clock).WithAutoCounts(repository.NewInboxAdviceOutboundRepository(db)),
		add,
		command.NewDismissCandidate(f.repository, clock),
		command.NewRestoreCandidate(f.repository, clock),
		command.NewAcceptAdvice(f.advice, f.repository, recordsFake{}, add, clock),
		command.NewDismissAdvice(f.advice, f.repository, clock),
		command.NewRestoreAdvice(f.advice, nil, clock),
		f.thread,
		command.NewSendAdviceMessage(f.advice, f.port, clock),
		command.NewAdoptAdviceDraft(f.advice, recordsFake{}, &services.AdviceRunner{}, clock),
		command.NewDiscardAdviceProposal(f.advice, clock),
		command.NewResetAdviceSession(f.advice, f.advice, f.port),
		query.NewAdvicePhotos(f.advice, services.NewPhotoStore(f.media)),
		command.NewSaveAdviceMemo(f.advice, &todofake.Publisher{}, silentNotices{}, clock),
		command.NewSetAdviceKind(f.advice, recordsFake{}, clock),
		query.NewRelatedAdvice(f.advice, f.memories, clock),
		f.runtime,
	)
	f.app = fiber.New(fiber.Config{ErrorHandler: middleware.ErrorHandler})
	f.app.Get("/api/inbox", handler.ResponseHandler(f.controller.List))
	f.app.Post("/api/inbox/candidates/:id/accept", handler.EmptyHandler(f.controller.Accept))
	f.app.Post("/api/inbox/candidates/:id/dismiss", handler.EmptyHandler(f.controller.Dismiss))
	f.app.Post("/api/inbox/candidates/:id/restore", handler.EmptyHandler(f.controller.Restore))
	f.app.Post("/api/inbox/advice/:id/accept", handler.EmptyHandler(f.controller.AcceptAdvice))
	f.app.Post("/api/inbox/advice/:id/dismiss", handler.EmptyHandler(f.controller.DismissAdvice))
	f.app.Post("/api/inbox/advice/:id/restore", handler.EmptyHandler(f.controller.RestoreAdvice))
	f.app.Get("/api/inbox/advice/:id/thread", handler.EmptyHandler(f.controller.Thread))
	f.app.Post("/api/inbox/advice/:id/session/reset", handler.EmptyHandler(f.controller.ResetSession))
	f.app.Get("/api/inbox/advice/:id", handler.EmptyHandler(f.controller.Advice))
	f.app.Get("/api/inbox/advice/:id/images/:message_id", handler.EmptyHandler(f.controller.Image))
	f.app.Post("/api/inbox/advice/:id/messages", handler.EmptyHandler(f.controller.SendMessage))
	f.app.Post("/api/inbox/advice/:id/proposal/adopt", handler.EmptyHandler(f.controller.AdoptProposal))
	f.app.Post("/api/inbox/advice/:id/proposal/discard", handler.EmptyHandler(f.controller.DiscardProposal))
	f.app.Post("/api/inbox/advice/:id/memo", handler.EmptyHandler(f.controller.SaveMemo))
	f.app.Post("/api/inbox/advice/:id/kind", handler.EmptyHandler(f.controller.SetKind))
	f.app.Get("/api/inbox/advice/:id/related", handler.EmptyHandler(f.controller.Related))
	return f
}

func (f *fixture) seed(t *testing.T, createdAt time.Time, messageIDs ...int64) {
	t.Helper()
	title := "工作群"
	var candidates []domain.NewCandidate
	for _, id := range messageIDs {
		date := createdAt
		candidates = append(candidates, domain.NewCandidate{ChatID: -100777, ThreadKey: "42", MessageID: id, Label: "[工作群] 同事: 請安排", ChatTitle: &title, MessageDate: &date, Text: "請安排簡報"})
	}
	if err := f.repository.SaveDigest(t.Context(), domain.DigestRun{Candidates: candidates, End: createdAt, At: createdAt}); err != nil {
		t.Fatal(err)
	}
}

func (f *fixture) call(t *testing.T, method, path string) (int, map[string]any) {
	t.Helper()
	return f.callWith(t, method, path, "")
}

func (f *fixture) callWith(t *testing.T, method, path, body string) (int, map[string]any) {
	t.Helper()
	response, err := f.app.Test(httptest.NewRequest(method, path, strings.NewReader(body)), fiber.TestConfig{Timeout: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	raw, _ := io.ReadAll(response.Body)
	decoded := map[string]any{}
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("body %q: %v", raw, err)
	}
	return response.StatusCode, decoded
}

// Feature: 收件匣 API
//
//	Scenario: GET /api/inbox 的 JSON：last/next digest（UTC）、pending_count、候選欄位與 expired；未啟用或未執行時回 {ok:true, enabled:false}（go-inbox-candidates: Digest and inbox API parity）
//	  Given 現在 2026-11-22 14:20 +08:00，一筆 8 天前與一筆剛建立的候選，上次 digest 12:30
//	  When GET /api/inbox
//	  Then ok 為真；last_digest_at "2026-11-22 04:30:00"、next_digest_at "2026-11-22 12:00:00"（20:00+08:00）；pending_count 1；候選依新到舊，欄位 id／chat_id／thread_id（"42"）／message_id／label／chat_title／thread_title／message_date／text／created_at（UTC）／expired；advice 為空陣列；setup 模式或使用者帳號未設定時 enabled 為 false
func Test_List_ShapeAndDisabledCases(t *testing.T) {
	f := newFixture(t)
	f.seed(t, f.now.AddDate(0, 0, -8), 1)
	f.seed(t, f.now.Add(-time.Minute), 2)
	if err := f.repository.SaveDigest(t.Context(), domain.DigestRun{End: time.Date(2026, 11, 22, 12, 30, 0, 0, taipei), At: f.now}); err != nil {
		t.Fatal(err)
	}

	status, body := f.call(t, http.MethodGet, "/api/inbox")

	candidates, _ := body["candidates"].([]any)
	first, _ := candidates[0].(map[string]any)
	second, _ := candidates[1].(map[string]any)
	if status != 200 || body["ok"] != true || body["last_digest_at"] != "2026-11-22 04:30:00" || body["next_digest_at"] != "2026-11-22 12:00:00" || body["pending_count"] != float64(1) || len(candidates) != 2 {
		t.Fatalf("list %d %v", status, body)
	}
	if first["message_id"] != float64(2) || first["expired"] != false || first["thread_id"] != "42" || first["label"] != "[工作群] 同事: 請安排" || first["chat_title"] != "工作群" || first["thread_title"] != nil ||
		first["text"] != "請安排簡報" || first["created_at"] != "2026-11-22 06:19:00" || first["chat_id"] != float64(-100777) || first["id"] == nil || first["message_date"] == nil || second["expired"] != true {
		t.Fatalf("candidates %v", candidates)
	}
	if advice, isList := body["advice"].([]any); !isList || len(advice) != 0 {
		t.Fatalf("advice %v", body["advice"])
	}

	f.settings.Result.Config.Inbox.UserClientConfigured = false
	_, notConfigured := f.call(t, http.MethodGet, "/api/inbox")
	f.settings.Result.Config.Inbox.UserClientConfigured = true
	f.runtime.mode = entity.ModeSetup
	_, inSetup := f.call(t, http.MethodGet, "/api/inbox")
	if notConfigured["ok"] != true || notConfigured["enabled"] != false || inSetup["ok"] != true || inSetup["enabled"] != false || notConfigured["candidates"] != nil {
		t.Fatalf("disabled: %v / %v", notConfigured, inSetup)
	}
}

// Feature: 收件匣 API
//
//	Scenario: 候選動作的狀態碼與文字：成功 200、sink 失敗 502 且仍 pending、處理中 409、已處理 400、不存在 404、逾時 504、未啟用 503、只有已略過的可復原（go-inbox-candidates: Digest and inbox API parity）
//	  Given 數筆候選與可編排的 sink
//	  When 對它們 accept／dismiss／restore
//	  Then 狀態碼與錯誤文字依 Rust；sink 失敗後候選仍 pending 並可再試；accept 成功回 {ok:true, ref}；已處理再動作回 400「這則已處理過」；復原非 dismissed 回 400「只有已略過的候選可以復原」；未啟用回 503「收件匣未在執行中」
func Test_Actions_StatusCodes(t *testing.T) {
	f := newFixture(t)
	f.seed(t, f.now, 1, 2, 3)
	first, _ := f.repository.FindByKey(t.Context(), -100777, "42", 1)
	second, _ := f.repository.FindByKey(t.Context(), -100777, "42", 2)

	f.sink.failure = errors.New("notion 無回應")
	failStatus, failBody := f.call(t, http.MethodPost, "/api/inbox/candidates/"+itoa(first.ID)+"/accept")
	stillPending, _ := f.repository.Get(t.Context(), first.ID)
	f.sink.failure = nil
	okStatus, okBody := f.call(t, http.MethodPost, "/api/inbox/candidates/"+itoa(first.ID)+"/accept")
	againStatus, againBody := f.call(t, http.MethodPost, "/api/inbox/candidates/"+itoa(first.ID)+"/dismiss")
	dismissStatus, dismissBody := f.call(t, http.MethodPost, "/api/inbox/candidates/"+itoa(second.ID)+"/dismiss")
	restoreStatus, restoreBody := f.call(t, http.MethodPost, "/api/inbox/candidates/"+itoa(second.ID)+"/restore")
	notDismissedStatus, notDismissedBody := f.call(t, http.MethodPost, "/api/inbox/candidates/"+itoa(second.ID)+"/restore")
	missingStatus, missingBody := f.call(t, http.MethodPost, "/api/inbox/candidates/999/accept")
	badIDStatus, _ := f.call(t, http.MethodPost, "/api/inbox/candidates/abc/dismiss")

	if failStatus != 502 || failBody["ok"] != false || failBody["error"] != "notion 無回應" || stillPending.Status != domain.Pending || stillPending.ClaimedAt != nil {
		t.Fatalf("sink failure: %d %v, candidate %+v", failStatus, failBody, stillPending)
	}
	if okStatus != 200 || okBody["ok"] != true || okBody["ref"] != "12" || againStatus != 400 || againBody["error"] != "這則已處理過" {
		t.Fatalf("accept/dismiss again: %d %v / %d %v", okStatus, okBody, againStatus, againBody)
	}
	if dismissStatus != 200 || dismissBody["ok"] != true || restoreStatus != 200 || restoreBody["ok"] != true || notDismissedStatus != 400 || notDismissedBody["error"] != "只有已略過的候選可以復原" {
		t.Fatalf("dismiss/restore: %d %v / %d %v / %d %v", dismissStatus, dismissBody, restoreStatus, restoreBody, notDismissedStatus, notDismissedBody)
	}
	if missingStatus != 404 || missingBody["error"] != "找不到候選" || badIDStatus != 404 {
		t.Fatalf("missing: %d %v, bad id %d", missingStatus, missingBody, badIDStatus)
	}

	f.settings.Result.Config.Inbox.UserClientConfigured = false
	offStatus, offBody := f.call(t, http.MethodPost, "/api/inbox/candidates/"+itoa(second.ID)+"/dismiss")
	f.settings.Result.Config.Inbox.UserClientConfigured = true
	f.runtime.mode = entity.ModeSetup
	setupStatus, setupBody := f.call(t, http.MethodPost, "/api/inbox/candidates/"+itoa(second.ID)+"/accept")
	if offStatus != 503 || offBody["error"] != "收件匣未在執行中" || setupStatus != 503 || setupBody["error"] != "收件匣未在執行中" {
		t.Fatalf("disabled: %d %v / %d %v", offStatus, offBody, setupStatus, setupBody)
	}
}

// Feature: 收件匣 API
//
//	Scenario: 同一候選 add 進行中時再 accept 回 409、dismiss 回 409；accept 等不到 sink 時回 504，之後 sink 完成候選仍成為 captured（go-inbox-candidates: Candidate actions are claimed）
//	  Given 一個卡在 sink 的 accept（逾時設 100 ms）
//	  When 它逾時回應、同一候選再 accept 與 dismiss、之後放行 sink
//	  Then 第一個 accept 回 504「逾時」；再 accept 與 dismiss 都回 409「處理中」；放行後候選為 captured
func Test_Accept_TimeoutKeepsTheAddRunning(t *testing.T) {
	f := newFixture(t)
	f.controller.AcceptTimeout = 100 * time.Millisecond
	f.sink.release = make(chan struct{})
	f.seed(t, f.now, 1)
	candidate, _ := f.repository.FindByKey(t.Context(), -100777, "42", 1)

	timeoutStatus, timeoutBody := f.call(t, http.MethodPost, "/api/inbox/candidates/"+itoa(candidate.ID)+"/accept")
	secondStatus, secondBody := f.call(t, http.MethodPost, "/api/inbox/candidates/"+itoa(candidate.ID)+"/accept")
	dismissStatus, dismissBody := f.call(t, http.MethodPost, "/api/inbox/candidates/"+itoa(candidate.ID)+"/dismiss")
	close(f.sink.release)
	deadline := time.Now().Add(5 * time.Second)
	var done domain.Candidate
	for time.Now().Before(deadline) {
		done, _ = f.repository.Get(t.Context(), candidate.ID)
		if done.Status == domain.Captured {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	if timeoutStatus != 504 || timeoutBody["error"] != "逾時" || secondStatus != 409 || secondBody["error"] != "處理中" || dismissStatus != 409 || dismissBody["error"] != "處理中" || done.Status != domain.Captured {
		t.Fatalf("timeout %d %v, second %d %v, dismiss %d %v, final %+v", timeoutStatus, timeoutBody, secondStatus, secondBody, dismissStatus, dismissBody, done)
	}
}

func itoa(id int64) string { return strconv.FormatInt(id, 10) }

// sentAdvice stores an advice that owns message 7 of the chat and is delivered as message 900.
func (f *fixture) sentAdvice(t *testing.T) int64 {
	t.Helper()
	return f.sentAdviceFrom(t, 7)
}

// sentAdviceFrom stores a delivered advice of source message (topic "42" for message 7, the message id otherwise) on
// home message 893 + message.
func (f *fixture) sentAdviceFrom(t *testing.T, message int64) int64 {
	t.Helper()
	title, topic := "工作群", "42"
	if message != 7 {
		topic = itoa(message)
	}
	id, created, err := f.advice.CreateBatch(t.Context(), domain.NewAdviceBatch{
		SourceChatID: -100777, SourceThreadKey: topic, ChatTitle: &title, InputSnapshot: "snapshot", HomeChatID: 1001,
		Sources: []domain.SourceRef{{ChatID: -100777, ThreadKey: topic, MessageID: message}}, SnapshotMaxMessageID: message,
	}, f.now)
	if err != nil || !created {
		t.Fatalf("create advice: %v %v", created, err)
	}
	result := `{"decision":"suggest","summary":"對方請確認範圍","facts":["來源有請求"],"questions":["範圍是什麼？"],"next_step":"回覆釐清","reply_draft":"請問細部範圍？"}`
	for _, step := range []func() (bool, error){
		func() (bool, error) { return f.advice.ReserveAnalysis(t.Context(), id, f.now, 3, 10*time.Minute) },
		func() (bool, error) { return f.advice.RecordSuccess(t.Context(), id, result, f.now) },
		func() (bool, error) { return f.advice.ReserveDelivery(t.Context(), id, f.now, 3, 10*time.Minute) },
		func() (bool, error) { return f.advice.RecordDeliverySuccess(t.Context(), id, 893+message, nil, f.now) },
	} {
		if ok, err := step(); err != nil || !ok {
			t.Fatalf("prepare advice: %v %v", ok, err)
		}
	}
	return id
}

// Feature: 收件匣 API
//
//	Scenario: GET /api/inbox 列出已送出的建議與它的結構化內容；建議持有來源的候選不列出（go-inbox-advice: The digest excludes advice-owned sources）
//	  Given 一則已送出的建議持有訊息 7，另有訊息 7 與 8 的候選
//	  When GET /api/inbox
//	  Then advice 有一筆：id／chat_title／thread_title／summary／facts／next_step／questions／reply_draft／sent_at（UTC）／todo_ref／expired；沒有標題的舊資料以 summary 當 title；只列出訊息 8 的候選；pending_count 為 2
//
// spectra-scenario: inbox-proactive-advice / Old Advice without a title shows its summary
func Test_List_IncludesAdviceAndHidesItsSources(t *testing.T) {
	f := newFixture(t)
	f.seed(t, f.now, 7, 8)
	id := f.sentAdvice(t)

	status, body := f.call(t, http.MethodGet, "/api/inbox")

	advice, _ := body["advice"].([]any)
	candidates, _ := body["candidates"].([]any)
	if status != 200 || len(advice) != 1 || len(candidates) != 1 || body["pending_count"] != float64(2) {
		t.Fatalf("list %d %v", status, body)
	}
	item, _ := advice[0].(map[string]any)
	facts, _ := item["facts"].([]any)
	if item["id"] != float64(id) || item["chat_title"] != "工作群" || item["thread_title"] != nil || item["title"] != "對方請確認範圍" || item["summary"] != "對方請確認範圍" || item["next_step"] != "回覆釐清" || len(facts) != 1 ||
		item["reply_draft"] != "請問細部範圍？" || item["sent_at"] != "2026-11-22 06:20:00" || item["todo_ref"] != nil || !reflect.DeepEqual(item["todo_ids"], []any{}) || item["expired"] != false {
		t.Fatalf("advice %v", item)
	}
}

// Feature: 收件匣 API
//
//	Scenario: 建議動作的狀態碼與文字：加入待辦 200 並寫回 ref、再加入 400「狀態不符」、sink 失敗 502 且 todo_ref 仍空、略過／復原 200、不存在 404、未啟用 503（go-inbox-advice: Telegram add-to-todo from the Advice notice）
//	  Given 一則已送出的建議與可編排的 sink
//	  When 加入待辦（先失敗、再成功、再一次）、略過、再略過、復原、對不存在的建議動作、在 setup 模式動作
//	  Then 依序 502／200 帶 ref 12／400；略過 200，再略過 400；復原 200；不存在 404「找不到建議」；setup 模式 503「收件匣未在執行中」；列表中的 todo_ref 為 12
func Test_AdviceActions_StatusCodes(t *testing.T) {
	f := newFixture(t)
	id := f.sentAdvice(t)
	path := "/api/inbox/advice/" + itoa(id)

	f.sink.failure = errors.New("notion 無回應")
	failStatus, failBody := f.call(t, http.MethodPost, path+"/accept")
	f.sink.failure = nil
	okStatus, okBody := f.call(t, http.MethodPost, path+"/accept")
	againStatus, againBody := f.call(t, http.MethodPost, path+"/accept")
	dismissStatus, _ := f.call(t, http.MethodPost, path+"/dismiss")
	dismissAgainStatus, dismissAgainBody := f.call(t, http.MethodPost, path+"/dismiss")
	restoreStatus, _ := f.call(t, http.MethodPost, path+"/restore")
	missingStatus, missingBody := f.call(t, http.MethodPost, "/api/inbox/advice/999/dismiss")
	f.runtime.mode = entity.ModeSetup
	setupStatus, setupBody := f.call(t, http.MethodPost, path+"/accept")
	f.runtime.mode = entity.ModeRunning
	_, listing := f.call(t, http.MethodGet, "/api/inbox")

	if failStatus != 502 || failBody["error"] != "notion 無回應" || okStatus != 200 || okBody["ref"] != "12" || againStatus != 400 || againBody["error"] != "狀態不符" {
		t.Fatalf("accept: %d %v / %d %v / %d %v", failStatus, failBody, okStatus, okBody, againStatus, againBody)
	}
	if dismissStatus != 200 || dismissAgainStatus != 400 || dismissAgainBody["error"] != "狀態不符" || restoreStatus != 200 || missingStatus != 404 || missingBody["error"] != "找不到建議" || setupStatus != 503 || setupBody["error"] != "收件匣未在執行中" {
		t.Fatalf("dismiss: %d / %d %v / restore %d / %d %v / %d %v", dismissStatus, dismissAgainStatus, dismissAgainBody, restoreStatus, missingStatus, missingBody, setupStatus, setupBody)
	}
	advice, _ := listing["advice"].([]any)
	item, _ := advice[0].(map[string]any)
	if len(advice) != 1 || item["todo_ref"] != "12" || !reflect.DeepEqual(item["todo_ids"], []any{float64(12)}) || f.sink.calls != 2 {
		t.Fatalf("advice %v, sink calls %d", advice, f.sink.calls)
	}
}

// portFake is the running brain of the discussion.
type portFake struct {
	busy    bool
	down    bool
	replies []string
	queued  []string
}

func (port *portFake) Busy(int64) bool { return port.busy }

func (port *portFake) WhileIdle(_ int64, act func() error) (bool, error) {
	if port.busy {
		return false, nil
	}
	return true, act()
}

func (port *portFake) SendReply(_ context.Context, _ int64, _ *int64, _ int64, text string) (int64, error) {
	if port.down {
		return 0, domain.ErrDiscussionUnavailable
	}
	port.replies = append(port.replies, text)
	return 7000 + int64(len(port.replies)), nil
}

func (port *portFake) Enqueue(_ int64, _ *int64, _ int64, text string) error {
	port.queued = append(port.queued, text)
	return nil
}

// Feature: 收件匣 API
//
//	Scenario: 討論 API：送出訊息回 202 帶訊息 id，討論串列出訊息、提議、答覆、草稿與 busy；提議採用與捨棄；各種拒絕的狀態碼與文字（go-inbox-advice-thread: Advice discussion parity）
//	  Given 一則已送出的建議、一個可運作的大腦
//	  When 讀討論串、送出訊息（正常、空白、不是 JSON、大腦未執行、不存在的建議）、寫入提議後採用、再採用、捨棄
//	  Then 討論串一開始 messages 為空、proposal 為 null、answers 為 {}、busy 為 false；送出回 202 與 message_id 7001，之後 messages 有一則 user／console；空白 400「訊息文字須介於 1 到 4000 字元」；壞 JSON 400「無效的請求內容」；大腦未執行 503「建議討論服務未在執行中」；不存在 404「找不到建議」；採用後 reply_draft 為新草稿、proposal 為 null；再採用 400「無待處理的草稿提議」；捨棄沒有提議 400；busy 反映大腦
//
// spectra-scenario: inbox-advice-thread / Thread after a proposal
func Test_AdviceThread_API(t *testing.T) {
	f := newFixture(t)
	id := f.sentAdvice(t)
	base := "/api/inbox/advice/" + itoa(id)

	_, empty := f.call(t, http.MethodGet, base+"/thread")
	sentStatus, sentBody := f.callWith(t, http.MethodPost, base+"/messages", `{"text":" 舊版週五可以先給 "}`)
	blankStatus, blankBody := f.callWith(t, http.MethodPost, base+"/messages", `{"text":"   "}`)
	badStatus, badBody := f.callWith(t, http.MethodPost, base+"/messages", `not json`)
	f.port.down = true
	downStatus, downBody := f.callWith(t, http.MethodPost, base+"/messages", `{"text":"hi"}`)
	f.port.down = false
	missingStatus, missingBody := f.callWith(t, http.MethodPost, "/api/inbox/advice/999/messages", `{"text":"hi"}`)
	proposal := `{"reply_draft":"B","created_at":"2026-11-22T14:00:00+08:00"}`
	if ok, err := f.advice.SetProposal(t.Context(), id, &proposal, nil, f.now); err != nil || !ok {
		t.Fatalf("propose: %v %v", ok, err)
	}
	f.port.busy = true
	_, withProposal := f.call(t, http.MethodGet, base+"/thread")
	adoptStatus, _ := f.call(t, http.MethodPost, base+"/proposal/adopt")
	adoptAgainStatus, adoptAgainBody := f.call(t, http.MethodPost, base+"/proposal/adopt")
	discardStatus, discardBody := f.call(t, http.MethodPost, base+"/proposal/discard")
	_, adopted := f.call(t, http.MethodGet, base+"/thread")
	notFoundStatus, _ := f.call(t, http.MethodGet, "/api/inbox/advice/999/thread")

	messages, _ := adopted["messages"].([]any)
	first, _ := messages[0].(map[string]any)
	if empty["ok"] != true || len(empty["messages"].([]any)) != 0 || empty["proposal"] != nil || len(empty["answers"].(map[string]any)) != 0 || empty["busy"] != false || empty["reply_draft"] != "請問細部範圍？" {
		t.Fatalf("empty thread = %v", empty)
	}
	if sentStatus != 202 || sentBody["message_id"] != float64(7001) || first["role"] != "user" || first["via"] != "console" || first["text"] != "舊版週五可以先給" || first["created_at"] == nil {
		t.Fatalf("sent %d %v, message %v", sentStatus, sentBody, first)
	}
	if blankStatus != 400 || blankBody["error"] != "訊息文字須介於 1 到 4000 字元" || badStatus != 400 || badBody["error"] != "無效的請求內容" ||
		downStatus != 503 || downBody["error"] != "建議討論服務未在執行中" || missingStatus != 404 || missingBody["error"] != "找不到建議" {
		t.Fatalf("refusals: %d %v / %d %v / %d %v / %d %v", blankStatus, blankBody, badStatus, badBody, downStatus, downBody, missingStatus, missingBody)
	}
	draft, _ := withProposal["proposal"].(map[string]any)
	if draft["reply_draft"] != "B" || withProposal["busy"] != true || adopted["proposal"] != nil || adopted["reply_draft"] != "B" {
		t.Fatalf("with proposal %v, adopted %v", withProposal, adopted)
	}
	if adoptStatus != 200 || adoptAgainStatus != 400 || adoptAgainBody["error"] != "無待處理的草稿提議" || discardStatus != 400 || discardBody["error"] != "無待處理的草稿提議" || notFoundStatus != 404 {
		t.Fatalf("proposal actions: %d / %d %v / %d %v / %d", adoptStatus, adoptAgainStatus, adoptAgainBody, discardStatus, discardBody, notFoundStatus)
	}
	if len(f.port.queued) != 1 || f.port.queued[0] != "舊版週五可以先給" {
		t.Fatalf("queued %q", f.port.queued)
	}
}

// Feature: 重開建議討論 session
//
//	Scenario: 沒有紀錄也回 200；回答中 409；不存在 404；runtime 未執行 503（inbox-advice-thread: Reset an advice discussion session from the panel）
//	  Given 一則已送出的建議
//	  When 依序在閒置、回答中、不存在的編號、runtime 停止時要求重設
//	  Then 依序 200、409、404、503
//
// spectra-scenario: inbox-advice-thread / Reset while answering
func Test_ResetSession_StatusCodes(t *testing.T) {
	f := newFixture(t)
	path := "/api/inbox/advice/" + strconv.FormatInt(f.sentAdvice(t), 10) + "/session/reset"

	idle, _ := f.call(t, http.MethodPost, path)
	f.port.busy = true
	busy, refused := f.call(t, http.MethodPost, path)
	f.port.busy = false
	missing, _ := f.call(t, http.MethodPost, "/api/inbox/advice/999/session/reset")
	f.runtime.mode = entity.ModeSetup
	stopped, _ := f.call(t, http.MethodPost, path)

	if idle != http.StatusOK || busy != http.StatusConflict || refused["error"] != domain.ErrAdviceBusy.Error() || missing != http.StatusNotFound || stopped != http.StatusServiceUnavailable {
		t.Fatalf("statuses %d %d %d %d, refused %v", idle, busy, missing, stopped, refused)
	}
}

type silentNotices struct{}

func (silentNotices) Added(context.Context, string, memory.Scope)   {}
func (silentNotices) Updated(context.Context, string, memory.Scope) {}

// informationalAdvice is a delivered advice of kind fyi with a memo.
func (f *fixture) informationalAdvice(t *testing.T) int64 {
	t.Helper()
	id := f.sentAdvice(t)
	result := `{"decision":"suggest","kind":"fyi","summary":"部署時間","facts":[],"questions":[],"next_step":"","memo":{"title":"部署時間","content":"週五部署","tag":"工作群","expires_at":"2999-01-01"}}`
	if err := f.db.Exec(`UPDATE inbox_advice_batches SET result_json = ? WHERE id = ?`, result, id).Error; err != nil {
		t.Fatal(err)
	}
	return id
}

func listedAdvice(t *testing.T, f *fixture) []any {
	t.Helper()
	status, body := f.call(t, http.MethodGet, "/api/inbox")
	if status != http.StatusOK {
		t.Fatalf("list %d %v", status, body)
	}
	advice, _ := body["advice"].([]any)
	return advice
}

// Feature: 建議的記憶草稿 API
//
//	Scenario: 列表帶 kind、memo、補標籤與已記下的記憶；知會卡記下後離開清單
//	  Given 一張知會卡
//	  When 列出、記下、再列出
//	  Then 列出時 kind 為 fyi、memo 四欄、memories 空；記下回 {ok, memory_id, dismissed:true}；清單不再有它
//
// spectra-scenario: inbox-http-api / Informational memo is saved and the Advice leaves the list
func Test_SaveMemo_InformationalLeavesTheList(t *testing.T) {
	f := newFixture(t)
	id := f.informationalAdvice(t)

	before := listedAdvice(t, f)
	status, saved := f.callWith(t, http.MethodPost, "/api/inbox/advice/"+itoa(id)+"/memo", `{"title":"部署時間","content":"週五部署","tag":null,"expires_at":""}`)
	after := listedAdvice(t, f)

	item, _ := before[0].(map[string]any)
	memo, _ := item["memo"].(map[string]any)
	memories, isList := item["memories"].([]any)
	if item["kind"] != "fyi" || memo["title"] != "部署時間" || memo["content"] != "週五部署" || memo["tag"] != "工作群" || memo["expires_at"] != "2999-01-01" ||
		item["memo_tag"] != "工作群" || !isList || len(memories) != 0 {
		t.Fatalf("listed %v", item)
	}
	if status != http.StatusOK || saved["ok"] != true || saved["memory_id"] != float64(1) || saved["dismissed"] != true || len(after) != 0 {
		t.Fatalf("save %d %v, then %v", status, saved, after)
	}
}

// Feature: 建議的記憶草稿 API
//
//	Scenario: 沒有 kind 的舊建議是 action；記下後仍列出並帶記憶
//	  Given 一張舊格式的建議
//	  When 記下後列出
//	  Then kind 為 action、memo 為 null；回應沒有 dismissed；memories 帶編號與顯示標題
//
// spectra-scenario: inbox-http-api / Action memo keeps the Advice open
func Test_SaveMemo_ActionKeepsTheAdvice(t *testing.T) {
	f := newFixture(t)
	id := f.sentAdvice(t)

	status, saved := f.callWith(t, http.MethodPost, "/api/inbox/advice/"+itoa(id)+"/memo", `{"content":"週五部署"}`)
	listed := listedAdvice(t, f)

	if status != http.StatusOK || saved["dismissed"] != nil || len(listed) != 1 {
		t.Fatalf("save %d %v, listed %v", status, saved, listed)
	}
	item, _ := listed[0].(map[string]any)
	memories, _ := item["memories"].([]any)
	if item["kind"] != "action" || item["memo"] != nil || len(memories) != 1 {
		t.Fatalf("listed %v", item)
	}
	if first, _ := memories[0].(map[string]any); first["id"] != float64(1) || first["display_title"] != "週五部署" {
		t.Fatalf("memories %v", memories)
	}
}

// Feature: 建議的記憶草稿 API
//
//	Scenario: 拒絕的狀態碼與訊息
//	  Given 一張知會卡
//	  When 送超長標題、壞日期、空內容、不存在的 replace_id、壞本文、不存在的建議、略過後再記
//	  Then 依序 400 記憶 API 的訊息、404「找不到該記憶」、400、404「找不到建議」、400「這則建議已處理」；沒有寫入任何記憶
//
// spectra-scenario: inbox-http-api / Invalid memo writes nothing
// spectra-scenario: inbox-http-api / Handled Advice rejects a memo
// spectra-scenario: habit-learning / Agent tools cannot write habits
func Test_SaveMemo_Refusals(t *testing.T) {
	f := newFixture(t)
	id := f.informationalAdvice(t)
	path := "/api/inbox/advice/" + itoa(id) + "/memo"
	refusals := []struct {
		path, body string
		status     int
		message    string
	}{
		{path, `{"title":"` + strings.Repeat("字", 61) + `","content":"c"}`, 400, "標題最多 60 字"},
		{path, `{"content":"c","expires_at":"2026/12/12"}`, 400, "有效期格式錯誤"},
		{path, `{"content":" "}`, 400, "記憶內容不可為空"},
		{path, `{"content":"c","replace_id":99}`, 404, "找不到該記憶"},
		{path, `{"content":"c","tag":" 習慣 "}`, 400, "「習慣」只能從每天的提議採用，不能用「記下來」存或覆寫"},
		{path, `not json`, 400, "無效的請求內容"},
		{"/api/inbox/advice/999/memo", `{"content":"c"}`, 404, "找不到建議"},
	}
	for _, refusal := range refusals {
		status, body := f.callWith(t, http.MethodPost, refusal.path, refusal.body)
		if status != refusal.status || body["error"] != refusal.message {
			t.Fatalf("%s %s: %d %v", refusal.path, refusal.body, status, body)
		}
	}
	if status, _ := f.call(t, http.MethodPost, "/api/inbox/advice/"+itoa(id)+"/dismiss"); status != http.StatusOK {
		t.Fatalf("dismiss %d", status)
	}
	status, body := f.callWith(t, http.MethodPost, path, `{"content":"c"}`)

	memories, err := f.memories.ListAll(t.Context())
	if status != 400 || body["error"] != "這則建議已處理" || err != nil || len(memories) != 0 {
		t.Fatalf("handled: %d %v, memories %v %v", status, body, memories, err)
	}
}

// Feature: 建議的卡片類型 API
//
//	Scenario: 手動切換、加入待辦自動轉待辦卡、拒絕的值與狀態
//	  Given 一張知會卡
//	  When 切成 action、切回 fyi、送未知值，再加入待辦、記下記憶、略過後切換、對不存在的建議切換
//	  Then 切換只改 kind；未知值 400 且不變；加入待辦後是 action 帶 todo_ref，記下不略過；略過後 400「這則建議已處理」；不存在 404
//
// spectra-scenario: inbox-http-api / Owner switches the kind manually
// spectra-scenario: inbox-http-api / Unknown kind is rejected
// spectra-scenario: inbox-http-api / Adding an informational Advice to todos makes it an action
func Test_AdviceKind_API(t *testing.T) {
	f := newFixture(t)
	f.seed(t, f.now, 7)
	id := f.informationalAdvice(t)
	path := "/api/inbox/advice/" + itoa(id)
	kind := func() (any, any) {
		item, _ := listedAdvice(t, f)[0].(map[string]any)
		return item["kind"], item["todo_ref"]
	}

	status, body := f.callWith(t, http.MethodPost, path+"/kind", `{"kind":"action"}`)
	switched, todoRef := kind()
	if status != 200 || body["ok"] != true || switched != "action" || todoRef != nil {
		t.Fatalf("to action: %d %v, %v %v", status, body, switched, todoRef)
	}
	f.callWith(t, http.MethodPost, path+"/kind", `{"kind":"fyi"}`)
	status, body = f.callWith(t, http.MethodPost, path+"/kind", `{"kind":"todo"}`)
	if unchanged, _ := kind(); status != 400 || body["error"] != "無效的請求內容" || unchanged != "fyi" {
		t.Fatalf("unknown kind: %d %v, %v", status, body, unchanged)
	}

	if status, body = f.call(t, http.MethodPost, path+"/accept"); status != 200 {
		t.Fatalf("accept %d %v", status, body)
	}
	status, saved := f.callWith(t, http.MethodPost, path+"/memo", `{"content":"週五部署"}`)
	if added, reference := kind(); added != "action" || reference != "12" || status != 200 || saved["dismissed"] != nil {
		t.Fatalf("after add: %v %v, save %d %v", added, reference, status, saved)
	}

	f.call(t, http.MethodPost, path+"/dismiss")
	status, body = f.callWith(t, http.MethodPost, path+"/kind", `{"kind":"fyi"}`)
	missing, missingBody := f.callWith(t, http.MethodPost, "/api/inbox/advice/999/kind", `{"kind":"fyi"}`)
	if status != 400 || body["error"] != "這則建議已處理" || missing != 404 || missingBody["error"] != "找不到建議" {
		t.Fatalf("refusals: %d %v, %d %v", status, body, missing, missingBody)
	}
}

// Feature: 相關記憶與卡片 API
//
//	Scenario: 列出同標籤的記憶與同話題的已處理卡片；不相干的不列；不存在的建議 404
//	  Given 一張知會卡（草稿標籤「工作群」）、同標籤的過期記憶、不相干記憶、同聊天同話題已略過的卡片
//	  When 取相關
//	  Then 記憶帶顯示標題、標籤、已過期與原因「同標籤」；卡片帶摘要、狀態「已處理」與原因「同話題」
//
// spectra-scenario: inbox-http-api / Related lists the same-tag memory and the same-chat Advice
// spectra-scenario: inbox-http-api / Unrelated items are not listed
func Test_Related_API(t *testing.T) {
	f := newFixture(t)
	older := f.sentAdvice(t)
	if status, _ := f.call(t, http.MethodPost, "/api/inbox/advice/"+itoa(older)+"/dismiss"); status != 200 {
		t.Fatal("dismiss")
	}
	for _, stored := range []memory.Memory{
		{Title: "測試環境網址", Content: "https://test.invalid", Tag: "工作群", ExpiresAt: "2000-01-01"},
		{Title: "停車公告", Content: "地下室", Tag: "總務"},
	} {
		if _, err := f.memories.Insert(t.Context(), stored, f.now); err != nil {
			t.Fatal(err)
		}
	}
	title := "工作群"
	id, _, err := f.advice.CreateBatch(t.Context(), domain.NewAdviceBatch{
		SourceChatID: -100777, SourceThreadKey: "42", ChatTitle: &title, InputSnapshot: "snapshot", HomeChatID: 1001,
		Sources: []domain.SourceRef{{ChatID: -100777, ThreadKey: "42", MessageID: 8}}, SnapshotMaxMessageID: 8,
	}, f.now)
	if err != nil {
		t.Fatal(err)
	}
	result := `{"decision":"suggest","kind":"fyi","summary":"部署時間","memo":{"title":"部署時間","content":"週五","tag":"工作群"}}`
	if err := f.db.Exec(`UPDATE inbox_advice_batches SET result_json = ?, status = 'sent', sent_at = '2026-11-22 14:00:00+08:00', sent_message_id = 901 WHERE id = ?`, result, id).Error; err != nil {
		t.Fatal(err)
	}

	status, body := f.call(t, http.MethodGet, "/api/inbox/advice/"+itoa(id)+"/related")
	missing, _ := f.call(t, http.MethodGet, "/api/inbox/advice/999/related")

	encoded, _ := json.Marshal(body)
	want := `{"advice":[{"id":` + itoa(older) + `,"reason":"同話題","status":"已處理","summary":"對方請確認範圍","title":"對方請確認範圍"}],"memories":[{"display_title":"測試環境網址","expired":true,"id":1,"reason":"同標籤","tag":"工作群"}],"ok":true}`
	if status != 200 || string(encoded) != want || missing != 404 {
		t.Fatalf("related %d %s, missing %d", status, encoded, missing)
	}
}

// Feature: 待辦的來源建議
//
//	Scenario: GET /api/inbox/advice/{id} 帶建議的標題與連著的全部待辦編號；不存在是 404
//	  Given 標題為「部署時間」的建議，連著待辦 1 與 2
//	  When 讀這張建議與一張不存在的建議
//	  Then 有 title「部署時間」、todo_ids [1,2]；不存在 404
func Test_Advice_NamesItsTitleAndTodos(t *testing.T) {
	f := newFixture(t)
	f.seed(t, f.now, 7)
	id := f.informationalAdvice(t)
	if linked, err := f.advice.SetTodoRef(t.Context(), id, "1", "", f.now); err != nil || !linked {
		t.Fatalf("link: %v %v", linked, err)
	}
	if err := f.db.Exec(`INSERT INTO inbox_advice_todos (advice_id, todo_id, created_at) VALUES (?, 2, ?)`, id, "2026-11-22 14:20:00+08:00").Error; err != nil {
		t.Fatal(err)
	}

	status, body := f.call(t, http.MethodGet, "/api/inbox/advice/"+itoa(id))
	missing, _ := f.call(t, http.MethodGet, "/api/inbox/advice/9999")

	if status != 200 || body["title"] != "部署時間" || !reflect.DeepEqual(body["todo_ids"], []any{float64(1), float64(2)}) || missing != 404 {
		t.Fatalf("advice %d %v, missing %d", status, body, missing)
	}
}

// Feature: 收件匣 API
//
//	Scenario: 自動送過、對話已結束的建議照樣列出並標記等擁有者；擁有者做過事就不標（advice-auto-ask: Advice with automatic sends is not auto-resolved）
//	  Given 一則已自動送出一次的建議，重新評估判 resolved
//	  When 列出，之後擁有者改種類再列一次
//	  Then 第一次 awaiting_owner 為真、auto_ask_count 為 1；第二次 awaiting_owner 為假、仍列出
//
// spectra-scenario: advice-auto-ask / Finished conversation stays in the inbox
// spectra-scenario: advice-auto-ask / Card shows the automatic count
func Test_InboxController_List_MarksAFinishedConversationWaitingForTheOwner(t *testing.T) {
	f := newFixture(t)
	id := f.sentAdvice(t)
	outbound := repository.NewInboxAdviceOutboundRepository(f.db)
	record, _, err := outbound.Begin(t.Context(), domain.NewOutbound{AdviceID: id, Origin: domain.OutboundAuto, Kind: domain.OutboundDraft, Text: "（助理代回）請問細部範圍？", ChatID: -100777}, f.now)
	if err != nil || outbound.MarkSent(t.Context(), record, 5) != nil {
		t.Fatalf("send: %v", err)
	}
	if committed, err := f.advice.CommitReevalResolved(t.Context(), id, domain.AdviceState{}, f.now.Add(time.Minute), 7, nil); err != nil || !committed {
		t.Fatalf("resolve: %v %v", committed, err)
	}
	listed := func() map[string]any {
		_, body := f.call(t, http.MethodGet, "/api/inbox")
		items, _ := body["advice"].([]any)
		if len(items) != 1 {
			t.Fatalf("advice %v", items)
		}
		return items[0].(map[string]any)
	}

	before := listed()
	f.now = f.now.Add(time.Hour)
	if err := f.advice.SetKind(t.Context(), id, domain.KindFYI, f.now); err != nil {
		t.Fatal(err)
	}
	after := listed()

	if before["awaiting_owner"] != true || before["auto_ask_count"] != float64(1) || after["awaiting_owner"] != false {
		t.Fatalf("before %v/%v, after %v", before["awaiting_owner"], before["auto_ask_count"], after["awaiting_owner"])
	}
}

// Feature: 採用提議
//
//	Scenario: 討論裡提的稿看得到所有聊天，採用後建議不再是只看自己聊天的草稿（advice-auto-ask: Drafts that may be sent automatically see only their own chat）
//	  Given 一則草稿只看自己聊天的建議與一則改草稿的提議
//	  When 採用提議
//	  Then 建議換成新草稿，且不再帶那個標記
//
// spectra-scenario: advice-auto-ask / Draft written before the restriction is not sent
func Test_InboxController_AdoptingAProposalEndsTheOwnChatDraft(t *testing.T) {
	f := newFixture(t)
	id := f.sentAdvice(t)
	if err := f.db.WithContext(t.Context()).Exec(`UPDATE inbox_advice_batches SET result_json = json_set(result_json, '$.own_chat_draft', 'yes') WHERE id = ?`, id).Error; err != nil {
		t.Fatal(err)
	}
	proposal := `{"reply_draft":"新的稿，可以嗎？"}`
	if ok, err := f.advice.SetProposal(t.Context(), id, &proposal, nil, f.now); err != nil || !ok {
		t.Fatalf("propose: %v %v", ok, err)
	}
	before, beforeErr := f.advice.Get(t.Context(), id)

	status, _ := f.call(t, http.MethodPost, "/api/inbox/advice/"+strconv.FormatInt(id, 10)+"/proposal/adopt")

	after, err := f.advice.Get(t.Context(), id)
	if err != nil || beforeErr != nil || status != 200 || !before.OwnChatDraft() || after.OwnChatDraft() || !strings.Contains(*after.ResultJSON, "新的稿") {
		t.Fatalf("status %d, before %v, after %v %v (%v %v)", status, before.OwnChatDraft(), after.OwnChatDraft(), *after.ResultJSON, err, beforeErr)
	}
}

// Feature: 加入待辦的內容
//
//	Scenario: 從建議加入用建議的標題與摘要內文，摘要報告的候選加入維持原格式（inbox-proactive-advice: Todo added from an advice carries the advice's summary）
//	  Given 一則有標題、摘要、下一步與問題的建議，與一則待確認的候選
//	  When 分別加入待辦
//	  Then 建議那筆標題為 AI 標題、內文先摘要後原始訊息；候選那筆是 [inbox] 格式，標題為其第一行
//
// spectra-scenario: inbox-proactive-advice / Advice todo uses the AI title and summary
// spectra-scenario: inbox-proactive-advice / Digest confirmation keeps the old format
func Test_InboxController_AnAdviceTodoCarriesTheSummaryAndACandidateTodoDoesNot(t *testing.T) {
	f := newFixture(t)
	f.seed(t, f.now, 31)
	id := f.sentAdvice(t)
	if err := f.db.WithContext(t.Context()).Exec(`UPDATE inbox_advice_batches SET result_json = json_set(result_json, '$.title', '確認活動範圍') WHERE id = ?`, id).Error; err != nil {
		t.Fatal(err)
	}
	listed, err := f.repository.ListPending(t.Context())
	if err != nil || len(listed) != 1 {
		t.Fatalf("candidates %d, err %v", len(listed), err)
	}

	acceptStatus, _ := f.call(t, http.MethodPost, "/api/inbox/advice/"+itoa(id)+"/accept")
	adviceTitle, adviceContent := f.sink.title, f.sink.content
	candidateStatus, _ := f.call(t, http.MethodPost, "/api/inbox/candidates/"+itoa(listed[0].ID)+"/accept")

	if acceptStatus != 200 || adviceTitle != "確認活動範圍" || !strings.HasPrefix(adviceContent, "摘要\n對方請確認範圍\n\n下一步\n回覆釐清\n\n待釐清\n- 範圍是什麼？\n\n---\n原始訊息\n[inbox] ") || !strings.Contains(adviceContent, "\nid: -100777:42:7\n") {
		t.Fatalf("advice: %d %q %q", acceptStatus, adviceTitle, adviceContent)
	}
	if candidateStatus != 200 || !strings.HasPrefix(f.sink.content, "[inbox] ") || strings.Contains(f.sink.content, "摘要") || f.sink.title != "工作群 的訊息" {
		t.Fatalf("candidate: %d %q %q", candidateStatus, f.sink.title, f.sink.content)
	}
}

// Feature: 收件匣 API
//
//	Scenario: 略過建議可帶原因：帶 handled 記原因、沒有 body 照舊略過且原因不明、不認得的原因或不是 JSON 的 body 回 400 且不改任何東西
//	  Given 三張已送出的建議
//	  When 第一張帶 {"reason":"handled"}、第二張不帶 body、第三張先帶 {"reason":"later"} 再帶不是 JSON 的 body
//	  Then 前兩張 200，決定紀錄分別是 {"reason":"handled"} 與 NULL；第三張兩次都 400「無效的請求內容」，仍未略過也沒有紀錄
//
// spectra-scenario: inbox-http-api / Dismiss as handled
// spectra-scenario: inbox-http-api / Dismiss without a body
// spectra-scenario: inbox-http-api / Unknown reason is refused
func Test_DismissAdvice_Reason(t *testing.T) {
	f := newFixture(t)
	handled, plain, refused := f.sentAdvice(t), f.sentAdviceFrom(t, 8), f.sentAdviceFrom(t, 9)
	path := func(id int64) string { return "/api/inbox/advice/" + itoa(id) + "/dismiss" }

	handledStatus, _ := f.callWith(t, http.MethodPost, path(handled), `{"reason":"handled"}`)
	plainStatus, _ := f.call(t, http.MethodPost, path(plain))
	laterStatus, laterBody := f.callWith(t, http.MethodPost, path(refused), `{"reason":"later"}`)
	brokenStatus, brokenBody := f.callWith(t, http.MethodPost, path(refused), `{`)

	var records []string
	if err := f.db.Raw(`SELECT advice_id || ' ' || ifnull(detail, '-') FROM inbox_owner_decisions WHERE action = 'dismiss' ORDER BY id`).Scan(&records).Error; err != nil {
		t.Fatal(err)
	}
	stored, err := f.advice.Get(t.Context(), refused)
	want := []string{itoa(handled) + ` {"reason":"handled"}`, itoa(plain) + " -"}
	if handledStatus != 200 || plainStatus != 200 || laterStatus != 400 || laterBody["error"] != "無效的請求內容" || brokenStatus != 400 ||
		brokenBody["error"] != "無效的請求內容" || err != nil || stored.DismissedAt != nil || !slices.Equal(records, want) {
		t.Fatalf("status %d %d %d %v %d %v, records %v, refused %+v %v", handledStatus, plainStatus, laterStatus, laterBody, brokenStatus, brokenBody, records, stored.DismissedAt, err)
	}
}

// Feature: 收件匣 API
//
//	Scenario: 來源訊息正在加入待辦時略過建議回 409，建議仍開著也沒有略過紀錄
//	  Given 已送出的建議，它的來源訊息 7 的候選正被加入待辦（已認領）
//	  When 帶 {"reason":"not_needed"} 略過
//	  Then 409「處理中」，建議沒有略過，沒有 dismiss 紀錄
//
// spectra-scenario: inbox-http-api / Dismiss while its source is being added
func Test_DismissAdvice_WhileItsSourceIsBeingAdded(t *testing.T) {
	f := newFixture(t)
	id := f.sentAdvice(t)
	f.seed(t, f.now, 7)
	candidate, err := f.repository.FindByKey(t.Context(), -100777, "42", 7)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.repository.Claim(t.Context(), candidate.ID, f.now); err != nil {
		t.Fatal(err)
	}

	status, body := f.callWith(t, http.MethodPost, "/api/inbox/advice/"+itoa(id)+"/dismiss", `{"reason":"not_needed"}`)

	var records int64
	countErr := f.db.Raw(`SELECT count(*) FROM inbox_owner_decisions WHERE action = 'dismiss'`).Scan(&records).Error
	stored, getErr := f.advice.Get(t.Context(), id)
	if status != http.StatusConflict || body["error"] != "處理中" || countErr != nil || getErr != nil || stored.DismissedAt != nil || records != 0 {
		t.Fatalf("status %d %v, records %d %v, dismissed %v %v", status, body, records, countErr, stored.DismissedAt, getErr)
	}
}
