package repository

import (
	"testing"
	"time"

	"telebrain/domain/project"
)

// Feature: 專案儲存
//
//	Scenario: 依名稱（不分大小寫）切換 writable，只改旗標；找不到名稱回找不到（go-project-commands: Project management command parity）
//	  Given 專案 alpha（唯讀、有說明與提示詞）
//	  When 以 ALPHA 設為可寫、再設為唯讀、對 ghost 設定
//	  Then 旗標隨之切換而其他欄位不變；ghost 回找不到
func Test_ProjectRepository_SetWritable(t *testing.T) {
	ctx, repository := newProjectFixture(t)
	prompt := "先讀 README"
	_, _ = repository.Create(ctx, project.Draft{Name: "alpha", Path: "/a", Enabled: true, Description: "說明", SystemPrompt: &prompt}, time.Now())

	onErr := repository.SetWritable(ctx, "ALPHA", true)
	writable, _ := repository.Find(ctx, "alpha")
	offErr := repository.SetWritable(ctx, "alpha", false)
	readOnly, _ := repository.Find(ctx, "alpha")
	missing := repository.SetWritable(ctx, "ghost", true)

	if onErr != nil || offErr != nil || !writable.Writable || readOnly.Writable {
		t.Fatalf("errors %v %v, writable %+v, read-only %+v", onErr, offErr, writable, readOnly)
	}
	if readOnly.Path != "/a" || readOnly.Description != "說明" || !readOnly.Enabled || readOnly.SystemPrompt == nil || *readOnly.SystemPrompt != prompt || !project.IsNotFound(missing) {
		t.Fatalf("fields = %+v, missing = %v", readOnly, missing)
	}
}
