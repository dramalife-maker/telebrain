package inbox_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"gorm.io/gorm"

	todocommand "telebrain/application/todo/command"
	todofake "telebrain/application/todo/unit_test/fake"
	"telebrain/application/userclient/unit_test/fake"
	"telebrain/cmd/rdbms/migrate/migratetest"
	"telebrain/database/models"
	"telebrain/database/repository"
	"telebrain/domain/agent"
	"telebrain/domain/hometopic"
	domain "telebrain/domain/inbox"
	settingsdomain "telebrain/domain/settings"
	"telebrain/services/agent/acp"
	"telebrain/services/inbox"
	"telebrain/services/telegram"
)

const (
	suggestJSON  = `{"decision":"suggest","title":"確認活動範圍","duplicate_of":null,"summary":"對方請確認範圍","facts":["來源有請求"],"questions":["範圍是什麼？"],"next_step":"回覆釐清","reply_draft":"請問細部範圍？"}`
	skipJSON     = `{"decision":"skip","duplicate_of":null,"summary":"","facts":[],"questions":[],"next_step":"","reply_draft":null}`
	adviceChatID = int64(-100777)
	homeChatID   = int64(1001)
)

// adviceScript is an analyzer that answers each kind of turn from a function and counts the turns.
type adviceScript struct {
	mutex     sync.Mutex
	analyze   func(ctx context.Context, snapshot string, open []domain.OpenSuggestion) (string, error)
	reevaluat func(ctx context.Context, input string, allowResolved bool) (string, error)
	group     func(ctx context.Context, input string, allowResolved bool) (string, error)
	analyzed  int
	grouped   int
	singled   int
	prompts   []string
	// levels are the allowed decisions of every group turn and todays the date of every re-evaluation, in order.
	levels []map[int64]domain.ReevalLevel
	// level is the allowed decisions of the last single turn.
	level  domain.ReevalLevel
	todays []string
	// habits are the owner habits of every turn, in order.
	habits [][]string
	// photos are the photos of every turn, in order.
	photos [][]domain.PromptPhoto
	// nudge answers a nudge draft turn; nil fails it.
	nudge func(ctx context.Context, input string) (string, error)
}

func (script *adviceScript) Analyze(ctx context.Context, snapshot string, open, skipped []domain.OpenSuggestion, photos []domain.PromptPhoto, habits ...string) (string, error) {
	script.mutex.Lock()
	script.habits = append(script.habits, habits)
	script.analyzed++
	script.photos = append(script.photos, photos)
	script.prompts = append(script.prompts, domain.BuildAdvicePrompt(snapshot, open, skipped))
	call := script.analyze
	script.mutex.Unlock()
	return call(ctx, snapshot, open)
}

func (script *adviceScript) Reevaluate(ctx context.Context, input string, level domain.ReevalLevel, today string, photos []domain.PromptPhoto, habits ...string) (string, error) {
	allowResolved := level.AllowsResolved()
	script.mutex.Lock()
	script.habits = append(script.habits, habits)
	script.singled++
	script.level = level
	script.todays = append(script.todays, today)
	script.photos = append(script.photos, photos)
	call := script.reevaluat
	script.mutex.Unlock()
	return call(ctx, input, allowResolved)
}

func (script *adviceScript) ReevaluateGroup(ctx context.Context, input string, levels map[int64]domain.ReevalLevel, today string, photos []domain.PromptPhoto, habits ...string) (string, error) {
	allowResolved := false
	for _, level := range levels {
		allowResolved = allowResolved || level.AllowsResolved()
	}
	script.mutex.Lock()
	script.grouped++
	script.habits = append(script.habits, habits)
	script.levels = append(script.levels, levels)
	script.todays = append(script.todays, today)
	script.photos = append(script.photos, photos)
	call := script.group
	script.mutex.Unlock()
	return call(ctx, input, allowResolved)
}

func (script *adviceScript) DraftNudge(ctx context.Context, input string) (string, error) {
	script.mutex.Lock()
	call := script.nudge
	script.mutex.Unlock()
	if call == nil {
		return "", errors.New("no nudge scripted")
	}
	return call(ctx, input)
}

func (script *adviceScript) counts() (analyzed, grouped, singled int) {
	script.mutex.Lock()
	defer script.mutex.Unlock()
	return script.analyzed, script.grouped, script.singled
}

type sentNotice struct {
	chatID   int64
	threadID *int64
	replyTo  int64
	id       int64
	text     string
	keyboard telegram.InlineKeyboardMarkup
	// topic is the home topic the message is marked with.
	topic hometopic.Kind
	// html is true for a message sent or edited as Telegram HTML.
	html bool
}

// adviceChat is the bot: it records every message and edit.
type adviceChat struct {
	mutex   sync.Mutex
	nextID  int64
	sent    []sentNotice
	edits   []sentNotice
	replies []sentNotice
	markups []sentNotice
	failure error
	// editFailure is what every edit answers; the edit is recorded either way.
	editFailure error
}

func (chat *adviceChat) SendInlineKeyboard(ctx context.Context, chatID int64, threadID *int64, text string, keyboard telegram.InlineKeyboardMarkup) (int64, error) {
	chat.mutex.Lock()
	defer chat.mutex.Unlock()
	if chat.failure != nil {
		return 0, chat.failure
	}
	chat.nextID++
	chat.sent = append(chat.sent, sentNotice{chatID: chatID, threadID: threadID, id: 900 + chat.nextID, text: text, keyboard: keyboard, topic: hometopic.Of(ctx)})
	return 900 + chat.nextID, nil
}

func (chat *adviceChat) SendInlineKeyboardHTML(ctx context.Context, chatID int64, threadID *int64, text string, keyboard telegram.InlineKeyboardMarkup) (int64, error) {
	id, err := chat.SendInlineKeyboard(ctx, chatID, threadID, text, keyboard)
	chat.mutex.Lock()
	defer chat.mutex.Unlock()
	for index := range chat.sent {
		if err == nil && chat.sent[index].id == id {
			chat.sent[index].html = true
		}
	}
	return id, err
}

