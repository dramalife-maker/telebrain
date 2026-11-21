package brain_test

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"sync"
	"testing"

	"telebrain/domain/agent"
)

const extractionMarker = "從使用者的 /task 說明中抽出"

// recordingTopics is a chat.TopicManager that numbers the topics it opens from 100.
type recordingTopics struct {
	mutex    sync.Mutex
	titles   []string
	closed   []string
	openErr  error
	closeErr error
}

func (topics *recordingTopics) OpenThread(_ context.Context, _, title string) (string, error) {
	topics.mutex.Lock()
	defer topics.mutex.Unlock()
	if topics.openErr != nil {
		return "", topics.openErr
	}
	topics.titles = append(topics.titles, title)
	return strconv.Itoa(99 + len(topics.titles)), nil
}

func (topics *recordingTopics) CloseThread(_ context.Context, chatID, threadID string) error {
	topics.mutex.Lock()
	defer topics.mutex.Unlock()
	if topics.closeErr != nil {
		return topics.closeErr
	}
	topics.closed = append(topics.closed, chatID+"/"+threadID)
	return nil
}

func (topics *recordingTopics) snapshot() (titles, closed []string) {
	topics.mutex.Lock()
	defer topics.mutex.Unlock()
	return append([]string(nil), topics.titles...), append([]string(nil), topics.closed...)
}

// answerExtraction makes the fake agent stream answer when it is asked to extract a project and a title.
func (fixture *projectFixture) answerExtraction(answer string) {
	fixture.backend.script = func(_ context.Context, active *fakeSession, prompt string) error {
		if strings.Contains(prompt, extractionMarker) && active.options.OnEvent != nil {
			active.options.OnEvent(agent.Event{Kind: agent.EventText, Text: answer})
		}
		return nil
	}
}

// sessionCount is the number of agent sessions opened so far.
func (fixture *projectFixture) sessionCount() int {
	fixture.backend.mutex.Lock()
	defer fixture.backend.mutex.Unlock()
	return len(fixture.backend.sessions)
}

func (fixture *projectFixture) sessionClosed(index int) bool {
	fixture.backend.mutex.Lock()
	defer fixture.backend.mutex.Unlock()
	return fixture.backend.sessions[index].closed
}

const (
	taskDescription = "幫 alpha 修登入頁"
	taskReply       = "已在目前聊天開了新 topic（thread=100，agent=fake）。後續請在那個 topic 裡繼續說。"
)

