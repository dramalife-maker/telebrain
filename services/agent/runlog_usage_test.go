package agent_test

import (
	"context"
	"errors"
	"testing"

	domain "telebrain/domain/agent"
	"telebrain/domain/usage"
	"telebrain/services/agent"
)

// toolFake is a backend whose turns stream tools tool starts and one text event to the sink they were opened with, then
// end with finished and err.
type toolFake struct {
	tools    int
	finished domain.Finished
	err      error
}

func (fake *toolFake) Open(_ context.Context, options domain.OpenOptions) (domain.Session, error) {
	return &toolFakeSession{fake: fake, sink: options.OnEvent}, nil
}

func (fake *toolFake) Resume(ctx context.Context, _ string, options domain.OpenOptions) (domain.Session, error) {
	return fake.Open(ctx, options)
}

type toolFakeSession struct {
	fake *toolFake
	sink domain.EventSink
}

func (*toolFakeSession) ID() string { return "s" }
func (session *toolFakeSession) Prompt(context.Context, string) (domain.Finished, error) {
	for range session.fake.tools {
		session.sink(domain.Event{Kind: domain.EventTool, ToolTitle: "read"})
	}
	session.sink(domain.Event{Kind: domain.EventText, Text: "ok"})
	return session.fake.finished, session.fake.err
}
func (*toolFakeSession) Cancel(context.Context) error { return nil }
func (*toolFakeSession) Close(context.Context) error  { return nil }

// recorderFake keeps the runs it is given and fails with err.
type recorderFake struct {
	runs []usage.Run
	err  error
}

func (fake *recorderFake) Record(ctx context.Context, run usage.Run) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	fake.runs = append(fake.runs, run)
	return fake.err
}

// Feature: AI 用量
//
//	Scenario: 每個回合存一筆；工具次數每回合重算；排程帶編號與名稱；Codex 輸入扣掉快取；原本的事件照樣收到
//	  Given 開 session 時有自己的事件接收，codex 後端回報 input 50000 含快取 42000
//	  When 排程 12 每日早報的回合用了 3 次工具，下一個主對話回合用 1 次
//	  Then 存兩筆：第一筆 schedule、S-12、每日早報、工具 3、input 8000；第二筆 chat、沒有排程、工具 1；原本的接收收到全部 6 個事件
//
// spectra-scenario: ai-usage / Successful turn is stored
// spectra-scenario: ai-usage / Count restarts each turn
// spectra-scenario: ai-usage / Schedule turn carries its schedule
// spectra-scenario: ai-usage / Codex input is normalised
func Test_Logged_StoresEveryTurn(t *testing.T) {
	fake := &toolFake{tools: 3, finished: domain.Finished{Usage: &domain.Usage{InputTokens: count(50000), OutputTokens: count(900), CacheReadTokens: count(42000), InputIncludesCache: true}}}
	recorder := &recorderFake{}
	var seen int
	model := "gpt-5"
	session, err := agent.Logged(fake, "codex", recorder).Open(t.Context(), domain.OpenOptions{Model: &model, OnEvent: func(domain.Event) { seen++ }})
	if err != nil {
		t.Fatal(err)
	}
	scheduled := domain.WithScheduleRef(domain.WithRunKind(t.Context(), domain.RunSchedule), domain.ScheduleRef{ID: 12, Title: "每日早報"})

	_, _ = session.Prompt(scheduled, "a")
	fake.tools, fake.finished = 1, domain.Finished{}
	_, _ = session.Prompt(domain.WithScheduleRef(domain.WithRunKind(t.Context(), domain.RunChat), domain.ScheduleRef{ID: 99}), "b")

	if len(recorder.runs) != 2 || seen != 6 {
		t.Fatalf("runs %+v, events seen %d", recorder.runs, seen)
	}
	first, second := recorder.runs[0], recorder.runs[1]
	if first.Kind != "schedule" || first.ScheduleID == nil || *first.ScheduleID != 12 || *first.ScheduleTitle != "每日早報" || first.ToolCalls != 3 ||
		*first.InputTokens != 8000 || *first.CacheReadTokens != 42000 || first.Agent != "codex" || first.Model != "gpt-5" || !first.OK || first.EndedAt.IsZero() {
		t.Errorf("first run %+v", first)
	}
	if second.Kind != "chat" || second.ScheduleID != nil || second.ToolCalls != 1 || second.Reported() {
		t.Errorf("second run %+v", second)
	}
}

// Feature: AI 用量
//
//	Scenario: 呼叫端沒要事件，工具次數照樣算
//	  Given 隔離分析回合開 session 時沒有事件接收
//	  When 後端在回合中開始 2 次工具呼叫
//	  Then 存的那筆工具次數是 2
//
// spectra-scenario: ai-usage / Tool calls counted without a caller handler
func Test_Logged_CountsToolsWithoutAHandler(t *testing.T) {
	recorder := &recorderFake{}
	session, err := agent.Logged(&toolFake{tools: 2}, "claude", recorder).Open(t.Context(), domain.OpenOptions{})
	if err != nil {
		t.Fatal(err)
	}

	_, _ = session.Prompt(domain.WithRunKind(t.Context(), domain.RunAdviceAnalysis), "a")

	if len(recorder.runs) != 1 || recorder.runs[0].ToolCalls != 2 || recorder.runs[0].Kind != "advice_analysis" {
		t.Fatalf("runs %+v", recorder.runs)
	}
}

