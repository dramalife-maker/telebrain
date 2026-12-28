package brain_test

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"telebrain/domain/agent"
	"telebrain/domain/chat"
	"telebrain/domain/studio"
	"telebrain/domain/untrusted"
	"telebrain/services/brain"
)

// studioNotices are the notices of a studio the brain has not been given.
type studioNotices struct {
	mutex   sync.Mutex
	pending []studio.Notice
	marked  []int64
	// markedAt are the times given with the successful Marks, in the same order as marked.
	markedAt []time.Time
	// failMarks makes the next that many Marks fail.
	failMarks int
}

func (notices *studioNotices) Pending(context.Context) ([]studio.Notice, error) {
	notices.mutex.Lock()
	defer notices.mutex.Unlock()
	return append([]studio.Notice(nil), notices.pending...), nil
}

func (notices *studioNotices) Mark(_ context.Context, id int64, at time.Time) (bool, error) {
	notices.mutex.Lock()
	defer notices.mutex.Unlock()
	if notices.failMarks > 0 {
		notices.failMarks--
		return false, errors.New("mark failed")
	}
	for index, notice := range notices.pending {
		if notice.Event.ID == id {
			notices.pending = append(notices.pending[:index], notices.pending[index+1:]...)
			notices.marked = append(notices.marked, id)
			notices.markedAt = append(notices.markedAt, at)
			return true, nil
		}
	}
	return false, nil
}

func (notices *studioNotices) add(id int64, studioID int64, name, conclusion string) {
	report := studio.Report{Conclusion: conclusion, Summary: "摘要"}.JSON()
	notices.mutex.Lock()
	defer notices.mutex.Unlock()
	notices.pending = append(notices.pending, studio.Notice{StudioName: name, Event: studio.Event{ID: id, StudioID: studioID, Kind: studio.EventReport, Summary: conclusion, ReportJSON: &report, Notify: true}})
}

// addForTask adds the report notice of task taskID, titled title, of studio studioID.
func (notices *studioNotices) addForTask(id, studioID int64, name string, taskID int64, title string) {
	notices.add(id, studioID, name, "結論")
	notices.mutex.Lock()
	defer notices.mutex.Unlock()
	last := &notices.pending[len(notices.pending)-1]
	last.TaskTitle, last.Event.TaskID = untrusted.Of(title), &taskID
}

// addHandover adds the notice of a handover the PM handled as detail says.
func (notices *studioNotices) addHandover(id, studioID int64, name string, detail studio.HandoverDetail) {
	text := detail.JSON()
	notices.mutex.Lock()
	defer notices.mutex.Unlock()
	notices.pending = append(notices.pending, studio.Notice{StudioName: name, Event: studio.Event{ID: id, StudioID: studioID, Kind: studio.EventHandover, Summary: studio.HandoverSummary(detail), DetailJSON: &text, Notify: true}})
}

func studioFixture(t *testing.T) (*fixture, *studioNotices) {
	t.Helper()
	notices := &studioNotices{}
	return newFixture(t, func(options *brain.Options) {
		options.Studios = brain.StudioNotices{Pending: notices, Marker: notices}
	}), notices
}

func (fixture *fixture) studioPrompts() []string {
	var prompts []string
	for _, prompt := range fixture.backend.snapshotPrompts() {
		if strings.HasPrefix(prompt, "[系統通知｜工作室") {
			prompts = append(prompts, prompt)
		}
	}
	return prompts
}

