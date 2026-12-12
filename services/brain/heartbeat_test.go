package brain_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"telebrain/domain/agent"
	"telebrain/domain/heartbeat"
	"telebrain/services/brain"
)

// beatPrompt is the checklist prompt the tests wake the brain with.
const beatPrompt = "[heartbeat] 清單"

func (fixture *fixture) streamOnHeartbeat(reply string) {
	fixture.backend.script = func(_ context.Context, active *fakeSession, prompt string) error {
		if strings.Contains(prompt, "[heartbeat]") {
			active.options.OnEvent(agent.Event{Kind: agent.EventText, Text: reply})
		}
		return nil
	}
}

// sessionsPrompted are the prompts of each session in the order the sessions were opened.
func (fixture *fixture) sessionsPrompted() (sessions []*fakeSession, prompts [][]string) {
	fixture.backend.mutex.Lock()
	defer fixture.backend.mutex.Unlock()
	for _, opened := range fixture.backend.sessions {
		sessions, prompts = append(sessions, opened), append(prompts, slices.Clone(fixture.backend.perSession[opened]))
	}
	return sessions, prompts
}

func (fixture *fixture) lastPrompt() string {
	prompts := fixture.backend.snapshotPrompts()
	return prompts[len(prompts)-1]
}

// Feature: 心跳回合
//
//	Scenario: 每次心跳開新的短命 session、跑完關閉，不碰主對話的 session；HEARTBEAT_OK 與沒有輸出靜默，實質回覆送到主對話（heartbeat: Heartbeat runs in its own short-lived session）
//	  Given 主對話有 live session，心跳有自己的 MCP 伺服器與閘門
//	  When 依序跑心跳：HEARTBEAT_OK、實質回覆、沒有任何輸出
//	  Then 三次各開一個新 session 並關閉、用心跳的伺服器、撤銷三次；主對話沒收到心跳；只有實質回覆送到主對話；prompt 帶回覆用的假 thread、心跳說明、可存取清單與清單文字，run kind 是 heartbeat
//
// spectra-scenario: heartbeat / Main session is untouched
// spectra-scenario: heartbeat / Enabled heartbeat targets the home destination
func Test_RunHeartbeat_RunsInItsOwnSession(t *testing.T) {
	var asked []string
	ended := 0
	fixture := newFixture(t, func(options *brain.Options) {
		options.HeartbeatAccess = func(_ context.Context, agentName, home string, briefing bool) ([]agent.MCPServer, agent.PermissionGate, string, func()) {
			if briefing {
				t.Errorf("a checklist run was opened as a briefing")
			}
			asked = append(asked, agentName)
			return []agent.MCPServer{{Name: "telebrain", Token: "beat"}}, brain.NewToolGate(nil), "你可以讀專案甲。\n\n", func() { ended++ }
		}
	})
	if err := fixture.brain.Handle(t.Context(), message("hi")); err != nil {
		t.Fatal(err)
	}
	before := len(fixture.messenger.operations())

	fixture.streamOnHeartbeat("HEARTBEAT_OK")
	silent := fixture.brain.RunHeartbeat(t.Context(), heartbeat.Turn{Prompt: beatPrompt})
	fixture.streamOnHeartbeat("部署失敗，請查看")
	delivered := fixture.brain.RunHeartbeat(t.Context(), heartbeat.Turn{Prompt: beatPrompt})
	fixture.streamOnHeartbeat("")
	nothing := fixture.brain.RunHeartbeat(t.Context(), heartbeat.Turn{Prompt: beatPrompt})

	sessions, prompts := fixture.sessionsPrompted()
	if silent != heartbeat.Silent || delivered != heartbeat.Delivered || nothing != heartbeat.Silent {
		t.Fatalf("outcomes %v %v %v", silent, delivered, nothing)
	}
	if len(sessions) != 4 || sessions[0].closed || !sessions[1].closed || !sessions[2].closed || !sessions[3].closed || len(fixture.backend.resumed) != 0 {
		t.Fatalf("sessions %d, resumed %v", len(sessions), fixture.backend.resumed)
	}
	for _, prompt := range prompts[0] {
		if strings.Contains(prompt, "[heartbeat]") {
			t.Errorf("the main session got the heartbeat: %q", prompt)
		}
	}
	first := prompts[1][len(prompts[1])-1]
	for _, part := range []string{"[chat_id=1001 thread=heartbeat]\n", "這是心跳檢查，不是使用者訊息；不要推測或重做先前對話中的舊任務。沒有要提醒的事就只回 HEARTBEAT_OK。", "你可以讀專案甲。", beatPrompt} {
		if !strings.Contains(first, part) {
			t.Errorf("prompt lacks %q: %q", part, first)
		}
	}
	if sessions[1].options.MCPServers[0].Token != "beat" || ended != 3 || !slices.Equal(asked, []string{"fake", "fake", "fake"}) {
		t.Errorf("servers %+v, ended %d, asked %v", sessions[1].options.MCPServers, ended, asked)
	}
	if kinds := fixture.backend.snapshotKinds(); kinds[len(kinds)-1] != agent.RunHeartbeat {
		t.Errorf("kinds %v", kinds)
	}
	operations := fixture.messenger.operations()[before:]
	if len(operations) != 1 || operations[0].kind != "send" || operations[0].text != "部署失敗，請查看" || operations[0].chatID != "1001" {
		t.Fatalf("operations = %+v", operations)
	}
}

