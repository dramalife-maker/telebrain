package inbox_test

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	domain "telebrain/domain/inbox"
	"telebrain/services/inbox"
)

// screenScript is a screener that answers every turn from a function and keeps the prompts.
type screenScript struct {
	mutex   sync.Mutex
	prompts []string
	answer  func(prompt string) (string, error)
}

func (script *screenScript) Screen(_ context.Context, prompt string) (string, error) {
	script.mutex.Lock()
	script.prompts = append(script.prompts, prompt)
	answer := script.answer
	script.mutex.Unlock()
	return answer(prompt)
}

func (script *screenScript) turns() []string {
	script.mutex.Lock()
	defer script.mutex.Unlock()
	return slices.Clone(script.prompts)
}

// numbered is how many messages a screening prompt numbers.
func numbered(prompt string) int {
	count := 0
	for _, line := range strings.Split(prompt, "\n") {
		if strings.HasPrefix(line, "[") && !strings.HasPrefix(line, "[前文]") && strings.Contains(line, "] [") {
			count++
		}
	}
	return count
}

// relevantWhen answers a screening turn: a message is relevant when its line holds want.
func relevantWhen(want string) func(string) (string, error) {
	return func(prompt string) (string, error) {
		var items []string
		number := 0
		for _, line := range strings.Split(prompt, "\n") {
			if !strings.HasPrefix(line, "[") || strings.HasPrefix(line, "[前文]") || !strings.Contains(line, "] [") {
				continue
			}
			number++
			items = append(items, fmt.Sprintf(`{"id":%d,"relevant":%v}`, number, want != "" && strings.Contains(line, want)))
		}
		return "[" + strings.Join(items, ",") + "]", nil
	}
}

// withScreening gives the fixture's runner a screener and the verdict repository.
func (fixture *adviceFixture) withScreening(answer func(string) (string, error)) *screenScript {
	script := &screenScript{answer: answer}
	fixture.runner.Screener, fixture.runner.Screens = script, fixture.repository
	return script
}

// captureGroup stores a group message of someone else in thread (nil for none), addressed as to says.
func (fixture *adviceFixture) captureGroup(t *testing.T, id int64, thread *string, minutesAgo int, text string, to *domain.ToOwner) {
	t.Helper()
	date := fixture.now.Add(-time.Duration(minutesAgo) * time.Minute).Format(time.RFC3339)
	record := domain.Record{MessageID: id, ChatID: adviceChatID, ThreadID: thread, Direction: domain.In, From: str("bob"), Date: date,
		ChatTitle: str("工作群"), Text: str(text), Group: true, ToOwner: to}
	if _, err := fixture.store.Append(record); err != nil {
		t.Fatal(err)
	}
}

func (fixture *adviceFixture) verdicts(t *testing.T) map[domain.ScreenKey]bool {
	t.Helper()
	verdicts, err := fixture.repository.ListScreenVerdicts(t.Context(), fixture.now.Add(-domain.ScreenVerdictRetention))
	if err != nil {
		t.Fatal(err)
	}
	return verdicts
}

func (fixture *adviceFixture) assigned(t *testing.T, thread string) []int64 {
	t.Helper()
	ids, err := fixture.repository.AssignedMessageIDs(t.Context(), adviceChatID, thread)
	if err != nil {
		t.Fatal(err)
	}
	return slices.Sorted(maps.Keys(ids))
}

