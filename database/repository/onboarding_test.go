package repository

import (
	"errors"
	"slices"
	"testing"

	onboardingdomain "telebrain/domain/onboarding"
	settingsdomain "telebrain/domain/settings"

	"pkg/rdbms"
)

// Feature: 下一步清單的收起狀態
//
//	Scenario: 預設未收起，收起後為收起，之後存設定仍保留（setup-wizard: Saving settings keeps the dismissal）
//	  Given 已存設定的暫存資料庫
//	  When 讀狀態、收起、再以 Save 存一份改過的設定
//	  Then 依序是未收起、收起、仍收起，且改過的設定有存進去
//
// spectra-scenario: setup-wizard / Saving settings keeps the dismissal
func Test_DismissalRepository_SavingSettingsKeepsTheDismissal(t *testing.T) {
	ctx, settings := newTemporaryRepository(t)
	repository := NewDismissalRepository(settings.db)
	config := buildStoredConfig()
	if err := settings.Save(ctx, config); err != nil {
		t.Fatal(err)
	}

	before, beforeErr := repository.Dismissed(ctx)
	dismissErr := repository.Dismiss(ctx)
	dismissed, dismissedErr := repository.Dismissed(ctx)
	config.MCP.Port = 9200
	saveErr := settings.Save(ctx, config)
	saved, savedErr := repository.Dismissed(ctx)
	stored, loadErr := settings.Load(ctx)

	if err := errors.Join(beforeErr, dismissErr, dismissedErr, saveErr, savedErr, loadErr); err != nil {
		t.Fatal(err)
	}
	if before || !dismissed || !saved || stored.Config.MCP.Port != 9200 {
		t.Fatalf("before %t, dismissed %t, after a save %t, port %d", before, dismissed, saved, stored.Config.MCP.Port)
	}
}

// Feature: 下一步清單的收起狀態
//
//	Scenario: 沒有設定列時回未收起，收起回 ErrNoSettings 且不建立設定列
//	  Given 還沒存過設定的暫存資料庫
//	  When 讀狀態、收起
//	  Then 未收起；ErrNoSettings；設定仍是空的
func Test_DismissalRepository_RefusesWithoutSettings(t *testing.T) {
	ctx, settings := newTemporaryRepository(t)
	repository := NewDismissalRepository(settings.db)

	dismissed, readErr := repository.Dismissed(ctx)
	dismissErr := repository.Dismiss(ctx)
	stored, loadErr := settings.Load(ctx)

	if err := errors.Join(readErr, loadErr); err != nil {
		t.Fatal(err)
	}
	if dismissed || !errors.Is(dismissErr, onboardingdomain.ErrNoSettings) || stored.State != settingsdomain.LoadStateEmpty {
		t.Fatalf("dismissed %t, dismiss %v, state %v", dismissed, dismissErr, stored.State)
	}
}

// Feature: 下一步清單的收起狀態
//
//	Scenario: 重複收起視為成功且不再寫入
//	  Given 已存設定的暫存資料庫，記下每次寫入改到的資料表
//	  When 連續收起兩次
//	  Then 兩次都成功，只有第一次寫了 app_settings
func Test_DismissalRepository_DismissingAgainWritesNothing(t *testing.T) {
	ctx, settings := newTemporaryRepository(t)
	repository := NewDismissalRepository(settings.db)
	if err := settings.Save(ctx, buildStoredConfig()); err != nil {
		t.Fatal(err)
	}
	var written []string
	if err := rdbms.Observe(settings.db, func(tables []string) { written = append(written, tables...) }); err != nil {
		t.Fatal(err)
	}

	firstErr := repository.Dismiss(ctx)
	first := slices.Clone(written)
	secondErr := repository.Dismiss(ctx)

	if firstErr != nil || secondErr != nil || !slices.Equal(first, []string{"app_settings"}) || len(written) != len(first) {
		t.Fatalf("errors %v %v, writes of the first %v, of both %v", firstErr, secondErr, first, written)
	}
}

// Feature: 下一步清單的收起狀態
//
//	Scenario: 資料庫讀寫失敗時回錯誤，不當成沒有設定
//	  Given 已關閉的資料庫
//	  When 讀狀態、收起
//	  Then 兩者都回錯誤，且不是 ErrNoSettings
func Test_DismissalRepository_ReportsDatabaseFailures(t *testing.T) {
	ctx, settings := newTemporaryRepository(t)
	repository := NewDismissalRepository(settings.db)
	if err := rdbms.Close(settings.db); err != nil {
		t.Fatal(err)
	}

	_, readErr := repository.Dismissed(ctx)
	dismissErr := repository.Dismiss(ctx)

	if readErr == nil || dismissErr == nil || errors.Is(dismissErr, onboardingdomain.ErrNoSettings) {
		t.Fatalf("read %v, dismiss %v", readErr, dismissErr)
	}
}
