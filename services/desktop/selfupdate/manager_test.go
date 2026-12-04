package selfupdate_test

import (
	"errors"
	"testing"

	"telebrain/services/desktop/selfupdate"
)

// Feature: 新版檢查
//
//	Scenario: 只有比目前版本新、且不是略過版號的正式版才算有新版；dev 版號停用（desktop-self-update: Update check against GitHub stable releases）
//	  Given 各種目前版本、最新正式版與略過版號
//	  When 檢查
//	  Then 狀態依表格；有新版時帶版號與說明
//
// spectra-scenario: desktop-self-update / Newer release found
// spectra-scenario: desktop-self-update / Automatic check disabled / version comparison
func Test_Check_VersionComparison(t *testing.T) {
	for name, test := range map[string]struct {
		current, latest, skipped string
		want                     selfupdate.State
	}{
		"newer":                    {"0.16.0", "v0.16.1", "", selfupdate.StateAvailable},
		"same":                     {"0.16.0", "v0.16.0", "", selfupdate.StateIdle},
		"same with a build suffix": {"0.16.0+abc1234", "v0.16.0", "", selfupdate.StateIdle},
		"skipped":                  {"0.16.0", "v0.16.1", "0.16.1", selfupdate.StateIdle},
		"newer than the skipped":   {"0.16.0", "v0.16.2", "0.16.1", selfupdate.StateAvailable},
		"dev":                      {"dev", "v0.16.1", "", selfupdate.StateDisabled},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t, test.current, &release{tag: test.latest, notes: "修正"})
			f.preferences.skipped = test.skipped

			err := f.manager.Check(t.Context())
			status := f.manager.Status(t.Context())

			if status.State != test.want || status.Current != test.current || (test.want == selfupdate.StateDisabled) != errors.Is(err, selfupdate.ErrDisabled) {
				t.Fatalf("status %+v, err %v", status, err)
			}
			if test.want == selfupdate.StateAvailable && (status.Latest != test.latest[1:] || status.Notes != "修正" || status.CheckedAt == nil || status.Error != nil) {
				t.Fatalf("status %+v", status)
			}
		})
	}
}

// Feature: 新版檢查
//
//	Scenario: 草稿、預發布與沒有任何發布都視為已是最新（desktop-self-update: Update check against GitHub stable releases）
//	  Given 最新發布是預發布、草稿，或 404
//	  When 檢查
//	  Then 狀態 idle、沒有最新版號、沒有錯誤
//
// spectra-scenario: desktop-self-update / Prerelease ignored
func Test_Check_OnlyStableReleasesCount(t *testing.T) {
	for name, latest := range map[string]*release{
		"prerelease": {tag: "v0.17.0-rc1", prerelease: true},
		"draft":      {tag: "v0.17.0", draft: true},
		"no release": nil,
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t, "0.16.0", latest)

			status := f.check(t)

			if status.State != selfupdate.StateIdle || status.Latest != "" || status.Error != nil {
				t.Fatalf("status %+v", status)
			}
		})
	}
}

// Feature: 新版檢查
//
//	Scenario: 檢查失敗保留上次結果並記錯誤碼；從沒成功過時狀態是 error（desktop-self-update: Update check against GitHub stable releases）
//	  Given 上次查到 0.16.1，之後 GitHub 回 500；另一個從沒成功過
//	  When 再檢查
//	  Then 前者仍是 available、最新 0.16.1、錯誤 network；後者是 error、錯誤 network
//
// spectra-scenario: desktop-self-update / Network error keeps last result
func Test_Check_NetworkErrorKeepsTheLastResult(t *testing.T) {
	f := newFixture(t, "0.16.0", &release{tag: "v0.16.1"})
	f.check(t)
	f.github.set(func() { f.github.broken = true })
	kept := f.manager.Check(t.Context())
	status := f.manager.Status(t.Context())

	never := newFixture(t, "0.16.0", &release{tag: "v0.16.1"})
	never.github.set(func() { never.github.broken = true })
	_ = never.manager.Check(t.Context())
	failed := never.manager.Status(t.Context())

	if kept == nil || status.State != selfupdate.StateAvailable || status.Latest != "0.16.1" || status.Error == nil || status.Error.Code != "network" {
		t.Fatalf("err %v, status %+v", kept, status)
	}
	if failed.State != selfupdate.StateError || failed.Error == nil || failed.Error.Code != "network" {
		t.Fatalf("status %+v", failed)
	}
}

// Feature: 新版檢查
//
//	Scenario: 發布沒有可驗證的執行檔時不提供下載（desktop-self-update: Verified download and self-replacement）
//	  Given 沒有 checksums.txt、checksums.txt 沒有這個檔、執行檔名稱版號對不上的發布
//	  When 檢查
//	  Then 錯誤 release_invalid，狀態不是 available
func Test_Check_RefusesAReleaseThatCannotBeVerified(t *testing.T) {
	for name, latest := range map[string]*release{
		"no checksums":       {tag: "v0.16.1", checksum: "none"},
		"checksum of others": {tag: "v0.16.1", checksum: "00ff  other.exe"},
		"another version":    {tag: "v0.16.1", assetName: "telebrain-desktop-v0.16.0-windows-amd64.exe"},
		"another name":       {tag: "v0.16.1", assetName: "telebrain-v0.16.1.zip"},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t, "0.16.0", latest)

			_ = f.manager.Check(t.Context())
			status := f.manager.Status(t.Context())

			if status.State != selfupdate.StateError || status.Error == nil || status.Error.Code != "release_invalid" {
				t.Fatalf("status %+v, error %+v", status, status.Error)
			}
			if err := f.manager.Download(); !errors.Is(err, selfupdate.ErrState) {
				t.Fatalf("download: %v", err)
			}
		})
	}
}

