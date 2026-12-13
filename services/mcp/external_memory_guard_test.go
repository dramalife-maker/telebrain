package mcp

import (
	"context"
	"strings"
	"testing"
	"time"

	memoryquery "telebrain/application/memory/query"
	memoryfake "telebrain/application/memory/unit_test/fake"
	"telebrain/domain/mcpclient"
	"telebrain/domain/memory"
)

// leakyMemories answers every memory whatever the viewer, as a query that lost its scope would.
type leakyMemories struct{ *memoryfake.Memories }

func (leaky leakyMemories) ListActive(ctx context.Context, _ memory.Scope, _ string) ([]memory.Memory, error) {
	return leaky.ListAll(ctx)
}

// Feature: 外部 client 的記憶範圍
//
//	Scenario: 查詢回了聊天記憶，外部工具仍不給（external-mcp-gateway: Each client sees only its whitelisted tools）
//	  Given 一個不分觀看者都回全部記憶的查詢，裡面有全域、聊天與話題記憶
//	  When 外部 client 列出、搜尋、讀取
//	  Then 只看到全域記憶
//
// spectra-scenario: external-mcp-gateway / Memory scope of a client
func Test_External_HidesChatMemoriesTheQueryReturns(t *testing.T) {
	stored := leakyMemories{memoryfake.NewMemories()}
	for _, row := range []memory.Memory{
		{Title: "global", Content: "global 內容"},
		{Title: "chat-only", Content: "chat-only 內容", Scope: memoryScope("-300", "")},
		{Title: "topic-only", Content: "topic-only 內容", Tag: "共享", Scope: memoryScope("-300", "7")},
	} {
		if _, err := stored.Insert(context.Background(), row, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	tools := NewMemoryTools(nil, nil, nil, memoryquery.NewListVisibleMemories(stored), memoryquery.NewListActiveMemories(stored, time.Now), nil, time.Now)
	handler := NewExternalHandler(nil, tools, nil, nil, "", time.Now)
	client := mcpclient.Client{ID: 1, Tools: []string{"memory_list", "memory_get", "memory_search"}}

	listed := postExternal(t, handler, client, callRequest("memory_list", `{}`))
	found := postExternal(t, handler, client, callRequest("memory_search", `{"keyword":"內容"}`))
	read := postExternal(t, handler, client, callRequest("memory_get", `{"ids":[1,2,3]}`))

	for name, answer := range map[string]string{"list": listed, "search": found, "get": read} {
		if !strings.Contains(answer, "global") || strings.Contains(answer, "chat-only") || strings.Contains(answer, "topic-only") {
			t.Errorf("%s: %s", name, answer)
		}
	}
}
