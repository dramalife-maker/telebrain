package brain_test

import (
	"slices"
	"testing"
	"time"

	"telebrain/domain/chat"
)

// Feature: /task 原句在確認回覆之後才執行
//
//	Scenario: 背景執行原句要等指令回覆送出後才開始，佔位訊息不會搶在確認回覆之前（go-project-commands: Task prompt follows its confirmation）
//	  Given 帶「回覆後」登記處的 context，agent 不回任何東西
//	  When OpenTask 收到說明，釋放前後各檢查一次
//	  Then 釋放前新 session 沒有收到原句、聊天沒有任何訊息；釋放並等回合結束後才收到原句且送出佔位訊息
func Test_Brain_OpenTask_RunsTheDescriptionAfterTheReplyIsReleased(t *testing.T) {
	fixture := newProjectFixture(t, nil)
	fixture.answerExtraction(`{"project": null, "title": "標題"}`)
	ctx, release := chat.WithAfterReply(t.Context())

	reply := fixture.brain.OpenTask(ctx, "1001", "做事", nil)
	time.Sleep(200 * time.Millisecond)
	promptsBeforeRelease := slices.Clone(promptsOf(fixture.fixture, 1))
	operationsBeforeRelease := len(fixture.messenger.operations())
	release()
	fixture.brain.Wait()

	if reply != taskReply || len(promptsBeforeRelease) != 0 || operationsBeforeRelease != 0 {
		t.Fatalf("reply %q, prompts before release %q, operations before release %d", reply, promptsBeforeRelease, operationsBeforeRelease)
	}
	if prompts := promptsOf(fixture.fixture, 1); len(prompts) != 1 || prompts[0] != "做事" || len(fixture.messenger.operations()) == 0 {
		t.Fatalf("prompts after release = %q, operations %d", prompts, len(fixture.messenger.operations()))
	}
}
