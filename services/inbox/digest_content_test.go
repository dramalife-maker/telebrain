package inbox_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	domain "telebrain/domain/inbox"
	"telebrain/services/inbox"
)

// summarizerFake answers every content summary turn with answer and keeps the prompts.
type summarizerFake struct {
	mutex   sync.Mutex
	prompts []string
	answer  string
	failure error
}

func (fake *summarizerFake) SummarizeTopic(_ context.Context, prompt string) (string, error) {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	fake.prompts = append(fake.prompts, prompt)
	return fake.answer, fake.failure
}

func (fake *summarizerFake) turns() int {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	return len(fake.prompts)
}

// captureGroup stores a group message of someone else, addressed as to says.
func (fixture *digestFixture) captureGroup(t *testing.T, chat int64, thread *string, id int64, date, text string, to *domain.ToOwner) {
	t.Helper()
	record := domain.Record{MessageID: id, ChatID: chat, ThreadID: thread, Direction: domain.In, From: str("同事"), Date: date, ChatTitle: str("工作群"),
		Text: str(text), Group: true, ToOwner: to}
	if _, err := fixture.store.Append(record); err != nil {
		t.Fatal(err)
	}
}

func readSummary(t *testing.T, root inbox.Root, chat int64, thread *string) string {
	t.Helper()
	body, err := os.ReadFile(inbox.SummaryPath(root, chat, thread, "20261122-1230-1420"))
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

// Feature: 收件匣 digest
//
//	Scenario: 群組裡別人之間的請求不是候選，分類器也不被問到；點名擁有者的照舊
//	  Given 白名單群組一則沒點名擁有者的請求，和一則 @ 擁有者的請求
//	  When 執行 digest
//	  Then 只有 @ 擁有者的那則被問、成為候選
//
// spectra-scenario: inbox-digest / Request between others in a group is not a candidate
func Test_Digest_SkipsUnaddressedGroupMessages(t *testing.T) {
	fixture := newDigest(t)
	fixture.captureGroup(t, -100777, nil, 1, "2026-11-22T13:00:00+08:00", "請安排下週簡報", nil)
	fixture.captureGroup(t, -100777, nil, 2, "2026-11-22T13:10:00+08:00", "請處理合約", &domain.ToOwner{Kind: domain.AddressedByMention})

	ran := fixture.digest.RunNow(t.Context())

	pending, _ := fixture.repository.ListPending(t.Context())
	if !strings.HasPrefix(ran, "Ran ") || !slices.Equal(fixture.classifier.asked, []string{"請處理合約"}) || len(pending) != 1 || pending[0].MessageID != 2 {
		t.Fatalf("ran %q, asked %q, pending %+v", ran, fixture.classifier.asked, pending)
	}
}

// Feature: 收件匣 digest
//
//	Scenario: 有群組訊息的話題，摘要檔的「其他動態」寫 AI 整理的內容；只有私訊的話題不問
//	  Given 群組話題 42 有兩則訊息、一則私訊，內容摘要回答兩行（其中一行帶角括號與換行、一行空白）
//	  When 執行 digest
//	  Then 只問一次，prompt 有群組的兩則訊息；群組話題的摘要檔列出整理過的兩行，私訊的摘要檔「其他動態」是（無）
//
// spectra-scenario: inbox-digest / Group topic summary is written
func Test_Digest_WritesTheContentSummaryOfGroupTopics(t *testing.T) {
	fixture := newDigest(t)
	summarizer := &summarizerFake{answer: `["決定週五上線", "Amy <負責>\n設計稿", "  "]`}
	fixture.digest.Summarizer = summarizer
	fixture.captureGroup(t, -100777, str("42"), 1, "2026-11-22T13:00:00+08:00", "那就週五上線", nil)
	fixture.captureGroup(t, -100777, str("42"), 2, "2026-11-22T13:05:00+08:00", "設計稿 Amy 來", nil)
	fixture.capture(t, domain.In, 111, nil, 1, "2026-11-22T13:10:00+08:00", "私訊一句")

	ran := fixture.digest.RunNow(t.Context())

	group, direct := readSummary(t, fixture.root, -100777, str("42")), readSummary(t, fixture.root, 111, nil)
	if !strings.HasPrefix(ran, "Ran ") || summarizer.turns() != 1 || !strings.Contains(summarizer.prompts[0], "那就週五上線") || !strings.Contains(summarizer.prompts[0], "設計稿 Amy 來") {
		t.Fatalf("ran %q, prompts %q", ran, summarizer.prompts)
	}
	if !strings.Contains(group, "## 其他動態\n\n- 決定週五上線\n- Amy 負責 設計稿\n") || !strings.Contains(direct, "## 其他動態\n\n（無）") {
		t.Fatalf("group summary:\n%s\ndirect summary:\n%s", group, direct)
	}
}

// Feature: 收件匣 digest
//
//	Scenario: 內容摘要失敗或讀不懂時，摘要檔照寫、其他動態是（無），digest 照樣記錄
//	  Given 一則群組訊息，內容摘要失敗；另一輪回答讀不懂
//	  When 執行 digest
//	  Then 都是 Ran；摘要檔的其他動態是（無）
//
// spectra-scenario: inbox-digest / Summarizer failure keeps the digest
func Test_Digest_ContentSummaryFailureKeepsTheDigest(t *testing.T) {
	for name, summarizer := range map[string]*summarizerFake{
		"failure":    {failure: errors.New("timeout")},
		"unreadable": {answer: "今天大家在聊天"},
	} {
		t.Run(name, func(t *testing.T) {
			fixture := newDigest(t)
			fixture.digest.Summarizer = summarizer
			fixture.captureGroup(t, -100777, nil, 1, "2026-11-22T13:00:00+08:00", "那就週五上線", nil)

			ran := fixture.digest.RunNow(t.Context())

			if body := readSummary(t, fixture.root, -100777, nil); !strings.HasPrefix(ran, "Ran ") || !strings.Contains(body, "## 其他動態\n\n（無）") {
				t.Fatalf("ran %q\n%s", ran, body)
			}
		})
	}
}

// failingSave fails the first SaveDigest and passes the later ones to the repository.
type failingSave struct {
	domain.CandidateRepository
	failed bool
}

func (save *failingSave) SaveDigest(ctx context.Context, run domain.DigestRun) error {
	if !save.failed {
		save.failed = true
		return errors.New("database is locked")
	}
	return save.CandidateRepository.SaveDigest(ctx, run)
}

// Feature: 收件匣 digest
//
//	Scenario: 同一個時間窗的 digest 在寫完摘要後失敗、重跑時，已寫好的內容摘要不再問；記錄之後才重新問
//	  Given 一則群組訊息，第一輪存候選失敗，時間窗不推進
//	  When 跑三輪：失敗、成功、再成功
//	  Then 內容摘要只在第一輪與第三輪被問，第二輪的摘要檔仍有內容
func Test_Digest_ContentSummaryIsNotAskedAgainAfterAFailedRun(t *testing.T) {
	fixture := newDigest(t)
	fixture.digest.State = withoutWatermark{fixture.repository}
	fixture.digest.Candidates = &failingSave{CandidateRepository: fixture.repository}
	summarizer := &summarizerFake{answer: `["決定週五上線"]`}
	fixture.digest.Summarizer = summarizer
	fixture.captureGroup(t, -100777, nil, 1, "2026-11-22T13:00:00+08:00", "那就週五上線", nil)

	failed := fixture.digest.RunNow(t.Context())
	afterFailure := summarizer.turns()
	_ = fixture.digest.RunNow(t.Context())
	afterRecorded, body := summarizer.turns(), readSummary(t, fixture.root, -100777, nil)
	_ = fixture.digest.RunNow(t.Context())

	if strings.HasPrefix(failed, "Ran ") || afterFailure != 1 || afterRecorded != 1 || summarizer.turns() != 2 || !strings.Contains(body, "- 決定週五上線") {
		t.Fatalf("failed %q, turns %d then %d then %d\n%s", failed, afterFailure, afterRecorded, summarizer.turns(), body)
	}
}

// Feature: 收件匣 digest
//
//	Scenario: 結果寫進資料庫之後才把群組內容送給擁有者；寫入失敗那輪不送，之後成功的那輪送一次；送不出去不影響整理
//	  Given 一個群組話題與一則私訊，第一輪存候選失敗；最後一輪送摘要會失敗
//	  When 跑三輪
//	  Then 第一輪沒有送；第二輪送一則，只有群組的內容；第三輪仍是 Ran
//
// spectra-scenario: telegram-home-topics / Digest that fails to record sends nothing
// spectra-scenario: telegram-home-topics / Two groups in one message
func Test_Digest_TellsTheGroupSummariesOnceRecorded(t *testing.T) {
	fixture := newDigest(t)
	fixture.digest.State = withoutWatermark{fixture.repository}
	fixture.digest.Candidates = &failingSave{CandidateRepository: fixture.repository}
	fixture.digest.Summarizer = &summarizerFake{answer: `["logo 定稿"]`}
	var told []string
	var failure error
	fixture.digest.Tell = func(_ context.Context, text string) error {
		told = append(told, text)
		return failure
	}
	fixture.captureGroup(t, -100777, nil, 1, "2026-11-22T13:00:00+08:00", "logo 就這版", nil)
	fixture.capture(t, domain.In, 111, nil, 1, "2026-11-22T13:10:00+08:00", "私訊一句")

	_ = fixture.digest.RunNow(t.Context())
	afterFailure := len(told)
	_ = fixture.digest.RunNow(t.Context())
	afterRecorded := slices.Clone(told)
	failure = errors.New("telegram is down")
	ran := fixture.digest.RunNow(t.Context())

	if afterFailure != 0 || len(afterRecorded) != 1 || !strings.HasPrefix(ran, "Ran ") {
		t.Fatalf("told %d after the failed run, then %q; the last run %q", afterFailure, afterRecorded, ran)
	}
	if text := afterRecorded[0]; !strings.HasPrefix(text, "群組摘要 11-22 ") || strings.Count(text, "【") != 1 || !strings.HasSuffix(text, "】\n・logo 定稿") {
		t.Fatalf("told %q", text)
	}
}

// Feature: 收件匣 digest
//
//	Scenario: 列出已存的摘要：新的時段在前，可只看一個聊天，有上限，標題從檔案讀出
//	  Given 兩個聊天、兩個時段的摘要檔，和一個不在 chat/thread/period 結構裡的檔案
//	  When 列出全部、只列 -100、只列一筆
//	  Then 全部三筆，第一筆是較新的時段；-100 兩筆；只列一筆時是最新的，總數仍是三；標題來自檔案
//
// spectra-scenario: inbox-digest / Latest summaries of a group
func Test_Summaries_ListsTheNewestFirst(t *testing.T) {
	root := inbox.Root(t.TempDir())
	for _, input := range []inbox.SummaryInput{
		{ChatID: -100, ChatTitle: "工作群", ThreadID: str("42"), ThreadTitle: "上線", PeriodID: "20261221-0800-1230"},
		{ChatID: -100, ChatTitle: "工作群", ThreadID: str("42"), ThreadTitle: "上線", PeriodID: "20261221-1230-2000"},
		{ChatID: 111, ChatTitle: "小美", ThreadTitle: "—", PeriodID: "20261221-0800-1230"},
	} {
		if err := inbox.WriteSummary(root, input); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(string(root), "summaries", "stray.md"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	summaries := inbox.NewSummaries(root)
	chat := int64(-100)

	all, _, allErr := summaries.List(domain.SummaryFilter{}, 10)
	group, _, groupErr := summaries.List(domain.SummaryFilter{ChatID: &chat}, 10)
	newest, newestTotal, newestErr := summaries.List(domain.SummaryFilter{}, 1)

	if allErr != nil || groupErr != nil || newestErr != nil || len(all) != 3 || len(group) != 2 || len(newest) != 1 || newestTotal != 3 {
		t.Fatalf("all %+v %v, group %+v %v, newest %+v %v", all, allErr, group, groupErr, newest, newestErr)
	}
	first := all[0]
	if first.PeriodID != "20261221-1230-2000" || first.ChatID != -100 || first.ThreadID == nil || *first.ThreadID != "42" || first.ChatTitle != "工作群" || first.ThreadTitle != "上線" ||
		all[1].ChatID != -100 || all[2].ChatID != 111 || all[2].ThreadID != nil || newest[0].PeriodID != first.PeriodID {
		t.Fatalf("all %+v", all)
	}
}