// Feature: 工作室通知
//
//	Scenario: 主對話的 session 閒置時立即依序收到未送達的通知（沒有佔位訊息，不是擁有者的回合），每則的回覆送成自己的一則訊息後記為已送達；回合記為 studio_result 並帶工作室；再通知一次不重複
//	  Given 主對話已有 live session；兩則未送達的工作室通知
//	  When 通知大腦兩次
//	  Then agent 依序收到兩則通知 prompt；兩則都標為已送達；送出兩則訊息、沒有編輯或刪除；回合不是擁有者的；用途是 studio_result 且帶工作室 W-3「整理」；第二次通知沒有重複
//
// spectra-scenario: studios / Report hands the task to the owner
func Test_DeliverStudio_IdleSessionGetsTheNoticesSilently(t *testing.T) {
	fixture, notices := studioFixture(t)
	var refs []agent.StudioRef
	var mutex sync.Mutex
	ownerTurns := 0
	fixture.backend.script = func(ctx context.Context, _ *fakeSession, prompt string) error {
		if ref, ok := agent.StudioRefOf(ctx); ok && strings.HasPrefix(prompt, "[系統通知｜工作室") {
			mutex.Lock()
			refs = append(refs, ref)
			if fixture.brain.OwnerTurn() != 0 {
				ownerTurns++
			}
			mutex.Unlock()
		}
		return nil
	}
	if err := fixture.brain.Handle(t.Context(), message("hi")); err != nil {
		t.Fatal(err)
	}
	operations := len(fixture.messenger.operations())
	notices.add(41, 3, "整理", "第一份")
	notices.add(42, 3, "整理", "第二份")

	fixture.brain.DeliverStudio(t.Context())
	fixture.brain.DeliverStudio(t.Context())

	prompts := fixture.studioPrompts()
	if len(prompts) != 2 || !strings.Contains(prompts[0], "事件 #41") || !strings.Contains(prompts[0], "第一份") || !strings.Contains(prompts[1], "事件 #42") || len(notices.marked) != 2 {
		t.Fatalf("prompts %q, marked %v", prompts, notices.marked)
	}
	if sent := fixture.messenger.operations()[operations:]; len(sent) != 2 || sent[0].kind != "send" || sent[1].kind != "send" || ownerTurns != 0 {
		t.Errorf("operations %+v, owner turns %d", sent, ownerTurns)
	}
	kinds := fixture.backend.snapshotKinds()
	studioTurns := 0
	for _, kind := range kinds {
		if kind == agent.RunStudioResult {
			studioTurns++
		}
	}
	if studioTurns != 2 || len(refs) != 2 || refs[0].ID != 3 || refs[0].Name != "整理" {
		t.Errorf("kinds %v, refs %+v", kinds, refs)
	}
}

// Feature: 工作室通知
//
//	Scenario: 回合進行中不插隊，通知留著，下一個主對話回合開頭先補送再處理使用者的訊息
//	  Given 主對話的回合進行中；一則未送達的通知
//	  When 回合進行中通知大腦；回合結束後使用者再送一則訊息
//	  Then 進行中那次沒有送、仍待送達；使用者的下一則訊息之前 agent 先收到通知，之後標為已送達
//
// spectra-scenario: studios / Undelivered report is sent after a restart
func Test_DeliverStudio_BusySessionKeepsTheNoticeForTheNextTurn(t *testing.T) {
	fixture, notices := studioFixture(t)
	entered, release := make(chan struct{}), make(chan struct{})
	fixture.backend.script = func(_ context.Context, _ *fakeSession, prompt string) error {
		if strings.HasSuffix(prompt, "\nhold") {
			close(entered)
			<-release
		}
		return nil
	}
	done := make(chan struct{})
	go func() {
		_ = fixture.brain.Handle(t.Context(), message("hold"))
		close(done)
	}()
	<-entered
	notices.add(41, 3, "整理", "回報")

	fixture.brain.DeliverStudio(t.Context())
	during := len(fixture.studioPrompts())
	close(release)
	<-done
	if err := fixture.brain.Handle(t.Context(), message("next")); err != nil {
		t.Fatal(err)
	}

	prompts := fixture.backend.snapshotPrompts()
	noticeAt, nextAt := -1, -1
	for index, prompt := range prompts {
		if strings.HasPrefix(prompt, "[系統通知｜工作室") {
			noticeAt = index
		}
		if strings.HasSuffix(prompt, "\nnext") {
			nextAt = index
		}
	}
	if during != 0 || noticeAt < 0 || noticeAt > nextAt || len(notices.marked) != 1 {
		t.Fatalf("during %d, notice at %d, next at %d, marked %v", during, noticeAt, nextAt, notices.marked)
	}
}

