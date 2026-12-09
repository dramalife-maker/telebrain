package mcp

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	followupcommand "telebrain/application/followup/command"
	followupquery "telebrain/application/followup/query"
	followupfake "telebrain/application/followup/unit_test/fake"
	schedulefake "telebrain/application/schedule/unit_test/fake"
	"telebrain/domain/relay"
	"telebrain/domain/schedule"
)

type quietNotifier struct{ delivered int }

func (notifier *quietNotifier) Deliver(context.Context, string, *string) { notifier.delivered++ }

type followupFixture struct {
	tools      *FollowupTools
	repository *followupfake.Followups
	replies    *relay.Relay
	notifier   *quietNotifier
}

func newFollowupFixture(threads ThreadResolver) *followupFixture {
	repository, replies, notifier := followupfake.NewFollowups(), relay.New(), &quietNotifier{}
	now := time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC)
	settings := schedulefake.Settings{Value: schedule.Settings{Agents: []string{"fake"}, AllowedChats: []int64{1001}}}
	tools := NewFollowupTools(
		followupcommand.NewCreateFollowup(repository, settings, func() time.Time { return now }),
		followupquery.NewListFollowups(repository), followupcommand.NewCancelFollowup(repository),
		followupcommand.NewCompleteFollowup(repository, replies, notifier, nil), threads,
	)
	return &followupFixture{tools: tools, repository: repository, replies: replies, notifier: notifier}
}

func followupArguments() FollowupAddArguments {
	return FollowupAddArguments{Title: "查 CI", Prompt: "看 pipeline 好了沒", ChatID: "1001", AgentType: "fake"}
}

// Feature: MCP 交辦追蹤工具
//
//	Scenario: followup_add／list／cancel 的文字與 Rust 相同：建立回編號與一行摘要（預設 every 300s），漏帶 thread 時以聊天唯一的 session 補上，驗證失敗回「錯誤：…」，取消只對 active 有效（go-heartbeat-followups: Followup parity）
//	  Given 聊天 1001 只有一個 thread 為 55 的 session
//	  When 建立（沒帶 thread）、列出、建立未知 agent 的、取消、再取消、列出空的
//	  Then 「已建立 followup F-1。」加摘要含 every 300s 與 thread=55；清單有該筆；未知 agent 回「錯誤：沒有 "ghost" 這個 agent。可用的是：["fake"]」；取消回「followup F-1 已取消。」，再取消回「錯誤：找不到可取消的 followup F-1。」；沒有追蹤時回「目前沒有 followup。」
func Test_FollowupTools_AddListCancel(t *testing.T) {
	fixture := newFollowupFixture(fixedThreads{"1001": "55"})
	empty := newFollowupFixture(nil).tools.List(t.Context())
	unknown := followupArguments()
	unknown.AgentType = "ghost"

	added := fixture.tools.Add(t.Context(), followupArguments())
	listed := fixture.tools.List(t.Context())
	rejected := fixture.tools.Add(t.Context(), unknown)
	cancelled := fixture.tools.Cancel(t.Context(), FollowupIDArguments{FollowupID: 1})
	again := fixture.tools.Cancel(t.Context(), FollowupIDArguments{FollowupID: 1})

	if !strings.HasPrefix(added, "已建立 followup F-1。\nF-1 查 CI → 下次 2026-08-01 00:05:00 UTC · every 300s · attempt 0 · chat=1001 thread=55 · agent=fake") || !strings.Contains(listed, "F-1 ") || !strings.Contains(listed, "看 pipeline 好了沒") {
		t.Fatalf("added %q, listed %q", added, listed)
	}
	if rejected != `錯誤：沒有 "ghost" 這個 agent。可用的是：["fake"]` || cancelled != "followup F-1 已取消。" || again != "錯誤：找不到可取消的 followup F-1。" || empty != "目前沒有 followup。" {
		t.Fatalf("rejected %q, cancelled %q, again %q, empty %q", rejected, cancelled, again, empty)
	}
}

// Feature: MCP 交辦追蹤工具
//
//	Scenario: followup_complete 存下結果、排進回覆並通知 brain；只對 active 有效，空結果被拒（go-heartbeat-followups: Followup parity）
//	  Given 一筆 active 追蹤
//	  When 以空白結果完成、以結果完成、再完成一次、完成不存在的編號
//	  Then 「錯誤：result_summary 不能是空的。」；「followup F-1 已完成。」加摘要含 [done] 與 result=…；通知了一次、回覆是結果；再完成回「錯誤：找不到可完成的 active followup F-1。」，別筆（F-9）回「錯誤：followup F-9 不是這次執行的 followup（F-1）。」
func Test_FollowupTools_Complete(t *testing.T) {
	fixture := newFollowupFixture(nil)
	fixture.tools.Add(t.Context(), followupArguments())
	var recorded []string
	run := fixture.tools.forRun(1, func(id int64, summary string) { recorded = append(recorded, fmt.Sprintf("%d:%s", id, summary)) })

	blank := run.Complete(t.Context(), FollowupCompleteArguments{FollowupID: 1, ResultSummary: " "})
	done := run.Complete(t.Context(), FollowupCompleteArguments{FollowupID: 1, ResultSummary: "部署完成"})
	again := run.Complete(t.Context(), FollowupCompleteArguments{FollowupID: 1, ResultSummary: "再一次"})
	missing := run.Complete(t.Context(), FollowupCompleteArguments{FollowupID: 9, ResultSummary: "x"})

	reply, _ := fixture.replies.Pop("1001", nil)
	if blank != "錯誤：result_summary 不能是空的。" || !strings.HasPrefix(done, "followup F-1 已完成。\nF-1 [done] 查 CI") || !strings.HasSuffix(done, " · result=部署完成") {
		t.Fatalf("blank %q, done %q", blank, done)
	}
	if again != "錯誤：找不到可完成的 active followup F-1。" || missing != "錯誤：followup F-9 不是這次執行的 followup（F-1）。" || fixture.notifier.delivered != 1 || reply.Text != "部署完成" {
		t.Fatalf("again %q, missing %q, delivered %d, reply %q", again, missing, fixture.notifier.delivered, reply.Text)
	}
	if len(recorded) != 1 || recorded[0] != "1:部署完成" {
		t.Fatalf("results told to the registry: %q; only the completion that was accepted counts", recorded)
	}
}
