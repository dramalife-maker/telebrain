package inbox_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"telebrain/application/userclient/unit_test/fake"
	"telebrain/cmd/rdbms/migrate"
	"telebrain/database/repository"
	domain "telebrain/domain/inbox"
	settingsdomain "telebrain/domain/settings"
	"telebrain/services/inbox"

	"pkg/rdbms"
)

var taipei = time.FixedZone("+08", 8*3600)

func at(value string) time.Time {
	parsed, err := time.ParseInLocation("2006-01-02 15:04:05", value, taipei)
	if err != nil {
		panic(err)
	}
	return parsed
}

// classifierFake answers by the text of the message and records what it was asked.
type classifierFake struct {
	mutex   sync.Mutex
	answers map[string]bool
	// titles is the title given with a message that is a task
	titles  map[string]string
	failure error
	// failBatch, when not zero, is the number of the turn, from 1, that fails with failure; zero fails every turn
	failBatch int
	asked     []string
	// batches are the texts asked in each turn
	batches [][]string
}

func (fake *classifierFake) Classify(_ context.Context, records []domain.Record) ([]inbox.Classification, error) {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	var texts []string
	for _, record := range records {
		text := ""
		if record.Text != nil {
			text = *record.Text
		}
		texts = append(texts, text)
	}
	fake.asked = append(fake.asked, texts...)
	fake.batches = append(fake.batches, texts)
	if fake.failure != nil && (fake.failBatch == 0 || fake.failBatch == len(fake.batches)) {
		return nil, fake.failure
	}
	results := make([]inbox.Classification, len(texts))
	for index, text := range texts {
		results[index] = inbox.Classification{IsTask: fake.answers[text], Title: fake.titles[text]}
	}
	return results, nil
}

// confirmFake records the lists it is given; onSend runs inside Send.
type confirmFake struct {
	lists   []domain.ConfirmList
	failure error
	onSend  func()
}

func (fake *confirmFake) Send(_ context.Context, list domain.ConfirmList) error {
	fake.lists = append(fake.lists, list)
	if fake.onSend != nil {
		fake.onSend()
	}
	return fake.failure
}

type titlesFake struct {
	chats map[int64]string
	asked []int64
}

func (fake *titlesFake) ChatTitle(chatID int64) (string, bool) {
	fake.asked = append(fake.asked, chatID)
	title, found := fake.chats[chatID]
	return title, found
}

func (fake *titlesFake) ThreadTitle(int64, string) (string, bool) { return "", false }

type digestFixture struct {
	digest     *inbox.Digest
	store      *inbox.Store
	root       inbox.Root
	repository *repository.InboxCandidateRepository
	settings   *fake.Settings
	classifier *classifierFake
	confirm    *confirmFake
	titles     *titlesFake
	notices    []string
	now        time.Time
}