func (chat *adviceChat) EditMessageHTML(_ context.Context, chatID, messageID int64, text string, keyboard telegram.InlineKeyboardMarkup) error {
	chat.mutex.Lock()
	defer chat.mutex.Unlock()
	chat.edits = append(chat.edits, sentNotice{chatID: chatID, id: messageID, text: text, keyboard: keyboard, html: true})
	return chat.editFailure
}

func (chat *adviceChat) EditMessageText(_ context.Context, chatID, messageID int64, text string, keyboard telegram.InlineKeyboardMarkup) error {
	chat.mutex.Lock()
	defer chat.mutex.Unlock()
	chat.edits = append(chat.edits, sentNotice{chatID: chatID, id: messageID, text: text, keyboard: keyboard})
	return chat.editFailure
}

func (chat *adviceChat) EditReplyMarkup(_ context.Context, chatID, messageID int64, keyboard telegram.InlineKeyboardMarkup) error {
	chat.mutex.Lock()
	defer chat.mutex.Unlock()
	chat.markups = append(chat.markups, sentNotice{chatID: chatID, id: messageID, keyboard: keyboard})
	return chat.editFailure
}

func (chat *adviceChat) keyboards() []sentNotice {
	chat.mutex.Lock()
	defer chat.mutex.Unlock()
	return append([]sentNotice(nil), chat.markups...)
}

func (chat *adviceChat) SendReply(ctx context.Context, chatID int64, threadID *int64, replyTo int64, text string) (int64, error) {
	chat.mutex.Lock()
	defer chat.mutex.Unlock()
	chat.nextID++
	chat.replies = append(chat.replies, sentNotice{chatID: chatID, threadID: threadID, replyTo: replyTo, id: 900 + chat.nextID, text: text, topic: hometopic.Of(ctx)})
	return 900 + chat.nextID, nil
}

func (chat *adviceChat) notices() []sentNotice {
	chat.mutex.Lock()
	defer chat.mutex.Unlock()
	return append([]sentNotice(nil), chat.sent...)
}

type adviceFixture struct {
	db         *gorm.DB
	repository *repository.InboxAdviceRepository
	store      *inbox.Store
	runner     *inbox.AdviceRunner
	outbound   *repository.InboxAdviceOutboundRepository
	script     *adviceScript
	chat       *adviceChat
	config     settingsdomain.Config
	now        time.Time
	todos      *repository.TodoRepository
}

func newAdviceFixture(t *testing.T) *adviceFixture {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	t.Cleanup(cancel)
	db := migratetest.Open(ctx, t, filepath.Join(t.TempDir(), "advice.db"))
	config := settingsdomain.NewFirstRunConfig()
	config.Chat.GroupID = homeChatID
	config.Inbox.UserClientConfigured = true
	config.Inbox.AdviceEnabled = true
	config.Inbox.GroupWhitelist = []settingsdomain.InboxWhitelistEntry{{ChatID: adviceChatID}}
	fixture := &adviceFixture{
		db:         db,
		outbound:   repository.NewInboxAdviceOutboundRepository(db),
		repository: repository.NewInboxAdviceRepository(db),
		store:      inbox.NewStore(inbox.Root(t.TempDir())),
		script:     &adviceScript{},
		chat:       &adviceChat{},
		config:     config,
		now:        at("2026-11-22 14:00:00"),
	}
	fixture.script.analyze = func(context.Context, string, []domain.OpenSuggestion) (string, error) { return suggestJSON, nil }
	fixture.script.reevaluat = func(context.Context, string, bool) (string, error) {
		return "", errors.New("unexpected single re-evaluation")
	}
	fixture.script.group = func(context.Context, string, bool) (string, error) {
		return "", errors.New("unexpected group re-evaluation")
	}
	fixture.runner = &inbox.AdviceRunner{
		Repo: fixture.repository, Store: fixture.store, Analyzer: fixture.script,
		Gate: inbox.Gate{Sessions: fake.Sessions{}, FeedOverride: true}, Now: func() time.Time { return fixture.now },
	}
	fixture.todos = repository.NewTodoRepository(db)
	fixture.runner.Todos = todocommand.NewCreateTodo(fixture.todos, &todofake.Publisher{}, func() time.Time { return fixture.now })
	fixture.runner.Attach(fixture.chat)
	return fixture
}

// age moves the delivery of the advice a month back, past the topic group window, which sends it down the single path.
func (fixture *adviceFixture) age(t *testing.T, id int64) {
	t.Helper()
	sentAt := models.Time{Time: fixture.now.AddDate(0, -1, 0)}
	if err := fixture.db.WithContext(t.Context()).Exec(`UPDATE inbox_advice_batches SET sent_at = ? WHERE id = ?`, sentAt, id).Error; err != nil {
		t.Fatal(err)
	}
}

// capture stores a message of the whitelisted chat dated minutesAgo before the fixture clock.
func (fixture *adviceFixture) capture(t *testing.T, direction domain.Direction, id int64, minutesAgo int, text string) {
	t.Helper()
	date := fixture.now.Add(-time.Duration(minutesAgo) * time.Minute).Format(time.RFC3339)
	record := domain.Record{MessageID: id, ChatID: adviceChatID, Direction: direction, From: str("alice"), Date: date, ChatTitle: str("工作群"), Text: str(text)}
	if _, err := fixture.store.Append(record); err != nil {
		t.Fatal(err)
	}
}

func (fixture *adviceFixture) tick(t *testing.T) int {
	t.Helper()
	delivered, err := fixture.runner.Tick(t.Context(), fixture.config)
	if err != nil {
		t.Fatal(err)
	}
	return delivered
}

