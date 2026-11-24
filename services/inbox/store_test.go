package inbox_test

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	domain "telebrain/domain/inbox"
	"telebrain/services/inbox"
)

func str(value string) *string { return &value }

func record(chatID int64, thread *string, messageID int64) domain.Record {
	return domain.Record{MessageID: messageID, ChatID: chatID, ThreadID: thread, Direction: domain.In, Date: "2026-11-22T03:00:00+08:00", Text: str("m")}
}

// Feature: 收件匣 JSONL 儲存
//
//	Scenario: 紀錄附加到 <根>/chats/<chat_id>.jsonl，一則一行，讀回內容相同（go-inbox-capture: Inbox capture parity）
//	  Given 空的收件匣根目錄
//	  When 附加兩則同聊天的紀錄
//	  Then 檔案在 chats/<chat_id>.jsonl、共兩行 JSON；Read 依序讀回兩則
func Test_Store_AppendsOneLinePerRecord(t *testing.T) {
	root := t.TempDir()
	store := inbox.NewStore(inbox.Root(root))

	first, firstErr := store.Append(record(-100777, str("42"), 1))
	second, secondErr := store.Append(record(-100777, nil, 2))

	raw, readErr := os.ReadFile(filepath.Join(root, "chats", "-100777.jsonl"))
	rows, rowsErr := store.Read(-100777)
	if firstErr != nil || secondErr != nil || first != inbox.Written || second != inbox.Written || readErr != nil || rowsErr != nil {
		t.Fatalf("outcomes %v %v, errors %v %v %v %v", first, second, firstErr, secondErr, readErr, rowsErr)
	}
	if strings.Count(string(raw), "\n") != 2 || len(rows) != 2 || rows[0].MessageID != 1 || *rows[0].ThreadID != "42" || rows[1].MessageID != 2 || rows[1].ThreadID != nil {
		t.Fatalf("file %q, rows %+v", raw, rows)
	}
	if store.Path(-100777) != filepath.Join(root, "chats", "-100777.jsonl") {
		t.Fatalf("path %q", store.Path(-100777))
	}
}

// Feature: 收件匣 JSONL 儲存
//
//	Scenario: 同一聊天裡 (thread_id, message_id) 只寫一次；不同 thread 的同號訊息是不同訊息；重啟後（新的 Store）仍認得檔案裡既有的訊息（go-inbox-capture: Inbox capture parity）
//	  Given 已寫入 (無 thread, 5) 與 (thread 42, 5)
//	  When 再寫同樣兩筆，再用新 Store 寫 (無 thread, 5)
//	  Then 重複的回報 Skipped 且檔案行數不變；不同 thread 的 (thread 7, 5) 照常寫入
func Test_Store_AppendsEachIdentityOnce(t *testing.T) {
	root := t.TempDir()
	store := inbox.NewStore(inbox.Root(root))
	_, _ = store.Append(record(111, nil, 5))
	_, _ = store.Append(record(111, str("42"), 5))

	again, againErr := store.Append(record(111, nil, 5))
	againThread, againThreadErr := store.Append(record(111, str("42"), 5))
	restarted, restartedErr := inbox.NewStore(inbox.Root(root)).Append(record(111, nil, 5))
	other, otherErr := store.Append(record(111, str("7"), 5))

	rows, _ := store.Read(111)
	if againErr != nil || againThreadErr != nil || restartedErr != nil || otherErr != nil ||
		again != inbox.Skipped || againThread != inbox.Skipped || restarted != inbox.Skipped || other != inbox.Written || len(rows) != 3 {
		t.Fatalf("outcomes %v %v %v %v, rows %d", again, againThread, restarted, other, len(rows))
	}
}

// Feature: 收件匣 JSONL 儲存
//
//	Scenario: 同一則訊息被並行附加多次，只寫入一次（go-inbox-capture: Inbox capture parity）
//	  Given 同一個 Store 與同一則紀錄
//	  When 20 個 goroutine 同時附加
//	  Then 恰一個回報 Written，檔案只有一行
func Test_Store_ConcurrentDuplicatesWriteOnce(t *testing.T) {
	store := inbox.NewStore(inbox.Root(t.TempDir()))
	var written, waiting sync.WaitGroup
	results := make(chan inbox.AppendOutcome, 20)
	start := make(chan struct{})
	for range 20 {
		waiting.Add(1)
		written.Add(1)
		go func() {
			defer written.Done()
			waiting.Done()
			<-start
			outcome, err := store.Append(record(111, nil, 9))
			if err != nil {
				t.Error(err)
			}
			results <- outcome
		}()
	}
	waiting.Wait()
	close(start)
	written.Wait()
	close(results)

	count := 0
	for outcome := range results {
		if outcome == inbox.Written {
			count++
		}
	}
	rows, _ := store.Read(111)
	if count != 1 || len(rows) != 1 {
		t.Fatalf("written %d times, %d rows", count, len(rows))
	}
}

