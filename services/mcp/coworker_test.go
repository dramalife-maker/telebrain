package mcp

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"telebrain/domain/memory"
)

// coworkerFixture serves a coworker token over memories tagged B 專案, A 專案 and 習慣, an expired one of B 專案 and one of
// another chat tagged B 專案.
type coworkerFixture struct {
	handler http.Handler
	token   string
	asked   *[]string
	ids     map[string]int64
}

func newCoworkerFixture(t *testing.T) coworkerFixture {
	t.Helper()
	tools, repository, _ := newMemoryTools()
	ids := map[string]int64{}
	add := func(name, tag, expires string, scope memory.Scope) {
		id, err := repository.Insert(context.Background(), memory.Memory{Title: name, Content: name + " 內容 mock", Tag: tag, ExpiresAt: expires, Scope: scope}, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		ids[name] = id
	}
	add("allowed", "B 專案", "", memory.Scope{})
	add("other-tag", "A 專案", "", memory.Scope{})
	add("habit", memory.TagHabit, "", memory.Scope{})
	add("expired", "B 專案", "2020-01-01", memory.Scope{})
	add("chat-scoped", "B 專案", "", memoryScope("-300", ""))
	runs := NewRunRegistry()
	asked := &[]string{}
	token, _ := runs.BeginCoworker(CoworkerRun{Tags: []string{"B 專案", memory.TagHabit}, AskOwner: func(_ context.Context, question string) string {
		*asked = append(*asked, question)
		return "已轉給 Power"
	}})
	handler := NewHandler(nil, nil, tools, nil, nil, NewGeneralTools(nil, nil, nil, time.Now), nil, runs, nil)
	return coworkerFixture{handler: handler, token: token, asked: asked, ids: ids}
}

// Feature: 同事群組的工具
//
//	Scenario: coworker token 只看得到七個唯讀工具；其他工具直接呼叫也不存在
//
// spectra-scenario: coworker-bot / No owner context in a coworker session
func Test_Coworker_OffersExactlySevenTools(t *testing.T) {
	fixture := newCoworkerFixture(t)

	names := toolNames(t, postAs(t, fixture.handler, fixture.token, listRequest))
	written := postAs(t, fixture.handler, fixture.token, callRequest("memory_add", `{"content":"x","chat_id":"-300"}`))

	want := []string{"ask_owner", "datetime_add", "datetime_convert", "datetime_now", "memory_get", "memory_list", "memory_search"}
	if !slices.Equal(names, want) || !strings.Contains(written, `"error"`) {
		t.Fatalf("tools %v, memory_add %s", names, written)
	}
}

// Feature: 同事群組的工具
//
//	Scenario: 只讀得到可讀標籤、未過期、全域、非習慣的記憶；agent 帶的 chat_id 沒有作用
//
// spectra-scenario: coworker-bot / Only allowed memories are visible
func Test_Coworker_ReadsOnlyAllowedMemories(t *testing.T) {
	fixture := newCoworkerFixture(t)
	call := func(name, arguments string) string {
		return postAs(t, fixture.handler, fixture.token, callRequest(name, arguments))
	}

	listed := call("memory_list", `{"chat_id":"-300"}`)
	found := call("memory_search", `{"keyword":"mock","chat_id":"-300"}`)
	refused := call("memory_get", `{"ids":[2,3,4,5],"chat_id":"-300"}`)
	read := call("memory_get", `{"ids":[1]}`)

	for _, hidden := range []string{"other-tag", "habit", "expired", "chat-scoped"} {
		if strings.Contains(listed+found+refused+read, hidden+" 內容") || strings.Contains(listed+found+read, hidden) {
			t.Fatalf("%s is visible: %s %s %s %s", hidden, listed, found, refused, read)
		}
	}
	if !strings.Contains(listed, "allowed") || !strings.Contains(found, "allowed") || !strings.Contains(read, "allowed 內容") ||
		strings.Count(refused, "找不到") != 4 {
		t.Fatalf("listed %s found %s read %s refused %s", listed, found, read, refused)
	}
}

// Feature: 同事群組的工具
//
//	Scenario: ask_owner 只收問題，群組與訊息由發 token 的一方決定；token 撤銷後沒有任何工具
func Test_Coworker_AskOwnerAndRevocation(t *testing.T) {
	fixture := newCoworkerFixture(t)
	runs := NewRunRegistry()
	token, end := runs.BeginCoworker(CoworkerRun{AskOwner: func(context.Context, string) string { return "" }})
	handler := NewHandler(nil, nil, nil, nil, nil, nil, nil, runs, nil)

	answered := postAs(t, fixture.handler, fixture.token, callRequest("ask_owner", `{"question":"要改嗎？","chat_id":"-999","message_id":1}`))
	end()
	after := toolNames(t, postAs(t, handler, token, listRequest))

	if !strings.Contains(answered, "已轉給 Power") || !slices.Equal(*fixture.asked, []string{"要改嗎？"}) || len(after) != 0 {
		t.Fatalf("answered %s asked %v after end %v", answered, *fixture.asked, after)
	}
}
