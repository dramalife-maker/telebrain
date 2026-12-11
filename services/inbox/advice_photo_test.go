package inbox_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"telebrain/domain/agent"
	domain "telebrain/domain/inbox"
	"telebrain/domain/userclient"
	"telebrain/services/inbox"
)

// media stores an inbound message without text that carries media of the kind, dated minutesAgo before the fixture clock.
func (fixture *adviceFixture) media(t *testing.T, id int64, minutesAgo int, kind string) {
	t.Helper()
	date := fixture.now.Add(-time.Duration(minutesAgo) * time.Minute).Format(time.RFC3339)
	record := domain.Record{MessageID: id, ChatID: adviceChatID, Direction: domain.In, From: str("alice"), Date: date, ChatTitle: str("工作群"), Media: &domain.Media{Kind: kind}}
	if _, err := fixture.store.Append(record); err != nil {
		t.Fatal(err)
	}
}

// Feature: 主動建議的圖片訊息
//
//	Scenario: 沒有文字的收進照片也會進分析，快照以圖片標記顯示（inbox-proactive-advice: Bounded analysis of captured text）
//	  Given 白名單群組一則沒有文字的照片
//	  When tick
//	  Then 分析跑一次，快照那一行是該訊息的「[圖片]」
//
// spectra-scenario: inbox-proactive-advice / Photo without text is eligible
func Test_AdviceRunner_PhotoWithoutTextIsEligible(t *testing.T) {
	fixture := newAdviceFixture(t)
	var snapshots []string
	fixture.script.analyze = func(_ context.Context, snapshot string, _ []domain.OpenSuggestion) (string, error) {
		snapshots = append(snapshots, snapshot)
		return suggestJSON, nil
	}
	fixture.media(t, 510, 30, "photo")

	fixture.tick(t)

	want := "from alice (ID: 510, inbound): [圖片]"
	if len(snapshots) != 1 || !strings.HasSuffix(snapshots[0], want) {
		t.Fatalf("snapshots = %q", snapshots)
	}
}

// Feature: 主動建議的圖片訊息
//
//	Scenario: 沒有文字的貼圖、檔案、影片仍不分析（inbox-proactive-advice: Bounded analysis of captured text）
//	  Given 白名單群組只有沒有文字的貼圖與檔案
//	  When tick
//	  Then 分析沒有跑
//
// spectra-scenario: inbox-proactive-advice / Empty and old input is excluded
func Test_AdviceRunner_OtherMediaWithoutTextIsNotEligible(t *testing.T) {
	fixture := newAdviceFixture(t)
	fixture.media(t, 511, 30, "sticker")
	fixture.media(t, 512, 29, "document")

	fixture.tick(t)

	if analyzed, _, _ := fixture.script.counts(); analyzed != 0 {
		t.Fatalf("analyzed %d", analyzed)
	}
}

// photoAccount is the user account of the photo tests: it writes size bytes for every photo and records what it was asked.
type photoAccount struct {
	asked []int64
	size  int
	// offline makes every download fail the way an account without a connection does.
	offline bool
	// broken makes every download fail for good.
	broken bool
	// timed are the messages whose photo has a self-destruct timer.
	timed []int64
}

func (account *photoAccount) DownloadPhoto(_ context.Context, chatID, messageID, limit int64, path string) error {
	account.asked = append(account.asked, messageID)
	if account.offline {
		return userclient.ErrNotConnected
	}
	if slices.Contains(account.timed, messageID) {
		return fmt.Errorf("message %d: %w", messageID, userclient.ErrSelfDestructingPhoto)
	}
	if account.broken || chatID != adviceChatID || limit != 10<<20 {
		return errors.New("the message has no photo")
	}
	return os.WriteFile(path, make([]byte, max(account.size, 4)), 0o600)
}

// withPhotos gives the runner of the fixture a photo folder and a user account.
func (fixture *adviceFixture) withPhotos(t *testing.T) (*photoAccount, string) {
	t.Helper()
	account, root := &photoAccount{}, filepath.Join(t.TempDir(), "inbox-media")
	fixture.runner.Photos, fixture.runner.Account = inbox.NewPhotoStore(root), account
	return account, root
}

// files are the names in the directory, sorted; none when it does not exist.
func files(t *testing.T, directory string) []string {
	t.Helper()
	entries, err := os.ReadDir(directory)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	names := []string{}
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names
}