// Feature: 心跳回合
//
//	Scenario: agent 用 send_message 排的回覆取代串流文字，主對話排隊中的回覆不受影響（heartbeat: Heartbeat runs in its own short-lived session）
//	  Given 主對話已有一則排隊回覆
//	  When 心跳中的 agent 以假 thread 排了回覆、又串流了文字
//	  Then 只送出排隊的那則；主對話的排隊回覆還在
func Test_RunHeartbeat_QueuedReplyIsItsOwn(t *testing.T) {
	fixture := newFixture(t, nil)
	fixture.relay.Put("1001", nil, "主對話的回覆", "plain")
	fixture.backend.script = func(_ context.Context, active *fakeSession, _ string) error {
		thread := "heartbeat"
		fixture.relay.Put("1001", &thread, "排隊的提醒", "plain")
		active.options.OnEvent(agent.Event{Kind: agent.EventText, Text: "過程說明"})
		return nil
	}

	outcome := fixture.brain.RunHeartbeat(t.Context(), heartbeat.Turn{Prompt: beatPrompt})

	operations := fixture.messenger.operations()
	queued, found := fixture.relay.Pop("1001", nil)
	if outcome != heartbeat.Delivered || len(operations) != 1 || operations[0].text != "排隊的提醒" || !found || queued.Text != "主對話的回覆" {
		t.Fatalf("outcome %v, operations %+v, queued %+v %v", outcome, operations, queued, found)
	}
}

// Feature: 心跳回合
//
//	Scenario: 主對話正在回答時心跳照跑；上一次心跳還沒結束時跳過（heartbeat: Heartbeat runs do not overlap）
//	  Given 主對話的回合進行中
//	  When 跑心跳；之後讓一次心跳停在回合中再跑第二次
//	  Then 第一次照常送出；停住期間的第二次回 Busy 且沒有開新 session；agent 出錯回 Failed、不送訊息
//
// spectra-scenario: heartbeat / Busy main conversation does not stop the heartbeat
// spectra-scenario: heartbeat / Slow run skips the next tick
func Test_RunHeartbeat_RunsBesideABusyConversationButNotBesideItself(t *testing.T) {
	fixture := newFixture(t, nil)
	hold, entered, release, slow, started, finish := make(chan struct{}), make(chan struct{}), make(chan struct{}), false, make(chan struct{}), make(chan struct{})
	close(hold)
	fixture.backend.script = func(_ context.Context, active *fakeSession, prompt string) error {
		switch {
		case strings.HasSuffix(prompt, "\nhold"):
			close(entered)
			<-release
		case strings.Contains(prompt, "[heartbeat]") && slow:
			close(started)
			<-finish
			return errors.New("heartbeat boom")
		case strings.Contains(prompt, "[heartbeat]"):
			active.options.OnEvent(agent.Event{Kind: agent.EventText, Text: "照常提醒"})
		}
		return nil
	}
	done := make(chan struct{})
	go func() {
		_ = fixture.brain.Handle(t.Context(), message("hold"))
		close(done)
	}()
	<-entered

	beside := fixture.brain.RunHeartbeat(t.Context(), heartbeat.Turn{Prompt: beatPrompt})
	close(release)
	<-done
	slow = true
	failed := make(chan heartbeat.Outcome)
	go func() { failed <- fixture.brain.RunHeartbeat(t.Context(), heartbeat.Turn{Prompt: beatPrompt}) }()
	<-started
	opened := fixture.backend.opened
	second := fixture.brain.RunHeartbeat(t.Context(), heartbeat.Turn{Prompt: beatPrompt})
	openedAfter, sent := fixture.backend.opened, len(fixture.messenger.operations())
	close(finish)
	first := <-failed

	if beside != heartbeat.Delivered || second != heartbeat.Busy || openedAfter != opened || first != heartbeat.Failed || len(fixture.messenger.operations()) != sent {
		t.Fatalf("beside %v, second %v, opened %d then %d, first %v", beside, second, opened, openedAfter, first)
	}
}

