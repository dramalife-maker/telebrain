package chat_test

import (
	"slices"
	"testing"

	"telebrain/domain/chat"
)

// Feature: 回覆送出後才執行的工作
//
//	Scenario: 登記的工作等到釋放才依序執行，沒有登記處時立刻執行（go-project-commands: Task prompt follows its confirmation）
//	  Given 一個帶登記處的 context 與一個沒有登記處的 context
//	  When 在前者登記兩個工作、釋放前後各檢查一次；在後者登記一個工作
//	  Then 前者釋放前沒有任何工作執行，釋放後依登記順序執行且只執行一次；後者登記時立刻執行
func Test_AfterReply_RunsOnReleaseOrImmediately(t *testing.T) {
	var order []string
	ctx, release := chat.WithAfterReply(t.Context())

	chat.AfterReply(ctx, func() { order = append(order, "first") })
	chat.AfterReply(ctx, func() { order = append(order, "second") })
	beforeRelease := slices.Clone(order)
	release()
	release()
	afterRelease := slices.Clone(order)
	chat.AfterReply(t.Context(), func() { order = append(order, "immediate") })

	if len(beforeRelease) != 0 || !slices.Equal(afterRelease, []string{"first", "second"}) || !slices.Equal(order, []string{"first", "second", "immediate"}) {
		t.Fatalf("before %v, after %v, final %v", beforeRelease, afterRelease, order)
	}
}

// Feature: 回覆送出後才執行的工作
//
//	Scenario: 釋放之後才登記的工作立刻執行（go-project-commands: Task prompt follows its confirmation）
//	  Given 已經釋放的登記處
//	  When 再登記一個工作
//	  Then 該工作立刻執行
func Test_AfterReply_RegisteredAfterReleaseRunsAtOnce(t *testing.T) {
	ctx, release := chat.WithAfterReply(t.Context())
	release()
	ran := false

	chat.AfterReply(ctx, func() { ran = true })

	if !ran {
		t.Fatal("the work registered after the release did not run")
	}
}
