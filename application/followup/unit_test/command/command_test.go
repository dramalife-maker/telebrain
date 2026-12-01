package command_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	followupcommand "telebrain/application/followup/command"
	"telebrain/application/followup/unit_test/fake"
	schedulefake "telebrain/application/schedule/unit_test/fake"
	"telebrain/domain/followup"
	"telebrain/domain/relay"
	"telebrain/domain/schedule"
)

var now = time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC)

func create(repository *fake.Followups) *followupcommand.CreateFollowup {
	settings := schedulefake.Settings{Value: schedule.Settings{Agents: []string{"a2", "fake"}, AllowedChats: []int64{-100}}}
	projects := schedulefake.Projects{Enabled: map[string]int64{"alpha": 7}}
	return followupcommand.NewCreateFollowup(repository, settings, projects, func() time.Time { return now })
}

func valid() followupcommand.NewInput {
	return followupcommand.NewInput{Title: " 查 CI ", Prompt: "看 pipeline", ChatID: "-100", AgentType: "fake"}
}

// Feature: 交辦追蹤
//
//	Scenario: 建立追蹤的輸入檢查與預設值（go-heartbeat-followups: Followup parity）
//	  Given 可用的 agent 是 a2 與 fake、專案 alpha 是 7，現在 2026-08-01 00:00 UTC
//	  When 以合法輸入、指定間隔與專案建立，以及空標題、空 prompt、空 chat、空 agent、未知 agent、間隔 59、chat 非整數、thread 非整數、未知專案各一次
//	  Then 合法的間隔預設 300 秒、第一次檢查在 5 分鐘後、標題去空白、attempt 0；指定的間隔與專案被採用；其餘都是 RuleError 並帶與 Rust 版相同的訊息，也沒有寫入
func Test_CreateFollowup(t *testing.T) {
	repository := fake.NewFollowups()
	command := create(repository)

	row, err := command.Handle(t.Context(), valid())
	custom := valid()
	interval, project, thread := int64(120), "alpha", "55"
	custom.IntervalSeconds, custom.Project, custom.ThreadID = &interval, &project, &thread
	second, secondErr := command.Handle(t.Context(), custom)

	if err != nil || row.Title != "查 CI" || row.IntervalSeconds != 300 || !row.NextRun.Equal(now.Add(5*time.Minute)) || row.AttemptCount != 0 || row.ChatID != -100 || row.ThreadID != nil {
		t.Fatalf("default %+v, %v", row, err)
	}
	if secondErr != nil || second.IntervalSeconds != 120 || !second.NextRun.Equal(now.Add(2*time.Minute)) || *second.ProjectID != 7 || *second.ThreadID != 55 {
		t.Fatalf("custom %+v, %v", second, secondErr)
	}

	rejections := []struct {
		name   string
		change func(*followupcommand.NewInput)
		want   string
	}{
		{"title", func(input *followupcommand.NewInput) { input.Title = " " }, "title 不能是空的。"},
		{"prompt", func(input *followupcommand.NewInput) { input.Prompt = "" }, "prompt 不能是空的。"},
		{"chat", func(input *followupcommand.NewInput) { input.ChatID = "" }, "chat_id 不能是空的。"},
		{"agent", func(input *followupcommand.NewInput) { input.AgentType = "" }, "agent_type 不能是空的。"},
		{"unknown agent", func(input *followupcommand.NewInput) { input.AgentType = "ghost" }, `沒有 "ghost" 這個 agent。可用的是：["a2", "fake"]`},
		{"interval", func(input *followupcommand.NewInput) { short := int64(59); input.IntervalSeconds = &short }, "interval_seconds 下限為 60。"},
		{"chat text", func(input *followupcommand.NewInput) { input.ChatID = "abc" }, "chat_id 不在允許清單內"},
		{"thread text", func(input *followupcommand.NewInput) { bad := "x"; input.ThreadID = &bad }, "message_thread_id 必須是整數。"},
	}
	for _, testCase := range rejections {
		input := valid()
		testCase.change(&input)
		_, err := command.Handle(t.Context(), input)
		var rule *followup.RuleError
		if !errors.As(err, &rule) || rule.Message != testCase.want {
			t.Errorf("%s: %v, want %q", testCase.name, err, testCase.want)
		}
	}
	missing := valid()
	ghost := "ghost"
	missing.Project = &ghost
	if _, err := command.Handle(t.Context(), missing); err == nil || !strings.Contains(err.Error(), "ghost") {
		t.Errorf("unknown project: %v", err)
	}
	if rows, _ := repository.List(t.Context(), 10); len(rows) != 2 {
		t.Fatalf("stored %d followups", len(rows))
	}
}

type deliveries struct{ calls []string }

func (notifier *deliveries) Deliver(_ context.Context, chatID string, threadID *string) {
	notifier.calls = append(notifier.calls, chatID+"/"+*threadID)
}

