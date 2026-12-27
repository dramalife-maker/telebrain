package studio_test

import (
	"strings"
	"testing"

	"telebrain/domain/studio"
	"telebrain/domain/untrusted"
)

// Feature: worker 認得擁有者自己的話
//
//	Scenario: 擁有者在任務頁說的話與選的選項，以方括號標頭開頭送給 worker
//	  Given 擁有者在任務頁寫的兩行話，與 worker 寫的、含角括號與換行的選項標籤
//	  When 組 OwnerToWorkerPrompt 與 AnswerPrompt
//	  Then 前者是單獨一行的 [擁有者直接跟你說] 接擁有者的原話；後者是 [擁有者選了] 接淨化後的標籤，只有一行
//
// spectra-scenario: studios / Owner answers by a button
// spectra-scenario: studios / Owner adds a detail on the task page
func Test_OwnerWordsToWorker_BracketedHeaders(t *testing.T) {
	spoken := studio.OwnerToWorkerPrompt("只合併 Windows 那組\n其他 <先別動>")
	chosen := studio.AnswerPrompt(untrusted.Of("全部<保留>\n就好"))

	if spoken != "[擁有者直接跟你說]\n只合併 Windows 那組\n其他 <先別動>" {
		t.Errorf("owner to worker %q", spoken)
	}
	if chosen != "[擁有者選了] 全部保留 就好" {
		t.Errorf("answer %q", chosen)
	}
}

// Feature: worker 認得擁有者自己的話
//
//	Scenario: worker 的第一個 prompt 用兩個標頭說明哪些是擁有者自己的話
//	  Given 一件任務
//	  When 組 worker 與接續、接著做的第一個 prompt
//	  Then 都寫明 [擁有者選了] 與 [擁有者直接跟你說] 開頭的是擁有者自己的決定；接著做的提示說照 [擁有者直接跟你說] 後面的話繼續
func Test_WorkerPrompts_NameOwnerHeaders(t *testing.T) {
	task := studio.Task{TaskText: "整理 TODO"}
	access := studio.Access{Folder: "C:/studios/1"}
	for name, prompt := range map[string]string{
		"WorkerPrompt":         studio.WorkerPrompt(untrusted.Of(task.TaskText), access),
		"ResumedWorkerPrompt":  studio.ResumedWorkerPrompt(studio.BreakStopped, task, untrusted.Of("讀到一半"), access),
		"ReopenedWorkerPrompt": studio.ReopenedWorkerPrompt(task, untrusted.Of("整理完了"), access),
	} {
		for _, want := range []string{"開頭標著 [擁有者選了]", "開頭標著 [擁有者直接跟你說]"} {
			if !strings.Contains(prompt, want) {
				t.Errorf("%s lacks %q:\n%s", name, want, prompt)
			}
		}
	}
	for name, prompt := range map[string]string{
		"ReopenedPrompt":       studio.ReopenedPrompt(access),
		"ReopenedWorkerPrompt": studio.ReopenedWorkerPrompt(task, untrusted.Of("整理完了"), access),
	} {
		if !strings.Contains(prompt, "照下面 [擁有者直接跟你說] 後面的話繼續") {
			t.Errorf("%s does not point to the owner header:\n%s", name, prompt)
		}
	}
}
