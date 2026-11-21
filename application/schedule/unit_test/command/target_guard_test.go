package command_test

import (
	"testing"

	"telebrain/application/schedule/command"
	"telebrain/application/schedule/unit_test/fake"
	"telebrain/domain/schedule"
)

const outsideChatError = "chat_id 不在允許清單內"

// targetCase is an edit of the target of the schedule seeded on chat 1001 (no thread).
type targetCase struct {
	name string
	// allowed are the allowed chats of the settings when the edit runs.
	allowed []int64
	chat    *string
	thread  *string
	wantErr string
	// wantChat and wantThread are the target stored afterwards; a zero wantThread is none.
	wantChat   int64
	wantThread int64
}

func targetCases() []targetCase {
	return []targetCase{
		{name: "to another allowed chat", allowed: []int64{1001, 2002}, chat: text("2002"), wantChat: 2002},
		{name: "to a chat that is not allowed", allowed: []int64{1001}, chat: text("3003"), wantErr: outsideChatError, wantChat: 1001},
		{name: "to a chat that is not allowed with a thread", allowed: []int64{1001}, chat: text("3003"), thread: text("5"), wantErr: outsideChatError, wantChat: 1001},
		{name: "only the thread of an allowed chat", allowed: []int64{1001}, thread: text("1348"), wantChat: 1001, wantThread: 1348},
		{name: "only the thread of a chat that is no longer allowed", allowed: []int64{2002}, thread: text("1348"), wantErr: outsideChatError, wantChat: 1001},
		{name: "the same target of a chat that is no longer allowed", allowed: []int64{2002}, chat: text("1001"), wantChat: 1001},
		{name: "no target", allowed: []int64{2002}, wantChat: 1001},
	}
}

func (testCase targetCase) check(t *testing.T, f *fixture, id int64, err error) {
	t.Helper()
	stored, getErr := f.repository.Get(t.Context(), id)
	if getErr != nil || stored == nil {
		t.Fatalf("schedule: %v", getErr)
	}
	switch {
	case testCase.wantErr == "" && err != nil:
		t.Fatalf("unexpected error %v", err)
	case testCase.wantErr != "" && (err == nil || err.Error() != testCase.wantErr):
		t.Fatalf("error = %v, want %q", err, testCase.wantErr)
	}
	var thread int64
	if stored.ThreadID != nil {
		thread = *stored.ThreadID
	}
	if stored.ChatID != testCase.wantChat || thread != testCase.wantThread {
		t.Fatalf("stored target %d/%d, want %d/%d", stored.ChatID, thread, testCase.wantChat, testCase.wantThread)
	}
	if testCase.wantErr != "" && len(f.publisher.Topics()) != 0 {
		t.Fatalf("a rejected edit published %v", f.publisher.Topics())
	}
}

// Feature: 修改排程目標的允許名單
//
//	Scenario: schedule_edit 改 chat_id／message_thread_id 時套用允許名單，不允許時回與建立相同的錯誤且不寫入（go-schedule-chat-guard: Schedule target changes respect the allow-list）
//	  Given 建立在聊天 1001 的排程，各種允許清單
//	  When 改到允許的聊天、清單外的聊天（含 thread）、只改 thread、聊天已不在清單時只改 thread、帶相同目標、不改目標
//	  Then 改後目標生效；清單外與「聊天已不在清單時只改 thread」回「chat_id 不在允許清單內」，目標不變、沒有發布；目標沒變的修改不受清單影響
func Test_EditSchedule_TargetChange_RespectsTheAllowlist_Table(t *testing.T) {
	for _, testCase := range targetCases() {
		t.Run(testCase.name, func(t *testing.T) {
			f := newFixture()
			id := f.seed(t)
			f.source = fake.Settings{Value: allowing(testCase.allowed...)}
			edit := command.NewEditSchedule(f.repository, f.source, f.projects, f.publisher, f.clock)

			_, err := edit.Handle(t.Context(), command.EditInput{ID: id, Title: text("改過"), ChatID: testCase.chat, ThreadID: testCase.thread})

			testCase.check(t, f, id, err)
		})
	}
}

// Feature: 修改排程目標的允許名單
//
//	Scenario: 主控台整份取代時同樣套用允許名單（go-schedule-chat-guard: Schedule target changes respect the allow-list）
//	  Given 建立在聊天 1001 的排程，各種允許清單
//	  When 取代成允許的聊天、清單外的聊天（含 thread）、只改 thread、聊天已不在清單時只改 thread、帶相同目標
//	  Then 與 schedule_edit 相同：清單外回「chat_id 不在允許清單內」，目標不變、沒有發布
func Test_ReplaceSchedule_TargetChange_RespectsTheAllowlist_Table(t *testing.T) {
	for _, testCase := range targetCases() {
		if testCase.chat == nil && testCase.thread == nil {
			continue
		}
		t.Run(testCase.name, func(t *testing.T) {
			f := newFixture()
			id := f.seed(t)
			f.source = fake.Settings{Value: allowing(testCase.allowed...)}
			replace := command.NewReplaceSchedule(f.repository, f.source, f.projects, f.publisher, f.clock)
			chat := "1001"
			if testCase.chat != nil {
				chat = *testCase.chat
			}

			err := replace.Handle(t.Context(), command.ReplaceInput{ID: id, Title: "改過", Prompt: "喝水", Sphere: "personal", ChatID: chat, ThreadID: testCase.thread})

			testCase.check(t, f, id, err)
		})
	}
}

func allowing(chats ...int64) schedule.Settings {
	changed := settings
	changed.AllowedChats = chats
	return changed
}