// Feature: 交辦追蹤
//
//	Scenario: 完成追蹤存下最終結果，排進該話題的回覆（不蓋掉已排隊的）並請 brain 取走結果；不是 active 的追蹤不能完成，空結果被拒（go-heartbeat-followups: Followup parity）
//	  Given 話題 5 的 active 追蹤，其中一筆的話題已有排隊的回覆
//	  When 完成兩筆、再完成第一筆一次、以空白結果完成
//	  Then 第一筆的結果被排進 relay、第二筆保留原回覆；通知了各自的聊天與話題；再完成回 nil；空白結果是 RuleError
func Test_CompleteFollowup(t *testing.T) {
	repository := fake.NewFollowups()
	thread, other := int64(5), int64(6)
	first := repository.Put(followup.Followup{ChatID: -100, ThreadID: &thread, NextRun: now})
	second := repository.Put(followup.Followup{ChatID: -100, ThreadID: &other, NextRun: now})
	replies := relay.New()
	queued := "6"
	replies.Put("-100", &queued, "進度", "plain")
	notices := &deliveries{}
	command := followupcommand.NewCompleteFollowup(repository, replies, notices)

	done, err := command.Handle(t.Context(), first, " 好了 ")
	_, secondErr := command.Handle(t.Context(), second, "第二筆")
	again, againErr := command.Handle(t.Context(), first, "再一次")
	_, blankErr := command.Handle(t.Context(), second, "  ")

	fiveReply, _ := replies.Pop("-100", ptr("5"))
	sixReply, _ := replies.Pop("-100", ptr("6"))
	var rule *followup.RuleError
	if err != nil || secondErr != nil || againErr != nil || done == nil || *done.ResultSummary != "好了" || again != nil || !errors.As(blankErr, &rule) {
		t.Fatalf("done %+v %v, second %v, again %v %v, blank %v", done, err, secondErr, again, againErr, blankErr)
	}
	if fiveReply.Text != "好了" || sixReply.Text != "進度" {
		t.Fatalf("replies %q %q", fiveReply.Text, sixReply.Text)
	}
	if len(notices.calls) != 2 || notices.calls[0] != "-100/5" || notices.calls[1] != "-100/6" {
		t.Fatalf("notified %v", notices.calls)
	}
}

func ptr(text string) *string { return &text }

// Feature: 交辦追蹤
//
//	Scenario: 目標聊天不在允許清單內的追蹤被拒，沒有寫入；允許的聊天照常建立（go-short-lived-agent-hardening: Followups respect the chat allow-list）
//	  Given 允許清單只有聊天 -100
//	  When 建立目標為 -100 與 -200 的追蹤
//	  Then -100 成功；-200 回 RuleError「chat_id 不在允許清單內」，儲存裡只有一筆
func Test_CreateFollowup_RefusesAChatOutsideTheAllowList(t *testing.T) {
	repository := fake.NewFollowups()
	command := create(repository)
	outside := valid()
	outside.ChatID = "-200"

	_, allowedErr := command.Handle(t.Context(), valid())
	_, outsideErr := command.Handle(t.Context(), outside)

	var rule *followup.RuleError
	rows, _ := repository.List(t.Context(), 10)
	if allowedErr != nil || !errors.As(outsideErr, &rule) || rule.Message != "chat_id 不在允許清單內" || len(rows) != 1 {
		t.Fatalf("allowed %v, outside %v, stored %d", allowedErr, outsideErr, len(rows))
	}
}

// Feature: model 的輸入檢查
//
//	Scenario: 建立追蹤時 agent_model 藏指令就拒絕，不寫入（go-agent-backends: Agent model and effort values are validated on input）
//	  Given 合法的追蹤輸入
//	  When agent_model 是 x&calc，以及是合法的模型 ID
//	  Then 前者回 RuleError 並提到 agent_model、沒有寫入；後者建立成功
func Test_CreateFollowup_RefusesAnUnsafeAgentModel(t *testing.T) {
	repository := fake.NewFollowups()
	handler := create(repository)
	injected := valid()
	injected.AgentModel = ptr("x&calc")
	allowed := valid()
	allowed.AgentModel = ptr("claude-opus-4-1[1m]")

	_, injectedErr := handler.Handle(t.Context(), injected)
	stored, _ := repository.Get(t.Context(), 1)
	row, allowedErr := handler.Handle(t.Context(), allowed)

	var rule *followup.RuleError
	if !errors.As(injectedErr, &rule) || !strings.Contains(rule.Message, "agent_model") || stored != nil {
		t.Fatalf("err %v, stored %+v", injectedErr, stored)
	}
	if allowedErr != nil || row.AgentModel == nil || *row.AgentModel != "claude-opus-4-1[1m]" {
		t.Fatalf("allowed %+v, %v", row, allowedErr)
	}
}