// Feature: 收件匣 JSONL 儲存
//
//	Scenario: 依 (chat, thread, message) 找出原始訊息；topic 不同或訊息不存在時找不到，沒有檔案也不是錯誤（go-inbox-candidates: Candidate actions are claimed）
//	  Given 已寫入 (無 thread, 5)、(thread 42, 5)
//	  When 找 (無 thread, 5)、(thread 42, 5)、(thread 7, 5)、(無 thread, 6)、沒有檔案的聊天
//	  Then 前兩個各找到自己的紀錄（thread 欄位不同）；其餘 found 為 false 且沒有錯誤
func Test_Store_FindsByIdentity(t *testing.T) {
	store := inbox.NewStore(inbox.Root(t.TempDir()))
	_, _ = store.Append(record(111, nil, 5))
	_, _ = store.Append(record(111, str("42"), 5))

	plain, plainFound, plainErr := store.Find(111, nil, 5)
	topic, topicFound, topicErr := store.Find(111, str("42"), 5)
	_, otherTopic, _ := store.Find(111, str("7"), 5)
	_, otherMessage, _ := store.Find(111, nil, 6)
	_, noFile, noFileErr := store.Find(404, nil, 5)

	if plainErr != nil || !plainFound || plain.ThreadID != nil || topicErr != nil || !topicFound || topic.ThreadID == nil || *topic.ThreadID != "42" || otherTopic || otherMessage || noFile || noFileErr != nil {
		t.Fatalf("find: %+v %v %v / %+v %v %v / %v %v %v %v", plain, plainFound, plainErr, topic, topicFound, topicErr, otherTopic, otherMessage, noFile, noFileErr)
	}
}

// Feature: 收件匣 JSONL 儲存
//
//	Scenario: 視窗取出所有聊天在 (起, 迄] 內的紀錄，依時間排序；日期壞掉的不算；列出有檔案的聊天（go-inbox-candidates: Digest and inbox API parity）
//	  Given 兩個聊天各有紀錄：邊界上的起點與迄點、視窗內、視窗外、日期壞掉
//	  When 取視窗 (12:00, 13:00] 與列出聊天
//	  Then 起點那筆不含、迄點那筆含；結果依時間升冪（跨聊天）；壞日期與視窗外不含；聊天依 id 升冪
func Test_Store_WindowAndChats(t *testing.T) {
	store := inbox.NewStore(inbox.Root(t.TempDir()))
	dated := func(chat int64, id int64, date string) domain.Record {
		return domain.Record{MessageID: id, ChatID: chat, Direction: domain.In, Date: date, Text: str("m")}
	}
	for _, row := range []domain.Record{
		dated(222, 1, "2026-11-22T12:00:00+08:00"), dated(222, 2, "2026-11-22T12:40:00+08:00"), dated(222, 3, "2026-11-22T13:00:00+08:00"),
		dated(111, 1, "2026-11-22T12:20:00+08:00"), dated(111, 2, "2026-11-22T11:59:59+08:00"), dated(111, 3, "2026-11-22T13:00:01+08:00"), dated(111, 4, "garbled"),
		dated(111, 5, "2026-11-22T04:30:00Z"),
	} {
		if _, err := store.Append(row); err != nil {
			t.Fatal(err)
		}
	}
	start := time.Date(2026, 11, 22, 12, 0, 0, 0, time.FixedZone("+08", 8*3600))

	window, err := store.Window(start, start.Add(time.Hour))
	chats, chatsErr := store.Chats()
	empty, emptyErr := inbox.NewStore(inbox.Root(t.TempDir())).Chats()

	var got []string
	for _, record := range window {
		got = append(got, strconv.FormatInt(record.ChatID, 10)+"/"+strconv.FormatInt(record.MessageID, 10))
	}
	want := []string{"111/1", "111/5", "222/2", "222/3"}
	if err != nil || chatsErr != nil || emptyErr != nil || !slices.Equal(got, want) || !slices.Equal(chats, []int64{111, 222}) || len(empty) != 0 {
		t.Fatalf("window %v (%v), chats %v (%v), empty %v (%v)", got, err, chats, chatsErr, empty, emptyErr)
	}
}

// Feature: 收件匣 JSONL 儲存
//
//	Scenario: 讀不存在的聊天檔回空清單，不是錯誤（go-inbox-capture: Inbox capture parity）
//	  Given 沒有任何檔案的收件匣
//	  When 讀某聊天
//	  Then 空清單、沒有錯誤
func Test_Store_ReadMissingChat(t *testing.T) {
	rows, err := inbox.NewStore(inbox.Root(t.TempDir())).Read(404)

	if err != nil || len(rows) != 0 {
		t.Fatalf("rows %v, err %v", rows, err)
	}
}