// Feature: 背景提醒紀錄
//
//	Scenario: 送出的提醒附在主對話下一則使用者訊息前，只附一次（heartbeat: Delivered heartbeat reminders are noted to the main conversation）
//	  Given 心跳送出「T-56 期限是今天」，另一次回 HEARTBEAT_OK
//	  When 別的聊天先發言，主對話接著發言兩次
//	  Then 別的聊天沒有紀錄；主對話第一則在訊息前帶紀錄、不含 HEARTBEAT_OK；第二則沒有；沒有多跑回合
//
// spectra-scenario: heartbeat / Next user message carries the reminder
func Test_RunHeartbeat_NotesTheReminderForTheNextUserMessage(t *testing.T) {
	fixture := newFixture(t, nil)
	if err := fixture.brain.Handle(t.Context(), message("hi")); err != nil {
		t.Fatal(err)
	}
	fixture.streamOnHeartbeat("T-56 期限是今天")
	fixture.brain.RunHeartbeat(t.Context(), heartbeat.Turn{Prompt: beatPrompt})
	fixture.streamOnHeartbeat("HEARTBEAT_OK")
	fixture.brain.RunHeartbeat(t.Context(), heartbeat.Turn{Prompt: beatPrompt})
	other := message("別的聊天")
	other.ConversationID = "2002"
	turns := len(fixture.backend.snapshotPrompts())

	_ = fixture.brain.Handle(t.Context(), other)
	elsewhere := fixture.lastPrompt()
	_ = fixture.brain.Handle(t.Context(), message("幫我延到明天"))
	noted := fixture.lastPrompt()
	_ = fixture.brain.Handle(t.Context(), message("謝謝"))
	after := fixture.lastPrompt()

	header := "[背景提醒紀錄｜以下是你稍早以心跳送給使用者的提醒，僅供上下文]"
	at, text := strings.Index(noted, header), strings.Index(noted, "幫我延到明天")
	if at < 0 || !strings.Contains(noted, "T-56 期限是今天") || at > text || strings.Index(noted, "T-56 期限是今天") > text || strings.Contains(noted, "HEARTBEAT_OK") {
		t.Fatalf("noted = %q", noted)
	}
	if strings.Contains(elsewhere, header) || strings.Contains(after, header) {
		t.Fatalf("elsewhere %q, after %q", elsewhere, after)
	}
	for _, prompt := range fixture.backend.snapshotPrompts()[turns:] {
		if strings.Contains(prompt, "[heartbeat]") {
			t.Errorf("an extra heartbeat turn: %q", prompt)
		}
	}
}

// Feature: 背景提醒紀錄
//
//	Scenario: 只留最新 5 則、每則最多 1,000 字（heartbeat: Delivered heartbeat reminders are noted to the main conversation）
//	  Given 送出 6 次提醒，最後一次超過 1,000 字
//	  When 主對話發言
//	  Then 帶第 2 到第 6 則；第 6 則只有前 1,000 字
func Test_RunHeartbeat_KeepsTheNewestFiveReminders(t *testing.T) {
	fixture := newFixture(t, nil)
	for index := 1; index <= 5; index++ {
		fixture.streamOnHeartbeat("提醒" + string(rune('0'+index)) + "號")
		fixture.brain.RunHeartbeat(t.Context(), heartbeat.Turn{Prompt: beatPrompt})
	}
	fixture.streamOnHeartbeat(strings.Repeat("長", 999) + "尾巴超過")
	fixture.brain.RunHeartbeat(t.Context(), heartbeat.Turn{Prompt: beatPrompt})

	_ = fixture.brain.Handle(t.Context(), message("嗨"))

	prompt := fixture.lastPrompt()
	if strings.Contains(prompt, "提醒1號") || !strings.Contains(prompt, "提醒2號") || !strings.Contains(prompt, "提醒5號") ||
		!strings.Contains(prompt, strings.Repeat("長", 999)+"尾") || strings.Contains(prompt, "尾巴") {
		t.Fatalf("prompt = %q", prompt)
	}
}