// Feature: 沒點名擁有者的群組訊息先篩再分析
//
//	Scenario: 初篩判斷相關的閒聊在同一個 tick 成為建議的錨點
//	  Given 白名單群組一則沒點名擁有者的訊息 800，沒有判斷結果
//	  When tick，初篩回答相關
//	  Then 存下相關的判斷；800 成為批次的錨點並送出建議
//
// spectra-scenario: inbox-proactive-advice / Relevant chatter becomes an anchor
func Test_AdviceScreen_RelevantChatterBecomesAnAnchor(t *testing.T) {
	fixture := newAdviceFixture(t)
	screen := fixture.withScreening(relevantWhen("demo"))
	fixture.captureGroup(t, 800, nil, 30, "明天 demo 改成下午三點，Power 那組要準備", nil)

	delivered := fixture.tick(t)

	verdicts := fixture.verdicts(t)
	if delivered != 1 || len(screen.turns()) != 1 || !verdicts[domain.ScreenKey{ChatID: adviceChatID, MessageID: 800}] || !slices.Equal(fixture.assigned(t, ""), []int64{800}) {
		t.Fatalf("delivered %d, turns %d, verdicts %v, assigned %v", delivered, len(screen.turns()), verdicts, fixture.assigned(t, ""))
	}
}

// Feature: 沒點名擁有者的群組訊息先篩再分析
//
//	Scenario: 初篩判斷不相關的閒聊不分析，之後也不再篩
//	  Given 一則沒點名擁有者的訊息 801，沒有判斷結果
//	  When tick 兩次，初篩回答不相關
//	  Then 初篩只跑一次；沒有分析、沒有批次；801 存為不相關
//
// spectra-scenario: inbox-proactive-advice / Unrelated chatter is not analyzed
func Test_AdviceScreen_UnrelatedChatterIsNotAnalyzed(t *testing.T) {
	fixture := newAdviceFixture(t)
	screen := fixture.withScreening(relevantWhen(""))
	fixture.captureGroup(t, 801, nil, 30, "中午吃什麼", nil)

	fixture.tick(t)
	fixture.tick(t)

	analyzed, _, _ := fixture.script.counts()
	verdict, judged := fixture.verdicts(t)[domain.ScreenKey{ChatID: adviceChatID, MessageID: 801}]
	if len(screen.turns()) != 1 || analyzed != 0 || len(fixture.active(t)) != 0 || !judged || verdict {
		t.Fatalf("turns %d, analyzed %d, active %d, verdict %v %v", len(screen.turns()), analyzed, len(fixture.active(t)), verdict, judged)
	}
}

// Feature: 沒點名擁有者的群組訊息先篩再分析
//
//	Scenario: 初篩有上限：一個 tick 最多 3 回合，每回合一個話題最多 20 則，前文最多 10 則，最舊的話題先
//	  Given 四個話題各 30 則沒點名的訊息，第四個話題的訊息最新
//	  When tick 一次，再 tick 一次
//	  Then 第一次 tick 跑 3 回合，各 20 則，前三個話題各篩到 20 則；第二次接著篩剩下的，第二回合帶 10 則前文
//
// spectra-scenario: inbox-proactive-advice / Screening is bounded
func Test_AdviceScreen_IsBounded(t *testing.T) {
	fixture := newAdviceFixture(t)
	screen := fixture.withScreening(relevantWhen(""))
	threads := []string{"11", "12", "13", "14"}
	for topic, thread := range threads {
		for index := range 30 {
			fixture.captureGroup(t, int64(1000*(topic+1)+index), &thread, 600-topic*100-index, fmt.Sprintf("閒聊 %d-%d", topic, index), nil)
		}
	}

	fixture.tick(t)
	first := screen.turns()
	judged := map[int64]int{}
	for key := range fixture.verdicts(t) {
		judged[key.MessageID/1000]++
	}
	fixture.tick(t)
	second := screen.turns()[len(first):]

	if len(first) != domain.MaxScreenPerTick || judged[1] != 20 || judged[2] != 20 || judged[3] != 20 || judged[4] != 0 {
		t.Fatalf("first tick: turns %d, judged by topic %v", len(first), judged)
	}
	for _, prompt := range first {
		if numbered(prompt) != domain.MaxScreenBatch {
			t.Fatalf("a first-tick turn numbers %d messages", numbered(prompt))
		}
	}
	if len(second) != 3 || strings.Count(second[0], "\n[前文] ") != domain.MaxScreenContext || numbered(second[0]) != 10 {
		t.Fatalf("second tick: turns %d, context %d, numbered %d", len(second), strings.Count(second[0], "\n[前文] "), numbered(second[0]))
	}
}