func loadedIDs(photos []domain.PromptPhoto) (loaded, missing []int64) {
	for _, photo := range photos {
		if photo.Path == "" {
			missing = append(missing, photo.MessageID)
			continue
		}
		loaded = append(loaded, photo.MessageID)
	}
	return loaded, missing
}

// Feature: 建議批次的照片
//
//	Scenario: 只存最新的 5 張，其餘列為未載入；分析時檔案已經在（inbox-advice-images: Photos of an advice batch are downloaded within bounds）
//	  Given 批次有 7 張照片（訊息 601–607，607 最新）
//	  When tick
//	  Then 建議資料夾有 603–607 五個 jpg；分析收到 7 張，其中 601、602 沒有路徑；下載依最新優先
//
// spectra-scenario: inbox-advice-images / Newest five are kept
func Test_AdviceRunner_Photos_KeepsTheNewestFive(t *testing.T) {
	fixture := newAdviceFixture(t)
	account, root := fixture.withPhotos(t)
	var present []string
	fixture.script.analyze = func(context.Context, string, []domain.OpenSuggestion) (string, error) {
		present = files(t, filepath.Join(root, "1"))
		return suggestJSON, nil
	}
	for id := int64(601); id <= 607; id++ {
		fixture.media(t, id, int(700-id), "photo")
	}

	fixture.tick(t)

	if want := []string{"603.jpg", "604.jpg", "605.jpg", "606.jpg", "607.jpg"}; !slices.Equal(present, want) {
		t.Fatalf("files during the analysis = %v", present)
	}
	loaded, missing := loadedIDs(fixture.script.photos[0])
	if !slices.Equal(loaded, []int64{603, 604, 605, 606, 607}) || !slices.Equal(missing, []int64{601, 602}) {
		t.Fatalf("loaded %v, missing %v", loaded, missing)
	}
	if !slices.Equal(account.asked, []int64{607, 606, 605, 604, 603}) {
		t.Fatalf("asked = %v", account.asked)
	}
	first := fixture.script.photos[0][2]
	if first.From != "alice" || first.Date == "" || first.Path != filepath.Join(root, "1", "603.jpg") {
		t.Fatalf("photo = %+v", first)
	}
}

// Feature: 建議批次的照片
//
//	Scenario: 照片永久下載不到時照常分析，照片列為未載入（inbox-advice-images: Photos of an advice batch are downloaded within bounds）
//	  Given 帳號回報該訊息沒有照片；另一個情形是下載回來超過 10 MB
//	  When tick
//	  Then 分析照跑並送出建議；照片沒有路徑；資料夾沒有檔案
func Test_AdviceRunner_Photos_FailedDownloadStillAnalyses_Table(t *testing.T) {
	for name, account := range map[string]photoAccount{"no photo": {broken: true}, "over 10 MB": {size: 10<<20 + 1}} {
		t.Run(name, func(t *testing.T) {
			fixture := newAdviceFixture(t)
			given, root := fixture.withPhotos(t)
			*given = account
			fixture.media(t, 505, 30, "photo")

			delivered := fixture.tick(t)

			if delivered != 1 || len(fixture.script.photos) != 1 {
				t.Fatalf("delivered %d, turns %d", delivered, len(fixture.script.photos))
			}
			loaded, missing := loadedIDs(fixture.script.photos[0])
			if len(loaded) != 0 || !slices.Equal(missing, []int64{505}) || len(files(t, filepath.Join(root, "1"))) != 0 {
				t.Fatalf("loaded %v, missing %v, files %v", loaded, missing, files(t, filepath.Join(root, "1")))
			}
		})
	}
}

