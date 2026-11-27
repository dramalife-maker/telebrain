package onboarding_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	onboardingdomain "telebrain/domain/onboarding"
	"telebrain/services/onboarding"
)

func markerIn(directory string) string {
	return filepath.Join(directory, "telebrain.db"+onboarding.ReplyMarkerSuffix)
}

// Feature: 大腦回合紀錄
//
//	Scenario: 回覆過的紀錄跨重啟保留，失敗原因不保留（setup-wizard: Completion view and next steps checklist）
//	  Given 沒有紀錄
//	  When 一次失敗、一次回覆、再一次失敗，然後以同一個標記檔重新建立
//	  Then 回覆會清掉失敗原因；失敗不取消回覆過；重新建立後仍是回覆過、沒有失敗原因
func Test_TurnLog_RemembersTheReplyAcrossRestarts(t *testing.T) {
	marker := markerIn(t.TempDir())
	log := onboarding.NewTurnLog(marker)
	initial := log.Turns()

	log.RecordFailure("codex", "not logged in")
	failed := log.Turns()
	log.RecordReply()
	replied := log.Turns()
	log.RecordFailure("claude", "timeout")
	failedAgain := log.Turns()
	restarted := onboarding.NewTurnLog(marker).Turns()

	if initial != (onboardingdomain.BrainTurns{}) || failed != (onboardingdomain.BrainTurns{Failure: "not logged in", FailedAgent: "codex"}) {
		t.Fatalf("initial %+v failed %+v", initial, failed)
	}
	if replied != (onboardingdomain.BrainTurns{HasReplied: true}) || failedAgain != (onboardingdomain.BrainTurns{HasReplied: true, Failure: "timeout", FailedAgent: "claude"}) {
		t.Fatalf("replied %+v failed again %+v", replied, failedAgain)
	}
	if restarted != (onboardingdomain.BrainTurns{HasReplied: true}) {
		t.Fatalf("restarted %+v", restarted)
	}
}

// Feature: 大腦回合紀錄
//
//	Scenario: 重設後回到沒有紀錄
//	  Given 回覆過且最近一次失敗
//	  When 重設
//	  Then 狀態全清、標記檔不存在；沒有標記檔時重設也沒事
func Test_TurnLog_Reset_ForgetsEverything(t *testing.T) {
	marker := markerIn(t.TempDir())
	log := onboarding.NewTurnLog(marker)
	log.Reset()
	log.RecordReply()
	log.RecordFailure("claude", "boom")

	log.Reset()

	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatalf("marker err = %v", err)
	}
	if state := log.Turns(); state != (onboardingdomain.BrainTurns{}) {
		t.Fatalf("state = %+v", state)
	}
}

// Feature: 大腦回合紀錄
//
//	Scenario: 過長的原因截斷
//	  Given 600 個中文字的原因
//	  When 記錄失敗
//	  Then 保留前 500 個字並以刪節號結尾
func Test_TurnLog_RecordFailure_BoundsTheReason(t *testing.T) {
	log := onboarding.NewTurnLog(markerIn(t.TempDir()))

	log.RecordFailure("claude", strings.Repeat("錯", 600))

	if reason := log.Turns().Failure; reason != strings.Repeat("錯", 500)+"…" {
		t.Fatalf("reason has %d runes", len([]rune(reason)))
	}
}

// Feature: 大腦回合紀錄
//
//	Scenario: 標記檔寫不進去時本次行程仍記得回覆過
//	  Given 標記檔路徑在不存在的資料夾
//	  When 記錄回覆
//	  Then 狀態為回覆過
func Test_TurnLog_RecordReply_SurvivesAnUnwritableMarker(t *testing.T) {
	log := onboarding.NewTurnLog(markerIn(filepath.Join(t.TempDir(), "missing")))

	log.RecordReply()

	if !log.Turns().HasReplied {
		t.Fatal("the reply was forgotten")
	}
}