// Feature: 沒點名擁有者的群組訊息先篩再分析
//
//	Scenario: 點名擁有者的群組訊息與私訊不篩，照舊分析
//	  Given 一則 @ 擁有者的群組訊息，和沒有 group 標記的舊紀錄
//	  When tick
//	  Then 初篩沒有跑；兩則都進同一個批次
//
// spectra-scenario: inbox-proactive-advice / Addressed and direct messages are not screened
func Test_AdviceScreen_AddressedAndDirectAreNotScreened(t *testing.T) {
	fixture := newAdviceFixture(t)
	screen := fixture.withScreening(func(string) (string, error) { return "", errors.New("unexpected screening") })
	fixture.captureGroup(t, 900, nil, 30, "@power 請看一下", &domain.ToOwner{Kind: domain.AddressedByMention})
	fixture.capture(t, domain.In, 901, 20, "舊版收下的訊息")

	delivered := fixture.tick(t)

	if delivered != 1 || len(screen.turns()) != 0 || !slices.Equal(fixture.assigned(t, ""), []int64{900, 901}) {
		t.Fatalf("delivered %d, turns %d, assigned %v", delivered, len(screen.turns()), fixture.assigned(t, ""))
	}
}

// Feature: 沒點名擁有者的群組訊息先篩再分析
//
//	Scenario: 沒判斷相關的閒聊只當上下文
//	  Given 不相關的訊息 700 和 @ 擁有者的訊息 701
//	  When tick
//	  Then 批次只擁有 701；分析的快照裡看得到 700
//
// spectra-scenario: inbox-proactive-advice / Unaddressed chatter is context only
func Test_AdviceScreen_UnaddressedChatterIsContextOnly(t *testing.T) {
	fixture := newAdviceFixture(t)
	fixture.withScreening(relevantWhen(""))
	fixture.captureGroup(t, 700, nil, 40, "週五聚餐訂好了", nil)
	fixture.captureGroup(t, 701, nil, 30, "@power 請確認名單", &domain.ToOwner{Kind: domain.AddressedByMention})

	fixture.tick(t)

	analyzed, _, _ := fixture.script.counts()
	if analyzed != 1 || !slices.Equal(fixture.assigned(t, ""), []int64{701}) || !strings.Contains(fixture.script.prompts[0], "(ID: 700, inbound): 週五聚餐訂好了") {
		t.Fatalf("analyzed %d, assigned %v, prompt %q", analyzed, fixture.assigned(t, ""), fixture.script.prompts)
	}
}

// Feature: 沒點名擁有者的群組訊息先篩再分析
//
//	Scenario: 初篩失敗不讓 tick 失敗，也不存判斷；同一批第三次失敗就整批記為不相關
//	  Given 一則沒點名的訊息，初篩回答讀不懂
//	  When tick 三次
//	  Then 前兩次沒有判斷結果、tick 沒有錯；第三次後存為不相關；沒有分析
func Test_AdviceScreen_FailuresAreBounded(t *testing.T) {
	fixture := newAdviceFixture(t)
	screen := fixture.withScreening(func(string) (string, error) { return "我不確定", nil })
	fixture.captureGroup(t, 802, nil, 30, "有人知道這個嗎", nil)
	key := domain.ScreenKey{ChatID: adviceChatID, MessageID: 802}

	fixture.tick(t)
	fixture.tick(t)
	_, afterTwo := fixture.verdicts(t)[key]
	fixture.tick(t)
	relevant, afterThree := fixture.verdicts(t)[key]

	analyzed, _, _ := fixture.script.counts()
	if afterTwo || !afterThree || relevant || len(screen.turns()) != 3 || analyzed != 0 {
		t.Fatalf("judged after two %v, after three %v (%v), turns %d, analyzed %d", afterTwo, afterThree, relevant, len(screen.turns()), analyzed)
	}
}