// Feature: 下載與驗證
//
//	Scenario: 驗證通過才是 ready；ready 時檢查不改狀態、再下載被拒（desktop-self-update: Verified download and self-replacement）
//	  Given 有新版
//	  When 下載，之後檢查並再下載
//	  Then ready、進度 100；檢查後仍 ready；第二次下載回 update_state
func Test_Download_ReachesReadyOnce(t *testing.T) {
	f := newFixture(t, "0.16.0", &release{tag: "v0.16.1"})
	f.check(t)

	if err := f.manager.Download(); err != nil {
		t.Fatal(err)
	}
	ready := f.waitState(t)
	f.github.set(func() { f.github.latest = &release{tag: "v0.16.2"} })
	after := f.check(t)
	again := f.manager.Download()

	if ready.State != selfupdate.StateReady || ready.Progress != 100 || ready.Error != nil {
		t.Fatalf("ready %+v, error %+v", ready, ready.Error)
	}
	if after.State != selfupdate.StateReady || after.Latest != "0.16.1" || !errors.Is(again, selfupdate.ErrState) {
		t.Fatalf("after %+v, again %v", after, again)
	}
}

// Feature: 下載與驗證
//
//	Scenario: SHA256 不符時丟棄下載，回到 available 並記 checksum_mismatch（desktop-self-update: Verified download and self-replacement）
//	  Given checksums.txt 的雜湊和執行檔不同
//	  When 下載
//	  Then 狀態 available、錯誤 checksum_mismatch、不能重新啟動
//
// spectra-scenario: desktop-self-update / Checksum mismatch
func Test_Download_ChecksumMismatch(t *testing.T) {
	f := newFixture(t, "0.16.0", &release{tag: "v0.16.1", checksum: "00112233445566778899aabbccddeeff00112233445566778899aabbccddeeff  telebrain-desktop-v0.16.1-windows-amd64.exe"})
	f.check(t)

	if err := f.manager.Download(); err != nil {
		t.Fatal(err)
	}
	status := f.waitState(t)
	restart := f.manager.Restart(t.Context())

	if status.State != selfupdate.StateAvailable || status.Error == nil || status.Error.Code != "checksum_mismatch" || status.Progress != 0 || !errors.Is(restart, selfupdate.ErrState) {
		t.Fatalf("status %+v, error %+v, restart %v", status, status.Error, restart)
	}
}

// Feature: 下載與驗證
//
//	Scenario: 下載中斷時回到 available 並記 network（desktop-self-update: Update check against GitHub stable releases）
//	  Given 執行檔下載回 502
//	  When 下載
//	  Then 狀態 available、錯誤 network；可以再下載
func Test_Download_NetworkError(t *testing.T) {
	f := newFixture(t, "0.16.0", &release{tag: "v0.16.1"})
	f.check(t)
	f.github.set(func() { f.github.brokenDownload = true })

	if err := f.manager.Download(); err != nil {
		t.Fatal(err)
	}
	failed := f.waitState(t)
	f.github.set(func() { f.github.brokenDownload = false })
	if err := f.manager.Download(); err != nil {
		t.Fatal(err)
	}
	retried := f.waitState(t)

	if failed.State != selfupdate.StateAvailable || failed.Error == nil || failed.Error.Code != "network" || retried.State != selfupdate.StateReady {
		t.Fatalf("failed %+v %+v, retried %+v", failed, failed.Error, retried)
	}
}

// Feature: 略過版本
//
//	Scenario: 略過後該版不再算有新版，出現更新的版本時重新提示（desktop-self-update: Update notice in the console）
//	  Given 有新版 0.16.1
//	  When 略過 0.16.1，再檢查；之後發布 0.16.2
//	  Then 略過後 idle 且不算有新版；0.16.2 又是 available
//
// spectra-scenario: desktop-self-update / Skip hides the marker
func Test_Skip_HidesOnlyThatVersion(t *testing.T) {
	f := newFixture(t, "0.16.0", &release{tag: "v0.16.1"})
	f.check(t)
	before := f.manager.Available(t.Context())

	if err := f.manager.Skip(t.Context(), "0.16.1"); err != nil {
		t.Fatal(err)
	}
	skipped, hidden := f.check(t), f.manager.Available(t.Context())
	f.github.set(func() { f.github.latest = &release{tag: "v0.16.2"} })
	newer := f.check(t)

	if !before || hidden || skipped.State != selfupdate.StateIdle || skipped.Skipped != "0.16.1" || newer.State != selfupdate.StateAvailable || !f.manager.Available(t.Context()) {
		t.Fatalf("before %v hidden %v, skipped %+v, newer %+v", before, hidden, skipped, newer)
	}
}
