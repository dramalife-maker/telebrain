package inbox_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"telebrain/services/inbox"
)

// Feature: 時段摘要檔
//
//	Scenario: 摘要檔寫在 summaries/<chat>/<thread 或 _>/<period>.md，內容樣板與 Rust 一致，讀得回來，缺檔時說明找不到（go-inbox-candidates: Digest and inbox API parity）
//	  Given 一份 topic 內有待確認請求的摘要與一份私訊、沒有待確認的摘要
//	  When 寫入並讀取
//	  Then 路徑與 Markdown 逐字符合樣板（無待確認顯示「（無）」、無 thread 為 null）；讀不存在的 period 回「找不到 summary：」開頭的錯誤
func Test_Summary_WriteAndRead(t *testing.T) {
	root := inbox.Root(t.TempDir())
	topic := inbox.SummaryInput{
		ChatID: -100777, ChatTitle: "工作群", ThreadID: str("42"), ThreadTitle: "議題", PeriodStart: "2026-11-22T12:30:00+08:00", PeriodEnd: "2026-11-22T20:00:00+08:00",
		Timezone: "Asia/Taipei", GeneratedAt: "2026-11-22T20:00:05+08:00", PeriodID: "20261122-1230-2000",
		Overview: "此時段共 2 則訊息，其中 1 則待確認：[工作群] 同事: 請安排", PendingLines: []string{"[工作群] 同事: 請安排"},
	}
	direct := inbox.SummaryInput{ChatID: 111, ChatTitle: "小美", ThreadTitle: "—", PeriodID: "20261122-1230-2000", Overview: "此時段共 1 則訊息，無待確認請求。"}

	topicErr, directErr := inbox.WriteSummary(root, topic), inbox.WriteSummary(root, direct)
	gotTopic, readTopicErr := inbox.ReadSummary(root, -100777, str("42"), "20261122-1230-2000")
	gotDirect, _ := inbox.ReadSummary(root, 111, nil, "20261122-1230-2000")
	_, missingErr := inbox.ReadSummary(root, 111, nil, "20991231-0000-0001")

	wantTopic := "# Inbox summary\n\n- chat_id: -100777\n- chat_title: 工作群\n- thread_id: 42\n- thread_title: 議題\n- period_start: 2026-11-22T12:30:00+08:00\n- period_end: 2026-11-22T20:00:00+08:00\n- timezone: Asia/Taipei\n- generated_at: 2026-11-22T20:00:05+08:00\n\n" +
		"## 時段摘要\n\n此時段共 2 則訊息，其中 1 則待確認：[工作群] 同事: 請安排\n\n## 待確認請求\n\n- [工作群] 同事: 請安排\n\n## 其他動態\n\n（無）\n"
	if topicErr != nil || directErr != nil || readTopicErr != nil || gotTopic != wantTopic {
		t.Fatalf("topic summary: %v %v %v\n%s", topicErr, directErr, readTopicErr, gotTopic)
	}
	if !strings.Contains(gotDirect, "- thread_id: null\n") || !strings.Contains(gotDirect, "## 待確認請求\n\n（無）\n") {
		t.Fatalf("direct summary:\n%s", gotDirect)
	}
	if _, err := os.Stat(filepath.Join(string(root), "summaries", "-100777", "42", "20261122-1230-2000.md")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(string(root), "summaries", "111", "_", "20261122-1230-2000.md")); err != nil {
		t.Fatal(err)
	}
	if missingErr == nil || !strings.HasPrefix(missingErr.Error(), "找不到 summary：") {
		t.Fatalf("missing: %v", missingErr)
	}
}

// Feature: 時段摘要檔
//
//	Scenario: 保留期清理刪除修改時間早於截止的 .md 檔，其餘不動，沒有 summaries 目錄時回 0（go-inbox-candidates: Digest and inbox API parity）
//	  Given 一份 100 天前與一份剛寫的摘要，另有不是 .md 的檔案
//	  When 以 60 天前為截止清理
//	  Then 只刪除舊的 .md，回報 1；沒有 summaries 目錄時回 0
func Test_PruneSummaries(t *testing.T) {
	root := inbox.Root(t.TempDir())
	now := time.Date(2026, 11, 22, 12, 0, 0, 0, time.UTC)
	for _, period := range []string{"old", "new"} {
		if err := inbox.WriteSummary(root, inbox.SummaryInput{ChatID: 111, PeriodID: period}); err != nil {
			t.Fatal(err)
		}
	}
	other := filepath.Join(string(root), "summaries", "111", "_", "keep.txt")
	if err := os.WriteFile(other, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	oldPath := inbox.SummaryPath(root, 111, nil, "old")
	hundredDaysAgo := now.AddDate(0, 0, -100)
	if err := os.Chtimes(oldPath, hundredDaysAgo, hundredDaysAgo); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(other, hundredDaysAgo, hundredDaysAgo); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(inbox.SummaryPath(root, 111, nil, "new"), now, now); err != nil {
		t.Fatal(err)
	}

	removed, err := inbox.PruneSummaries(root, now.AddDate(0, 0, -60))
	none, noneErr := inbox.PruneSummaries(inbox.Root(t.TempDir()), now)

	_, oldErr := os.Stat(oldPath)
	_, newErr := os.Stat(inbox.SummaryPath(root, 111, nil, "new"))
	_, otherErr := os.Stat(other)
	if err != nil || removed != 1 || oldErr == nil || newErr != nil || otherErr != nil || noneErr != nil || none != 0 {
		t.Fatalf("removed %d (%v), old %v, new %v, other %v, empty root %d (%v)", removed, err, oldErr, newErr, otherErr, none, noneErr)
	}
}