// Feature: 工作室通知
//
//	Scenario: 通知的回合失敗時留著、不標送達，下一個回合補送
//	  Given 主對話已有 live session；一則通知，第一次送會失敗
//	  When 通知大腦；之後使用者再送一則訊息
//	  Then 第一次之後仍待送達；下一則訊息前補送成功並標為已送達
//
// spectra-scenario: studios / Undelivered report is sent after a restart
func Test_DeliverStudio_FailedNoticeIsGivenAgainOnTheNextTurn(t *testing.T) {
	fixture, notices := studioFixture(t)
	if err := fixture.brain.Handle(t.Context(), message("hi")); err != nil {
		t.Fatal(err)
	}
	failing := true
	fixture.backend.script = func(_ context.Context, _ *fakeSession, prompt string) error {
		if failing && strings.HasPrefix(prompt, "[系統通知｜工作室") {
			return errors.New("turn failed")
		}
		return nil
	}
	notices.add(41, 3, "整理", "回報")
	operations := len(fixture.messenger.operations())

	fixture.brain.DeliverStudio(t.Context())
	keptAfterFailure, sentAfterFailure := len(notices.pending), len(fixture.messenger.operations())-operations
	failing = false
	if err := fixture.brain.Handle(t.Context(), message("next")); err != nil {
		t.Fatal(err)
	}

	if keptAfterFailure != 1 || sentAfterFailure != 0 || len(notices.marked) != 1 {
		t.Fatalf("kept %d, sent %d, marked %v", keptAfterFailure, sentAfterFailure, notices.marked)
	}
}

// noticeReplies makes the fake agent answer a notice the way way says: "stream" streams text, "tool" queues it with
// send_message and streams another, "none" says nothing. It counts the turns of notices.
func noticeReplies(fixture *fixture, way string, turns *int) {
	fixture.backend.script = func(_ context.Context, session *fakeSession, prompt string) error {
		if !strings.HasPrefix(prompt, "[系統通知｜工作室") {
			return nil
		}
		*turns++
		switch way {
		case "stream":
			session.options.OnEvent(agent.Event{Kind: agent.EventText, Text: "整理好了，共 3 項重複"})
		case "tool":
			fixture.relay.Put("1001", nil, "已完成", "plain")
			session.options.OnEvent(agent.Event{Kind: agent.EventText, Text: "已回覆"})
		}
		return nil
	}
}

// Feature: 工作室通知送到主場
//
//	Scenario: 協調者在通知回合說的話以自己的一則訊息送到主場：send_message 的文字優先、只送一次，沒有 send_message 就送串流文字，什麼都沒說就送一行寫明工作室與任務的固定文字；沒有佔位訊息
//	  Given 主對話已有 live session；一則 W-3「整理」任務 #7「整理 TODO」的回報通知
//	  When 協調者分別用串流文字、send_message 加串流文字、什麼都沒說回答
//	  Then 主場各收到一則：「整理好了，共 3 項重複」、「已完成」、含 W-3、#7 與「整理 TODO」的一行；沒有編輯或刪除；都標為已送達
//
// spectra-scenario: studios / Owner is told of a finished task
// spectra-scenario: studios / Reply through send_message is sent once
// spectra-scenario: studios / Coordinator says nothing
func Test_DeliverStudio_WhatTheCoordinatorSaidIsSentToTheOwner(t *testing.T) {
	for _, testCase := range []struct {
		way  string
		want []string
	}{
		{"stream", []string{"整理好了，共 3 項重複"}},
		{"tool", []string{"已完成"}},
		{"none", []string{"W-3", "#7", "整理 TODO"}},
	} {
		t.Run(testCase.way, func(t *testing.T) {
			fixture, notices := studioFixture(t)
			if err := fixture.brain.Handle(t.Context(), message("hi")); err != nil {
				t.Fatal(err)
			}
			turns := 0
			noticeReplies(fixture, testCase.way, &turns)
			notices.addForTask(41, 3, "整理", 7, "整理 TODO")
			before := len(fixture.messenger.operations())

			fixture.brain.DeliverStudio(t.Context())

			sent := fixture.messenger.operations()[before:]
			if len(sent) != 1 || sent[0].kind != "send" || sent[0].chatID != "1001" || sent[0].threadID != nil || turns != 1 || len(notices.marked) != 1 {
				t.Fatalf("operations %+v, turns %d, marked %v", sent, turns, notices.marked)
			}
			for _, want := range testCase.want {
				if !strings.Contains(sent[0].text, want) {
					t.Errorf("message %q lacks %q", sent[0].text, want)
				}
			}
			if testCase.way != "none" && sent[0].text != testCase.want[0] {
				t.Errorf("message %q, want exactly %q", sent[0].text, testCase.want[0])
			}
		})
	}
}

