package scheduler_test

import (
	"strings"
	"testing"

	"telebrain/domain/agent"
	"telebrain/domain/followup"
	"telebrain/domain/hometopic"
	"telebrain/domain/schedule"
)

func threadOf(value int64) *int64 { return &value }

// homeAt sets the stored settings: the home group is 1001, the chat of the fixture rows, and its home thread is thread.
func (f *fixture) homeAt(thread *int64) {
	f.settings.Result.Config.Chat.GroupID = 1001
	f.settings.Result.Config.Chat.HomeThreadID = thread
}

func threadsSent(messages []sentMessage) []string {
	var threads []string
	for _, message := range messages {
		if message.thread == nil {
			threads = append(threads, "-")
			continue
		}
		threads = append(threads, *message.thread)
	}
	return threads
}

// Feature: 家用群組沒指定話題的排程
//
//	Scenario: 送到家用群組、話題為 0 或沒有的排程，訊息送到主場話題；明確話題照舊；其他聊天不動
//	  Given 家用群組 1001、主場話題 42；到期的 static 排程：話題 0、沒有話題、話題 7、另一個聊天沒有話題
//	  When tick
//	  Then 送出的話題依序是 42、42、7、沒有
//
// spectra-scenario: schedule-management / Home group schedule without topic goes to the home thread
// spectra-scenario: schedule-management / Explicit topic is kept
func Test_Tick_HomeGroupSchedulesGoToTheHomeThread(t *testing.T) {
	f := newFixture(t)
	f.homeAt(threadOf(42))
	for id, row := range []schedule.Schedule{{ThreadID: threadOf(0)}, {}, {ThreadID: threadOf(7)}, {ChatID: 2002}} {
		row.ID, row.Title, row.Prompt, row.Cron, row.NextRun = int64(id+1), "提醒", "喝水", "2026-08-01 09:00", at("2026-08-01 01:00")
		f.put(row)
	}

	f.scheduler().Tick(t.Context())

	if got := strings.Join(threadsSent(f.messenger.sent), ","); got != "42,42,7,-" {
		t.Fatalf("threads %s, sent %+v", got, f.messenger.sent)
	}
	if stored := f.get(t, 1); stored.ThreadID == nil || *stored.ThreadID != 0 {
		t.Fatalf("the stored row changed: %+v", stored)
	}
}

// Feature: 家用群組沒指定話題的排程
//
//	Scenario: 沒有設定主場話題時照舊送到群組（General）；主場話題改了，下一次執行就跟著改
//	  Given 家用群組 1001、沒有主場話題、一個沒有話題的 static 排程
//	  When 手動執行一次，設定主場話題 42 後再執行一次
//	  Then 第一次沒有話題，第二次是 42
//
// spectra-scenario: schedule-management / No home thread configured keeps General
func Test_ExecuteNow_ReadsTheHomeThreadAtEachRun(t *testing.T) {
	f := newFixture(t)
	f.homeAt(nil)
	f.put(schedule.Schedule{ID: 1, Title: "提醒", Prompt: "喝水", Cron: "0 9 * * *", IsRecurring: true, NextRun: at("2026-08-02 01:00")})
	runner := f.scheduler()

	runner.ExecuteNow(t.Context(), 1)
	f.homeAt(threadOf(42))
	runner.ExecuteNow(t.Context(), 1)

	if got := strings.Join(threadsSent(f.messenger.sent), ","); got != "-,42" {
		t.Fatalf("threads %s", got)
	}
}