func (fixture *adviceFixture) active(t *testing.T) []domain.AdviceBatch {
	t.Helper()
	batches, err := fixture.repository.ListActive(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return batches
}

// delivered runs a tick that analyzes and delivers one advice for message 500 and returns it.
func (fixture *adviceFixture) delivered(t *testing.T) domain.AdviceBatch {
	t.Helper()
	fixture.capture(t, domain.In, 500, 30, "@alice 請確認活動名單範圍")
	if fixture.tick(t) != 1 {
		t.Fatal("the first tick did not deliver")
	}
	batches := fixture.active(t)
	if len(batches) != 1 {
		t.Fatalf("active advice = %d", len(batches))
	}
	return batches[0]
}

// Feature: 主動建議
//
//	Scenario: 分析一次、送到主場一次，來源標籤與按鈕帶上，第二次 tick 不重送（go-inbox-advice: Proactive advice parity）
//	  Given 白名單群組的一則請求，建議已啟用
//	  When tick 兩次
//	  Then 主場只收到一則通知：以 HTML 送出，文字含「工作群 · A-」與頁尾，按鈕為 advice:add:<id>，送到主場聊天；分析只跑一次；批次為 sent，帶訊息 id
//
// spectra-scenario: inbox-proactive-advice / Request needs clarification
func Test_AdviceRunner_DeliversOnceToTheHome(t *testing.T) {
	fixture := newAdviceFixture(t)
	fixture.capture(t, domain.In, 500, 30, "@alice 請確認活動名單範圍")

	first := fixture.tick(t)
	second := fixture.tick(t)

	notices := fixture.chat.notices()
	analyzed, _, _ := fixture.script.counts()
	active := fixture.active(t)
	if first != 1 || second != 0 || len(notices) != 1 || analyzed != 1 || len(active) != 1 {
		t.Fatalf("delivered %d then %d, notices %d, analyzed %d, active %d", first, second, len(notices), analyzed, len(active))
	}
	notice := notices[0]
	if !notice.html || !strings.Contains(notice.text, "工作群 · A-") || !strings.HasSuffix(notice.text, "（直接回覆此訊息以接續討論）") || notice.chatID != homeChatID {
		t.Fatalf("notice = %+v", notice)
	}
	wantData := fmt.Sprintf("advice:add:%d", active[0].ID)
	if got := notice.keyboard.InlineKeyboard; len(got) != 2 || got[0][0].CallbackData != wantData || len(got[1]) != 2 {
		t.Fatalf("keyboard = %+v, want %s", got, wantData)
	}
	if active[0].Status != domain.AdviceSent || active[0].SentMessageID == nil || *active[0].SentMessageID != notice.id {
		t.Fatalf("batch = %+v", active[0])
	}
}

// Feature: 主動建議
//
//	Scenario: 建議未啟用或收件匣未啟用時整個 tick 什麼都不做（go-inbox-advice: Proactive advice parity）
//	  Given 一則請求，advice_enabled 為 false；再把它開啟但 user client 未設定
//	  When tick
//	  Then 分析沒有跑、沒有通知、沒有任何批次
func Test_AdviceRunner_StaysQuietWhenDisabled(t *testing.T) {
	fixture := newAdviceFixture(t)
	fixture.capture(t, domain.In, 501, 30, "@alice 請處理")

	fixture.config.Inbox.AdviceEnabled = false
	fixture.tick(t)
	fixture.config.Inbox.AdviceEnabled = true
	fixture.config.Inbox.UserClientConfigured = false
	fixture.tick(t)

	analyzed, _, _ := fixture.script.counts()
	if analyzed != 0 || len(fixture.chat.notices()) != 0 || len(fixture.active(t)) != 0 {
		t.Fatalf("analyzed %d, notices %d", analyzed, len(fixture.chat.notices()))
	}
}

// Feature: 主動建議
//
//	Scenario: skip 與讀不懂的輸出都不送出；讀不懂的批次依 10 分鐘間隔重試，3 次後成為 failed 不再分析（go-inbox-advice: Proactive advice parity）
//	  Given 先回 skip 的分析器；另一個每次都回亂碼的分析器
//	  When skip：tick 一次；亂碼：在同一時刻 tick 兩次，再每隔 10 分鐘 tick 到第四次
//	  Then skip 批次為 ignored、沒有通知；亂碼批次同一時刻只分析一次，之後共分析 3 次，批次為 failed 且 last_error 為解析錯誤，沒有通知
//
// spectra-scenario: inbox-proactive-advice / Routine acknowledgement produces no suggestion
// spectra-scenario: inbox-proactive-advice / Malformed output is not sent
func Test_AdviceRunner_SkipAndMalformedAreNotDelivered(t *testing.T) {
	skipped := newAdviceFixture(t)
	skipped.script.analyze = func(context.Context, string, []domain.OpenSuggestion) (string, error) { return skipJSON, nil }
	skipped.capture(t, domain.In, 502, 30, "@alice ok 收到")
	skipped.tick(t)
	ignored, _ := skipped.repository.Get(t.Context(), 1)

	garbled := newAdviceFixture(t)
	garbled.script.analyze = func(context.Context, string, []domain.OpenSuggestion) (string, error) { return "not-json-at-all", nil }
	garbled.capture(t, domain.In, 503, 30, "@alice 請安排另一件事")
	garbled.tick(t)
	garbled.tick(t)
	sameInstant, _, _ := garbled.script.counts()
	for step := 0; step < 4; step++ {
		garbled.now = garbled.now.Add(10 * time.Minute)
		garbled.tick(t)
	}
	failed, _ := garbled.repository.Get(t.Context(), 1)

	analyzed, _, _ := garbled.script.counts()
	if ignored.Status != domain.AdviceIgnored || len(skipped.chat.notices()) != 0 {
		t.Fatalf("skip batch = %+v", ignored)
	}
	if sameInstant != 1 || analyzed != 3 || failed.Status != domain.AdviceFailed || failed.LastError == nil || !strings.Contains(*failed.LastError, "無效的 JSON 輸出") || len(garbled.chat.notices()) != 0 {
		t.Fatalf("same instant %d, analyzed %d, batch %+v", sameInstant, analyzed, failed)
	}
}

// Feature: 主動建議
//
//	Scenario: 分析進行中批次被過期，結果寫回 0 列、不送出，批次維持 expired（go-inbox-advice: Advice state writes are conditional）
//	  Given 分析器在回答前阻塞，tick 在背景執行中
//	  When 分析器阻塞時，主場改變使批次被過期，再放行分析器回答 suggest
//	  Then tick 結束；批次為 expired 且沒有結果，last_error 為「home destination changed」；沒有通知送出
func Test_AdviceRunner_ExpiredDuringAnalysisIsNotWrittenBack(t *testing.T) {
	fixture := newAdviceFixture(t)
	fixture.capture(t, domain.In, 504, 30, "@alice 請確認報價")
	entered, release := make(chan struct{}), make(chan struct{})
	fixture.script.analyze = func(context.Context, string, []domain.OpenSuggestion) (string, error) {
		close(entered)
		<-release
		return suggestJSON, nil
	}
	done := make(chan error, 1)
	go func() {
		_, err := fixture.runner.Tick(t.Context(), fixture.config)
		done <- err
	}()
	select {
	case <-entered:
	case <-time.After(30 * time.Second):
		t.Fatal("the analysis never started")
	}

	moved := domain.AdviceExpiry{CreatedBefore: fixture.now.Add(-24 * time.Hour), HomeChatID: 2002, WhitelistedChats: []int64{adviceChatID}}
	expired, expireErr := fixture.repository.ExpireStale(t.Context(), moved, fixture.now)
	close(release)
	var tickErr error
	select {
	case tickErr = <-done:
	case <-time.After(30 * time.Second):
		t.Fatal("the tick never ended")
	}

	batch, _ := fixture.repository.Get(t.Context(), 1)
	if expireErr != nil || tickErr != nil || expired != 1 {
		t.Fatalf("expired %d, errors %v %v", expired, expireErr, tickErr)
	}
	if batch.Status != domain.AdviceExpired || batch.ResultJSON != nil || batch.LastError == nil || *batch.LastError != "home destination changed" || len(fixture.chat.notices()) != 0 {
		t.Fatalf("batch = %+v, notices %d", batch, len(fixture.chat.notices()))
	}
}

// Feature: 主動建議
//
//	Scenario: 分析的 prompt 帶語言與證據邊界、不可信標記，並列出未結案建議供去重（go-inbox-advice: Proactive advice parity）
//	  Given 一則含連結的請求，以及已送出的另一則建議
//	  When 新話題的請求被分析
//	  Then prompt 含「繁體中文」「UNTRUSTED_INBOX_MESSAGES」「Do not claim to have opened or read linked documents」與 UNTRUSTED_OPEN_SUGGESTIONS 區塊（含既有建議的 id 與摘要）
func Test_AdviceRunner_PromptCarriesBoundariesAndOpenSuggestions(t *testing.T) {
	fixture := newAdviceFixture(t)
	first := fixture.delivered(t)
	thread := "77"
	fixture.capture(t, domain.In, 505, 5, "@alice please confirm the spreadsheet https://example.com/x.xlsx")
	other := domain.Record{MessageID: 506, ChatID: adviceChatID, ThreadID: &thread, Direction: domain.In, From: str("bob"), Date: fixture.now.Add(-4 * time.Minute).Format(time.RFC3339), Text: str("另一個話題的請求")}
	if _, err := fixture.store.Append(other); err != nil {
		t.Fatal(err)
	}

	fixture.tick(t)

	prompts := fixture.script.prompts
	last := prompts[len(prompts)-1]
	for _, want := range []string{"繁體中文", "UNTRUSTED_INBOX_MESSAGES", "Do not claim to have opened or read linked documents", "UNTRUSTED_OPEN_SUGGESTIONS", fmt.Sprintf("- id %d |", first.ID), "對方請確認範圍"} {
		if !strings.Contains(last, want) {
			t.Fatalf("prompt lacks %q:\n%s", want, last)
		}
	}
}

// Feature: 主動建議
//
//	Scenario: 操作者回覆後的重新評估結案：主場通知改成已結束並移除按鈕，建議離開操作面（go-inbox-advice: Proactive advice parity）
//	  Given 已送出的建議，之後操作者在來源話題發了一則外送訊息
//	  When tick，群組重新評估回 resolved
//	  Then 主場通知被編輯成含「已結束」且鍵盤為空；建議不在 ListActive；重新評估只跑一次
func Test_AdviceRunner_OperatorReplyResolves(t *testing.T) {
	fixture := newAdviceFixture(t)
	advice := fixture.delivered(t)
	fixture.script.group = func(context.Context, string, bool) (string, error) {
		return fmt.Sprintf(`{"assignments":[],"suggestions":[{"advice_id":%d,"decision":"resolved","summary":"","facts":[],"questions":[],"next_step":"","reply_draft":null}]}`, advice.ID), nil
	}
	fixture.now = fixture.now.Add(5 * time.Minute)
	fixture.capture(t, domain.Out, 520, 1, "已回覆對方，這件結束")

	fixture.tick(t)

	_, grouped, _ := fixture.script.counts()
	if grouped != 1 || len(fixture.chat.edits) != 1 || len(fixture.active(t)) != 0 {
		t.Fatalf("grouped %d, edits %d, active %d", grouped, len(fixture.chat.edits), len(fixture.active(t)))
	}
	edit := fixture.chat.edits[0]
	if !strings.Contains(edit.text, "已結束") || len(edit.keyboard.InlineKeyboard) != 0 || edit.id != *advice.SentMessageID {
		t.Fatalf("edit = %+v", edit)
	}
}

// Feature: 主動建議
//
//	Scenario: 只有對方訊息的重新評估不能結案：resolved 被拒絕、建議保留、失敗記錄在建議上（go-inbox-advice: Proactive advice parity）
//	  Given 已送出的建議，之後對方又發了一則訊息
//	  When tick，群組重新評估回 resolved
//	  Then 建議仍在 ListActive；沒有編輯通知；建議的 last_error 有值
func Test_AdviceRunner_InboundOnlyCannotResolve(t *testing.T) {
	fixture := newAdviceFixture(t)
	advice := fixture.delivered(t)
	fixture.script.group = func(context.Context, string, bool) (string, error) {
		return fmt.Sprintf(`{"assignments":[{"message_id":506,"advice_id":%d}],"suggestions":[{"advice_id":%d,"decision":"resolved","summary":"","facts":[],"questions":[],"next_step":"","reply_draft":null}]}`, advice.ID, advice.ID), nil
	}
	fixture.now = fixture.now.Add(5 * time.Minute)
	fixture.capture(t, domain.In, 506, 1, "這件事已處理，不用管了")

	fixture.tick(t)

	still, _ := fixture.repository.Get(t.Context(), advice.ID)
	if len(fixture.active(t)) != 1 || len(fixture.chat.edits) != 0 || still.LastError == nil || still.ResolvedAt != nil {
		t.Fatalf("active %d, edits %d, batch %+v", len(fixture.active(t)), len(fixture.chat.edits), still)
	}
}

// Feature: 主動建議
//
//	Scenario: 對方追問使建議更新時，編輯主場通知並回覆一則進展訊息，文字固定（go-inbox-advice: Proactive advice parity）
//	  Given 已送出的建議，之後對方追問一則
//	  When tick，群組重新評估把追問指派給該建議並更新摘要
//	  Then 主場通知被編輯成新內容；對原通知回覆「建議 A-<id> 有新進展：<摘要>」；該建議持有追問訊息；沒有新的建議通知；存的主場話題不變，兩則都標成「收件匣」
//
// spectra-scenario: telegram-home-topics / Advice stays valid after the split
func Test_AdviceRunner_CounterpartFollowUpPingsTheOperator(t *testing.T) {
	fixture := newAdviceFixture(t)
	advice := fixture.delivered(t)
	summary := "廠商補充 ErrorCode 99"
	fixture.script.group = func(context.Context, string, bool) (string, error) {
		return fmt.Sprintf(`{"assignments":[{"message_id":601,"advice_id":%d}],"suggestions":[{"advice_id":%d,"decision":"update","summary":%q,"facts":["對方補充"],"questions":["還需確認？"],"next_step":"回覆","reply_draft":"收到補充"}]}`, advice.ID, advice.ID, summary), nil
	}
	fixture.now = fixture.now.Add(5 * time.Minute)
	fixture.capture(t, domain.In, 601, 1, "ErrorCode 99 了")

	fixture.tick(t)

	assigned, _ := fixture.repository.AssignedMessageIDs(t.Context(), adviceChatID, "")
	if len(fixture.chat.replies) != 1 || len(fixture.chat.edits) != 1 || len(fixture.chat.notices()) != 1 {
		t.Fatalf("replies %d, edits %d, notices %d", len(fixture.chat.replies), len(fixture.chat.edits), len(fixture.chat.notices()))
	}
	reply := fixture.chat.replies[0]
	want := fmt.Sprintf("建議 A-%d 有新進展：%s", advice.ID, summary)
	if reply.text != want || reply.replyTo != *advice.SentMessageID || reply.chatID != homeChatID {
		t.Fatalf("reply = %+v, want %q", reply, want)
	}
	if notice := fixture.chat.notices()[0]; notice.topic != hometopic.Inbox || notice.threadID != nil || reply.topic != hometopic.Inbox || reply.threadID != nil {
		t.Fatalf("notice %+v, reply %+v", notice, reply)
	}
	if _, owned := assigned[601]; !owned || !strings.Contains(fixture.chat.edits[0].text, summary) {
		t.Fatalf("assigned %v, edit %q", assigned, fixture.chat.edits[0].text)
	}
}

// Feature: 主動建議
//
//	Scenario: 話題裡已有送出的建議時，未指派的對方訊息留給群組重新評估，不另開批次也不再通知（go-inbox-advice: Proactive advice parity）
//	  Given 已送出的建議，之後對方在同話題又發一則；群組重新評估把它指派給該建議
//	  When tick
//	  Then 分析只跑過一次（沒有新批次）；主場只有一則建議通知
func Test_AdviceRunner_TopicGroupHoldsInbound(t *testing.T) {
	fixture := newAdviceFixture(t)
	advice := fixture.delivered(t)
	fixture.script.group = func(context.Context, string, bool) (string, error) {
		return fmt.Sprintf(`{"assignments":[{"message_id":701,"advice_id":%d}],"suggestions":[{"advice_id":%d,"decision":"unchanged"}]}`, advice.ID, advice.ID), nil
	}
	fixture.now = fixture.now.Add(5 * time.Minute)
	fixture.capture(t, domain.In, 701, 1, "再約 Archer 嘍")

	fixture.tick(t)

	analyzed, grouped, _ := fixture.script.counts()
	if analyzed != 1 || grouped != 1 || len(fixture.chat.notices()) != 1 {
		t.Fatalf("analyzed %d, grouped %d, notices %d", analyzed, grouped, len(fixture.chat.notices()))
	}
}

// Feature: 主動建議
//
//	Scenario: 群組重新評估連續失敗 3 次後，推進水位並把對方訊息交給新批次分析（go-inbox-advice: Proactive advice parity）
//	  Given 已送出的建議，之後對方追問一則；群組重新評估每次都失敗
//	  When 每隔 10 分鐘 tick 三次，再 tick 一次
//	  Then 重新評估共跑 3 次；之後追問訊息由新批次持有並被分析；原建議仍在
func Test_AdviceRunner_ExhaustedGroupReevaluationReleasesTheInbound(t *testing.T) {
	fixture := newAdviceFixture(t)
	advice := fixture.delivered(t)
	fixture.script.group = func(context.Context, string, bool) (string, error) { return "", errors.New("agent 掛了") }
	fixture.now = fixture.now.Add(5 * time.Minute)
	fixture.capture(t, domain.In, 801, 1, "這是新的追問")

	for step := 0; step < 3; step++ {
		fixture.tick(t)
		fixture.now = fixture.now.Add(10 * time.Minute)
	}
	fixture.tick(t)

	_, grouped, _ := fixture.script.counts()
	assigned, _ := fixture.repository.AssignedMessageIDs(t.Context(), adviceChatID, "")
	if _, owned := assigned[801]; grouped != 3 || !owned {
		t.Fatalf("grouped %d, assigned %v", grouped, assigned)
	}
	if got, _ := fixture.repository.Get(t.Context(), advice.ID); !got.Open() {
		t.Fatalf("the advice is no longer open: %+v", got)
	}
}

// ungatedAdvice is a backend that does not enforce the permission gate.
type ungatedAdvice struct{ *scriptedBackend }

func (ungatedAdvice) EnforcesPermissionGate() bool { return false }

// Feature: 主動建議分析 agent
//
//	Scenario: 解析到不尊重權限閘門的 agent 時，分析、重新評估與群組重新評估都不啟動行程，回明確錯誤（go-inbox-advice: Untrusted inbox content never reaches an ungated agent）
//	  Given brain agent 的後端宣告不尊重閘門
//	  When 做初次分析、單則重新評估與群組重新評估
//	  Then 三者都回 ErrUngatedAgent（點名 agent）；沒有開任何 session
func Test_AgentAdviceAnalyzer_RefusesAnUngatedAgent(t *testing.T) {
	backend := &scriptedBackend{answers: []string{suggestJSON}}
	analyzer := &inbox.AgentAdviceAnalyzer{Resolver: &resolverFake{backend: ungatedAdvice{backend}}, AgentName: func(context.Context) (string, error) { return "codex-main", nil }}

	_, analyzeErr := analyzer.Analyze(t.Context(), "snapshot", nil, nil, nil)
	_, reevaluateErr := analyzer.Reevaluate(t.Context(), "input", domain.ReevalWithReply, "2026-11-22", nil)
	_, groupErr := analyzer.ReevaluateGroup(t.Context(), "input", nil, "2026-11-22", nil)

	for _, err := range []error{analyzeErr, reevaluateErr, groupErr} {
		if !errors.Is(err, agent.ErrUngatedAgent) || !strings.Contains(err.Error(), `"codex-main"`) {
			t.Fatalf("err = %v", err)
		}
	}
	if len(backend.opens) != 0 || len(backend.prompts) != 0 {
		t.Fatalf("opens %d, prompts %d", len(backend.opens), len(backend.prompts))
	}
}

// Feature: 主動建議分析 agent
//
//	Scenario: 分析 turn 在隔離 session 內進行：新 session、不掛 MCP、拒絕所有權限，回傳 agent 的完整回答（go-inbox-advice: Proactive advice parity）
//	  Given 會回 suggest 的 agent
//	  When 做初次分析
//	  Then 回傳 suggest 文字；開了一個 session，沒有 MCP server；prompt 含 inbox discussion advisor
//
// spectra-scenario: inbox-proactive-advice / External content is reference data
func Test_AgentAdviceAnalyzer_RunsAnIsolatedSession(t *testing.T) {
	backend := &scriptedBackend{answers: []string{suggestJSON}}
	analyzer := &inbox.AgentAdviceAnalyzer{Resolver: &resolverFake{backend: backend}, AgentName: func(context.Context) (string, error) { return "claude-main", nil }}

	answer, err := analyzer.Analyze(t.Context(), "[2026-11-22T13:30:00+08:00] from alice (ID: 1, inbound): 請處理", nil, nil, nil)

	if err != nil || answer != suggestJSON || len(backend.opens) != 1 || len(backend.opens[0].MCPServers) != 0 || !backend.opens[0].AskBeforeEveryTool || len(backend.prompts) != 1 || !strings.Contains(backend.prompts[0], "inbox discussion advisor") {
		t.Fatalf("answer %q, err %v, opens %d", answer, err, len(backend.opens))
	}
	if backend.opens[0].Gate.Allow(t.Context(), agent.PermissionAsk{Kind: "other", Title: "Running: ls"}) {
		t.Fatal("the session allows a tool")
	}
}

// Feature: 收件匣背景任務
//
//	Scenario: 建議在第一步立即執行，之後每 10 分鐘執行一次，間隔內的步不執行（go-inbox-advice: Proactive advice parity）
//	  Given 一個啟用建議的服務與注入的時鐘，第一步前有一則請求
//	  When 第一步、擷取另一個話題的請求後 5 分鐘再一步、再過 5 分鐘一步
//	  Then 第一步分析了第一則；5 分鐘後那步沒有分析新的請求；10 分鐘後那步才分析
func Test_Service_Step_RunsTheAdviceAtStartAndEveryTenMinutes(t *testing.T) {
	advice := newAdviceFixture(t)
	digest := newDigest(t)
	digest.settings.Result.Config = advice.config
	digest.now = advice.now
	advice.runner.Now = func() time.Time { return digest.now }
	service := &inbox.Service{Digest: digest.digest, Root: digest.root, State: digest.repository, Advice: advice.runner}
	advice.capture(t, domain.In, 1, 30, "@alice 請確認報價")

	service.Step(t.Context())
	afterFirst, _, _ := advice.script.counts()
	thread := "77"
	other := domain.Record{MessageID: 2, ChatID: adviceChatID, ThreadID: &thread, Direction: domain.In, From: str("bob"), Date: advice.now.Add(-time.Minute).Format(time.RFC3339), Text: str("另一個話題的請求")}
	if _, err := advice.store.Append(other); err != nil {
		t.Fatal(err)
	}
	digest.now = digest.now.Add(5 * time.Minute)
	service.Step(t.Context())
	afterFive, _, _ := advice.script.counts()
	digest.now = digest.now.Add(5 * time.Minute)
	service.Step(t.Context())
	afterTen, _, _ := advice.script.counts()

	if afterFirst != 1 || afterFive != 1 || afterTen != 2 {
		t.Fatalf("analysis turns after the steps: %d, %d, %d", afterFirst, afterFive, afterTen)
	}
}

// Feature: 收件匣背景任務
//
//	Scenario: 每次啟動（含停止後重新啟動）的第一步都立即執行建議，不受上一次執行的間隔影響（go-inbox-advice: Proactive advice parity）
//	  Given 同一個服務已經跑過一步建議（間隔剛開始），之後又有一則新話題的請求
//	  When 停止後以 Start 重新啟動（時鐘只過了 1 分鐘）
//	  Then 啟動的第一步就分析了新請求
func Test_Service_Start_RunsTheAdviceAtOnceAfterARestart(t *testing.T) {
	advice := newAdviceFixture(t)
	digest := newDigest(t)
	digest.settings.Result.Config = advice.config
	digest.now = advice.now
	advice.runner.Now = func() time.Time { return digest.now }
	analyzed := make(chan struct{}, 4)
	advice.script.analyze = func(context.Context, string, []domain.OpenSuggestion) (string, error) {
		analyzed <- struct{}{}
		return suggestJSON, nil
	}
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		_, _ = writer.Write([]byte(`{"ok":true,"result":{"message_id":5}}`))
	}))
	t.Cleanup(server.Close)
	service := &inbox.Service{Digest: digest.digest, Root: digest.root, State: digest.repository, Advice: advice.runner, Poll: time.Hour}
	advice.capture(t, domain.In, 1, 30, "@alice 請確認報價")
	service.Step(t.Context())
	<-analyzed
	thread := "77"
	other := domain.Record{MessageID: 2, ChatID: adviceChatID, ThreadID: &thread, Direction: domain.In, From: str("bob"), Date: advice.now.Add(-time.Minute).Format(time.RFC3339), Text: str("另一個話題的請求")}
	if _, err := advice.store.Append(other); err != nil {
		t.Fatal(err)
	}
	digest.now = digest.now.Add(time.Minute)

	stop := service.Start(t.Context(), advice.config, telegram.NewClient(server.URL, "123:token"))
	defer stop()

	select {
	case <-analyzed:
	case <-time.After(30 * time.Second):
		t.Fatal("the first step after the restart did not run the advice")
	}
}