// Feature: 工作室通知送到主場
//
//	Scenario: 送不出去的訊息留在記憶體，下次交付以純文字重送，不再跑協調者的回合；它後面的通知等它送出後才處理
//	  Given 主對話已有 live session；通知 41、42；下一次 Send 會失敗
//	  When 通知大腦兩次
//	  Then 第一次協調者只有 1 個回合、沒送出任何訊息、兩則都沒標送達；第二次先送 41 的同一段文字（純文字）才跑 42 的回合並送出，兩則依序標為送達，協調者共 2 個回合
//
// spectra-scenario: studios / Sending fails
func Test_DeliverStudio_AMessageThatCouldNotBeSentIsSentAgainWithoutAnotherTurn(t *testing.T) {
	fixture, notices := studioFixture(t)
	if err := fixture.brain.Handle(t.Context(), message("hi")); err != nil {
		t.Fatal(err)
	}
	turns := 0
	var said []string
	fixture.backend.script = func(_ context.Context, session *fakeSession, prompt string) error {
		if strings.HasPrefix(prompt, "[系統通知｜工作室") {
			turns++
			text := "回覆第 " + strconv.Itoa(turns) + " 則"
			said = append(said, text)
			session.options.OnEvent(agent.Event{Kind: agent.EventText, Text: text})
		}
		return nil
	}
	notices.add(41, 3, "整理", "第一份")
	notices.add(42, 3, "整理", "第二份")
	before := len(fixture.messenger.operations())
	fixture.messenger.failSends = 1

	fixture.brain.DeliverStudio(t.Context())
	firstTurns, firstSent, firstMarked := turns, len(fixture.messenger.operations())-before, len(notices.marked)
	fixture.brain.DeliverStudio(t.Context())

	sent := fixture.messenger.operations()[before:]
	if firstTurns != 1 || firstSent != 0 || firstMarked != 0 {
		t.Fatalf("after the failure: turns %d, sent %d, marked %d", firstTurns, firstSent, firstMarked)
	}
	if len(sent) != 2 || len(said) != 2 || sent[0].text != said[0] || sent[1].text != said[1] || sent[0].format != chat.FormatPlain ||
		turns != 2 || len(notices.marked) != 2 || notices.marked[0] != 41 || notices.marked[1] != 42 {
		t.Errorf("sent %+v, turns %d, marked %v", sent, turns, notices.marked)
	}
}

// Feature: 工作室通知送到主場
//
//	Scenario: 擁有者在通知送達前傳訊息時，通知的訊息先送出、是自己的一則，再回答擁有者
//	  Given 主對話已有 live session；一則未送達的通知，協調者會串流「整理好了」
//	  When 擁有者傳「next」
//	  Then 第一個送出的是「整理好了」，之後才是這則訊息的佔位訊息；通知標為已送達
//
// spectra-scenario: studios / Notice waiting at the owner's message
func Test_DeliverStudio_TheNoticeMessageComesBeforeTheAnswerToTheOwner(t *testing.T) {
	fixture, notices := studioFixture(t)
	if err := fixture.brain.Handle(t.Context(), message("hi")); err != nil {
		t.Fatal(err)
	}
	turns := 0
	noticeReplies(fixture, "stream", &turns)
	notices.addForTask(41, 3, "整理", 7, "整理 TODO")
	before := len(fixture.messenger.operations())

	if err := fixture.brain.Handle(t.Context(), message("next")); err != nil {
		t.Fatal(err)
	}

	sent := fixture.messenger.operations()[before:]
	if len(sent) < 2 || sent[0].kind != "send" || sent[0].text != "整理好了，共 3 項重複" || sent[1].kind != "send" || sent[1].text == sent[0].text || len(notices.marked) != 1 {
		t.Fatalf("operations %+v, marked %v", sent, notices.marked)
	}
}