// Feature: 家用群組沒指定話題的排程
//
//	Scenario: agent 排程的 prompt、取回覆、傳檔與失敗通知都用主場話題
//	  Given 家用群組 1001、主場話題 42、話題 0 的 agent 排程；agent 以話題 42 排入文字與一個檔案，另一次沒有呼叫 send_message
//	  When 手動執行兩次
//	  Then prompt 帶 thread=42；回覆文字與檔案送到話題 42；失敗通知也送到話題 42
//
// spectra-scenario: schedule-management / Home group schedule without topic goes to the home thread
func Test_ExecuteNow_AgentScheduleUsesTheHomeThreadThroughout(t *testing.T) {
	f := newFixture(t)
	f.homeAt(threadOf(42))
	agentType := "fake"
	f.put(schedule.Schedule{ID: 1, Title: "報告", Prompt: "整理", Kind: "agent", AgentType: &agentType, ThreadID: threadOf(0), Cron: "0 9 * * *", IsRecurring: true, NextRun: at("2026-08-02 01:00")})
	topic := "42"
	f.backend.script = func(*fakeSession, string) (agent.Finished, error) {
		f.replies.Put("1001", &topic, "做好了", "plain")
		f.replies.AppendFile("1001", &topic, "report.txt", "")
		return agent.Finished{StopReason: "end_turn"}, nil
	}
	runner := f.scheduler()

	runner.ExecuteNow(t.Context(), 1)
	f.backend.script = nil
	runner.ExecuteNow(t.Context(), 1)

	if len(f.backend.prompts) != 2 || !strings.Contains(f.backend.prompts[0], "thread=42") {
		t.Fatalf("prompts %q", f.backend.prompts)
	}
	if got := strings.Join(threadsSent(f.messenger.sent), ","); got != "42,42" {
		t.Fatalf("message threads %s, sent %+v", got, f.messenger.sent)
	}
	files := f.files.requests()
	if len(files) != 1 || files[0].ThreadID == nil || *files[0].ThreadID != "42" {
		t.Fatalf("files %+v", files)
	}
}

// Feature: 家用群組沒指定話題的追蹤
//
//	Scenario: followup 的 prompt、回覆、傳檔與放棄通知都用主場話題
//	  Given 家用群組 1001、主場話題 42、沒有話題且只剩最後一次嘗試的追蹤；agent 排入文字與檔案但沒有完成
//	  When tick
//	  Then prompt 帶 thread=42；回覆、檔案與放棄通知都送到話題 42；relay 沒有殘留
//
// spectra-scenario: schedule-management / Home group schedule without topic goes to the home thread
func Test_Followup_HomeGroupUsesTheHomeThread(t *testing.T) {
	f := newFixture(t)
	f.homeAt(threadOf(42))
	f.putFollowup(followup.Followup{AttemptCount: followup.MaxAttempts - 1})
	topic := "42"
	f.backend.script = func(*fakeSession, string) (agent.Finished, error) {
		f.replies.Put("1001", &topic, "還在跑", "plain")
		f.replies.AppendFile("1001", &topic, "log.txt", "")
		return agent.Finished{StopReason: "end_turn"}, nil
	}

	f.scheduler().Tick(t.Context())

	if len(f.backend.prompts) != 1 || !strings.Contains(f.backend.prompts[0], "thread=42") {
		t.Fatalf("prompts %q", f.backend.prompts)
	}
	if got := strings.Join(threadsSent(f.messenger.sent), ","); got != "42,42" {
		t.Fatalf("message threads %s, sent %+v", got, f.messenger.sent)
	}
	files := f.files.requests()
	if len(files) != 1 || files[0].ThreadID == nil || *files[0].ThreadID != "42" {
		t.Fatalf("files %+v", files)
	}
	if _, left := f.replies.Pop("1001", nil); left {
		t.Fatal("a reply stayed in the relay")
	}
}

// Feature: 排程與追蹤的主場主題
//
//	Scenario: 排程的輸出標成「待辦與提醒」，追蹤的結果沒有標，留在「跟協調者聊天」；送往的 chat 與話題不變
//	  Given 家用群組 1001 的 static 排程，和一筆到期、會完成的追蹤
//	  When tick
//	  Then 排程那則標 todos，追蹤結果標 coordinator
//
// spectra-scenario: schedule-management / Home schedule lands in the reminder topic
// spectra-scenario: telegram-home-topics / Each kind lands in its topic
func Test_Tick_MarksSchedulesAsRemindersAndFollowupsNot(t *testing.T) {
	f := newFixture(t)
	f.homeAt(nil)
	f.put(schedule.Schedule{ID: 1, Title: "提醒", Prompt: "喝水", Cron: "2026-08-01 09:00", NextRun: at("2026-08-01 01:00")})
	id := f.putFollowup(followup.Followup{})
	f.backend.script = func(*fakeSession, string) (agent.Finished, error) {
		f.complete(t, id, "部署完成")
		return agent.Finished{StopReason: "end_turn"}, nil
	}

	f.scheduler().Tick(t.Context())

	marked := map[hometopic.Kind]string{}
	for _, message := range f.messenger.sent {
		marked[message.topic] += message.text
	}
	if len(f.messenger.sent) != 2 || !strings.Contains(marked[hometopic.Todos], "喝水") || marked[hometopic.Coordinator] != "部署完成" {
		t.Fatalf("sent %+v", f.messenger.sent)
	}
}
