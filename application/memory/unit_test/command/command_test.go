package command_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"telebrain/application/memory/command"
	"telebrain/application/memory/unit_test/fake"
	todofake "telebrain/application/todo/unit_test/fake"
	"telebrain/domain/event"
	"telebrain/domain/memory"
)

func text(value string) *string { return &value }

func scope(chatID string, threadID string) memory.Scope {
	result := memory.Scope{ChatID: text(chatID)}
	if threadID != "" {
		result.ThreadID = text(threadID)
	}
	return result
}

// Feature: 新增長期記憶
//
//	Scenario: 驗證內容、檢查範圍筆數、寫入並發布 memory（go-commands-memory: Long-term memory parity）
//	  Given 全域範圍已有 100 筆、話題 11 範圍沒有
//	  When 新增空白、過長、全域（已滿）、話題 11 與全域範圍的記憶
//	  Then 空白、過長與已滿的全域新增被拒且不發布；話題 11 的新增成功、內容去空白；成功時發布 memory 一次
func Test_AddMemory_Handle_Table(t *testing.T) {
	repository, publisher := fake.NewMemories(), &todofake.Publisher{}
	for range memory.MaxCount {
		_, _ = repository.Insert(context.Background(), memory.Memory{Content: "全域", Scope: memory.Scope{}}, time.Now())
	}
	handler := command.NewAddMemory(repository, publisher, time.Now)

	_, emptyErr := handler.Handle(context.Background(), command.AddInput{Content: "  ", Scope: scope("1001", "11")})
	_, longErr := handler.Handle(context.Background(), command.AddInput{Content: strings.Repeat("字", memory.MaxChars+1), Scope: scope("1001", "11")})
	_, fullErr := handler.Handle(context.Background(), command.AddInput{Content: "又一筆全域", Scope: memory.Scope{ThreadID: text("ignored")}})
	added, addErr := handler.Handle(context.Background(), command.AddInput{Content: " 回覆要短 ", Scope: scope("1001", "11")})

	if !errors.Is(emptyErr, memory.ErrEmpty) || !errors.Is(longErr, memory.ErrTooLong) || !errors.Is(fullErr, memory.ErrAtLimit) {
		t.Fatalf("errors: %v %v %v", emptyErr, longErr, fullErr)
	}
	if addErr != nil || added.Content != "回覆要短" || !added.Scope.Equal(scope("1001", "11")) {
		t.Fatalf("added = %+v, err = %v", added, addErr)
	}
	if topics := publisher.Topics(); len(topics) != 1 || topics[0] != event.TopicMemory {
		t.Fatalf("published %v", topics)
	}
}

// Feature: 新增長期記憶
//
//	Scenario: 寫入失敗不發布（go-commands-memory: Long-term memory parity）
//	  Given 寫入會失敗的儲存庫
//	  When 新增記憶
//	  Then 回傳錯誤且不發布
func Test_AddMemory_Handle_FailureDoesNotPublish(t *testing.T) {
	repository, publisher := fake.NewMemories(), &todofake.Publisher{}
	repository.FailWith = errors.New("disk full")

	_, err := command.NewAddMemory(repository, publisher, time.Now).Handle(context.Background(), command.AddInput{Content: "x", Scope: scope("1001", "")})

	if err == nil || len(publisher.Topics()) != 0 {
		t.Fatalf("err=%v published=%v", err, publisher.Topics())
	}
}