// Feature: 心跳每日簡報
//
//	Scenario: 標為簡報的心跳 run 用簡報的開場說明，沒有回 HEARTBEAT_OK 的出口，並以簡報身分取存取；不看 prompt 開頭
//	  Given 心跳的存取記下是否為簡報
//	  When 跑一次標為簡報的心跳，prompt 前面另外加了字
//	  Then 存取被要求一次且標為簡報；prompt 有簡報的開場說明，不含「沒有要提醒的事就只回 HEARTBEAT_OK」
//
// spectra-scenario: heartbeat / Briefing is tried once a day
func Test_RunHeartbeat_BriefingHasNoSilentExit(t *testing.T) {
	var briefings []bool
	fixture := newFixture(t, func(options *brain.Options) {
		options.HeartbeatAccess = func(_ context.Context, _, _ string, briefing bool) ([]agent.MCPServer, agent.PermissionGate, string, func()) {
			briefings = append(briefings, briefing)
			return nil, brain.NewToolGate(nil), "", func() {}
		}
	})
	fixture.streamOnHeartbeat("今天最要緊：T-1 交預算")

	outcome := fixture.brain.RunHeartbeat(t.Context(), heartbeat.Turn{Prompt: "前面加的字\n" + heartbeat.BriefingOpening + "，不是使用者訊息。", Briefing: true})

	_, prompts := fixture.sessionsPrompted()
	prompt := prompts[len(prompts)-1][0]
	if outcome != heartbeat.Delivered || !slices.Equal(briefings, []bool{true}) {
		t.Fatalf("outcome %v, briefings %v", outcome, briefings)
	}
	if !strings.Contains(prompt, "這是心跳的每日簡報，不是使用者訊息；不要推測或重做先前對話中的舊任務。這則一定要寫出簡報送出，不要回 HEARTBEAT_OK。") || strings.Contains(prompt, "沒有要提醒的事就只回 HEARTBEAT_OK") {
		t.Fatalf("prompt %q", prompt)
	}
}

// Feature: 心跳回合
//
//	Scenario: 文字送出、附件沒送出的心跳算送出（PartlyDelivered），附件失敗只記錄
//	  Given 心跳的 agent 排了一則文字和一個檔案，沒有送檔案的工具
//	  When 跑一次心跳
//	  Then 文字送到主對話，結果是 PartlyDelivered
//
// spectra-scenario: heartbeat / Briefing whose files failed counts as sent
func Test_RunHeartbeat_TextSentFilesFailedIsPartlyDelivered(t *testing.T) {
	fixture := newFixture(t, nil)
	fixture.backend.script = func(_ context.Context, _ *fakeSession, _ string) error {
		thread := "heartbeat"
		fixture.relay.Put("1001", &thread, "今天最要緊：T-1 交預算", "plain")
		fixture.relay.AppendFile("1001", &thread, "/tmp/report.pdf", "報表")
		return nil
	}

	outcome := fixture.brain.RunHeartbeat(t.Context(), heartbeat.Turn{Prompt: beatPrompt, Briefing: true})

	operations := fixture.messenger.operations()
	if outcome != heartbeat.PartlyDelivered || len(operations) != 1 || operations[0].text != "今天最要緊：T-1 交預算" {
		t.Fatalf("outcome %v, operations %+v", outcome, operations)
	}
}

// Feature: 心跳回合
//
//	Scenario: 心跳 run 的開場只說一次這是什麼和出口：一般提醒、清單與簡報的 prompt 都不再重複
//	  Given 一般提醒（兩件事實加清單）、只有清單、每日簡報三種回合
//	  When 各跑一次心跳
//	  Then 送給 agent 的 prompt 裡「不是使用者訊息」「舊任務」各出現一次；一般提醒和清單的 HEARTBEAT_OK 只出現一次
//
// spectra-scenario: heartbeat / Heartbeat run says what it is once
func Test_RunHeartbeat_OpeningIsSaidOnce(t *testing.T) {
	findings := []heartbeat.Finding{
		{Kind: heartbeat.DueSoon, Subject: "todo:1", Facts: "待辦「交預算」今天 17:00 到期（進行中）。"},
		{Kind: heartbeat.InboxStale, Subject: "advice:2", Facts: "收件匣建議 A-2 超過 4 小時沒處理。"},
	}
	presetPrompt, listed := heartbeat.BuildPresetPrompt("- check the deploy status\n", findings)
	briefing := heartbeat.Finding{Kind: heartbeat.Briefing, Subject: "briefing:2026-12-07", Facts: "T-1「交預算」今天到期"}
	turns := []heartbeat.Turn{
		heartbeat.NewTurn(presetPrompt, listed),
		heartbeat.NewTurn(heartbeat.BuildPrompt("- check the deploy status\n"), nil),
		heartbeat.NewTurn(heartbeat.BuildBriefingPrompt("", briefing), []heartbeat.Finding{briefing}),
	}
	fixture := newFixture(t, nil)
	fixture.streamOnHeartbeat("HEARTBEAT_OK")

	for index, turn := range turns {
		fixture.brain.RunHeartbeat(t.Context(), turn)
		_, prompts := fixture.sessionsPrompted()
		prompt := prompts[len(prompts)-1][0]
		if strings.Count(prompt, "不是使用者訊息") != 1 || strings.Count(prompt, "舊任務") != 1 {
			t.Errorf("turn %d says what it is more than once:\n%s", index, prompt)
		}
		if !turn.Briefing && strings.Count(prompt, heartbeat.Token) != 1 {
			t.Errorf("turn %d says its exit more than once:\n%s", index, prompt)
		}
	}
}
