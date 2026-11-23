package draft_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	schedulefake "telebrain/application/schedule/unit_test/fake"
	"telebrain/application/scheduledraft"
	userclientfake "telebrain/application/userclient/unit_test/fake"
	"telebrain/domain/schedule"
	settingsdomain "telebrain/domain/settings"
)

// scripted is a drafter that answers with a fixed text and remembers what it was asked.
type scripted struct {
	mutex   sync.Mutex
	answer  string
	failure error
	prompts []string
	agents  []string
	models  []*string
	// hold, when set, is waited on after the question was taken, and entered is closed once it was.
	hold    chan struct{}
	entered chan struct{}
}

func (drafter *scripted) Draft(ctx context.Context, prompt, agent string, model *string) (string, error) {
	drafter.mutex.Lock()
	drafter.prompts, drafter.agents, drafter.models = append(drafter.prompts, prompt), append(drafter.agents, agent), append(drafter.models, model)
	drafter.mutex.Unlock()
	if drafter.entered != nil {
		close(drafter.entered)
	}
	if drafter.hold != nil {
		select {
		case <-drafter.hold:
		case <-ctx.Done():
			return "", ctx.Err()
		}
	}
	return drafter.answer, drafter.failure
}

const static = `{"title":"寫週報","kind":"static","prompt":"記得寫週報","is_recurring":true,"cron":"0 9 * * 1","sphere":"personal","chat_id":"1001","agent_type":null,"project":null}`

var now = time.Date(2026, 11, 23, 1, 0, 0, 0, time.UTC)

type fixture struct {
	settings *userclientfake.Settings
	drafter  *scripted
	command  *scheduledraft.DraftSchedule
}

func newFixture(answer string) *fixture {
	config := settingsdomain.NewFirstRunConfig()
	config.Scheduler.Timezone = "Asia/Taipei"
	config.Chat.GroupID = 1001
	label := "主場"
	config.Chat.Allowed = map[int64]settingsdomain.ChatAccess{1001: {Label: &label}, -2002: {}}
	config.Brain.Agent = "fake"
	model := "opus"
	config.Brain.Model = &model
	settings := &userclientfake.Settings{Result: settingsdomain.LoadResult{State: settingsdomain.LoadStateLoaded, Config: config}}
	source := schedulefake.Settings{Value: schedule.Settings{Timezone: "Asia/Taipei", Agents: []string{"fake", "other"}, AllowedChats: []int64{1001, -2002}}}
	drafter := &scripted{answer: answer}
	command := scheduledraft.NewDraftSchedule(settings, source, schedulefake.Projects{Enabled: map[string]int64{"alpha": 7}}, drafter, func() time.Time { return now })
	return &fixture{settings: settings, drafter: drafter, command: command}
}

func failureOf(t *testing.T, err error) *scheduledraft.Failure {
	t.Helper()
	var failure *scheduledraft.Failure
	if !errors.As(err, &failure) {
		t.Fatalf("err = %v, want a failure", err)
	}
	return failure
}