// Feature: 工作室通知
//
//	Scenario: 主對話還沒有 session 時，通知會把它開起來再送（回報不能一直等到使用者先開口）
//	  Given 主對話沒有 live session；一則未送達的通知
//	  When 通知大腦
//	  Then 開了一個 session，agent 收到通知，標為已送達
//
// spectra-scenario: studios / Undelivered report is sent after a restart
func Test_DeliverStudio_OpensTheMainSessionWhenThereIsNone(t *testing.T) {
	fixture, notices := studioFixture(t)
	notices.add(41, 3, "整理", "回報")

	fixture.brain.DeliverStudio(t.Context())

	if len(fixture.studioPrompts()) != 1 || len(notices.marked) != 1 || fixture.backend.opened == 0 {
		t.Fatalf("prompts %q, marked %v, opened %d", fixture.studioPrompts(), notices.marked, fixture.backend.opened)
	}
}

// Feature: 工作室通知
//
//	Scenario: 沒有待送的通知時不開主對話的 session
//	  Given 主對話沒有 live session，也沒有通知
//	  When 通知大腦
//	  Then 沒有開任何 session
func Test_DeliverStudio_NothingPendingOpensNothing(t *testing.T) {
	fixture, _ := studioFixture(t)

	fixture.brain.DeliverStudio(t.Context())

	if fixture.backend.opened != 0 {
		t.Fatalf("opened %d sessions", fixture.backend.opened)
	}
}

// Feature: 工作室通知送到主場
//
//	Scenario: 轉交通知的安靜規則：PM 只開任務或轉話時不送、不管協調者說什麼；PM 開了任務又說話時協調者回 NOTHING_TO_TELL 或沒說話就不送，有要問或要回答擁有者的才送；PM 沒開任務、直接說話時一定送，協調者沒轉述就送固定一行；PM 出錯照常送固定一行；其他種類的通知回 NOTHING_TO_TELL 也算沒說話。不送的通知回合成功就標為已送達
//	  Given 主對話已有 live session；各種轉交通知與一則回報通知
//	  When 協調者分別以串流文字回答
//	  Then 如各案所列：送出的訊息數、內容，而且通知都標為已送達、協調者各 1 個回合
//
// spectra-scenario: studios / Opened task is not announced
// spectra-scenario: studios / PM only confirms
// spectra-scenario: studios / PM asks the owner something
// spectra-scenario: studios / PM answers without opening a task
// spectra-scenario: studios / Coordinator leaves out the PM's answer
// spectra-scenario: studios / Failed handover is told
func Test_DeliverStudio_QuietHandoverNotices(t *testing.T) {
	opened := []studio.TaskRef{{ID: 12, Title: "整理 TODO", Status: studio.TaskRunning}}
	for _, testCase := range []struct {
		name   string
		add    func(*studioNotices)
		answer string
		want   []string
	}{
		{"opened a task and the coordinator speaks", func(n *studioNotices) {
			n.addHandover(41, 3, "整理", studio.HandoverDetail{MessageID: 1, Opened: opened})
		}, "PM 開了任務", nil},
		{"only sent a message and the coordinator speaks", func(n *studioNotices) {
			n.addHandover(41, 3, "整理", studio.HandoverDetail{MessageID: 1, Sent: opened})
		}, "轉過去了", nil},
		{"the PM said something and the coordinator says the marker", func(n *studioNotices) {
			n.addHandover(41, 3, "整理", studio.HandoverDetail{MessageID: 1, Opened: opened, Said: []string{"開了，排第一個"}})
		}, studio.NothingToTell, nil},
		{"the PM said something and the coordinator says nothing", func(n *studioNotices) {
			n.addHandover(41, 3, "整理", studio.HandoverDetail{MessageID: 1, Opened: opened, Said: []string{"開了，排第一個"}})
		}, "", nil},
		{"the PM asks the owner something", func(n *studioNotices) {
			n.addHandover(41, 3, "整理", studio.HandoverDetail{MessageID: 1, Said: []string{"要合併重複的項目嗎？"}})
		}, "PM 想問：重複的要合併嗎？", []string{"PM 想問：重複的要合併嗎？"}},
		{"the PM answered without a task and the coordinator passes it on", func(n *studioNotices) {
			n.addHandover(41, 3, "整理", studio.HandoverDetail{MessageID: 1, Said: []string{"逾時設定是 60 分鐘"}})
		}, "查到了：逾時設定是 60 分鐘", []string{"查到了：逾時設定是 60 分鐘"}},
		{"the PM answered without a task and the coordinator says the marker", func(n *studioNotices) {
			n.addHandover(41, 3, "整理", studio.HandoverDetail{MessageID: 1, Said: []string{"逾時設定是 60 分鐘"}})
		}, studio.NothingToTell, []string{"W-3", "整理"}},
		{"the PM opened a task and answered the owner", func(n *studioNotices) {
			n.addHandover(41, 3, "整理", studio.HandoverDetail{MessageID: 1, Opened: opened, Said: []string{"逾時設定是 60 分鐘，另外開了一件整理"}})
		}, "逾時設定是 60 分鐘", []string{"逾時設定是 60 分鐘"}},
		{"the PM failed", func(n *studioNotices) {
			n.addHandover(41, 3, "整理", studio.HandoverDetail{MessageID: 1, Opened: opened, Failed: "boom"})
		}, studio.NothingToTell, []string{"W-3", "整理"}},
		{"the PM neither opened nor said anything", func(n *studioNotices) { n.addHandover(41, 3, "整理", studio.HandoverDetail{MessageID: 1}) }, studio.NothingToTell, []string{"W-3", "整理"}},
		{"a report answered with the marker", func(n *studioNotices) { n.addForTask(41, 3, "整理", 7, "整理 TODO") }, studio.NothingToTell, []string{"W-3", "#7", "整理 TODO"}},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			fixture, notices := studioFixture(t)
			if err := fixture.brain.Handle(t.Context(), message("hi")); err != nil {
				t.Fatal(err)
			}
			turns := 0
			fixture.backend.script = func(_ context.Context, session *fakeSession, prompt string) error {
				if strings.HasPrefix(prompt, "[系統通知｜工作室") {
					turns++
					if testCase.answer != "" {
						session.options.OnEvent(agent.Event{Kind: agent.EventText, Text: testCase.answer})
					}
				}
				return nil
			}
			testCase.add(notices)
			before := len(fixture.messenger.operations())

			fixture.brain.DeliverStudio(t.Context())

			sent := fixture.messenger.operations()[before:]
			expected := 0
			if len(testCase.want) > 0 {
				expected = 1
			}
			if turns != 1 || len(notices.marked) != 1 || len(sent) != expected {
				t.Fatalf("turns %d, marked %v, sent %+v", turns, notices.marked, sent)
			}
			for _, want := range testCase.want {
				if len(sent) == 1 && !strings.Contains(sent[0].text, want) {
					t.Errorf("message %q lacks %q", sent[0].text, want)
				}
			}
		})
	}
}

