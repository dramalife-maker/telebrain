package inbox_test

import (
	"strings"
	"testing"

	"telebrain/domain/inbox"
)

const closeToday = "2026-12-07"

func levelsOf(level inbox.ReevalLevel, ids ...int64) map[int64]inbox.ReevalLevel {
	levels := make(map[int64]inbox.ReevalLevel, len(ids))
	for _, id := range ids {
		levels[id] = level
	}
	return levels
}

// Feature: 重新評估的結案標準
//
//	Scenario: 擁有者這一輪回覆時，兩種 prompt 都說明 outbound 是擁有者、帶今天日期、列出五條標準與 todo 的格式
//	  Given 這一輪含擁有者新回覆，今天 2026-12-07
//	  When 組群組與單則 prompt
//	  Then 含 outbound／inbound 說明、日期、五條標準、可用 unchanged／update／resolved／todo／track（單則另有 separate）與 todo 欄位說明
//
// spectra-scenario: inbox-proactive-advice / Owner answer closes the matter
// spectra-scenario: inbox-proactive-advice / Operator reply can still close the matter
func Test_ReevalPrompts_StateWhoIsWhoTheDateAndTheCriteria(t *testing.T) {
	group := inbox.BuildGroupReevalPrompt("members", levelsOf(inbox.ReevalWithReply, 20), closeToday)
	single := inbox.BuildReevalPrompt("改好了", inbox.ReevalWithReply, closeToday)

	shared := []string{
		"outbound are the owner, for whom these suggestions are made; records marked inbound are the other party.",
		"Today is 2026-12-07 (Asia/Taipei).",
		`answered the other party's question or gave what was asked: "resolved"`,
		`committed to do something later`,
		`only acknowledges (thanks, OK, received): "resolved"`,
		`no new open point (greetings, acknowledgements, scheduling): "unchanged"`,
		`"update" only when an open point remains or has changed`,
		`"todo": {"title": "...", "due_date": "YYYY-MM-DD" or null}`,
	}
	for name, prompt := range map[string]string{"group": group, "single": single} {
		for _, want := range shared {
			if !strings.Contains(prompt, want) {
				t.Errorf("%s prompt lacks %q:\n%s", name, want, prompt)
			}
		}
	}
	if !strings.Contains(group, `Allowed member decisions: "unchanged", "update", "resolved", "todo", or "track".`) {
		t.Errorf("group decisions:\n%s", group)
	}
	if !strings.Contains(single, `Return ONLY JSON with decision "unchanged", "update", "resolved", "todo", "track", or "separate".`) {
		t.Errorf("single decisions:\n%s", single)
	}
}

// Feature: 重新評估的結案標準
//
//	Scenario: 三級允許決定：擁有者只在送出後回覆過的成員可以因對方收尾而結案、不能轉待辦；從沒回覆的成員只能 unchanged／update
//	  Given 群組三個成員分屬三級
//	  When 組 prompt
//	  Then 逐成員列出可用決定；第二級註明只用於對方收尾；全是第二級時沒有 todo
//
// spectra-scenario: inbox-proactive-advice / Counterpart thanks after an owner reply closes the matter
// spectra-scenario: inbox-proactive-advice / Counterpart cannot close the matter
func Test_ReevalPrompts_ListTheDecisionsEachMemberMayTake(t *testing.T) {
	mixed := inbox.BuildGroupReevalPrompt("members", map[int64]inbox.ReevalLevel{22: inbox.ReevalFollowUp, 20: inbox.ReevalWithReply, 21: inbox.ReevalAfterReply}, closeToday)
	after := inbox.BuildGroupReevalPrompt("members", levelsOf(inbox.ReevalAfterReply, 21), closeToday)
	singleAfter := inbox.BuildReevalPrompt("好的，謝謝", inbox.ReevalAfterReply, closeToday)

	want := "Allowed decisions per member:\n" +
		`- advice 20: "unchanged", "update", "resolved", "todo", "track"` + "\n" +
		`- advice 21: "unchanged", "update", "resolved" (only when the other party merely closes the matter: thanks, OK, received)` + "\n" +
		`- advice 22: "unchanged", "update"` + "\n"
	if !strings.Contains(mixed, want) {
		t.Errorf("mixed:\n%s", mixed)
	}
	for name, prompt := range map[string]string{"group": after, "single": singleAfter} {
		if !strings.Contains(prompt, "only when the other party merely closes the matter") || strings.Contains(prompt, `"todo"`) || !strings.Contains(prompt, "Today is 2026-12-07") {
			t.Errorf("%s after a reply:\n%s", name, prompt)
		}
	}
}