// Feature: 建議批次的照片
//
//	Scenario: 貼圖與檔案不下載；重試分析不重抓已存的照片（inbox-advice-images: Photos of an advice batch are downloaded within bounds）
//	  Given 一張照片、一個貼圖、一個檔案（後兩者帶文字所以在批次裡）；第一次分析失敗
//	  When 10 分鐘後重試
//	  Then 帳號只被要求過那張照片一次
func Test_AdviceRunner_Photos_OnlyPhotosAndOnlyOnce(t *testing.T) {
	fixture := newAdviceFixture(t)
	account, _ := fixture.withPhotos(t)
	fixture.media(t, 505, 30, "photo")
	for id, kind := range map[int64]string{506: "sticker", 507: "document"} {
		record := domain.Record{MessageID: id, ChatID: adviceChatID, Direction: domain.In, Date: fixture.now.Add(-20 * time.Minute).Format(time.RFC3339), Text: str("看一下"), Media: &domain.Media{Kind: kind}}
		if _, err := fixture.store.Append(record); err != nil {
			t.Fatal(err)
		}
	}
	answers := []string{"not-json", suggestJSON}
	fixture.script.analyze = func(context.Context, string, []domain.OpenSuggestion) (string, error) {
		answer := answers[0]
		answers = answers[1:]
		return answer, nil
	}

	fixture.tick(t)
	fixture.now = fixture.now.Add(10 * time.Minute)
	fixture.tick(t)

	if !slices.Equal(account.asked, []int64{505}) || len(fixture.script.photos) != 2 {
		t.Fatalf("asked %v, turns %d", account.asked, len(fixture.script.photos))
	}
	if loaded, _ := loadedIDs(fixture.script.photos[1]); !slices.Equal(loaded, []int64{505}) {
		t.Fatalf("retry photos = %+v", fixture.script.photos[1])
	}
}

// Feature: 建議批次的照片
//
//	Scenario: 群組重新評估看得到新照片，指派後存進該建議，累計不超過 5 張（inbox-advice-images: Photos of an advice batch are downloaded within bounds）
//	  Given 已送出的建議有 4 張照片；之後同話題又來 3 張
//	  When tick，群組重新評估把三張都指派給該建議
//	  Then 重新評估時列出 4 張舊圖與 3 張新圖且檔案都在；之後建議資料夾是原 4 張加最新的 607；沒有暫存資料夾殘留
func Test_AdviceRunner_Photos_ReevaluationCountsTowardFive(t *testing.T) {
	fixture := newAdviceFixture(t)
	_, root := fixture.withPhotos(t)
	for id := int64(501); id <= 504; id++ {
		fixture.media(t, id, int(535-id), "photo")
	}
	fixture.tick(t)
	advice := fixture.active(t)[0]
	var missingFiles []string
	var seen []int64
	fixture.script.group = func(context.Context, string, bool) (string, error) {
		for _, photo := range fixture.script.photos[len(fixture.script.photos)-1] {
			seen = append(seen, photo.MessageID)
			if _, err := os.Stat(photo.Path); err != nil {
				missingFiles = append(missingFiles, photo.Path)
			}
		}
		assignments := make([]string, 0, 3)
		for id := 605; id <= 607; id++ {
			assignments = append(assignments, fmt.Sprintf(`{"message_id":%d,"advice_id":%d}`, id, advice.ID))
		}
		return fmt.Sprintf(`{"assignments":[%s],"suggestions":[]}`, strings.Join(assignments, ",")), nil
	}
	fixture.now = fixture.now.Add(5 * time.Minute)
	for id := int64(605); id <= 607; id++ {
		fixture.media(t, id, int(608-id), "photo")
	}

	fixture.tick(t)

	if !slices.Equal(seen, []int64{501, 502, 503, 504, 605, 606, 607}) || len(missingFiles) != 0 {
		t.Fatalf("seen %v, missing files %v", seen, missingFiles)
	}
	if want := []string{"501.jpg", "502.jpg", "503.jpg", "504.jpg", "607.jpg"}; !slices.Equal(files(t, filepath.Join(root, "1")), want) {
		t.Fatalf("advice folder = %v", files(t, filepath.Join(root, "1")))
	}
	if !slices.Equal(files(t, root), []string{"1"}) {
		t.Fatalf("root = %v", files(t, root))
	}
}