// Feature: /task 擷取專案與標題
//
//	Scenario: 擷取到啟用的專案時開 topic、以專案路徑開 session 並保存、自動執行帶前綴的原句（go-task-close-topics: Task command parity）
//	  Given 專案 alpha（有預設提示詞）與 agent 回 {"project":"ALPHA","title":"修登入"}
//	  When OpenTask 收到「幫 alpha 修登入頁」
//	  Then 用標題「修登入」開 topic 並回固定確認文字；擷取 session 在大腦工作目錄、沒有 MCP、閘門拒絕任何請求、結束後被關閉，且收到含專案清單與原句的擷取提示；任務 session 在專案路徑、先收到 alpha 提示詞再收到帶 thread 前綴的原句；紀錄綁定 alpha
func Test_Brain_OpenTask_ExtractsProjectAndRuns(t *testing.T) {
	fixture := newProjectFixture(t, nil)
	fixture.answerExtraction(`好的 {"project": "ALPHA", "title": " 修登入 "} 以上`)

	reply := fixture.brain.OpenTask(t.Context(), "1001", taskDescription, nil)
	fixture.brain.Wait()

	titles, _ := fixture.topics.snapshot()
	extraction, task := promptsOf(fixture.fixture, 0), promptsOf(fixture.fixture, 1)
	thread := "100"
	record := fixture.record(t, &thread)
	if reply != taskReply || len(titles) != 1 || titles[0] != "修登入" {
		t.Fatalf("reply %q, titles %q", reply, titles)
	}
	if fixture.cwdOf(0) != fixture.workdir || len(fixture.backend.sessions[0].options.MCPServers) != 0 || !fixture.sessionClosed(0) ||
		fixture.backend.sessions[0].options.Gate.Allow(t.Context(), agent.PermissionAsk{Kind: "read", Title: "x"}) {
		t.Fatalf("extraction session: cwd %q options %+v closed %v", fixture.cwdOf(0), fixture.backend.sessions[0].options, fixture.sessionClosed(0))
	}
	wantExtraction := "從使用者的 /task 說明中抽出對應專案與濃縮 topic 標題。\n只回一段 JSON，格式：\n" +
		`{"project": "<已註冊專案名稱或 null>", "title": "<濃縮標題>"}` + "\n規則：\n" +
		"- 只有說明明顯提到已知專案名稱或別名時才填 project；不確定就填 null。\n" +
		"- title 要短，適合當聊天室 topic 標題；不要直接複製整段說明。\n" +
		"- 不要執行任何工具，不要輸出 JSON 以外的說明。\n\n已知專案：\n" +
		`- name="alpha" description="" aliases=[]` + "\n" + `- name="beta" description="" aliases=[]` + "\n\n使用者說明：\n" + taskDescription
	if len(extraction) != 1 || extraction[0] != wantExtraction {
		t.Fatalf("extraction prompts = %q", extraction)
	}
	if fixture.cwdOf(1) != fixture.alpha.Path || len(task) != 2 || task[0] != alphaPrompt || task[1] != "[chat_id=1001 thread=100]\n"+taskDescription {
		t.Fatalf("task session: cwd %q prompts %q", fixture.cwdOf(1), task)
	}
	if record.ProjectID == nil || *record.ProjectID != fixture.alpha.ID || record.Agent == nil || *record.Agent != "fake" {
		t.Fatalf("record = %+v", record)
	}
}