// Feature: 排程草稿
//
//	Scenario: 一句話整理成排程草稿：提示帶上句子、允許聊天（依編號、帶標籤）、主場與大腦 agent；以大腦 agent 與大腦 model 問；回傳的草稿通過排程規則，帶下次執行的時間（go-draft-suggest-kiro: Schedule draft and connector suggestion parity）
//	  Given 允許聊天 -2002 與 1001（標籤「主場」）、主場 1001、大腦 agent fake 與 model opus、現在 2026-11-23 09:00（Asia/Taipei）；agent 回答每週一 09:00 的 static 排程
//	  When 草稿
//	  Then 以 fake／opus 問一次；提示依序列出 -2002 與 1001: 主場；結果是標題「寫週報」、cron「0 9 * * 1」、聊天 1001、下次執行 2026-11-30 01:00 UTC、沒有專案
func Test_DraftSchedule_ReturnsAValidatedDraft(t *testing.T) {
	f := newFixture("整理如下 " + static)

	result, err := f.command.Handle(t.Context(), " 每週一早上 9 點提醒我寫週報 ")

	if err != nil || result.Draft.Title != "寫週報" || result.Draft.Cron != "0 9 * * 1" || result.Draft.ChatID != 1001 || result.Draft.Kind != "static" || result.Project != nil {
		t.Fatalf("result %+v, err %v", result, err)
	}
	if want := time.Date(2026, 11, 30, 1, 0, 0, 0, time.UTC); !result.Draft.NextRun.Equal(want) {
		t.Fatalf("next run = %v, want %v", result.Draft.NextRun, want)
	}
	prompt := f.drafter.prompts[0]
	if len(f.drafter.prompts) != 1 || f.drafter.agents[0] != "fake" || f.drafter.models[0] == nil || *f.drafter.models[0] != "opus" ||
		!strings.Contains(prompt, "-2002: \n1001: 主場") || !strings.Contains(prompt, "目前本地時間：2026-11-23 09:00") || !strings.HasSuffix(prompt, "每週一早上 9 點提醒我寫週報") {
		t.Fatalf("question %q to %v", prompt, f.drafter.agents)
	}
}

// Feature: 排程草稿
//
//	Scenario: agent 排程沒指名 agent 時用大腦 agent；主場聊天帶主場話題，其他聊天不帶；專案名稱原樣帶回（go-draft-suggest-kiro: Schedule draft and connector suggestion parity）
//	  Given 主場 1001 的主場話題 55；agent 回答 agent 排程（沒有 agent_type）指向主場，另一個回答指向 -2002 並指定專案 alpha
//	  When 草稿兩次
//	  Then 第一份的 agent_type 為 fake、話題 55；第二份話題為 nil、專案 id 為 7、Project 為 alpha
func Test_DraftSchedule_FillsTheDefaults(t *testing.T) {
	thread := int64(55)
	agentDraft := func(chat, project string) string {
		return `{"title":"整理","kind":"agent","prompt":"整理待辦","is_recurring":true,"cron":"0 9 * * *","sphere":"work","chat_id":"` + chat + `","agent_type":null,"project":` + project + `}`
	}
	f := newFixture(agentDraft("1001", "null"))
	f.settings.Result.Config.Chat.HomeThreadID = &thread

	first, firstErr := f.command.Handle(t.Context(), "每天整理")
	f.drafter.answer = agentDraft("-2002", `"alpha"`)
	second, secondErr := f.command.Handle(t.Context(), "每天整理")

	if firstErr != nil || first.Draft.AgentType == nil || *first.Draft.AgentType != "fake" || first.Draft.ThreadID == nil || *first.Draft.ThreadID != 55 {
		t.Fatalf("first %+v, err %v", first, firstErr)
	}
	if secondErr != nil || second.Draft.ThreadID != nil || second.Draft.ProjectID == nil || *second.Draft.ProjectID != 7 || second.Project == nil || *second.Project != "alpha" {
		t.Fatalf("second %+v, err %v", second, secondErr)
	}
}

