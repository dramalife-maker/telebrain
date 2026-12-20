package mcp

import (
	"slices"
	"strings"
	"testing"

	"telebrain/domain/followup"
	"telebrain/domain/relay"
	"telebrain/domain/todo"
)

// Feature: 建議討論建立的 followup
//
//	Scenario: 討論回合建立的 followup 記住來源建議，主對話建立的沒有；列表附來源（async-mcp-followup: Followups created in an advice discussion report back to that discussion）
//	  Given 建議 17 的討論 token 與常駐大腦
//	  When 討論以訊息前綴的假 thread「advice-17」建立一筆、再指定話題 9 建立一筆，大腦建立一筆
//	  Then 前兩筆記著建議 17，假 thread 當作沒給、話題 9 保留；大腦那筆沒有來源；followup_list 前兩行附「（來自 A-17）」
//
// spectra-scenario: async-mcp-followup / Result returns to the advice discussion
func Test_Discussion_FollowupRemembersItsAdvice(t *testing.T) {
	runs := NewRunRegistry()
	followups := newFollowupFixture(nil)
	handler := NewHandler(newToolsFixture(t, todo.ConnectorCatalog{}).tools, NewMessageTools(relay.New()), newMemoryToolsOnly(), newScheduleFixture(nil).tools, nil, nil, followups.tools, runs, nil)
	token, end := runs.BeginDiscussion(17)
	defer end()
	add := func(bearer, extra string) {
		answer := postAs(t, handler, bearer, callRequest("followup_add", `{"title":"查 CI","prompt":"p","chat_id":"1001","agent_type":"fake"`+extra+`}`))
		if !strings.Contains(answer, "已建立 followup") {
			t.Fatalf("followup_add: %s", answer)
		}
	}

	add(token, `,"message_thread_id":"advice-17"`)
	add(token, `,"message_thread_id":"9"`)
	add("main-token", "")
	listed := followups.tools.List(t.Context())

	rows, err := followups.repository.List(t.Context(), 10)
	if err != nil || len(rows) != 3 {
		t.Fatalf("rows %+v (%v)", rows, err)
	}
	slices.SortFunc(rows, func(a, b followup.Followup) int { return int(a.ID - b.ID) })
	if rows[0].AdviceID == nil || *rows[0].AdviceID != 17 || rows[0].ThreadID != nil ||
		rows[1].AdviceID == nil || *rows[1].AdviceID != 17 || rows[1].ThreadID == nil || *rows[1].ThreadID != 9 || rows[2].AdviceID != nil {
		t.Fatalf("rows %+v", rows)
	}
	if strings.Count(listed, "（來自 A-17）") != 2 {
		t.Fatalf("list = %s", listed)
	}
}