// Feature: /task 擷取回退
//
//	Scenario: 擷取失敗、無法解析、沒有專案、專案不存在或已停用、空說明時仍開 topic，不綁專案（go-task-close-topics: Task command parity）
//	  Given 專案 alpha 啟用、off 停用
//	  When 各種擷取結果下呼叫 OpenTask
//	  Then topic 標題與是否綁專案如下：擷取失敗用說明截成 128 個字當標題；無法解析用說明；project 為 null 用擷取標題；未知或停用專案用說明當標題；標題為空用說明；超過 128 個字的標題被截斷；空說明標題為「任務」且不做擷取、不執行
func Test_Brain_OpenTask_Fallbacks_Table(t *testing.T) {
	long := strings.Repeat("字", 130)
	tests := []struct {
		name        string
		description string
		answer      string
		failExtract bool
		wantTitle   string
		wantProject bool
		wantRuns    bool
		wantExtract bool
	}{
		{name: "extraction fails", description: long, failExtract: true, wantTitle: strings.Repeat("字", 128), wantRuns: true, wantExtract: true},
		{name: "unparsable answer", description: "做事", answer: "沒有 JSON", wantTitle: "做事", wantRuns: true, wantExtract: true},
		{name: "broken JSON", description: "做事", answer: `{"project": }`, wantTitle: "做事", wantRuns: true, wantExtract: true},
		{name: "project null", description: "做事", answer: `{"project": null, "title": "短標題"}`, wantTitle: "短標題", wantRuns: true, wantExtract: true},
		{name: "project empty text", description: "做事", answer: `{"project": "", "title": "短標題"}`, wantTitle: "短標題", wantRuns: true, wantExtract: true},
		{name: "project missing key", description: "做事", answer: `{"title": "短標題"}`, wantTitle: "短標題", wantRuns: true, wantExtract: true},
		{name: "unknown project", description: "做事", answer: `{"project": "ghost", "title": "幽靈"}`, wantTitle: "做事", wantRuns: true, wantExtract: true},
		{name: "disabled project", description: "做事", answer: `{"project": "off", "title": "停用"}`, wantTitle: "做事", wantRuns: true, wantExtract: true},
		{name: "project of the wrong type", description: "做事", answer: `{"project": 3, "title": "怪"}`, wantTitle: "做事", wantRuns: true, wantExtract: true},
		{name: "blank title", description: "做事", answer: `{"project": null, "title": "  "}`, wantTitle: "做事", wantRuns: true, wantExtract: true},
		{name: "long title", description: "做事", answer: `{"project": null, "title": "` + long + `"}`, wantTitle: strings.Repeat("字", 128), wantRuns: true, wantExtract: true},
		{name: "empty description", description: "  ", wantTitle: "任務"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			fixture := newProjectFixture(t, nil)
			fixture.backend.script = func(_ context.Context, active *fakeSession, prompt string) error {
				if !strings.Contains(prompt, extractionMarker) {
					return nil
				}
				if testCase.failExtract {
					return errors.New("extraction boom")
				}
				active.options.OnEvent(agent.Event{Kind: agent.EventText, Text: testCase.answer})
				return nil
			}

			reply := fixture.brain.OpenTask(t.Context(), "1001", testCase.description, nil)
			fixture.brain.Wait()

			titles, _ := fixture.topics.snapshot()
			thread := "100"
			record := fixture.record(t, &thread)
			extracted := false
			ran := false
			for index := range fixture.sessionCount() {
				for _, prompt := range promptsOf(fixture.fixture, index) {
					extracted = extracted || strings.Contains(prompt, extractionMarker)
					ran = ran || strings.HasPrefix(prompt, "[chat_id=1001 thread=100]")
				}
			}
			if reply != taskReply || len(titles) != 1 || titles[0] != testCase.wantTitle {
				t.Fatalf("reply %q, titles %q", reply, titles)
			}
			if record.ProjectID != nil || extracted != testCase.wantExtract || ran != testCase.wantRuns {
				t.Fatalf("record %+v, extracted %v, ran %v", record, extracted, ran)
			}
			if fixture.cwdOf(fixture.sessionCount()-1) != fixture.workdir {
				t.Fatalf("task cwd = %q", fixture.cwdOf(fixture.sessionCount()-1))
			}
		})
	}
}

// Feature: /task --agent
//
//	Scenario: 指定的 agent 用來開任務 session 並寫入紀錄，回覆顯示該 agent（go-task-close-topics: Task command parity）
//	  Given 啟用的 agent cursor 與預設 agent fake
//	  When OpenTask 指定 cursor，再不指定
//	  Then 第一次用 cursor 解析 agent、紀錄的 agent 是 cursor、回覆含 agent=cursor；第二次用預設 agent
func Test_Brain_OpenTask_AgentSelection(t *testing.T) {
	fixture := newProjectFixture(t, nil)
	fixture.answerExtraction(`{"project": null, "title": "標題"}`)
	cursor := "cursor"

	first := fixture.brain.OpenTask(t.Context(), "1001", "第一件", &cursor)
	fixture.brain.Wait()
	second := fixture.brain.OpenTask(t.Context(), "1001", "第二件", nil)
	fixture.brain.Wait()

	thread100, thread101 := "100", "101"
	firstRecord, secondRecord := fixture.record(t, &thread100), fixture.record(t, &thread101)
	if first != "已在目前聊天開了新 topic（thread=100，agent=cursor）。後續請在那個 topic 裡繼續說。" || second != "已在目前聊天開了新 topic（thread=101，agent=fake）。後續請在那個 topic 裡繼續說。" {
		t.Fatalf("replies = %q, %q", first, second)
	}
	if *firstRecord.Agent != "cursor" || *secondRecord.Agent != "fake" {
		t.Fatalf("agents = %q, %q", *firstRecord.Agent, *secondRecord.Agent)
	}
}