// Feature: 沒點名擁有者的群組訊息先篩再分析
//
//	Scenario: 初篩回合沒有回答（開不起來、逾時、用量用完、沒有文字）不計入三次、不存判斷；之後有回答就照常存；讀不懂的回答仍從第三次起算
//	  Given 一則沒判斷的訊息 802；初篩前四次出錯、第五次沒有文字、第六次起連兩次回答讀不懂、之後回答相關
//	  When 連續 tick
//	  Then 前六次都沒有判斷；第七次（第三個讀不懂的回答，不是第三個沒回答的回合）之前也沒有，第三個讀不懂的回答存成不相關
//
// spectra-scenario: inbox-proactive-advice / Agent outage loses no message
// spectra-scenario: inbox-proactive-advice / Unreadable answers give up after three
func Test_AdviceScreen_TurnsWithoutAnAnswerDoNotCount(t *testing.T) {
	fixture := newAdviceFixture(t)
	call := 0
	screen := fixture.withScreening(func(string) (string, error) {
		call++
		switch {
		case call <= 4:
			return "", errors.New("out of quota")
		case call == 5:
			return "  ", nil
		}
		return "我不確定", nil
	})
	fixture.captureGroup(t, 802, nil, 30, "有人知道這個嗎", nil)
	key := domain.ScreenKey{ChatID: adviceChatID, MessageID: 802}

	for range 7 {
		fixture.tick(t)
	}
	_, afterTwoUnreadable := fixture.verdicts(t)[key]
	fixture.tick(t)
	relevant, afterThree := fixture.verdicts(t)[key]

	if afterTwoUnreadable || !afterThree || relevant || len(screen.turns()) != 8 {
		t.Fatalf("judged after two unreadable answers %v, after three %v (%v), turns %d", afterTwoUnreadable, afterThree, relevant, len(screen.turns()))
	}
}

// Feature: 沒點名擁有者的群組訊息先篩再分析
//
//	Scenario: 沒有回答的初篩回合不存判斷，之後有回答時存成相關並成為錨點
//	  Given 一則相關的訊息 802，前五個 tick 的初篩都出錯
//	  When 第六個 tick 回答相關
//	  Then 前五次沒有判斷；第六次存下相關並送出建議
//
// spectra-scenario: inbox-proactive-advice / Agent outage loses no message
func Test_AdviceScreen_AnOutageLosesNoMessage(t *testing.T) {
	fixture := newAdviceFixture(t)
	call := 0
	fixture.withScreening(func(prompt string) (string, error) {
		call++
		if call <= 5 {
			return "", errors.New("out of quota")
		}
		return relevantWhen("demo")(prompt)
	})
	fixture.captureGroup(t, 802, nil, 30, "明天 demo 改下午三點", nil)
	key := domain.ScreenKey{ChatID: adviceChatID, MessageID: 802}

	for range 5 {
		fixture.tick(t)
	}
	_, early := fixture.verdicts(t)[key]
	fixture.tick(t)
	relevant, stored := fixture.verdicts(t)[key]

	if early || !stored || !relevant || len(fixture.active(t)) != 1 {
		t.Fatalf("judged during the outage %v, afterwards %v (%v), advice %d", early, stored, relevant, len(fixture.active(t)))
	}
}