// Feature: 工作室通知送到主場
//
//	Scenario: 訊息送出後記錄送達失敗：不再重送訊息、不再跑協調者的回合，之後補記用的是送出的時間
//	  Given 主對話已有 live session；一則通知，第一次記錄送達會失敗
//	  When 通知大腦、時間往後走一段、再通知大腦
//	  Then 主場只有 1 則訊息、協調者只有 1 個回合；第一次沒有標為已送達、第二次標了，時間是第一次送出的時間
//
// spectra-scenario: studios / Recording the delivery fails
func Test_DeliverStudio_RecordingTheDeliveryIsRetriedWithTheTimeItWasSent(t *testing.T) {
	fixture, notices := studioFixture(t)
	if err := fixture.brain.Handle(t.Context(), message("hi")); err != nil {
		t.Fatal(err)
	}
	turns := 0
	noticeReplies(fixture, "stream", &turns)
	notices.addForTask(41, 3, "整理", 7, "整理 TODO")
	notices.failMarks = 1
	before := len(fixture.messenger.operations())
	sentAt := fixture.now

	fixture.brain.DeliverStudio(t.Context())
	firstMarked := len(notices.marked)
	fixture.now = fixture.now.Add(3 * time.Hour)
	fixture.brain.DeliverStudio(t.Context())

	sent := fixture.messenger.operations()[before:]
	if firstMarked != 0 || len(notices.marked) != 1 || len(notices.markedAt) != 1 || !notices.markedAt[0].Equal(sentAt) {
		t.Errorf("marked %d then %v at %v, sent at %v", firstMarked, notices.marked, notices.markedAt, sentAt)
	}
	if len(sent) != 1 || turns != 1 {
		t.Errorf("operations %+v, turns %d", sent, turns)
	}
}