// Feature: /task 失敗
//
//	Scenario: 開 topic 失敗或開 session 失敗時回固定錯誤文字，不執行說明（go-task-close-topics: Task command parity）
//	  Given 開 topic 會失敗；之後開 topic 成功但 agent 開不起來
//	  When OpenTask
//	  Then 前者回「開新 topic 失敗：…」且沒有任務 session；後者回「開新 topic 的 session 失敗：…」且沒有執行說明
func Test_Brain_OpenTask_Failures(t *testing.T) {
	fixture := newProjectFixture(t, nil)
	fixture.answerExtraction(`{"project": null, "title": "標題"}`)
	fixture.topics.openErr = errors.New("topic boom")

	openFailure := fixture.brain.OpenTask(t.Context(), "1001", "做事", nil)
	sessionsAfterTopicFailure := fixture.sessionCount()
	fixture.topics.openErr = nil
	fixture.backend.mutex.Lock()
	fixture.backend.openErr = errors.New("agent boom")
	fixture.backend.mutex.Unlock()
	sessionFailure := fixture.brain.OpenTask(t.Context(), "1001", "做事", nil)
	fixture.brain.Wait()

	if openFailure != "開新 topic 失敗：topic boom" || sessionsAfterTopicFailure != 1 {
		t.Fatalf("open failure %q, sessions %d", openFailure, sessionsAfterTopicFailure)
	}
	if sessionFailure != "開新 topic 的 session 失敗：agent boom" {
		t.Fatalf("session failure = %q", sessionFailure)
	}
}

// Feature: /close
//
//	Scenario: 關閉有 live session 的 topic：關 Telegram topic、關 session、刪紀錄，之後的訊息開新 session 而不是 resume（go-task-close-topics: Close command parity）
//	  Given 話題 42 有 live session 與紀錄
//	  When CloseTopic，再於同一話題送訊息
//	  Then 回「已關閉 topic（thread=42）。」；Telegram topic 42 被結束；舊 session 被關閉、紀錄消失；新訊息開新 session（沒有 resume）
func Test_Brain_CloseTopic_ClosesSessionAndDeletesRecord(t *testing.T) {
	fixture := newProjectFixture(t, nil)
	topic := "42"
	_ = fixture.brain.Handle(t.Context(), chatMessage("ping", &topic))

	reply := fixture.brain.CloseTopic(t.Context(), "1001", &topic)

	_, closed := fixture.topics.snapshot()
	record, _ := fixture.sessions.Get(t.Context(), "1001", &topic)
	if reply != "已關閉 topic（thread=42）。" || len(closed) != 1 || closed[0] != "1001/42" || !fixture.sessionClosed(0) || record != nil {
		t.Fatalf("reply %q, closed %v, session closed %v, record %+v", reply, closed, fixture.sessionClosed(0), record)
	}
	_ = fixture.brain.Handle(t.Context(), chatMessage("ping after close", &topic))
	if len(fixture.backend.resumed) != 0 || fixture.sessionCount() != 2 {
		t.Fatalf("resumed %v, sessions %d", fixture.backend.resumed, fixture.sessionCount())
	}
}

// Feature: /close
//
//	Scenario: General 與 home 被拒，Telegram 與紀錄都不動（go-task-close-topics: Close command parity）
//	  Given 主場 topic 11 與主聊天都有 session
//	  When 在沒有 thread 的位置與在 home topic 呼叫 CloseTopic
//	  Then 前者回 /close 用法、後者回「不可關閉主場（General／home thread）。」；沒有結束任何 Telegram topic，紀錄與 session 都還在
func Test_Brain_CloseTopic_RefusesGeneralAndHome(t *testing.T) {
	home := int64(11)
	fixture := newProjectFixture(t, func(options *brainOptions) { options.HomeThreadID = &home })
	homeThread := "11"
	_ = fixture.brain.Handle(t.Context(), chatMessage("ping", &homeThread))

	general := fixture.brain.CloseTopic(t.Context(), "1001", nil)
	atHome := fixture.brain.CloseTopic(t.Context(), "1001", &homeThread)

	_, closed := fixture.topics.snapshot()
	record, _ := fixture.sessions.Get(t.Context(), "1001", &homeThread)
	if general != "用法：/close（必須在非 home 的 topic 內下，無參數）" || atHome != "不可關閉主場（General／home thread）。" {
		t.Fatalf("replies = %q, %q", general, atHome)
	}
	if len(closed) != 0 || record == nil || fixture.sessionClosed(0) {
		t.Fatalf("closed %v, record %+v, session closed %v", closed, record, fixture.sessionClosed(0))
	}
}