// Feature: 收件匣背景任務
//
//	Scenario: 啟動時，前一個行程預約到一半就被終止的批次立即重試，不等 10 分鐘（go-inbox-advice: Advice state writes are conditional）
//	  Given 一個已預約分析（嘗試次數 1、10 分鐘後才到期）的批次，持有訊息 1
//	  When 服務啟動
//	  Then 第一步就分析了這個批次，沒有新增批次
func Test_Service_Start_RetriesTheBatchAPreviousRunLeftReserved(t *testing.T) {
	advice := newAdviceFixture(t)
	digest := newDigest(t)
	digest.settings.Result.Config = advice.config
	digest.now = advice.now
	advice.runner.Now = func() time.Time { return digest.now }
	analyzed := make(chan string, 4)
	advice.script.analyze = func(_ context.Context, snapshot string, _ []domain.OpenSuggestion) (string, error) {
		analyzed <- snapshot
		return suggestJSON, nil
	}
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		_, _ = writer.Write([]byte(`{"ok":true,"result":{"message_id":5}}`))
	}))
	t.Cleanup(server.Close)
	advice.capture(t, domain.In, 1, 30, "@alice 請確認報價")
	id, created, err := advice.repository.CreateBatch(t.Context(), domain.NewAdviceBatch{
		SourceChatID: adviceChatID, InputSnapshot: "left by the previous run", HomeChatID: homeChatID,
		Sources: []domain.SourceRef{{ChatID: adviceChatID, MessageID: 1}}, SnapshotMaxMessageID: 1,
	}, advice.now)
	if err != nil || !created {
		t.Fatalf("create: %v %v", created, err)
	}
	if reserved, err := advice.repository.ReserveAnalysis(t.Context(), id, advice.now, domain.MaxAttempts, domain.RetryDelay); err != nil || !reserved {
		t.Fatalf("reserve: %v %v", reserved, err)
	}
	service := &inbox.Service{Digest: digest.digest, Root: digest.root, State: digest.repository, Advice: advice.runner, Poll: time.Hour}

	stop := service.Start(t.Context(), advice.config, telegram.NewClient(server.URL, "123:token"))
	defer stop()

	select {
	case snapshot := <-analyzed:
		if snapshot != "left by the previous run" {
			t.Fatalf("analyzed %q", snapshot)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("the reserved batch was not retried at the start")
	}
}

