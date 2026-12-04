package selfupdate_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"telebrain/services/desktop/selfupdate"
)

// readyUpdate is a fixture with a downloaded version, and a record of what the previous copy held when the restart was
// asked for.
func readyUpdate(t *testing.T) (*fixture, *[]string) {
	t.Helper()
	f := newFixture(t, "0.16.0", &release{tag: "v0.16.1"})
	atRestart := &[]string{}
	f.manager.SetRestartForTest(func(context.Context) error {
		content, err := os.ReadFile(f.previous)
		if err != nil {
			content = []byte(err.Error())
		}
		*atRestart = append(*atRestart, string(content))
		return nil
	})
	f.check(t)
	if err := f.manager.Download(); err != nil {
		t.Fatal(err)
	}
	f.waitState(t)
	return f, atRestart
}

// Feature: 保留上一版供手動換回
//
//	Scenario: 交給 helper 之前，目前的執行檔已複製成旁邊的 .prev.exe，覆蓋舊的；狀態帶這個路徑（desktop-self-update: Previous version kept for manual rollback）
//	  Given ready 的 0.16.1、旁邊有更舊的 .prev.exe
//	  When 重新啟動
//	  Then 重啟開始時 .prev.exe 內容是目前的執行檔；沒有暫存檔留下；狀態的 previous 是它的路徑
//
// spectra-scenario: desktop-self-update / Copy made before restart
func Test_Restart_KeepsThePreviousExecutable(t *testing.T) {
	f, atRestart := readyUpdate(t)
	before := f.manager.Status(t.Context()).Previous
	if err := os.WriteFile(f.previous, []byte("0.15.0"), 0o600); err != nil {
		t.Fatal(err)
	}

	err := f.manager.Restart(t.Context())
	status := f.manager.Status(t.Context())
	leftovers, _ := filepath.Glob(f.previous + ".*")

	if err != nil || len(*atRestart) != 1 || (*atRestart)[0] != runningExecutable || status.Previous != f.previous || before != "" || len(leftovers) != 0 {
		t.Fatalf("err %v, at restart %q, previous %q (before %q), leftovers %v", err, *atRestart, status.Previous, before, leftovers)
	}
}

// Feature: 保留上一版供手動換回
//
//	Scenario: 複製不了就不重啟，仍是 ready（desktop-self-update: Previous version kept for manual rollback）
//	  Given ready 的更新，.prev.exe 的位置是一個非空資料夾
//	  When 重新啟動
//	  Then 回 ErrBackup、沒有呼叫重啟、狀態 ready 帶 update_backup_failed
//
// spectra-scenario: desktop-self-update / Copy fails
func Test_Restart_RefusedWhenTheCopyFails(t *testing.T) {
	f, atRestart := readyUpdate(t)
	if err := os.MkdirAll(filepath.Join(f.previous, "in-the-way"), 0o750); err != nil {
		t.Fatal(err)
	}

	err := f.manager.Restart(t.Context())
	status := f.manager.Status(t.Context())
	leftovers, _ := filepath.Glob(f.previous + ".*")

	if !errors.Is(err, selfupdate.ErrBackup) || len(*atRestart) != 0 || status.State != selfupdate.StateReady || status.Error == nil || status.Error.Code != "update_backup_failed" || status.Previous != "" || len(leftovers) != 0 {
		t.Fatalf("err %v, restarts %d, status %+v %+v, leftovers %v", err, len(*atRestart), status, status.Error, leftovers)
	}
}
