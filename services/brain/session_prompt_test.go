package brain_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"telebrain/domain/session"
)

const threadPrompt = "thread 規則"

func (fixture *fixture) record(t *testing.T, threadID *string) session.Record {
	t.Helper()
	record, err := fixture.sessions.Get(t.Context(), "1001", threadID)
	if err != nil || record == nil {
		t.Fatalf("no session record: %v", err)
	}
	return *record
}

// Feature: 新底層 session 的提示詞
//
//	Scenario: resume 失敗而開新 session 時先收到話題提示詞再收到訊息（session-system-prompt: A freshly created underlying session receives both system prompt layers）
//	  Given 話題 11 的紀錄有提示詞，resume 會失敗
//	  When 話題送出訊息
//	  Then 新 session 依序收到提示詞、帶前綴的訊息
//
// spectra-scenario: session-system-prompt / Thread layer is sent
func Test_Brain_Handle_NewSession_ReceivesTheThreadPrompt(t *testing.T) {
	fixture := newFixture(t, nil)
	fixture.backend.resumeErr = errors.New("gone")
	topic, prompt := "11", threadPrompt
	_ = fixture.sessions.Upsert(t.Context(), session.Record{ChatID: "1001", ThreadID: &topic, AgentSessionID: "acp-old", Agent: text("fake"), SystemPrompt: &prompt}, time.Now())

	_ = fixture.brain.Handle(t.Context(), chatMessage("ping", &topic))

	fresh := promptsOf(fixture, 0)
	if len(fresh) != 2 || fresh[0] != threadPrompt || fresh[1] != "[chat_id=1001 thread=11]\nping" {
		t.Fatalf("prompts %q", fresh)
	}
}

// Feature: 新底層 session 的提示詞
//
//	Scenario: resume 成功時不重送提示詞（session-system-prompt: A freshly created underlying session receives both system prompt layers）
//	  Given 話題 11 的紀錄有提示詞，resume 會成功
//	  When 話題送出訊息
//	  Then 以 acp-old 恢復，agent 只收到帶前綴的訊息
//
// spectra-scenario: session-system-prompt / Successful resume does not resend the layer
func Test_Brain_Handle_ResumedSession_DoesNotResendPrompts(t *testing.T) {
	fixture := newFixture(t, nil)
	topic, prompt := "11", threadPrompt
	_ = fixture.sessions.Upsert(t.Context(), session.Record{ChatID: "1001", ThreadID: &topic, AgentSessionID: "acp-old", Agent: text("fake"), SystemPrompt: &prompt}, time.Now())

	_ = fixture.brain.Handle(t.Context(), chatMessage("ping", &topic))

	prompts := promptsOf(fixture, 0)
	if len(fixture.backend.resumed) != 1 || len(prompts) != 1 || prompts[0] != "[chat_id=1001 thread=11]\nping" {
		t.Fatalf("resumed %v, prompts %q", fixture.backend.resumed, prompts)
	}
}

// Feature: /agent 重建後的提示詞
//
//	Scenario: 切換 agent 後新 session 收到話題提示詞（session-system-prompt: A freshly created underlying session receives both system prompt layers）
//	  Given 話題 11 設定了提示詞，已有 live session
//	  When 切換到 cursor
//	  Then 新 session 收到提示詞
//
// spectra-scenario: session-system-prompt / Rebuilding a session via /agent also receives the layer
func Test_Brain_SwitchAgent_ResendsTheThreadPrompt(t *testing.T) {
	fixture := newFixture(t, withCursor)
	topic := "11"
	_ = fixture.brain.Handle(t.Context(), chatMessage("ping", &topic))
	_ = fixture.brain.SetSystemPrompt(t.Context(), "1001", &topic, threadPrompt)

	reply := fixture.brain.SwitchAgent(t.Context(), "1001", &topic, "cursor")

	fresh := promptsOf(fixture, 1)
	if reply != switchedReply || len(fresh) != 1 || fresh[0] != threadPrompt {
		t.Fatalf("reply %q, new session prompts %q", reply, fresh)
	}
}