// Feature: 排程草稿
//
//	Scenario: 失敗各有自己的種類與固定訊息：句子空白、設定未建立或壞掉、agent 失敗、逾時、agent 說無法整理、聊天不在允許清單、排程規則拒絕（go-draft-suggest-kiro: Schedule draft and connector suggestion parity）
//	  Given 各種情境
//	  When 草稿
//	  Then 種類與訊息依序為 BadInput「sentence 不能是空的」、NotReady「大腦整理尚未就緒」、NotReady（壞設定的原因）、Failed「大腦執行失敗」、TimedOut「大腦整理逾時，請再試一次或換個說法」、Declined「大腦沒有整理出可用的排程：看不出時間」、Declined（chat_id 不在允許清單內）、Declined（cron 規格看不懂）
func Test_DraftSchedule_FailureKinds(t *testing.T) {
	tests := []struct {
		name     string
		prepare  func(f *fixture)
		sentence string
		kind     scheduledraft.FailureKind
		message  string
	}{
		{"blank sentence", func(*fixture) {}, "   ", scheduledraft.BadInput, "sentence 不能是空的"},
		{"not set up", func(f *fixture) {
			f.settings.Result = settingsdomain.LoadResult{State: settingsdomain.LoadStateEmpty}
		}, "x", scheduledraft.NotReady, "大腦整理尚未就緒"},
		{"invalid settings", func(f *fixture) {
			f.settings.Result = settingsdomain.LoadResult{State: settingsdomain.LoadStateInvalid, Reason: "壞掉"}
		}, "x", scheduledraft.NotReady, "壞掉"},
		{"agent fails", func(f *fixture) { f.drafter.failure = errors.New("boom") }, "x", scheduledraft.Failed, "大腦執行失敗"},
		{"agent declines", func(f *fixture) { f.drafter.answer = `{"error":"看不出時間"}` }, "x", scheduledraft.Declined, "大腦沒有整理出可用的排程：看不出時間"},
		{"chat not allowed", func(f *fixture) { f.drafter.answer = strings.Replace(static, `"1001"`, `"-999"`, 1) }, "x", scheduledraft.Declined, "大腦沒有整理出可用的排程：chat_id 不在允許清單內"},
		{"schedule rules refuse", func(f *fixture) { f.drafter.answer = strings.Replace(static, "0 9 * * 1", "not-a-cron", 1) }, "x", scheduledraft.Declined, "大腦沒有整理出可用的排程：cron 規格看不懂"},
		{"too slow", func(f *fixture) {
			f.drafter.hold = make(chan struct{})
			f.command.WithTimeout(20 * time.Millisecond)
		}, "x", scheduledraft.TimedOut, "大腦整理逾時，請再試一次或換個說法"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			f := newFixture(static)
			testCase.prepare(f)

			_, err := f.command.Handle(t.Context(), testCase.sentence)

			failure := failureOf(t, err)
			if failure.Kind != testCase.kind || !strings.HasPrefix(failure.Message, testCase.message) {
				t.Fatalf("kind %v message %q, want %v %q", failure.Kind, failure.Message, testCase.kind, testCase.message)
			}
		})
	}
}

// Feature: 排程草稿
//
//	Scenario: 草稿進行中再收到請求回衝突，不問第二次 agent；進行中的草稿照常完成，之後可以再草稿（go-draft-suggest-kiro: Schedule draft and connector suggestion parity）
//	  Given 第一個草稿已把問題交給 agent、agent 還沒答
//	  When 此時再要一份草稿，再放行第一個，最後再要一份
//	  Then 第二個是 Busy「已有一個排程正在整理」；agent 只被問過一次；第一個成功；第三個成功
func Test_DraftSchedule_RejectsAConcurrentDraft(t *testing.T) {
	f := newFixture(static)
	f.drafter.hold, f.drafter.entered = make(chan struct{}), make(chan struct{})
	first := make(chan error, 1)
	go func() {
		_, err := f.command.Handle(t.Context(), "第一個")
		first <- err
	}()
	<-f.drafter.entered

	_, conflict := f.command.Handle(t.Context(), "第二個")
	asked := len(f.drafter.prompts)
	close(f.drafter.hold)
	firstErr := <-first
	f.drafter.hold, f.drafter.entered = nil, nil
	_, third := f.command.Handle(t.Context(), "第三個")

	failure := failureOf(t, conflict)
	if failure.Kind != scheduledraft.Busy || failure.Message != "已有一個排程正在整理" || asked != 1 || firstErr != nil || third != nil {
		t.Fatalf("conflict %+v, asked %d, first %v, third %v", failure, asked, firstErr, third)
	}
}
