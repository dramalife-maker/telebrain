package inbox_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	domain "telebrain/domain/inbox"
	"telebrain/services/inbox"
)

func seed(t *testing.T, store *inbox.Store, chatID int64, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(store.Path(chatID)), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(store.Path(chatID), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

const (
	completeLine = `{"message_id":1,"chat_id":111,"thread_id":null,"direction":"in","date":"2026-11-22T03:00:00+08:00","text":"舊的"}`
	cutOffLine   = `{"message_id":2,"chat_id":111,"thread_id":nu`
)

// Feature: JSONL 寫入安全
//
//	Scenario: 檔案停在半行（crash 中斷）時，下一則訊息寫在自己的一行，壞行讀取時被跳過（go-inbox-capture: JSONL writes do not lose records）
//	  Given 一個最後一行被截斷、沒有換行的聊天檔
//	  When 附加一則新訊息並讀取
//	  Then 新紀錄獨佔一行；Read 回傳先前完整的一行與新紀錄，不含壞行；檔案最後一個字元是換行
func Test_Append_AfterAPartialLastLine(t *testing.T) {
	store := inbox.NewStore(inbox.Root(t.TempDir()))
	seed(t, store, 111, completeLine+"\n"+cutOffLine)

	outcome, err := store.Append(record(111, nil, 3))

	raw, _ := os.ReadFile(store.Path(111))
	rows, readErr := store.Read(111)
	lines := strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n")
	if err != nil || readErr != nil || outcome != inbox.Written || len(lines) != 3 || lines[1] != cutOffLine || !strings.HasPrefix(lines[2], `{"message_id":3,`) || !strings.HasSuffix(string(raw), "\n") {
		t.Fatalf("outcome %v, err %v/%v, file %q", outcome, err, readErr, raw)
	}
	if len(rows) != 2 || rows[0].MessageID != 1 || rows[1].MessageID != 3 {
		t.Fatalf("rows %+v", rows)
	}
}

// Feature: JSONL 寫入安全
//
//	Scenario: 最後一行完整但沒有結尾換行時，附加前補上換行，兩筆都可讀（go-inbox-capture: JSONL writes do not lose records）
//	  Given 最後一行是完整 JSON 但沒有換行的檔案
//	  When 附加一則新訊息
//	  Then 原本那行與新紀錄各占一行，Read 兩筆都回傳
func Test_Append_AfterACompleteLineWithoutNewline(t *testing.T) {
	store := inbox.NewStore(inbox.Root(t.TempDir()))
	seed(t, store, 111, completeLine)

	_, err := store.Append(record(111, nil, 3))

	rows, readErr := store.Read(111)
	if err != nil || readErr != nil || len(rows) != 2 || rows[0].MessageID != 1 || rows[1].MessageID != 3 {
		t.Fatalf("rows %+v, errors %v/%v", rows, err, readErr)
	}
}

// Feature: JSONL 寫入安全
//
//	Scenario: 讀取時壞行與空行被跳過，其餘照常回傳（go-inbox-capture: JSONL writes do not lose records）
//	  Given 夾著壞 JSON、空行與完整行的檔案
//	  When 讀取
//	  Then 只回傳完整的紀錄
func Test_Read_SkipsMalformedAndBlankLines(t *testing.T) {
	store := inbox.NewStore(inbox.Root(t.TempDir()))
	seed(t, store, 111, "not json\n\n"+completeLine+"\n{\"message_id\":\n")

	rows, err := store.Read(111)

	if err != nil || len(rows) != 1 || rows[0].MessageID != 1 {
		t.Fatalf("rows %+v, err %v", rows, err)
	}
}

// Feature: JSONL 寫入安全
//
//	Scenario: 保留期清理刪除過期列；已處理的列用較短的保留期；日期無法解析的列與壞行保留（go-inbox-capture: JSONL writes do not lose records）
//	  Given 2026-11-22 為基準：原始列保留 30 天、已處理列保留 7 天；檔案裡有舊的未處理列、舊的已處理列、新的列、日期壞掉的列與壞行
//	  When 以這兩個截止時間清理
//	  Then 只刪除「超過 30 天的未處理列」與「超過 7 天的已處理列」，回報刪除 2 列；其餘照原順序保留；沒有留下暫存檔
func Test_Prune_DropsExpiredRows(t *testing.T) {
	store := inbox.NewStore(inbox.Root(t.TempDir()))
	line := func(id int, date string) string {
		return `{"message_id":` + string(rune('0'+id)) + `,"chat_id":111,"thread_id":null,"direction":"in","date":"` + date + `","text":"t"}`
	}
	seed(t, store, 111, strings.Join([]string{
		line(1, "2026-10-01T00:00:00+08:00"), // 未處理、超過 30 天 → 刪
		line(2, "2026-11-10T00:00:00+08:00"), // 已處理、超過 7 天 → 刪
		line(3, "2026-11-10T00:00:00+08:00"), // 未處理、30 天內 → 留
		line(4, "2026-11-20T00:00:00+08:00"), // 已處理、7 天內 → 留
		line(5, "not a date"),                // 日期壞掉 → 留
		"half a line",                        // 壞行 → 留
		"",
	}, "\n"))
	processed := domain.ProcessedSet{{ChatID: 111, MessageID: 2}: {}, {ChatID: 111, MessageID: 4}: {}}
	now := time.Date(2026, 11, 22, 12, 0, 0, 0, time.FixedZone("+08", 8*3600))

	removed, err := store.Prune(111, now.AddDate(0, 0, -30), now.AddDate(0, 0, -7), processed)

	raw, _ := os.ReadFile(store.Path(111))
	left := strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n")
	entries, _ := os.ReadDir(filepath.Dir(store.Path(111)))
	if err != nil || removed != 2 || len(left) != 4 || !strings.Contains(left[0], `"message_id":3,`) || !strings.Contains(left[1], `"message_id":4,`) ||
		!strings.Contains(left[2], "not a date") || left[3] != "half a line" || len(entries) != 1 {
		t.Fatalf("removed %d, err %v, left %q, entries %d", removed, err, left, len(entries))
	}
}

// Feature: JSONL 寫入安全
//
//	Scenario: 沒有要刪的列時不動檔案；沒有檔案時回 0（go-inbox-capture: JSONL writes do not lose records）
//	  Given 全是新紀錄的檔案；沒有檔案的聊天
//	  When 清理
//	  Then 回報刪除 0 列，檔案內容不變；沒有檔案的聊天不建立檔案
func Test_Prune_LeavesAnUntouchedFileAlone(t *testing.T) {
	store := inbox.NewStore(inbox.Root(t.TempDir()))
	seed(t, store, 111, completeLine+"\n"+cutOffLine)
	before, _ := os.ReadFile(store.Path(111))
	longAgo := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)

	removed, err := store.Prune(111, longAgo, longAgo, nil)
	missing, missingErr := store.Prune(222, longAgo, longAgo, nil)

	after, _ := os.ReadFile(store.Path(111))
	if err != nil || removed != 0 || missingErr != nil || missing != 0 || string(before) != string(after) {
		t.Fatalf("removed %d/%d, errors %v/%v, file changed %v", removed, missing, err, missingErr, string(before) != string(after))
	}
	if _, statErr := os.Stat(store.Path(222)); statErr == nil {
		t.Fatal("pruning created a file")
	}
}

// Feature: 已處理集合
//
//	Scenario: 紀錄的 (chat, thread, message) 是否在已處理集合裡；沒有 thread 的紀錄用空 thread key（go-inbox-capture: JSONL writes do not lose records）
//	  Given 包含 (111, "", 5) 與 (-100, "42", 7) 的集合
//	  When 查詢不同紀錄
//	  Then 只有 chat、thread 與 message id 全部相同的紀錄在集合內；nil 集合什麼都不含
func Test_ProcessedSet_Has(t *testing.T) {
	processed := domain.ProcessedSet{{ChatID: 111, MessageID: 5}: {}, {ChatID: -100, ThreadKey: "42", MessageID: 7}: {}}
	thread := "42"

	checks := []struct {
		name   string
		record domain.Record
		set    domain.ProcessedSet
		want   bool
	}{
		{name: "direct chat", record: domain.Record{ChatID: 111, MessageID: 5}, set: processed, want: true},
		{name: "topic", record: domain.Record{ChatID: -100, ThreadID: &thread, MessageID: 7}, set: processed, want: true},
		{name: "same message without the topic", record: domain.Record{ChatID: -100, MessageID: 7}, set: processed},
		{name: "other message", record: domain.Record{ChatID: 111, MessageID: 6}, set: processed},
		{name: "nil set", record: domain.Record{ChatID: 111, MessageID: 5}},
	}
	for _, check := range checks {
		if got := check.set.Has(check.record); got != check.want {
			t.Errorf("%s: Has = %v, want %v", check.name, got, check.want)
		}
	}
}