// Feature: AI 用量
//
//	Scenario: 存不進去只寫一行警告，回合照常回答；回合的 context 已取消仍會存；沒有 recorder 不存
//	  Given 會失敗的 recorder、已取消的回合 context、沒有 recorder 的後端
//	  When 各送一個回合
//	  Then 回合結果不受影響，有一行「ai run not stored」；取消的回合仍存了一筆；沒有 recorder 不出錯
//
// spectra-scenario: ai-usage / Storage failure does not fail the turn
func Test_Logged_StoreFailureNeverFailsTheTurn(t *testing.T) {
	failing := &recorderFake{err: errors.New("disk full")}
	session, _ := agent.Logged(&toolFake{finished: domain.Finished{StopReason: "end_turn"}}, "claude", failing).Open(t.Context(), domain.OpenOptions{})
	var finished domain.Finished
	var promptErr error

	all := captureLines(t, "", func() {
		finished, promptErr = session.Prompt(domain.WithRunKind(t.Context(), domain.RunHeartbeat), "a")
	})

	if promptErr != nil || finished.StopReason != "end_turn" {
		t.Fatalf("err %v, finished %+v", promptErr, finished)
	}
	if len(all) != 2 || all[0]["msg"] != "ai run" || all[1]["msg"] != "ai run not stored" || all[1]["level"] != "WARN" || all[1]["kind"] != "heartbeat" {
		t.Fatalf("lines %v", all)
	}

	stored := &recorderFake{}
	cancelled, cancel := context.WithCancel(t.Context())
	cancel()
	session, _ = agent.Logged(&toolFake{err: context.Canceled}, "claude", stored).Open(t.Context(), domain.OpenOptions{})
	_, _ = session.Prompt(cancelled, "b")
	if len(stored.runs) != 1 || stored.runs[0].OK {
		t.Errorf("cancelled turn stored %+v", stored.runs)
	}

	session, _ = agent.Logged(&toolFake{}, "claude", nil).Open(t.Context(), domain.OpenOptions{})
	if _, err := session.Prompt(t.Context(), "c"); err != nil {
		t.Errorf("no recorder: %v", err)
	}
}

// replayFake is toolFake whose Resume replays replayed tool starts to the sink, as session/load does with history.
type replayFake struct {
	toolFake
	replayed int
	images   bool
}

func (fake *replayFake) Resume(ctx context.Context, id string, options domain.OpenOptions) (domain.Session, error) {
	for range fake.replayed {
		options.OnEvent(domain.Event{Kind: domain.EventTool, ToolTitle: "old"})
	}
	session, err := fake.Open(ctx, options)
	if err != nil || !fake.images {
		return session, err
	}
	return &imageFakeSession{session.(*toolFakeSession)}, nil
}

type imageFakeSession struct{ *toolFakeSession }

func (session *imageFakeSession) PromptWithImages(ctx context.Context, text string, _ []string) (domain.Finished, error) {
	return session.Prompt(ctx, text)
}

// Feature: AI 用量
//
//	Scenario: 接回對話時重播的工具呼叫不算進第一回合
//	  Given 接回時重播 5 次工具呼叫的後端，文字回合與帶圖片的回合
//	  When 接回後第一回合用 1 次工具
//	  Then 那一筆工具次數是 1
//
// spectra-scenario: ai-usage / Replayed tool calls are not counted
func Test_Logged_DoesNotCountReplayedTools(t *testing.T) {
	for name, images := range map[string]bool{"text": false, "images": true} {
		t.Run(name, func(t *testing.T) {
			recorder := &recorderFake{}
			fake := &replayFake{toolFake: toolFake{tools: 1}, replayed: 5, images: images}
			session, err := agent.Logged(fake, "cursor", recorder).Resume(t.Context(), "s", domain.OpenOptions{})
			if err != nil {
				t.Fatal(err)
			}

			if imageSession, ok := session.(domain.ImageSession); ok && images {
				_, _ = imageSession.PromptWithImages(t.Context(), "a", nil)
			} else {
				_, _ = session.Prompt(t.Context(), "a")
			}

			if len(recorder.runs) != 1 || recorder.runs[0].ToolCalls != 1 {
				t.Fatalf("runs %+v", recorder.runs)
			}
		})
	}
}

// Feature: AI 用量
//
//	Scenario: 工作室的回合帶工作室編號與當時的名稱；非工作室的回合沒有；工作室的標記只用在工作室的用途
//	  Given 工作室 7「整理」的 worker 回合、同一個標記下的主對話回合、沒有標記的回合
//	  When 各跑一回合
//	  Then 第一筆 kind studio_worker、studio_id 7、名稱「整理」；第二筆與第三筆沒有工作室
//
// spectra-scenario: studios / Sub-worker turn is recorded
func Test_Logged_StoresTheStudioOfATurn(t *testing.T) {
	recorder := &recorderFake{}
	session, err := agent.Logged(&toolFake{}, "claude-code", recorder).Open(t.Context(), domain.OpenOptions{})
	if err != nil {
		t.Fatal(err)
	}
	ref := domain.StudioRef{ID: 7, Name: "整理"}

	_, _ = session.Prompt(domain.WithStudioRef(domain.WithRunKind(t.Context(), domain.RunStudioWorker), ref), "a")
	_, _ = session.Prompt(domain.WithStudioRef(domain.WithRunKind(t.Context(), domain.RunChat), ref), "b")
	_, _ = session.Prompt(domain.WithRunKind(t.Context(), domain.RunStudioResult), "c")

	if len(recorder.runs) != 3 {
		t.Fatalf("runs %+v", recorder.runs)
	}
	first, second, third := recorder.runs[0], recorder.runs[1], recorder.runs[2]
	if first.Kind != "studio_worker" || first.StudioID == nil || *first.StudioID != 7 || first.StudioName == nil || *first.StudioName != "整理" || second.StudioID != nil || third.StudioID != nil || third.Kind != "studio_result" {
		t.Errorf("runs %+v", recorder.runs)
	}
}
