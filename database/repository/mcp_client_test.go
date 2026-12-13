package repository

import (
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"telebrain/domain/mcpclient"
	"telebrain/domain/todo"
)

// Feature: 外部 client 的刪除
//
//	Scenario: 刪除一個 client 連同它的工具、舊標籤列、呼叫與冪等紀錄，其他 client 的紀錄留著（external-mcp-gateway: Clients are managed from the console）
//	  Given 兩個各有工具、舊標籤列、呼叫與冪等紀錄的 client
//	  When 刪除第一個
//	  Then 第一個的列全部不在，第二個的都在；再刪一次回找不到
//
// spectra-scenario: external-mcp-gateway / Remove clears the client's records
func Test_MCPClientRepository_RemoveTakesTheRecordsOfThatClientOnly(t *testing.T) {
	ctx, db, _ := adviceDatabase(t)
	clients := NewMCPClientRepository(db)
	at := time.Date(2026, 12, 12, 10, 0, 0, 0, time.FixedZone("+08", 8*3600))
	var ids []int64
	for index, name := range []string{"claude", "muse"} {
		id, err := clients.Add(ctx, mcpclient.NewClient{Name: name, TokenSHA256: strings.Repeat(string(rune('a'+index)), 64), TokenHint: "abc123",
			Tools: []string{"memory_list", "datetime_now", "memory_list"}, CreatedAt: at})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
		for _, statement := range []string{
			`INSERT INTO mcp_client_memory_tags (client_id, tag) VALUES (?, '舊')`,
			`INSERT INTO mcp_client_calls (client_id, tool_name, outcome, duration_ms, called_at) VALUES (?, 'memory_list', 'ok', 1, '2026-12-12 10:00:00+08:00')`,
			`INSERT INTO mcp_client_idempotency (client_id, idempotency_key, request_sha256, todo_id, created_at) VALUES (?, 'k1', 'h', 1, '2026-12-12 10:00:00+08:00')`,
		} {
			if err := db.WithContext(ctx).Exec(statement, id).Error; err != nil {
				t.Fatal(err)
			}
		}
	}

	_, taken := clients.Add(ctx, mcpclient.NewClient{Name: "muse", TokenSHA256: strings.Repeat("c", 64), CreatedAt: at})
	err := clients.Remove(ctx, ids[0])
	again := clients.Remove(ctx, ids[0])

	if err != nil || !errors.Is(again, mcpclient.ErrNotFound) || !errors.Is(taken, mcpclient.ErrNameTaken) {
		t.Fatalf("remove %v, again %v, duplicate name %v", err, again, taken)
	}
	for _, table := range []string{"mcp_client_tools", "mcp_client_memory_tags", "mcp_client_calls", "mcp_client_idempotency"} {
		var owners []int64
		if err := db.WithContext(ctx).Raw(`SELECT DISTINCT client_id FROM ` + table).Scan(&owners).Error; err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(owners, []int64{ids[1]}) {
			t.Errorf("%s holds rows of %v", table, owners)
		}
	}
	listed, err := clients.List(ctx)
	if err != nil || len(listed) != 1 || listed[0].Name != "muse" || !listed[0].Enabled || listed[0].AuthMethod != mcpclient.AuthBearer || listed[0].TokenHint != "abc123" ||
		!slices.Equal(listed[0].Tools, []string{"datetime_now", "memory_list"}) || !listed[0].CreatedAt.Equal(at) || listed[0].LastUsedAt != nil {
		t.Fatalf("listed %+v, err %v", listed, err)
	}
}

// Feature: 外部待辦的冪等建立
//
//	Scenario: 同一 client 同一 key 只建一筆；內容不同則拒絕；另一個 client 的同名 key 是另一件事；併發重送也只有一筆（external-mcp-gateway: External mytodo_add is narrow and idempotent）
//	  Given 兩個 client
//	  When 以相同 key 重送、換內容重送、另一個 client 用同 key，再以新 key 併發送 8 次
//	  Then 依序回原編號、ErrKeyReused、新編號；併發只建一筆
//
// spectra-scenario: external-mcp-gateway / Same key twice creates one todo
// spectra-scenario: external-mcp-gateway / Same key with different content is refused
func Test_MCPClientRepository_CreateTodoOnceKeepsOneTodoPerKey(t *testing.T) {
	ctx, db, _ := adviceDatabase(t)
	clients := NewMCPClientRepository(db)
	at := time.Date(2026, 12, 12, 10, 0, 0, 0, time.FixedZone("+08", 8*3600))
	first, _ := clients.Add(ctx, mcpclient.NewClient{Name: "claude", TokenSHA256: strings.Repeat("a", 64), CreatedAt: at})
	second, _ := clients.Add(ctx, mcpclient.NewClient{Name: "muse", TokenSHA256: strings.Repeat("b", 64), CreatedAt: at})
	draft := todo.Draft{Title: "買牛奶", At: at}
	count := func() (number int) {
		if err := db.WithContext(ctx).Raw(`SELECT COUNT(*) FROM todos`).Scan(&number).Error; err != nil {
			t.Fatal(err)
		}
		return number
	}

	original, created, err := clients.CreateTodoOnce(ctx, first, "k1", "hash-a", draft)
	again, createdAgain, againErr := clients.CreateTodoOnce(ctx, first, "k1", "hash-a", draft)
	_, _, reusedErr := clients.CreateTodoOnce(ctx, first, "k1", "hash-b", todo.Draft{Title: "買麵包", At: at})
	other, createdOther, otherErr := clients.CreateTodoOnce(ctx, second, "k1", "hash-b", draft)

	if err != nil || againErr != nil || otherErr != nil || !created || createdAgain || !createdOther || again != original || other == original || !errors.Is(reusedErr, mcpclient.ErrKeyReused) || count() != 2 {
		t.Fatalf("original %d %v %v, again %d %v %v, reused %v, other %d %v %v, todos %d", original, created, err, again, createdAgain, againErr, reusedErr, other, createdOther, otherErr, count())
	}
	var group sync.WaitGroup
	ids := make([]int64, 8)
	for index := range ids {
		group.Add(1)
		go func() {
			defer group.Done()
			id, _, err := clients.CreateTodoOnce(ctx, first, "k2", "hash-a", draft)
			if err != nil {
				t.Error(err)
			}
			ids[index] = id
		}()
	}
	group.Wait()
	if count() != 3 || len(slices.Compact(slices.Clone(ids))) != 1 {
		t.Fatalf("ids %v, todos %d", ids, count())
	}
}
