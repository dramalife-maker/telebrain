package repository

import (
	"testing"

	settingsdomain "telebrain/domain/settings"
)

// Feature: 更新偏好設定
//
//	Scenario: 沒寫過時自動檢查開、沒有略過版號；寫入後重新讀取仍在，清掉略過版號回到空白（desktop-self-update: Update settings persist）
//	  Given 剛遷移好的暫存資料庫
//	  When 讀預設值；關掉自動檢查、略過 0.16.1，換一個 repository 讀；再清掉略過版號、打開自動檢查
//	  Then 依序是 true／空白、false／0.16.1、true／空白
//
// spectra-scenario: desktop-self-update / Toggle survives restart
func Test_UpdatePreferences_Persist(t *testing.T) {
	ctx, settings := newTemporaryRepository(t)
	read := func() (bool, string) {
		t.Helper()
		stored := NewUpdatePreferencesRepository(settings.db)
		isOn, autoErr := stored.AutoCheck(ctx)
		skipped, skippedErr := stored.SkippedVersion(ctx)
		if autoErr != nil || skippedErr != nil {
			t.Fatal(autoErr, skippedErr)
		}
		return isOn, skipped
	}
	stored := NewUpdatePreferencesRepository(settings.db)

	defaultOn, defaultSkipped := read()
	if err := stored.SetAutoCheck(ctx, false); err != nil {
		t.Fatal(err)
	}
	if err := stored.SetSkippedVersion(ctx, "0.16.1"); err != nil {
		t.Fatal(err)
	}
	off, skipped := read()
	if err := stored.SetAutoCheck(ctx, true); err != nil {
		t.Fatal(err)
	}
	if err := stored.SetSkippedVersion(ctx, ""); err != nil {
		t.Fatal(err)
	}
	on, cleared := read()

	if !defaultOn || defaultSkipped != "" || off || skipped != "0.16.1" || !on || cleared != "" {
		t.Fatalf("default %v %q, off %v %q, on %v %q", defaultOn, defaultSkipped, off, skipped, on, cleared)
	}
}

// Feature: 更新偏好設定
//
//	Scenario: 更新偏好是狀態 key，不算已存的設定，存設定也不覆寫它（desktop-self-update: Update settings persist）
//	  Given 剛遷移好的暫存資料庫
//	  When 只寫更新偏好後讀設定；再存一次設定
//	  Then 設定仍是尚未建立；存完後偏好不變
func Test_UpdatePreferences_AreNotSettings(t *testing.T) {
	ctx, settings := newTemporaryRepository(t)
	stored := NewUpdatePreferencesRepository(settings.db)
	if err := stored.SetAutoCheck(ctx, false); err != nil {
		t.Fatal(err)
	}
	if err := stored.SetSkippedVersion(ctx, "0.16.1"); err != nil {
		t.Fatal(err)
	}

	before, loadErr := settings.Load(ctx)
	saveErr := settings.Save(ctx, settingsdomain.NewFirstRunConfig())
	isOn, _ := stored.AutoCheck(ctx)
	skipped, _ := stored.SkippedVersion(ctx)

	if loadErr != nil || before.State != settingsdomain.LoadStateEmpty {
		t.Fatalf("state %v, err %v", before.State, loadErr)
	}
	if saveErr != nil || isOn || skipped != "0.16.1" {
		t.Fatalf("save %v, auto %v, skipped %q", saveErr, isOn, skipped)
	}
}