// Feature: 擁有者承諾轉待辦的解析
//
//	Scenario: todo 決定帶 1–100 字的標題與可選日期，其他欄位必須為空；不是這一輪有擁有者回覆時，todo 與（沒回覆過時的）resolved 都被拒
//	  Given 各種模型輸出與允許等級
//	  When 解析單則與群組輸出
//	  Then 合法的得到標題（空白折成一個）與日期；不合法或不允許的回錯誤
//
// spectra-scenario: inbox-proactive-advice / Owner commitment becomes a todo
// spectra-scenario: inbox-proactive-advice / Counterpart cannot create a todo
// spectra-scenario: inbox-proactive-advice / Counterpart cannot close the matter
func Test_ReevalOutput_Todo(t *testing.T) {
	long := strings.Repeat("字", 101)
	tests := []struct {
		name      string
		body      string
		level     inbox.ReevalLevel
		wantTitle string
		wantDue   string
		wantErr   bool
	}{
		{"with a due date", `"decision":"todo","todo":{"title":" 重編 mock\n給 Paul ","due_date":"2026-12-08"}`, inbox.ReevalWithReply, "重編 mock 給 Paul", "2026-12-08", false},
		{"without a due date", `"decision":"todo","todo":{"title":"回報","due_date":null},"summary":"","facts":[]`, inbox.ReevalWithReply, "回報", "", false},
		{"exactly 100 characters", `"decision":"todo","todo":{"title":"` + strings.Repeat("字", 100) + `"}`, inbox.ReevalWithReply, strings.Repeat("字", 100), "", false},
		{"blank title", `"decision":"todo","todo":{"title":"  "}`, inbox.ReevalWithReply, "", "", true},
		{"title too long", `"decision":"todo","todo":{"title":"` + long + `"}`, inbox.ReevalWithReply, "", "", true},
		{"no todo object", `"decision":"todo"`, inbox.ReevalWithReply, "", "", true},
		{"bad date", `"decision":"todo","todo":{"title":"x","due_date":"明天"}`, inbox.ReevalWithReply, "", "", true},
		{"date with a time", `"decision":"todo","todo":{"title":"x","due_date":"2026-12-08 10:00"}`, inbox.ReevalWithReply, "", "", true},
		{"carries content", `"decision":"todo","todo":{"title":"x"},"summary":"改摘要"`, inbox.ReevalWithReply, "", "", true},
		{"after a reply only", `"decision":"todo","todo":{"title":"x"}`, inbox.ReevalAfterReply, "", "", true},
		{"follow-up only", `"decision":"todo","todo":{"title":"x"}`, inbox.ReevalFollowUp, "", "", true},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			single, singleErr := inbox.ParseReevalOutput(`{`+testCase.body+`}`, testCase.level)
			group, groupErr := inbox.ParseGroupReevalOutput(`{"assignments":[],"suggestions":[{"advice_id":20,`+testCase.body+`}]}`, []int64{20}, nil, levelsOf(testCase.level, 20))

			if testCase.wantErr {
				if singleErr == nil || groupErr == nil {
					t.Fatalf("accepted: %v %v", singleErr, groupErr)
				}
				return
			}
			if singleErr != nil || groupErr != nil || single.Todo == nil || len(group.Suggestions) != 1 || group.Suggestions[0].Todo == nil {
				t.Fatalf("single %+v (%v), group %+v (%v)", single, singleErr, group, groupErr)
			}
			for _, got := range []inbox.ReevalTodo{*single.Todo, *group.Suggestions[0].Todo} {
				if got.Title != testCase.wantTitle || got.DueDate != testCase.wantDue {
					t.Fatalf("todo %+v", got)
				}
			}
		})
	}
	if _, err := inbox.ParseReevalOutput(`{"decision":"resolved"}`, inbox.ReevalAfterReply); err != nil {
		t.Errorf("resolved after a reply: %v", err)
	}
	if _, err := inbox.ParseGroupReevalOutput(`{"assignments":[],"suggestions":[{"advice_id":20,"decision":"resolved"},{"advice_id":21,"decision":"resolved"}]}`, []int64{20, 21}, nil, map[int64]inbox.ReevalLevel{20: inbox.ReevalAfterReply, 21: inbox.ReevalFollowUp}); err == nil {
		t.Error("a member the owner never answered was resolved")
	}
	if got, err := inbox.ParseReevalOutput(`{"decision":"unchanged"}`, inbox.ReevalFollowUp); err != nil || got.Decision != inbox.ReevalUnchanged {
		t.Errorf("unchanged: %+v %v", got, err)
	}
}

// levelFor is the level of a case that only says whether the operator replied in this round.
func levelFor(replied bool) inbox.ReevalLevel {
	if replied {
		return inbox.ReevalWithReply
	}
	return inbox.ReevalFollowUp
}