// Feature: 帶照片的分析回合
//
//	Scenario: 分析回合的提示列出照片絕對路徑，閘門只放行那些照片（inbox-advice-images: Analysis turns may read only the photos of their advice）
//	  Given 一張已存與一張未載入的照片
//	  When 以實際的分析器做初次分析
//	  Then prompt 含已存照片的路徑與「1 photo(s) were not loaded.」；session 的閘門放行讀該路徑、拒絕讀別的檔
//
// spectra-scenario: inbox-advice-images / Reading the advice photo is allowed
func Test_AgentAdviceAnalyzer_PhotosAreListedAndReadable(t *testing.T) {
	photo := filepath.Join(t.TempDir(), "30", "505.jpg")
	if err := os.MkdirAll(filepath.Dir(photo), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(photo, []byte("jpeg"), 0o600); err != nil {
		t.Fatal(err)
	}
	backend := &scriptedBackend{answers: []string{suggestJSON}}
	analyzer := &inbox.AgentAdviceAnalyzer{Resolver: &resolverFake{backend: backend}, AgentName: func(context.Context) (string, error) { return "claude-main", nil }}

	_, err := analyzer.Analyze(t.Context(), "snapshot", nil, nil, []domain.PromptPhoto{{MessageID: 505, Path: photo}, {MessageID: 506}})

	if err != nil || len(backend.prompts) != 1 || !strings.Contains(backend.prompts[0], photo) || !strings.Contains(backend.prompts[0], "1 photo(s) were not loaded.") {
		t.Fatalf("err %v, prompts %q", err, backend.prompts)
	}
	gate := backend.opens[0].Gate
	if !gate.Allow(t.Context(), agent.PermissionAsk{Kind: "read", Paths: []string{photo}}) || gate.Allow(t.Context(), agent.PermissionAsk{Kind: "read", Paths: []string{photo + ".bak"}}) {
		t.Fatal("the gate does not allow exactly the photo")
	}
}

// Feature: 建議討論的圖片
//
//	Scenario: 回覆建議通知時，帶出該建議存好的圖片（inbox-advice-images: Discussion can see the advice photos）
//	  Given 已送出且帶一張圖片的建議
//	  When 使用者回覆它的通知
//	  Then 解析出的建議帶該圖片的絕對路徑
//
// spectra-scenario: inbox-advice-images / Photo listed in discussion
func Test_Discussion_Resolve_CarriesThePhotos(t *testing.T) {
	fixture := newAdviceFixture(t)
	_, root := fixture.withPhotos(t)
	fixture.media(t, 505, 30, "photo")
	fixture.tick(t)
	notice := fixture.chat.notices()[0]
	discussion := &inbox.Discussion{Repo: fixture.repository, Photos: fixture.runner.Photos, Now: func() time.Time { return fixture.now }}

	batch, found := discussion.Resolve(t.Context(), replyTo(fmt.Sprint(notice.id), nil, "5000", "這張圖是什麼"))

	if !found || !slices.Equal(batch.PhotoPaths, []string{filepath.Join(root, "1", "505.jpg")}) {
		t.Fatalf("found %v, photos %v", found, batch.PhotoPaths)
	}
}

// Feature: 建議一鍵代發
//
//	Scenario: 回覆建議通知時，帶出擁有者最近代發成功的內容，失敗的不帶、只帶最近 5 則
//	  Given 已送出的建議有 6 則成功代發與 1 則失敗的送出
//	  When 使用者回覆它的通知
//	  Then 解析出的建議帶最近 5 則成功的文字（舊到新），不含最早一則與失敗的那則
//
// spectra-scenario: advice-send / Discussion lists a manual send
func Test_Discussion_Resolve_CarriesWhatTheOwnerSent(t *testing.T) {
	fixture := newAdviceFixture(t)
	fixture.capture(t, domain.In, 1, 30, "請報價")
	fixture.tick(t)
	id := fixture.active(t)[0].ID
	for index := range 6 {
		sent, _, err := fixture.outbound.Begin(t.Context(), domain.NewOutbound{AdviceID: id, Origin: domain.OutboundManual, Kind: domain.OutboundQuestion, Text: fmt.Sprint("問題", index), ChatID: adviceChatID}, fixture.now)
		if err != nil || fixture.outbound.MarkSent(t.Context(), sent, int64(7000+index)) != nil {
			t.Fatal(err)
		}
	}
	failed, _, _ := fixture.outbound.Begin(t.Context(), domain.NewOutbound{AdviceID: id, Origin: domain.OutboundManual, Kind: domain.OutboundDraft, Text: "沒送出", ChatID: adviceChatID}, fixture.now)
	_ = fixture.outbound.MarkFailed(t.Context(), failed, "send_failed")
	notice := fixture.chat.notices()[0]
	discussion := &inbox.Discussion{Repo: fixture.repository, Outbound: fixture.outbound, Now: func() time.Time { return fixture.now }}

	batch, found := discussion.Resolve(t.Context(), replyTo(fmt.Sprint(notice.id), nil, "5000", "他回了嗎"))

	if !found || !slices.Equal(batch.SentByOwner, []string{"問題1", "問題2", "問題3", "問題4", "問題5"}) {
		t.Fatalf("found %v, sent %v", found, batch.SentByOwner)
	}
}

// Feature: 清理建議的照片
//
//	Scenario: 被清掉的建議同一輪刪掉照片資料夾，還在的保留（inbox-advice-images: Advice photos are removed with their advice）
//	  Given 帶照片的建議（31 天沒動過）、另一個仍在的建議資料夾、殘留的暫存資料夾與一個不是建議編號的資料夾
//	  When tick
//	  Then 舊建議的資料夾與暫存資料夾刪掉；仍在的與非編號資料夾保留
//
// spectra-scenario: inbox-advice-images / Pruned advice loses its photos
func Test_AdviceRunner_Photos_RemovedWithTheirAdvice(t *testing.T) {
	fixture := newAdviceFixture(t)
	_, root := fixture.withPhotos(t)
	fixture.media(t, 505, 30, "photo")
	fixture.tick(t)
	fixture.now = fixture.now.Add(31 * 24 * time.Hour)
	fixture.media(t, 606, 30, "photo")
	for _, name := range []string{".staging-left", "keep-me"} {
		if err := os.MkdirAll(filepath.Join(root, name), 0o750); err != nil {
			t.Fatal(err)
		}
	}
	before := files(t, root)

	fixture.tick(t)

	if !slices.Contains(before, "1") {
		t.Fatalf("before = %v", before)
	}
	if got, want := files(t, root), []string{"2", "keep-me"}; !slices.Equal(got, want) {
		t.Fatalf("folders = %v, want %v", got, want)
	}
}

// Feature: 限時照片不下載
//
//	Scenario: 限時照片不建檔、不延後分析，提示列為限時照片；同批的一般照片照常下載（inbox-advice-images: Self-destructing photos are not downloaded）
//	  Given 一批有一張一般照片與一張限時照片
//	  When tick 一次
//	  Then 當次就分析並送出；資料夾只有一般照片；限時那張沒有路徑、標為限時
//
// spectra-scenario: inbox-advice-images / Timed photo is skipped
func Test_AdviceRunner_Photos_ASelfDestructingPhotoIsNotKeptOrWaitedFor(t *testing.T) {
	fixture := newAdviceFixture(t)
	account, root := fixture.withPhotos(t)
	account.timed = []int64{506}
	fixture.media(t, 505, 30, "photo")
	fixture.media(t, 506, 29, "photo")

	delivered := fixture.tick(t)

	if delivered != 1 || len(fixture.script.photos) != 1 || !slices.Equal(files(t, filepath.Join(root, "1")), []string{"505.jpg"}) {
		t.Fatalf("delivered %d, turns %d, files %v", delivered, len(fixture.script.photos), files(t, filepath.Join(root, "1")))
	}
	photos := fixture.script.photos[0]
	if len(photos) != 2 || photos[0].Path == "" || photos[0].SelfDestructing || photos[1].Path != "" || !photos[1].SelfDestructing {
		t.Fatalf("photos %+v", photos)
	}
}

// Feature: 限時照片不下載
//
//	Scenario: 群組重新評估時新到的限時照片同樣不下載、不等待（inbox-advice-images: Self-destructing photos are not downloaded）
//	  Given 一則已送出的建議，之後同話題來了一張限時照片
//	  When tick
//	  Then 當次就重新評估；那張沒有路徑、標為限時
//
// spectra-scenario: inbox-advice-images / Timed photo is skipped
func Test_AdviceRunner_Photos_AReevaluationSkipsASelfDestructingPhoto(t *testing.T) {
	fixture := newAdviceFixture(t)
	account, _ := fixture.withPhotos(t)
	turns := fixture.groupWithANewPhoto(t, account)
	account.timed = []int64{605}

	fixture.tick(t)

	if len(*turns) != 1 {
		t.Fatalf("turns %d", len(*turns))
	}
	photos := (*turns)[0]
	if len(photos) != 2 || photos[0].MessageID != 501 || photos[0].Path == "" || photos[1].MessageID != 605 || photos[1].Path != "" || !photos[1].SelfDestructing {
		t.Fatalf("photos %+v", photos)
	}
}