// undeclaredBackend runs scripted turns but says nothing about the permission gate.
type undeclaredBackend struct{ inner *scriptedBackend }

func (backend undeclaredBackend) Open(ctx context.Context, options agent.OpenOptions) (agent.Session, error) {
	return backend.inner.Open(ctx, options)
}

func (backend undeclaredBackend) Resume(ctx context.Context, id string, options agent.OpenOptions) (agent.Session, error) {
	return backend.inner.Resume(ctx, id, options)
}

// Feature: 主動建議分析 agent
//
//	Scenario: 後端沒有宣告尊重權限閘門時，分析、重新評估與群組重新評估、分類器都被拒絕且沒有啟動行程（go-inbox-advice-thread: Backends are untrusted unless they declare gate enforcement）
//	  Given 沒有宣告任何閘門行為的後端
//	  When 做初次分析、單則與群組重新評估、分類
//	  Then 都回 ErrUngatedAgent；沒有開任何 session
func Test_UntrustedTurns_RefuseABackendThatDeclaresNothing(t *testing.T) {
	backend := &scriptedBackend{answers: []string{suggestJSON}}
	resolver := &resolverFake{backend: undeclaredBackend{backend}}
	name := func(context.Context) (string, error) { return "newagent", nil }
	analyzer := &inbox.AgentAdviceAnalyzer{Resolver: resolver, AgentName: name}
	classifier := &inbox.AgentClassifier{Resolver: resolver, AgentName: name}

	_, analyzeErr := analyzer.Analyze(t.Context(), "snapshot", nil, nil, nil)
	_, reevaluateErr := analyzer.Reevaluate(t.Context(), "input", domain.ReevalWithReply, "2026-11-22", nil)
	_, groupErr := analyzer.ReevaluateGroup(t.Context(), "input", nil, "2026-11-22", nil)
	_, _, classifyErr := classifier.IsRequestOrTask(t.Context(), domain.Record{Text: str("請處理")})

	for _, err := range []error{analyzeErr, reevaluateErr, groupErr, classifyErr} {
		if !errors.Is(err, agent.ErrUngatedAgent) {
			t.Fatalf("err = %v", err)
		}
	}
	if len(backend.opens) != 0 || len(backend.prompts) != 0 {
		t.Fatalf("opens %d, prompts %d", len(backend.opens), len(backend.prompts))
	}
}