// Feature: /system
//
//	Scenario: 設定、覆寫、清除 thread 提示詞；設定時立刻送到 live session，清除不送，agent 的回覆不會當成聊天訊息送出（go-project-system-prompt: Project switch and system prompt command parity）
//	  Given 話題 11 有 live session，agent 對提示詞排入一則 send_message 回覆
//	  When 設定「請簡短」、覆寫成「第二版」、再清除
//	  Then 回「system prompt 已更新。」兩次與「system prompt 已清除。」；live session 依序收到兩個提示詞且清除時沒有新的 prompt；紀錄的提示詞跟著變且 session id 不變；排入的回覆被丟棄、沒有新的聊天訊息
func Test_Brain_SetSystemPrompt_SetOverwriteClear(t *testing.T) {
	fixture := newFixture(t, nil)
	topic := "11"
	fixture.backend.script = func(_ context.Context, _ *fakeSession, prompt string) error {
		if prompt == "請簡短" || prompt == "第二版" {
			fixture.relay.Put("1001", &topic, "不該送出", "plain")
		}
		return nil
	}
	_ = fixture.brain.Handle(t.Context(), chatMessage("ping", &topic))
	operationsBefore := len(fixture.messenger.operations())
	idBefore := fixture.record(t, &topic).AgentSessionID

	first := fixture.brain.SetSystemPrompt(t.Context(), "1001", &topic, "請簡短")
	firstRecord := fixture.record(t, &topic)
	second := fixture.brain.SetSystemPrompt(t.Context(), "1001", &topic, "第二版")
	secondRecord := fixture.record(t, &topic)
	promptsBeforeClear := len(promptsOf(fixture, 0))
	cleared := fixture.brain.SetSystemPrompt(t.Context(), "1001", &topic, "")

	prompts := promptsOf(fixture, 0)
	if first != "system prompt 已更新。" || second != "system prompt 已更新。" || cleared != "system prompt 已清除。" {
		t.Fatalf("replies = %q %q %q", first, second, cleared)
	}
	if len(prompts) != promptsBeforeClear || prompts[len(prompts)-2] != "請簡短" || prompts[len(prompts)-1] != "第二版" {
		t.Fatalf("prompts = %q", prompts)
	}
	if firstRecord.SystemPrompt == nil || *firstRecord.SystemPrompt != "請簡短" || *secondRecord.SystemPrompt != "第二版" ||
		fixture.record(t, &topic).SystemPrompt != nil || firstRecord.AgentSessionID != idBefore {
		t.Fatalf("records = %+v %+v %+v", firstRecord, secondRecord, fixture.record(t, &topic))
	}
	if _, isQueued := fixture.relay.Pop("1001", &topic); isQueued || len(fixture.messenger.operations()) != operationsBefore {
		t.Fatalf("queued reply left over or chat operations grew: %d → %d", operationsBefore, len(fixture.messenger.operations()))
	}
}

// Feature: /system
//
//	Scenario: 沒有 live session 時先開 session 再送提示詞，之後的訊息不會重複送（go-project-system-prompt: Project switch and system prompt command parity）
//	  Given 話題 12 還沒有 session
//	  When 設定 thread 提示詞「請簡短」，再送出訊息
//	  Then 開了一個 session 並收到「請簡短」；紀錄存有提示詞；之後的訊息只多收到帶前綴的那則
func Test_Brain_SetSystemPrompt_OpensSessionWhenNoneIsLive(t *testing.T) {
	fixture := newFixture(t, nil)
	topic := "12"

	reply := fixture.brain.SetSystemPrompt(t.Context(), "1001", &topic, "請簡短")
	_ = fixture.brain.Handle(t.Context(), chatMessage("ping", &topic))

	prompts := promptsOf(fixture, 0)
	record := fixture.record(t, &topic)
	if reply != "system prompt 已更新。" || len(fixture.backend.sessions) != 1 || len(prompts) != 2 || prompts[0] != "請簡短" || prompts[1] != "[chat_id=1001 thread=12]\nping" {
		t.Fatalf("reply %q, sessions %d, prompts %q", reply, len(fixture.backend.sessions), prompts)
	}
	if record.SystemPrompt == nil || *record.SystemPrompt != "請簡短" || record.AgentSessionID != "acp-1" {
		t.Fatalf("record = %+v", record)
	}
}