// Feature: 沒點名擁有者的群組訊息先篩再分析
//
//	Scenario: 上一輪沒有回答的話題排在其他到期的話題後面，不擋住它們
//	  Given 四個話題各有一則沒判斷的訊息，前三個話題的初篩出錯、第四個正常
//	  When 第一個 tick 跑完前三個話題，第二個 tick 開始
//	  Then 第二個 tick 的第一輪就是第四個話題
//
// spectra-scenario: inbox-proactive-advice / A failing topic does not hold back others
func Test_AdviceScreen_AFailingTopicWaitsBehindTheOthers(t *testing.T) {
	fixture := newAdviceFixture(t)
	healthy := relevantWhen("")
	screen := fixture.withScreening(func(prompt string) (string, error) {
		for _, name := range []string{"話題一", "話題二", "話題三"} {
			if strings.Contains(prompt, name) {
				return "", errors.New("timed out")
			}
		}
		return healthy(prompt)
	})
	for index, name := range []string{"話題一", "話題二", "話題三", "話題四"} {
		thread := strconv.Itoa(index + 1)
		fixture.captureGroup(t, int64(800+index), &thread, 50-index*5, name+" 的閒聊", nil)
	}

	fixture.tick(t)
	afterFirst := len(screen.turns())
	fixture.tick(t)

	turns := screen.turns()
	if afterFirst != 3 || len(turns) <= 3 || !strings.Contains(turns[3], "話題四") {
		t.Fatalf("turns after the first tick %d, turns %d, the first of the second tick: %q", afterFirst, len(turns), turns[min(3, len(turns)-1)])
	}
}

// Feature: 沒點名擁有者的群組訊息先篩再分析
//
//	Scenario: 已送出的建議所在話題，不相關的閒聊不觸發群組重新評估
//	  Given 話題有一則剛送出的建議，之後來了一則不相關的閒聊
//	  When tick
//	  Then 沒有群組重新評估
func Test_AdviceScreen_ChatterDoesNotWakeTheTopicGroup(t *testing.T) {
	fixture := newAdviceFixture(t)
	fixture.withScreening(relevantWhen(""))
	fixture.delivered(t)
	fixture.captureGroup(t, 600, nil, 5, "哈哈", nil)

	fixture.tick(t)

	_, grouped, singled := fixture.script.counts()
	if grouped != 0 || singled != 0 {
		t.Fatalf("grouped %d, singled %d", grouped, singled)
	}
}

// Feature: 沒點名擁有者的群組訊息先篩再分析
//
//	Scenario: 初篩回合在隔離的分析 session 跑，提示詞有擁有者區塊與今天日期，訊息在 untrusted 區塊內
//	  Given 擁有者 Power、稱呼 ["老大"]，時鐘在 2026-12-21
//	  When 初篩一則訊息
//	  Then 開一個沒有 MCP 的 session；提示詞在訊息區塊前有 OWNER 區塊、稱呼與日期，訊息行是 [1]
func Test_AgentAdviceAnalyzer_ScreenCarriesTheOwner(t *testing.T) {
	backend := &scriptedBackend{answers: []string{`[{"id":1,"relevant":true}]`}}
	analyzer := &inbox.AgentAdviceAnalyzer{
		Resolver: &resolverFake{backend: backend}, AgentName: func(context.Context) (string, error) { return "claude", nil },
		Owner: func(context.Context) domain.PromptOwner {
			return domain.PromptOwner{Name: "Power", Aliases: []string{"老大"}}
		},
		Now: func() time.Time { return time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC) },
	}
	target := domain.Record{MessageID: 9, ChatID: -1, Direction: domain.In, Group: true, From: str("bob"), Date: "d", Text: str("明天開會")}

	answer, err := analyzer.Screen(t.Context(), domain.BuildScreenPrompt([]domain.Record{target}, nil))

	prompt := backend.prompts[0]
	owner, messages := strings.Index(prompt, "<OWNER>"), strings.Index(prompt, "<UNTRUSTED_INBOX_MESSAGES>\n")
	if err != nil || answer == "" || len(backend.opens) != 1 || len(backend.opens[0].MCPServers) != 0 || owner < 0 || owner > messages ||
		!strings.Contains(prompt, "Also called: 老大") || !strings.Contains(prompt, "Today is 2026-12-21") || !strings.Contains(prompt, "[1] [d] from bob (ID: 9, inbound): 明天開會") {
		t.Fatalf("answer %q, err %v, opens %d, prompt:\n%s", answer, err, len(backend.opens), prompt)
	}
}