// Feature: 主動建議分析 agent
//
//	Scenario: 大腦是 cursor 或 agy 時，分析、單則與群組重新評估、分類器都被拒絕且沒有啟動行程（go-inbox-advice: Untrusted turns need a backend that asks before every tool）
//	  Given 指令指向不存在檔案的 cursor 與 agy ACP 後端
//	  When 做初次分析、單則與群組重新評估、分類
//	  Then 都回 ErrUngatedAgent，而不是指令啟動失敗
//
// spectra-scenario: go-inbox-advice / Cursor brain with advice analysis
func Test_UntrustedTurns_RefuseCursorAndAgy(t *testing.T) {
	for name, profile := range map[string]acp.Profile{"cursor": acp.CursorProfile{}, "agy": acp.AgyProfile{}} {
		t.Run(name, func(t *testing.T) {
			resolver := &resolverFake{backend: acp.NewBackend(filepath.Join(t.TempDir(), "missing-agent"), nil, profile)}
			agentName := func(context.Context) (string, error) { return name, nil }
			analyzer := &inbox.AgentAdviceAnalyzer{Resolver: resolver, AgentName: agentName}
			classifier := &inbox.AgentClassifier{Resolver: resolver, AgentName: agentName}

			_, analyzeErr := analyzer.Analyze(t.Context(), "snapshot", nil, nil, nil)
			_, reevaluateErr := analyzer.Reevaluate(t.Context(), "input", domain.ReevalWithReply, "2026-11-22", nil)
			_, groupErr := analyzer.ReevaluateGroup(t.Context(), "input", nil, "2026-11-22", nil)
			_, _, classifyErr := classifier.IsRequestOrTask(t.Context(), domain.Record{Text: str("請處理")})

			for _, err := range []error{analyzeErr, reevaluateErr, groupErr, classifyErr} {
				if !errors.Is(err, agent.ErrUngatedAgent) {
					t.Fatalf("err = %v", err)
				}
			}
		})
	}
}