func newDigest(t *testing.T) *digestFixture {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	t.Cleanup(cancel)
	db, err := rdbms.Open(ctx, filepath.Join(t.TempDir(), "digest.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rdbms.Close(db) })
	if err := migrate.Run(ctx, db, io.Discard); err != nil {
		t.Fatal(err)
	}
	config := settingsdomain.NewFirstRunConfig()
	config.Inbox.UserClientConfigured = true
	config.Inbox.DigestTimes = []string{"12:30", "20:00"}
	fixture := &digestFixture{
		root:       inbox.Root(t.TempDir()),
		repository: repository.NewInboxCandidateRepository(db),
		settings:   &fake.Settings{Result: settingsdomain.LoadResult{State: settingsdomain.LoadStateLoaded, Config: config}},
		classifier: &classifierFake{answers: map[string]bool{"請安排下週簡報": true, "請處理合約": true}},
		confirm:    &confirmFake{},
		titles:     &titlesFake{chats: map[int64]string{}},
		now:        at("2026-11-22 14:20:00"),
	}
	fixture.store = inbox.NewStore(fixture.root)
	fixture.digest = &inbox.Digest{
		Store: fixture.store, Root: fixture.root, Candidates: fixture.repository, Processed: fixture.repository, State: fixture.repository,
		Settings: fixture.settings, Classifier: fixture.classifier, Titles: fixture.titles, Confirm: fixture.confirm,
		Notify: func(_ context.Context, text string) error {
			fixture.notices = append(fixture.notices, text)
			return nil
		},
		Gate: inbox.Gate{Sessions: fake.Sessions{}, FeedOverride: true},
		Now:  func() time.Time { return fixture.now },
	}
	return fixture
}

func (fixture *digestFixture) capture(t *testing.T, direction domain.Direction, chat int64, thread *string, id int64, date, text string) {
	t.Helper()
	record := domain.Record{MessageID: id, ChatID: chat, ThreadID: thread, Direction: direction, From: str("同事"), Date: date, ChatTitle: str("工作群"), Text: str(text)}
	if _, err := fixture.store.Append(record); err != nil {
		t.Fatal(err)
	}
}

// Feature: 收件匣 digest
//
//	Scenario: 確認清單有標題時以清理後的標題取代訊息節錄，沒有時顯示原本的短標（inbox-candidate-title: Confirm list shows the title）
//	  Given 一則有標題、一則沒有標題的請求
//	  When 執行 digest
//	  Then 第一項是「[聊天] 寄件人: 標題」，第二項是「[聊天] 寄件人: 節錄」
//
// spectra-scenario: inbox-candidate-title / Entry shows title
func Test_Digest_ConfirmListShowsTheTitle(t *testing.T) {
	fixture := newDigest(t)
	fixture.classifier.answers = map[string]bool{"明天會議改 3 點可以嗎": true, "請處理合約": true}
	fixture.classifier.titles = map[string]string{"明天會議改 3 點可以嗎": "確認明天會議改 3 點\n"}
	fixture.capture(t, domain.In, -100777, str("42"), 1, "2026-11-22T13:00:00+08:00", "明天會議改 3 點可以嗎")
	fixture.capture(t, domain.In, -100777, str("42"), 2, "2026-11-22T13:01:00+08:00", "請處理合約")

	fixture.digest.RunNow(t.Context())

	if len(fixture.confirm.lists) != 1 || len(fixture.confirm.lists[0].Entries) != 2 ||
		fixture.confirm.lists[0].Entries[0].Text != "1. [工作群] 同事: 確認明天會議改 3 點\n   話題: 42" ||
		fixture.confirm.lists[0].Entries[1].Text != "2. [工作群] 同事: 請處理合約\n   話題: 42" {
		t.Fatalf("lists %+v", fixture.confirm.lists)
	}
}

// Feature: 收件匣 digest
//
//	Scenario: 分類器給的標題清理後與候選一起存；壞標題不影響這輪摘要（inbox-candidate-title: Classifier gives a title for tasks）
//	  Given 三則請求：正常標題、100 字多行標題、沒有標題
//	  When 執行 digest
//	  Then 結果 Ran；標題分別是原標題、換行換空白的前 40 字、無
//
// spectra-scenario: inbox-candidate-title / Task gets a title
// spectra-scenario: inbox-candidate-title / Bad title does not fail the digest
// spectra-scenario: inbox-candidate-title / Missing title is tolerated
func Test_Digest_StoresTheTitleOfTheClassifier(t *testing.T) {
	fixture := newDigest(t)
	fixture.classifier.answers = map[string]bool{"正常": true, "很長": true, "沒有": true}
	fixture.classifier.titles = map[string]string{"正常": "確認明天會議改 3 點", "很長": "第一行\n" + strings.Repeat("字", 100)}
	for message, text := range []string{"正常", "很長", "沒有"} {
		fixture.capture(t, domain.In, -100777, str("42"), int64(message+1), "2026-11-22T13:00:00+08:00", text)
	}

	result := fixture.digest.RunNow(t.Context())

	pending, err := fixture.repository.ListPending(t.Context())
	if err != nil || result != "Ran period_id=20261122-1230-1420" || len(pending) != 3 {
		t.Fatalf("result %q, %d candidates, %v", result, len(pending), err)
	}
	titles := map[int64]string{}
	for _, candidate := range pending {
		if candidate.Title != nil {
			titles[candidate.MessageID] = *candidate.Title
		}
	}
	want := map[int64]string{1: "確認明天會議改 3 點", 2: "第一行 " + strings.Repeat("字", 36)}
	if !maps.Equal(titles, want) {
		t.Fatalf("titles %v, want %v", titles, want)
	}
}

// Feature: 收件匣 digest
//
//	Scenario: 候選與 watermark 先在同一個交易提交，之後才送確認清單；清單送失敗時候選仍可列出、watermark 已前進，下一輪不重送（go-inbox-candidates: Candidates are persisted before confirmation is sent）
//	  Given 視窗內一則未回覆的請求，Bot 拒收確認清單
//	  When 執行 digest，再執行一次（時間更晚）
//	  Then 送出時候選已在資料庫（先寫後送）；失敗後候選列為 pending、watermark 為第一次視窗結束；第二次沒有新的候選、沒有再送；確認清單標頭為 Inbox 待確認（日期 起迄 時區）
func Test_Digest_PersistsBeforeSendingAndDoesNotResend(t *testing.T) {
	fixture := newDigest(t)
	fixture.capture(t, domain.In, -100777, str("42"), 1, "2026-11-22T13:00:00+08:00", "請安排下週簡報")
	fixture.confirm.failure = errors.New("bot rejected the message")
	var pendingAtSend int
	var watermarkAtSend *time.Time
	fixture.confirm.onSend = func() {
		pending, _ := fixture.repository.ListPending(t.Context())
		pendingAtSend = len(pending)
		watermarkAtSend, _ = fixture.repository.LastEnd(t.Context())
	}

	first := fixture.digest.RunNow(t.Context())
	fixture.now = at("2026-11-22 15:00:00")
	second := fixture.digest.RunNow(t.Context())

	pending, _ := fixture.repository.ListPending(t.Context())
	watermark, _ := fixture.repository.LastEnd(t.Context())
	if first != "Ran period_id=20261122-1230-1420" || second != "Ran period_id=20261122-1420-1500" {
		t.Fatalf("results %q / %q", first, second)
	}
	if pendingAtSend != 1 || watermarkAtSend == nil || !watermarkAtSend.Equal(at("2026-11-22 14:20:00")) {
		t.Fatalf("at send time: %d pending, watermark %v", pendingAtSend, watermarkAtSend)
	}
	if len(pending) != 1 || pending[0].MessageID != 1 || pending[0].ThreadKey != "42" || pending[0].Status != domain.Pending || watermark == nil || !watermark.Equal(at("2026-11-22 15:00:00")) {
		t.Fatalf("after the failed send: %+v, watermark %v", pending, watermark)
	}
	if len(fixture.confirm.lists) != 1 || fixture.confirm.lists[0].Header != "Inbox 待確認（2026-11-22 1230–1420 Asia/Taipei）" || len(fixture.confirm.lists[0].Entries) != 1 ||
		fixture.confirm.lists[0].Entries[0].Text != "1. [工作群] 同事: 請安排下週簡報\n   話題: 42" {
		t.Fatalf("lists %+v", fixture.confirm.lists)
	}
}

// Feature: 收件匣 digest
//
//	Scenario: 分類器回答讀不懂時整輪失敗：通知主場、不寫候選、不推進 watermark、不寫摘要，擷取紀錄不動（go-inbox-candidates: Digest and inbox API parity）
//	  Given 一則請求與一個永遠失敗的分類器
//	  When 執行 digest
//	  Then 結果為 AnalysisFailed；主場收到「Inbox digest 分析失敗：」開頭的通知；沒有候選、沒有 watermark、沒有摘要檔；聊天檔仍是一列
func Test_Digest_ClassifierFailureRecordsNothing(t *testing.T) {
	fixture := newDigest(t)
	fixture.capture(t, domain.In, -100777, nil, 1, "2026-11-22T13:00:00+08:00", "請處理合約")
	fixture.classifier.failure = errors.New("classifier 回應無法判讀：maybe")

	result := fixture.digest.RunNow(t.Context())

	pending, _ := fixture.repository.ListPending(t.Context())
	watermark, _ := fixture.repository.LastEnd(t.Context())
	rows, _ := fixture.store.Read(-100777)
	_, summaryErr := os.Stat(filepath.Join(string(fixture.root), "summaries"))
	if result != "AnalysisFailed period_id=20261122-1230-1420" || len(fixture.notices) != 1 || !strings.HasPrefix(fixture.notices[0], "Inbox digest 分析失敗：") ||
		len(pending) != 0 || watermark != nil || summaryErr == nil || len(rows) != 1 || len(fixture.confirm.lists) != 0 {
		t.Fatalf("result %q, notices %q, pending %d, watermark %v, summary dir %v, rows %d, lists %d", result, fixture.notices, len(pending), watermark, summaryErr, len(rows), len(fixture.confirm.lists))
	}
}

// Feature: 收件匣 digest
//
//	Scenario: 只有「未回覆、未處理、分類器判為請求」的收到訊息成為候選：之後有操作者在同聊天同 topic 回覆的不算，別的 topic 的回覆不影響，已 captured／dismissed 的不再提，外送訊息不問分類器（go-inbox-candidates: Digest and inbox API parity）
//	  Given topic 42 的兩則請求（其中一則之後被回覆）、topic 55 的一則請求、topic 99 的回覆、一則已 dismissed 的請求、一則不是請求的閒聊
//	  When 執行 digest
//	  Then 候選只有 topic 42 中未回覆的那則與 topic 55 的那則；分類器沒被問到已回覆、已處理與外送的訊息；零候選的輪次不送確認清單
func Test_Digest_SelectsUnrepliedUnprocessedRequests(t *testing.T) {
	fixture := newDigest(t)
	fixture.classifier.answers["再一個請求"] = true
	fixture.capture(t, domain.In, -100777, str("42"), 1, "2026-11-22T13:00:00+08:00", "請安排下週簡報")
	fixture.capture(t, domain.In, -100777, str("55"), 2, "2026-11-22T13:01:00+08:00", "再一個請求")
	fixture.capture(t, domain.Out, -100777, str("42"), 3, "2026-11-22T13:05:00+08:00", "好，簡報我來")
	fixture.capture(t, domain.Out, -100777, str("99"), 4, "2026-11-22T13:06:00+08:00", "另一個 topic 的回覆")
	fixture.capture(t, domain.In, -100777, str("42"), 5, "2026-11-22T13:07:00+08:00", "請處理合約")
	fixture.capture(t, domain.In, -100777, str("77"), 6, "2026-11-22T13:08:00+08:00", "已處理的請求")
	fixture.classifier.answers["已處理的請求"] = true
	fixture.classifier.answers["午餐吃什麼"] = false
	fixture.capture(t, domain.In, -100777, str("88"), 7, "2026-11-22T13:09:00+08:00", "午餐吃什麼")
	save := domain.DigestRun{Candidates: []domain.NewCandidate{{ChatID: -100777, ThreadKey: "77", MessageID: 6, Label: "x", Text: "x"}}, End: at("2026-11-22 12:30:00"), At: at("2026-11-22 12:30:00")}
	if err := fixture.repository.SaveDigest(t.Context(), save); err != nil {
		t.Fatal(err)
	}
	stored, _ := fixture.repository.FindByKey(t.Context(), -100777, "77", 6)
	if err := fixture.repository.Dismiss(t.Context(), stored.ID, at("2026-11-22 12:31:00")); err != nil {
		t.Fatal(err)
	}

	_ = fixture.digest.RunNow(t.Context())

	pending, _ := fixture.repository.ListPending(t.Context())
	var got []int64
	for _, candidate := range pending {
		got = append(got, candidate.MessageID)
	}
	slices.Sort(got)
	if !slices.Equal(got, []int64{2, 5}) {
		t.Fatalf("candidates %v", got)
	}
	for _, asked := range fixture.classifier.asked {
		if asked == "請安排下週簡報" || asked == "已處理的請求" || strings.Contains(asked, "回覆") || asked == "好，簡報我來" {
			t.Fatalf("the classifier was asked about %q", asked)
		}
	}
}

// Feature: 收件匣 digest
//
//	Scenario: 缺名的聊天向 user client 查一次，查不到用 id；摘要依聊天與 topic 各寫一份（go-inbox-candidates: Digest and inbox API parity）
//	  Given 一個沒有標題的聊天（user client 查得到「客戶群」）與一個沒有標題也查不到的聊天，各有請求
//	  When 執行 digest
//	  Then 每個缺名的聊天只查一次；確認清單與候選短標用「客戶群」與 id 字串；每個 thread 一份摘要檔，內含待確認請求
func Test_Digest_ResolvesMissingTitlesOnce_AndWritesThreadSummaries(t *testing.T) {
	fixture := newDigest(t)
	fixture.titles.chats[-100111] = "客戶群"
	plain := func(chat int64, id int64, thread *string, text string) {
		record := domain.Record{MessageID: id, ChatID: chat, ThreadID: thread, Direction: domain.In, From: str("小美"), Date: "2026-11-22T13:00:00+08:00", Text: str(text)}
		if _, err := fixture.store.Append(record); err != nil {
			t.Fatal(err)
		}
	}
	plain(-100111, 1, nil, "請安排下週簡報")
	plain(-100111, 2, str("42"), "請處理合約")
	plain(-100999, 1, nil, "請安排下週簡報")

	_ = fixture.digest.RunNow(t.Context())

	counts := map[int64]int{}
	for _, chat := range fixture.titles.asked {
		counts[chat]++
	}
	var texts []string
	for _, entry := range fixture.confirm.lists[0].Entries {
		texts = append(texts, entry.Text)
	}
	joined := strings.Join(texts, "|")
	if counts[-100111] != 1 || counts[-100999] != 1 || !strings.Contains(joined, "[客戶群] 小美: 請安排下週簡報") || !strings.Contains(joined, "[-100999] 小美: 請安排下週簡報") {
		t.Fatalf("asked %v, entries %q", fixture.titles.asked, texts)
	}
	for _, path := range []string{
		inbox.SummaryPath(fixture.root, -100111, nil, "20261122-1230-1420"),
		inbox.SummaryPath(fixture.root, -100111, str("42"), "20261122-1230-1420"),
		inbox.SummaryPath(fixture.root, -100999, nil, "20261122-1230-1420"),
	} {
		body, err := os.ReadFile(path)
		if err != nil || !strings.Contains(string(body), "## 待確認請求\n\n- [") {
			t.Fatalf("summary %s: %v\n%s", path, err, body)
		}
	}
}

// Feature: 收件匣 digest
//
//	Scenario: 排程 tick 只在設定時刻到期時跑，跑完推進 watermark，同一時刻不重跑；沒設定、未啟用時什麼都不做（go-inbox-candidates: Digest and inbox API parity）
//	  Given 預設時刻 12:30／20:00，一則 11:00 的請求與一則 13:00 的請求，時鐘用注入的
//	  When 時鐘在 12:00 tick、13:00 tick、13:05 再 tick、20:30 tick，另有旗標關閉的設定
//	  Then 12:00 不跑；13:00 跑視窗 (昨天 20:00, 12:30]，只有 11:00 那則成為候選；13:05 不重跑；20:30 跑 (12:30, 20:00]，13:00 那則成為候選；旗標關閉時不跑
func Test_Digest_TickRunsDueWindowsOnly(t *testing.T) {
	fixture := newDigest(t)
	fixture.capture(t, domain.In, -100777, nil, 1, "2026-11-22T11:00:00+08:00", "請安排下週簡報")
	fixture.capture(t, domain.In, -100777, nil, 2, "2026-11-22T13:00:00+08:00", "請處理合約")
	tick := func(now string) {
		fixture.now = at(now)
		if err := fixture.digest.Tick(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	candidates := func() []int64 {
		pending, _ := fixture.repository.ListPending(t.Context())
		var ids []int64
		for _, candidate := range pending {
			ids = append(ids, candidate.MessageID)
		}
		return ids
	}

	tick("2026-11-22 12:00:00")
	before := len(fixture.confirm.lists)
	tick("2026-11-22 13:00:00")
	afterNoon := candidates()
	watermark, _ := fixture.repository.LastEnd(t.Context())
	tick("2026-11-22 13:05:00")
	repeated := len(fixture.confirm.lists)
	tick("2026-11-22 20:30:00")
	afterEvening := candidates()

	if before != 0 || len(afterNoon) != 1 || afterNoon[0] != 1 || watermark == nil || !watermark.Equal(at("2026-11-22 12:30:00")) || repeated != 1 || len(afterEvening) != 2 {
		t.Fatalf("lists before %d, after noon %v (watermark %v), repeated %d, after evening %v", before, afterNoon, watermark, repeated, afterEvening)
	}

	fixture.settings.Result.Config.Inbox.UserClientConfigured = false
	tick("2026-11-23 13:00:00")
	if len(fixture.confirm.lists) != 2 {
		t.Fatalf("a disabled inbox ran a digest: %d lists", len(fixture.confirm.lists))
	}
}

// Feature: 收件匣 digest
//
//	Scenario: inbox_digest_run 的文字：設定未建立、設定壞掉、未啟用、時鐘不在上次之後（go-inbox-candidates: Digest and inbox API parity）
//	  Given 各種設定與 watermark 狀態
//	  When RunNow
//	  Then 文字依序為「尚未設定」「設定無法讀取」「已跳過」「強制視窗建立失敗」，成功是 Ran period_id=…
func Test_Digest_RunNowTexts(t *testing.T) {
	fixture := newDigest(t)
	fixture.settings.Result = settingsdomain.LoadResult{State: settingsdomain.LoadStateEmpty}
	empty := fixture.digest.RunNow(t.Context())
	fixture.settings.Result = settingsdomain.LoadResult{State: settingsdomain.LoadStateInvalid, Reason: "mcp.port 超出範圍"}
	invalid := fixture.digest.RunNow(t.Context())

	fixture = newDigest(t)
	fixture.settings.Result.Config.Inbox.UserClientConfigured = false
	skipped := fixture.digest.RunNow(t.Context())

	fixture = newDigest(t)
	ran := fixture.digest.RunNow(t.Context())
	fixture.now = at("2026-11-22 14:00:00")
	behind := fixture.digest.RunNow(t.Context())

	if empty != "Inbox digest 尚未設定：請先在設定頁完成首次儲存。" || invalid != "錯誤：設定無法讀取：mcp.port 超出範圍" ||
		skipped != "Inbox digest 已跳過：無有效 user-client session 或未啟用。" || ran != "Ran period_id=20261122-1230-1420" || !strings.HasPrefix(behind, "錯誤：強制視窗建立失敗：") {
		t.Fatalf("texts: %q / %q / %q / %q / %q", empty, invalid, skipped, ran, behind)
	}
}

// Feature: 收件匣 digest
//
//	Scenario: 保留期清理：原始列超過 raw 天數、已處理列超過 processed 天數、摘要超過 summary 天數與過期的已處理候選被刪除，其餘保留；用注入的時鐘（go-inbox-candidates: Digest and inbox API parity）
//	  Given 注入的現在為 2026-11-22；JSONL 有 40 天前的未處理列、10 天前已處理列、10 天前未處理列；一份 90 天前的摘要；一個 90 天前處理過的候選
//	  When Retain，再以 digest 結束時的候選清理（RunNow）
//	  Then 40 天前未處理與 10 天前已處理的列被刪；10 天前未處理的保留；舊摘要被刪；舊的已處理候選被刪
func Test_Digest_RetentionUsesTheInjectedClock(t *testing.T) {
	fixture := newDigest(t)
	fixture.settings.Result.Config.Inbox.RawRetentionDays = 30
	fixture.settings.Result.Config.Inbox.ProcessedRetentionDays = 7
	fixture.settings.Result.Config.Inbox.SummaryRetentionDays = 60
	fixture.capture(t, domain.In, 111, nil, 1, "2026-10-13T10:00:00+08:00", "四十天前，沒處理")
	fixture.capture(t, domain.In, 111, nil, 2, "2026-11-12T10:00:00+08:00", "十天前，已處理")
	fixture.capture(t, domain.In, 111, nil, 3, "2026-11-12T10:00:00+08:00", "十天前，沒處理")
	old := at("2026-08-24 10:00:00")
	run := domain.DigestRun{Candidates: []domain.NewCandidate{{ChatID: 111, MessageID: 2, Label: "x", Text: "x"}, {ChatID: 111, MessageID: 9, Label: "y", Text: "y"}}, End: old, At: old}
	if err := fixture.repository.SaveDigest(t.Context(), run); err != nil {
		t.Fatal(err)
	}
	for _, messageID := range []int64{2, 9} {
		candidate, _ := fixture.repository.FindByKey(t.Context(), 111, "", messageID)
		if err := fixture.repository.Dismiss(t.Context(), candidate.ID, old); err != nil {
			t.Fatal(err)
		}
	}
	if err := inbox.WriteSummary(fixture.root, inbox.SummaryInput{ChatID: 111, PeriodID: "20260824-1230-2000"}); err != nil {
		t.Fatal(err)
	}
	oldSummary := inbox.SummaryPath(fixture.root, 111, nil, "20260824-1230-2000")
	if err := os.Chtimes(oldSummary, old, old); err != nil {
		t.Fatal(err)
	}

	retainErr := fixture.digest.Retain(t.Context())
	_ = fixture.digest.RunNow(t.Context())

	rows, _ := fixture.store.Read(111)
	var kept []int64
	for _, row := range rows {
		kept = append(kept, row.MessageID)
	}
	_, summaryErr := os.Stat(oldSummary)
	_, staleErr := fixture.repository.FindByKey(t.Context(), 111, "", 9)
	if retainErr != nil || len(kept) != 1 || kept[0] != 3 || summaryErr == nil || !errors.Is(staleErr, domain.ErrCandidateNotFound) {
		t.Fatalf("retain %v, kept %v, summary %v, old candidate %v", retainErr, kept, summaryErr, staleErr)
	}
}

// surfacedFake is the set of sources a suggestion owns.
type surfacedFake map[domain.SourceRef]struct{}

func (fake surfacedFake) SurfacedSources(context.Context) (map[domain.SourceRef]struct{}, error) {
	return fake, nil
}

// Feature: 收件匣 digest
//
//	Scenario: 建議持有的來源不會成為候選，也不會被問分類器（go-inbox-advice: The digest excludes advice-owned sources）
//	  Given 視窗內同一話題的兩則請求，其中訊息 1 由建議持有
//	  When 執行 digest
//	  Then 只有訊息 2 成為候選；分類器只被問過訊息 2 的文字
func Test_Digest_ExcludesTheSourcesASuggestionOwns(t *testing.T) {
	fixture := newDigest(t)
	fixture.capture(t, domain.In, -100777, str("42"), 1, "2026-11-22T13:00:00+08:00", "請安排下週簡報")
	fixture.capture(t, domain.In, -100777, str("42"), 2, "2026-11-22T13:05:00+08:00", "請處理合約")
	fixture.digest.Surfaced = surfacedFake{{ChatID: -100777, ThreadKey: "42", MessageID: 1}: {}}

	fixture.digest.RunNow(t.Context())

	pending, _ := fixture.repository.ListPending(t.Context())
	if len(pending) != 1 || pending[0].MessageID != 2 || len(fixture.classifier.asked) != 1 || fixture.classifier.asked[0] != "請處理合約" {
		t.Fatalf("pending %+v, asked %v", pending, fixture.classifier.asked)
	}
}

// Feature: 收件匣 digest
//
//	Scenario: 一個分類回合最多問 20 則訊息（inbox-digest: Digest classifies messages in batches）
//	  Given 25 則請求
//	  When 執行 digest
//	  Then 分類器被問兩回合，各 20 則與 5 則，順序同訊息；25 則都成為候選
//
// spectra-scenario: inbox-digest / Messages are asked twenty at a time
func Test_Digest_ClassifiesTwentyMessagesPerTurn(t *testing.T) {
	fixture := newDigest(t)
	for message := 1; message <= 25; message++ {
		text := fmt.Sprintf("請求 %02d", message)
		fixture.classifier.answers[text] = true
		fixture.capture(t, domain.In, -100777, nil, int64(message), fmt.Sprintf("2026-11-22T13:%02d:00+08:00", message), text)
	}

	result := fixture.digest.RunNow(t.Context())

	pending, _ := fixture.repository.ListPending(t.Context())
	batches := fixture.classifier.batches
	if result != "Ran period_id=20261122-1230-1420" || len(batches) != 2 || len(batches[0]) != 20 || len(batches[1]) != 5 ||
		batches[0][0] != "請求 01" || batches[1][4] != "請求 25" || len(pending) != 25 {
		t.Fatalf("result %q, batches %q, pending %d", result, batches, len(pending))
	}
}

// Feature: 收件匣 digest
//
//	Scenario: 分類在第二回合失敗時這輪失敗，下一輪只問還沒有答案的訊息（inbox-digest: Classified messages are not asked again after a failed run）
//	  Given 25 則請求，分類器第二回合失敗
//	  When 執行 digest 兩次，第二次分類器正常
//	  Then 第一次 AnalysisFailed 且沒有候選；第二次只問第二回合的 5 則，25 則都成為候選；第三次沒有訊息要問
//
// spectra-scenario: inbox-digest / A failed run asks only the rest next time
func Test_Digest_DoesNotAskAgainAfterAFailedRun(t *testing.T) {
	fixture := newDigest(t)
	for message := 1; message <= 25; message++ {
		text := fmt.Sprintf("請求 %02d", message)
		fixture.classifier.answers[text] = true
		fixture.capture(t, domain.In, -100777, nil, int64(message), fmt.Sprintf("2026-11-22T13:%02d:00+08:00", message), text)
	}
	fixture.classifier.failure, fixture.classifier.failBatch = errors.New("timeout"), 2

	failed := fixture.digest.RunNow(t.Context())
	failedPending, _ := fixture.repository.ListPending(t.Context())
	fixture.classifier.failure = nil
	ran := fixture.digest.RunNow(t.Context())
	pending, _ := fixture.repository.ListPending(t.Context())

	batches := fixture.classifier.batches
	if failed != "AnalysisFailed period_id=20261122-1230-1420" || len(failedPending) != 0 || !strings.HasPrefix(ran, "Ran ") ||
		len(batches) != 3 || len(batches[2]) != 5 || batches[2][0] != "請求 21" || len(pending) != 25 {
		t.Fatalf("failed %q (%d), ran %q, batches %q, pending %d", failed, len(failedPending), ran, batches, len(pending))
	}
}

// withoutWatermark is a digest state that remembers no earlier run, so that every run reads the same window.
type withoutWatermark struct{ domain.DigestStateRepository }

func (withoutWatermark) LastEnd(context.Context) (*time.Time, error) { return nil, nil }

// Feature: 收件匣 digest
//
//	Scenario: 摘要存好之後，已記下的分類答案就丟掉；同一則判為「不是待辦」的訊息下一輪會再問（inbox-digest: Classified messages are not asked again after a failed run）
//	  Given 一則判為「不是待辦」的訊息，兩輪都讀到同一個時間窗
//	  When 兩輪 digest 都成功
//	  Then 兩輪分類器都被問到這則訊息
//
// spectra-scenario: inbox-digest / A failed run asks only the rest next time
func Test_Digest_AsksAgainOnceTheDigestIsSaved(t *testing.T) {
	fixture := newDigest(t)
	fixture.digest.State = withoutWatermark{fixture.repository}
	fixture.capture(t, domain.In, -100777, nil, 1, "2026-11-22T13:00:00+08:00", "閒聊一句")

	first := fixture.digest.RunNow(t.Context())
	second := fixture.digest.RunNow(t.Context())

	if !strings.HasPrefix(first, "Ran ") || !strings.HasPrefix(second, "Ran ") || len(fixture.classifier.batches) != 2 {
		t.Fatalf("first %q, second %q, batches %q", first, second, fixture.classifier.batches)
	}
}
