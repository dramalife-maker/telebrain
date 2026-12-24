package studio_test

import (
	"testing"

	studiodomain "telebrain/domain/studio"
)

// Feature: 改帳號資料夾後的工作室
//
//	Scenario: 工作室 PM 下次從筆記重開（claude-account-dir: Changing an account folder starts its conversations again）
//	  Given PM 開了一件任務，worker 在跑，工作室用 Provider 7
//	  When 另一個 Provider 的帳號資料夾改變，再來 Provider 7 的改變
//	  Then 前者不動；後者讓 PM stopped，worker 仍在跑；下一句話開新的 PM
//
// spectra-scenario: settings-sqlite-store / Changing an account folder starts its conversations again
func Test_PM_RestartsWhenItsProviderFolderChanges(t *testing.T) {
	h := newHarness(t)
	h.useScripts(once("開任務", func(session *fakeSession) {
		h.call(session, "studio_task_new", `{"task":"整理 TODO"}`)
	}), holdTurn, nil)
	created := h.newStudio("整理")
	h.say(created.ID, "開任務")
	worker := h.waitRole(roleWorker, 1)
	pmRow := h.sessionsOf(created.ID)[0]

	untouched, otherErr := h.manager.RestartPMsOfProviders(h.ctx, map[int64]bool{codexProviderID: true})
	restarted, err := h.manager.RestartPMsOfProviders(h.ctx, map[int64]bool{claudeProviderID: true})
	h.say(created.ID, "還在嗎")
	fresh := h.waitRole(rolePM, 2)
	h.waitPrompt(fresh, "還在嗎")

	if len(untouched) != 0 || otherErr != nil {
		t.Fatalf("a studio of another provider was touched: %v %v", untouched, otherErr)
	}
	if len(restarted) != 1 || restarted[0] != created.ID || err != nil || h.session(pmRow.ID).Status != studiodomain.SessionStopped {
		t.Fatalf("restarted %v %v, old PM %+v", restarted, err, h.session(pmRow.ID))
	}
	if worker.closed.Load() || h.task(1).Status != studiodomain.TaskRunning {
		t.Errorf("worker closed %v, task %+v", worker.closed.Load(), h.task(1))
	}
}