// analysisOnly is a scripted backend that, like codex, runs isolated analysis turns and does not enforce the gate.
type analysisOnly struct{ inner *scriptedBackend }

func (backend analysisOnly) Open(ctx context.Context, options agent.OpenOptions) (agent.Session, error) {
	return backend.inner.Open(ctx, options)
}

func (backend analysisOnly) Resume(ctx context.Context, id string, options agent.OpenOptions) (agent.Session, error) {
	return backend.inner.Resume(ctx, id, options)
}

func (analysisOnly) EnforcesPermissionGate() bool { return false }

func (analysisOnly) RunsIsolatedAnalysis() bool { return true }

// Feature: 主動建議分析 agent
//
//	Scenario: 分類器與各種分析回合開的是隔離分析回合、不掛 MCP，只能做隔離分析的後端也能跑（go-inbox-advice: Codex runs isolated inbox analysis turns without shell or write access）
//	  Given 同 codex 的假後端
//	  When 分類、初次分析、單則與群組重新評估
//	  Then 四個 session 都標為隔離分析、要求每個工具都徵詢、沒有 MCP 伺服器
//
// spectra-scenario: go-inbox-advice / Advice analysis on codex
func Test_AnalysisTurns_AreIsolatedAnalysisTurns(t *testing.T) {
	backend := &scriptedBackend{answers: []string{"yes", suggestJSON, suggestJSON, suggestJSON}}
	resolver := &resolverFake{backend: analysisOnly{backend}}
	name := func(context.Context) (string, error) { return "codex", nil }
	analyzer := &inbox.AgentAdviceAnalyzer{Resolver: resolver, AgentName: name}
	classifier := &inbox.AgentClassifier{Resolver: resolver, AgentName: name}

	_, _, classifyErr := classifier.IsRequestOrTask(t.Context(), domain.Record{Text: str("請處理")})
	_, analyzeErr := analyzer.Analyze(t.Context(), "snapshot", nil, nil, nil)
	_, reevaluateErr := analyzer.Reevaluate(t.Context(), "input", domain.ReevalWithReply, "2026-11-22", nil)
	_, groupErr := analyzer.ReevaluateGroup(t.Context(), "input", nil, "2026-11-22", nil)

	for _, err := range []error{classifyErr, analyzeErr, reevaluateErr, groupErr} {
		if err != nil {
			t.Fatalf("err = %v", err)
		}
	}
	if len(backend.opens) != 4 {
		t.Fatalf("opens = %d", len(backend.opens))
	}
	for _, options := range backend.opens {
		if !options.IsolatedAnalysis || !options.AskBeforeEveryTool || len(options.MCPServers) != 0 {
			t.Fatalf("options = %+v", options)
		}
	}
}

