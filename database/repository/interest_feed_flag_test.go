package repository

import (
	"errors"
	"testing"

	settingsdomain "telebrain/domain/settings"
)

// Feature: 預設排程「興趣動態」的建立旗標
//
//	Scenario: 預設為 false，標記後為 true；標記不算已存設定，之後存設定也不清掉它
//	  Given 還沒存過設定的暫存資料庫
//	  When 讀旗標、標記、再讀；讀設定；存一份設定後再讀旗標與設定
//	  Then 依序是 false、true；標記後設定仍是空的；存設定後旗標仍是 true
//
// spectra-scenario: schedule-management / Deleted schedule is not recreated
func Test_InterestFeedFlag_SurvivesSettingsSavesAndIsNotASavedSetting(t *testing.T) {
	ctx, settings := newTemporaryRepository(t)
	flag := NewInterestFeedFlagRepository(settings.db)

	before, beforeErr := flag.Seeded(ctx)
	markErr := flag.MarkSeeded(ctx)
	after, afterErr := flag.Seeded(ctx)
	emptyLoad, loadErr := settings.Load(ctx)
	saveErr := settings.Save(ctx, buildStoredConfig())
	kept, keptErr := flag.Seeded(ctx)

	if err := errors.Join(beforeErr, markErr, afterErr, loadErr, saveErr, keptErr); err != nil {
		t.Fatal(err)
	}
	if before || !after || emptyLoad.State != settingsdomain.LoadStateEmpty || !kept {
		t.Fatalf("before %t, after %t, load state %v, kept %t", before, after, emptyLoad.State, kept)
	}
}