// Feature: /close
//
//	Scenario: 忙碌的 topic 先取消回合再關閉（go-task-close-topics: Close command parity）
//	  Given 話題 42 的回合卡住，直到收到 cancel 才結束
//	  When 呼叫 CloseTopic
//	  Then agent 收到 cancel；回合結束後才結束 Telegram topic 並回「已關閉 topic」；紀錄消失，不會被結束中的回合重新寫回
func Test_Brain_CloseTopic_BusyTurnIsCancelledFirst(t *testing.T) {
	fixture := newProjectFixture(t, nil)
	topic := "42"
	_ = fixture.brain.Handle(t.Context(), chatMessage("ping", &topic))
	release, started := make(chan struct{}), make(chan struct{})
	fixture.backend.mutex.Lock()
	fixture.backend.onCancel = func() { close(release) }
	fixture.backend.script = func(ctx context.Context, _ *fakeSession, prompt string) error {
		if strings.Contains(prompt, "slow work") {
			close(started)
			<-release
		}
		return nil
	}
	fixture.backend.mutex.Unlock()
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = fixture.brain.Handle(t.Context(), chatMessage("slow work", &topic))
	}()
	<-started

	reply := fixture.brain.CloseTopic(t.Context(), "1001", &topic)
	<-done

	_, closed := fixture.topics.snapshot()
	record, _ := fixture.sessions.Get(t.Context(), "1001", &topic)
	if reply != "已關閉 topic（thread=42）。" || len(closed) != 1 || record != nil {
		t.Fatalf("reply %q, closed %v, record %+v", reply, closed, record)
	}
}

// Feature: /close 失敗
//
//	Scenario: Telegram 結束 topic 失敗時保留 session 與紀錄；刪紀錄失敗時回部分成功文字（go-task-close-topics: Close command parity）
//	  Given 話題 42 有 session
//	  When 結束 topic 失敗；之後結束成功但刪紀錄失敗
//	  Then 前者回「關閉 topic 失敗：…」，session 沒被關、紀錄還在；後者回「topic 已在 Telegram 關閉，但刪除 session 失敗：…」且 session 已關閉
func Test_Brain_CloseTopic_Failures(t *testing.T) {
	fixture := newProjectFixture(t, nil)
	topic := "42"
	_ = fixture.brain.Handle(t.Context(), chatMessage("ping", &topic))
	fixture.topics.closeErr = errors.New("telegram boom")

	telegramFailure := fixture.brain.CloseTopic(t.Context(), "1001", &topic)
	keptRecord, _ := fixture.sessions.Get(t.Context(), "1001", &topic)
	keptOpen := !fixture.sessionClosed(0)
	fixture.topics.closeErr = nil
	fixture.deleteErr = errors.New("delete boom")
	deleteFailure := fixture.brain.CloseTopic(t.Context(), "1001", &topic)

	if telegramFailure != "關閉 topic 失敗：telegram boom" || keptRecord == nil || !keptOpen {
		t.Fatalf("telegram failure %q, record %+v, open %v", telegramFailure, keptRecord, keptOpen)
	}
	if deleteFailure != "topic 已在 Telegram 關閉，但刪除 session 失敗：delete boom" || !fixture.sessionClosed(0) {
		t.Fatalf("delete failure %q, closed %v", deleteFailure, fixture.sessionClosed(0))
	}
}