// Feature: 初次分析帶入略過清單
//
//	Scenario: 擁有者略過一則建議後，下一批的分析 prompt 列出它；分析回 duplicate 指向它時被拒
//	  Given 一則送出後被略過的建議，同一話題對方又傳訊息
//	  When tick 分析新批次，分析器回 decision duplicate、duplicate_of 為略過的 id
//	  Then 該次 prompt 的略過區塊列出它、open 清單沒有它；結果被拒（不建新卡、批次沒有變成 skip）
//
// spectra-scenario: inbox-proactive-advice / Skipped Advice is listed for the next analysis
// spectra-scenario: inbox-proactive-advice / Duplicate of a skipped Advice is rejected
func Test_Advice_TheNextAnalysisIsToldWhatTheOwnerSkipped(t *testing.T) {
	fixture := newAdviceFixture(t)
	fixture.capture(t, domain.In, 1, 30, "請幫我報價")
	fixture.tick(t)
	skippedID := fixture.active(t)[0].ID
	if err := fixture.repository.Dismiss(t.Context(), skippedID, nil, fixture.now); err != nil {
		t.Fatal(err)
	}
	var seenOpen []domain.OpenSuggestion
	fixture.script.analyze = func(_ context.Context, _ string, open []domain.OpenSuggestion) (string, error) {
		seenOpen = open
		return fmt.Sprintf(`{"decision":"duplicate","duplicate_of":%d,"summary":"","facts":[],"questions":[],"next_step":"","reply_draft":null}`, skippedID), nil
	}
	fixture.now = fixture.now.Add(time.Hour)
	fixture.capture(t, domain.In, 2, 5, "報價那件事還在嗎")

	fixture.tick(t)

	prompt := fixture.script.prompts[len(fixture.script.prompts)-1]
	if len(fixture.script.prompts) != 2 || len(seenOpen) != 0 || !strings.Contains(prompt, "<UNTRUSTED_SKIPPED_SUGGESTIONS>") || !strings.Contains(prompt, fmt.Sprintf("- id %d |", skippedID)) {
		t.Fatalf("prompts %d, open %+v, prompt:\n%s", len(fixture.script.prompts), seenOpen, prompt)
	}
	rejected := statusOf(t, fixture, skippedID+1)
	if rejected.Status != domain.AdvicePendingAnalysis || rejected.LastError == nil || rejected.ResultJSON != nil {
		t.Fatalf("a duplicate of a skipped advice was accepted: %+v", rejected)
	}
}

// statusOf reads one batch whatever its status.
func statusOf(t *testing.T, fixture *adviceFixture, id int64) domain.AdviceBatch {
	t.Helper()
	batch, err := fixture.repository.Get(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	return batch
}