// Feature: 更新長期記憶
//
//	Scenario: 依呼叫者的權限更新（go-commands-memory: Long-term memory parity）
//	  Given 全域、話題 11、話題 12 各一筆記憶
//	  When 以 AccessOwn（話題 11）、AccessVisible（話題 11）、AccessAny 更新各筆
//	  Then AccessOwn 只能改話題 11 的；AccessVisible 可改全域與話題 11 的；AccessAny 全都能改；不允許的 id 與不存在的 id 一樣回 ErrNotFound；空白與過長內容在查詢前就被拒
func Test_UpdateMemory_Handle_Table(t *testing.T) {
	tests := []struct {
		name    string
		access  memory.Access
		target  string
		content string
		wantErr error
	}{
		{name: "own scope as owner", access: memory.AccessOwn, target: "own", content: "新內容"},
		{name: "global as owner", access: memory.AccessOwn, target: "global", content: "新內容", wantErr: memory.ErrNotFound},
		{name: "other topic as owner", access: memory.AccessOwn, target: "other", content: "新內容", wantErr: memory.ErrNotFound},
		{name: "global when visible", access: memory.AccessVisible, target: "global", content: "新內容"},
		{name: "other topic when visible", access: memory.AccessVisible, target: "other", content: "新內容", wantErr: memory.ErrNotFound},
		{name: "other topic as console", access: memory.AccessAny, target: "other", content: "新內容"},
		{name: "unknown id", access: memory.AccessAny, target: "unknown", content: "新內容", wantErr: memory.ErrNotFound},
		{name: "blank content", access: memory.AccessOwn, target: "own", content: "  ", wantErr: memory.ErrEmpty},
		{name: "content too long", access: memory.AccessOwn, target: "unknown", content: strings.Repeat("字", memory.MaxChars+1), wantErr: memory.ErrTooLong},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			repository, publisher := fake.NewMemories(), &todofake.Publisher{}
			ids := map[string]int64{"unknown": 9999}
			ids["global"], _ = repository.Insert(context.Background(), memory.Memory{Content: "全域", Scope: memory.Scope{}}, time.Now())
			ids["own"], _ = repository.Insert(context.Background(), memory.Memory{Content: "自己的", Scope: scope("1001", "11")}, time.Now())
			ids["other"], _ = repository.Insert(context.Background(), memory.Memory{Content: "別人的", Scope: scope("1001", "12")}, time.Now())

			updated, err := command.NewUpdateMemory(repository, publisher, time.Now).Handle(context.Background(), command.UpdateInput{
				ID: ids[testCase.target], Changes: memory.Changes{Content: &testCase.content}, Viewer: scope("1001", "11"), Access: testCase.access,
			})

			if !errors.Is(err, testCase.wantErr) {
				t.Fatalf("err = %v, want %v", err, testCase.wantErr)
			}
			stored, _ := repository.Get(context.Background(), ids[testCase.target])
			if testCase.wantErr == nil {
				if updated.Content != "新內容" || stored.Content != "新內容" || !stored.Scope.Equal(updated.Scope) || len(publisher.Topics()) != 1 {
					t.Fatalf("updated = %+v stored = %+v published %v", updated, stored, publisher.Topics())
				}
				return
			}
			if stored.Content == "新內容" || len(publisher.Topics()) != 0 {
				t.Fatalf("a rejected update changed or published: %+v %v", stored, publisher.Topics())
			}
		})
	}
}

// Feature: 刪除長期記憶
//
//	Scenario: 依呼叫者的權限刪除（go-commands-memory: Long-term memory parity）
//	  Given 全域、話題 11、話題 12 各一筆記憶
//	  When 以 AccessOwn、AccessVisible、AccessAny 刪除各筆
//	  Then 只刪允許的那筆並發布 memory；不允許或不存在的 id 回「沒刪到」且不發布
func Test_RemoveMemory_Handle_Table(t *testing.T) {
	tests := []struct {
		name        string
		access      memory.Access
		target      string
		wantRemoved bool
	}{
		{name: "own scope as owner", access: memory.AccessOwn, target: "own", wantRemoved: true},
		{name: "global as owner", access: memory.AccessOwn, target: "global"},
		{name: "other topic as owner", access: memory.AccessOwn, target: "other"},
		{name: "global when visible", access: memory.AccessVisible, target: "global", wantRemoved: true},
		{name: "other topic when visible", access: memory.AccessVisible, target: "other"},
		{name: "other topic as console", access: memory.AccessAny, target: "other", wantRemoved: true},
		{name: "unknown id", access: memory.AccessAny, target: "unknown"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			repository, publisher := fake.NewMemories(), &todofake.Publisher{}
			ids := map[string]int64{"unknown": 9999}
			ids["global"], _ = repository.Insert(context.Background(), memory.Memory{Content: "全域", Scope: memory.Scope{}}, time.Now())
			ids["own"], _ = repository.Insert(context.Background(), memory.Memory{Content: "自己的", Scope: scope("1001", "11")}, time.Now())
			ids["other"], _ = repository.Insert(context.Background(), memory.Memory{Content: "別人的", Scope: scope("1001", "12")}, time.Now())

			removed, err := command.NewRemoveMemory(repository, publisher).Handle(context.Background(), ids[testCase.target], scope("1001", "11"), testCase.access)

			_, getErr := repository.Get(context.Background(), ids[testCase.target])
			isGone := errors.Is(getErr, memory.ErrNotFound)
			if err != nil || removed != testCase.wantRemoved || (testCase.target != "unknown" && isGone != testCase.wantRemoved) {
				t.Fatalf("removed=%v err=%v gone=%v", removed, err, isGone)
			}
			wantPublished := 0
			if testCase.wantRemoved {
				wantPublished = 1
			}
			if len(publisher.Topics()) != wantPublished {
				t.Fatalf("published %v, want %d topic(s)", publisher.Topics(), wantPublished)
			}
		})
	}
}

