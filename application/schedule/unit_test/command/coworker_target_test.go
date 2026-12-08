package command_test

import (
	"strings"
	"testing"

	followupcommand "telebrain/application/followup/command"
	followupfake "telebrain/application/followup/unit_test/fake"
	"telebrain/application/schedule/command"
	"telebrain/domain/schedule"
)

// Feature: 同事群組不能當目標
//
//	Scenario: 建立、改到、或編輯停在同事群組上的排程與追蹤一律拒絕
//	  Given chat 1001 可用、-300 是同事群組
//	  When 對 -300 建排程與追蹤、把排程改到 -300、在 1001 變成同事群組後只改標題
//	  Then 全部回「同事群組不能當排程或通知的目標」，什麼都沒改
//
// spectra-scenario: coworker-bot / Schedule to a coworker group is refused
func Test_CoworkerGroupsCannotBeTargets(t *testing.T) {
	f := newFixture()
	f.source.Value.CoworkerChats = []int64{-300}
	id := f.seed(t)
	input := schedule.NewInput{Title: "晨會", Kind: "static", Prompt: "喝水", Cron: "0 9 * * *", IsRecurring: true, Sphere: "personal", ChatID: "-300"}
	edit := command.NewEditSchedule(f.repository, f.source, f.publisher, f.clock)
	chat, title := "-300", "改名"

	_, createErr := f.create().Handle(t.Context(), input)
	_, moveErr := edit.Handle(t.Context(), command.EditInput{ID: id, ChatID: &chat})
	_, followErr := followupcommand.NewCreateFollowup(followupfake.NewFollowups(), f.source, f.clock).Handle(t.Context(), followupcommand.NewInput{
		Title: "查 CI", Prompt: "看", ChatID: "-300", AgentType: "fake",
	})
	f.source.Value.CoworkerChats, f.source.Value.AllowedChats = []int64{1001}, nil
	_, staleErr := command.NewEditSchedule(f.repository, f.source, f.publisher, f.clock).Handle(t.Context(), command.EditInput{ID: id, Title: &title})

	for name, err := range map[string]error{"create": createErr, "move": moveErr, "followup": followErr, "stale edit": staleErr} {
		if err == nil || !strings.Contains(err.Error(), schedule.CoworkerTarget) {
			t.Errorf("%s: %v", name, err)
		}
	}
	stored, _ := f.repository.List(t.Context())
	if len(stored) != 1 || stored[0].ChatID != 1001 || stored[0].Title != "晨會" {
		t.Fatalf("stored = %+v", stored)
	}
}
