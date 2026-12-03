package brain_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"telebrain/services/brain"
)

func namedFixture(t *testing.T) *fixture {
	t.Helper()
	return newFixture(t, func(options *brain.Options) { options.Brain.DisplayName = "小美" })
}

// Feature: 助理顯示名稱
//
//	Scenario: 自送到聊天的狀態與錯誤訊息用顯示名稱，送給 agent 的內容不含它（assistant-display-name: Operator-facing text uses the display name）
//	  Given 顯示名稱「小美」
//	  When 開新 session 對話、重載、再讓一個回合失敗
//	  Then 重載回「小美 session 已重載。」、失敗訊息以「小美出錯：」開頭；送給 agent 的所有 prompt（含開場說明與摘要請求）都沒有「小美」
//
// spectra-scenario: assistant-display-name / Agents do not learn the name
func Test_Brain_DisplayName_InRepliesNotInPrompts(t *testing.T) {
	fixture := namedFixture(t)
	fixture.queueReply("好", "plain")

	first := fixture.brain.Handle(t.Context(), message("哈囉"))
	reloaded := fixture.brain.Reload(t.Context(), "1001", nil)
	fixture.backend.script = func(_ context.Context, _ *fakeSession, prompt string) error {
		if strings.Contains(prompt, "壞掉") {
			return errors.New("boom")
		}
		return nil
	}
	failed := fixture.brain.Handle(t.Context(), message("壞掉"))

	var sent []string
	for _, op := range fixture.messenger.operations() {
		sent = append(sent, op.text)
	}
	if first != nil || failed != nil || reloaded != "小美 session 已重載。" || !strings.Contains(strings.Join(sent, "\n"), "小美出錯：\nboom") {
		t.Fatalf("errors %v %v, reloaded %q, sent %q", first, failed, reloaded, sent)
	}
	prompts := fixture.backend.snapshotPrompts()
	if len(prompts) < 4 || strings.Contains(strings.Join(prompts, "\n"), "小美") {
		t.Fatalf("%d prompts, one of them names the assistant", len(prompts))
	}
}

// Feature: 助理顯示名稱
//
//	Scenario: 重載失敗的訊息用顯示名稱（assistant-display-name: Operator-facing text uses the display name）
//	  Given 顯示名稱「小美」，agent 開不起來
//	  When 重載
//	  Then 回「小美重載失敗：」開頭的訊息
func Test_Brain_DisplayName_ReloadFailure(t *testing.T) {
	fixture := namedFixture(t)
	fixture.backend.openErr = errors.New("no cli")

	reply := fixture.brain.Reload(t.Context(), "1001", nil)

	if reply != "小美重載失敗：no cli" {
		t.Fatalf("reply = %q", reply)
	}
}