// Feature: 記憶的標題、標籤與有效期
//
//	Scenario: 寫入時清理欄位，不合法的有效期整筆拒絕
//	  Given 空的記憶庫
//	  When 以前後有空白的標題與標籤、合法有效期新增，再以 2026/12/12 新增
//	  Then 第一筆存清理後的值；第二筆回 ErrExpiryFormat、沒有新列、不發布
//
// spectra-scenario: explicit-long-term-memory / Malformed expiry is rejected
func Test_AddMemory_Handle_Details(t *testing.T) {
	repository, publisher := fake.NewMemories(), &todofake.Publisher{}
	handler := command.NewAddMemory(repository, publisher, time.Now)

	added, addErr := handler.Handle(context.Background(), command.AddInput{
		Content: "週五部署", Scope: scope("1001", ""), Title: " 部署時間 ", Tag: " ProjectX ", ExpiresAt: "2026-12-12",
	})
	_, badErr := handler.Handle(context.Background(), command.AddInput{Content: "另一件事", Scope: scope("1001", ""), ExpiresAt: "2026/12/12"})

	stored, _ := repository.Get(context.Background(), added.ID)
	all, _ := repository.ListAll(context.Background())
	if addErr != nil || stored.Title != "部署時間" || stored.Tag != "ProjectX" || stored.ExpiresAt != "2026-12-12" || added.Title != stored.Title {
		t.Fatalf("added = %+v stored = %+v err = %v", added, stored, addErr)
	}
	if !errors.Is(badErr, memory.ErrExpiryFormat) || len(all) != 1 || len(publisher.Topics()) != 1 {
		t.Fatalf("err = %v, rows %d, published %v", badErr, len(all), publisher.Topics())
	}
}

// Feature: 更新長期記憶
//
//	Scenario: 只改給了的欄位，空字串清除，沒給任何欄位被拒
//	  Given 一筆有標題、標籤、有效期的記憶
//	  When 只給新有效期與空標籤，再給空的變更
//	  Then 有效期換新、標籤清掉、內容與標題不變；空的變更回 ErrNoChanges 且不發布
//
// spectra-scenario: explicit-long-term-memory / memory_update changes title, tag and expiry only
func Test_UpdateMemory_Handle_ChangesOnlyGivenFields(t *testing.T) {
	repository, publisher := fake.NewMemories(), &todofake.Publisher{}
	id, _ := repository.Insert(context.Background(), memory.Memory{
		Content: "週五部署", Scope: scope("1001", ""), Title: "部署時間", Tag: "ProjectX", ExpiresAt: "2026-12-12",
	}, time.Now())
	handler := command.NewUpdateMemory(repository, publisher, time.Now)

	updated, err := handler.Handle(context.Background(), command.UpdateInput{
		ID: id, Changes: memory.Changes{Tag: text(""), ExpiresAt: text("2026-12-20")}, Viewer: scope("1001", ""),
	})
	_, noChangeErr := handler.Handle(context.Background(), command.UpdateInput{ID: id, Viewer: scope("1001", "")})

	stored, _ := repository.Get(context.Background(), id)
	if err != nil || stored.Content != "週五部署" || stored.Title != "部署時間" || stored.Tag != "" || stored.ExpiresAt != "2026-12-20" || updated.ExpiresAt != "2026-12-20" || updated.Tag != "" {
		t.Fatalf("stored = %+v updated = %+v err = %v", stored, updated, err)
	}
	if !errors.Is(noChangeErr, memory.ErrNoChanges) || len(publisher.Topics()) != 1 {
		t.Fatalf("err = %v, published %v", noChangeErr, publisher.Topics())
	}
}
