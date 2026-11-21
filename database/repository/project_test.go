package repository

import (
	"context"
	"io"
	"path/filepath"
	"testing"
	"time"

	"telebrain/cmd/rdbms/migrate"
	"telebrain/domain/project"

	"pkg/rdbms"
)

func newProjectFixture(t *testing.T) (context.Context, *ProjectRepository) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	db, err := rdbms.Open(ctx, filepath.Join(t.TempDir(), "project.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rdbms.Close(db) })
	if err := migrate.Run(ctx, db, io.Discard); err != nil {
		t.Fatal(err)
	}
	return ctx, NewProjectRepository(db)
}

// Feature: 專案儲存
//
//	Scenario: 寫入、讀回、更新與刪除，欄位完整往返（go-project-system-prompt: Project API parity）
//	  Given 專案 beta 與 alpha（別名、可寫、停用、提示詞各異）
//	  When 列出、依 id 讀取、以 ALPHA 尋找、更新 alpha、刪除 beta
//	  Then 列表依名稱排序且欄位完整；名稱查找不分大小寫；更新換掉全部欄位；刪除後只剩 alpha；缺少的 id 回找不到
func Test_ProjectRepository_RoundTripUpdateDelete(t *testing.T) {
	ctx, repository := newProjectFixture(t)
	prompt := "先讀 README"
	betaID, betaErr := repository.Create(ctx, project.Draft{Name: "beta", Path: "/b", Enabled: true}, time.Now())
	alphaID, alphaErr := repository.Create(ctx, project.Draft{
		Name: "alpha", Path: "/a", Aliases: []string{"a1", "第一"}, Writable: true, Description: "說明", SystemPrompt: &prompt,
	}, time.Now())
	if betaErr != nil || alphaErr != nil {
		t.Fatalf("create: %v %v", betaErr, alphaErr)
	}

	listed, listErr := repository.List(ctx)
	byID, getErr := repository.Get(ctx, alphaID)
	byName, findErr := repository.Find(ctx, "ALPHA")
	missing, missingErr := repository.Find(ctx, "ghost")

	if listErr != nil || len(listed) != 2 || listed[0].Name != "alpha" || listed[1].Name != "beta" {
		t.Fatalf("listed = %+v, err = %v", listed, listErr)
	}
	want := project.Project{ID: alphaID, Name: "alpha", Path: "/a", Aliases: []string{"a1", "第一"}, Writable: true, Description: "說明", SystemPrompt: &prompt}
	if getErr != nil || findErr != nil || byID == nil || byName == nil || !equal(*byID, want) || !equal(*byName, want) {
		t.Fatalf("alpha: %+v %+v %v %v", byID, byName, getErr, findErr)
	}
	if missingErr != nil || missing != nil || !listed[1].Enabled || listed[0].Enabled || listed[1].SystemPrompt != nil || len(listed[1].Aliases) != 0 {
		t.Fatalf("beta/missing: %+v %v %v", listed[1], missing, missingErr)
	}

	updateErr := repository.Update(ctx, alphaID, project.Draft{Name: "alpha2", Path: "/a2", Enabled: true})
	updated, _ := repository.Get(ctx, alphaID)
	notFoundUpdate := repository.Update(ctx, 999, project.Draft{Name: "x", Path: "/x"})
	deleteErr := repository.Delete(ctx, betaID)
	notFoundDelete := repository.Delete(ctx, betaID)
	left, _ := repository.List(ctx)

	if updateErr != nil || updated.Name != "alpha2" || updated.Path != "/a2" || updated.Writable || !updated.Enabled || updated.SystemPrompt != nil || len(updated.Aliases) != 0 {
		t.Fatalf("updated = %+v, err = %v", updated, updateErr)
	}
	if !project.IsNotFound(notFoundUpdate) || !project.IsNotFound(notFoundDelete) || deleteErr != nil || len(left) != 1 {
		t.Fatalf("missing: %v %v delete %v left %d", notFoundUpdate, notFoundDelete, deleteErr, len(left))
	}
}

// Feature: 專案名稱唯一
//
//	Scenario: 新增與更新撞到既有名稱回重複錯誤（go-project-system-prompt: Project API parity）
//	  Given 專案 alpha 與 beta
//	  When 再新增 alpha、把 beta 更新成 alpha
//	  Then 兩者都回「已經有一個專案叫 "alpha" 了。」
func Test_ProjectRepository_DuplicateName(t *testing.T) {
	ctx, repository := newProjectFixture(t)
	_, _ = repository.Create(ctx, project.Draft{Name: "alpha", Path: "/a"}, time.Now())
	betaID, _ := repository.Create(ctx, project.Draft{Name: "beta", Path: "/b"}, time.Now())

	_, createErr := repository.Create(ctx, project.Draft{Name: "alpha", Path: "/x"}, time.Now())
	updateErr := repository.Update(ctx, betaID, project.Draft{Name: "alpha", Path: "/b"})

	for _, err := range []error{createErr, updateErr} {
		if err == nil || err.Error() != `已經有一個專案叫 "alpha" 了。` {
			t.Fatalf("err = %v", err)
		}
	}
}

// Feature: 專案預設提示詞儲存
//
//	Scenario: 依名稱（不分大小寫）設定與清除，找不到名稱回找不到（go-project-system-prompt: Project switch and system prompts）
//	  Given 專案 alpha
//	  When 以 ALPHA 設定提示詞、再設為 nil、對 ghost 設定
//	  Then 提示詞先存入再清為 nil；ghost 回找不到
func Test_ProjectRepository_SetSystemPrompt(t *testing.T) {
	ctx, repository := newProjectFixture(t)
	_, _ = repository.Create(ctx, project.Draft{Name: "alpha", Path: "/a"}, time.Now())
	prompt := "先讀 README"

	setErr := repository.SetSystemPrompt(ctx, "ALPHA", &prompt)
	stored, _ := repository.Find(ctx, "alpha")
	clearErr := repository.SetSystemPrompt(ctx, "alpha", nil)
	cleared, _ := repository.Find(ctx, "alpha")
	missing := repository.SetSystemPrompt(ctx, "ghost", &prompt)

	if setErr != nil || stored.SystemPrompt == nil || *stored.SystemPrompt != prompt {
		t.Fatalf("set: %v %+v", setErr, stored)
	}
	if clearErr != nil || cleared.SystemPrompt != nil || !project.IsNotFound(missing) {
		t.Fatalf("clear: %v %+v missing %v", clearErr, cleared, missing)
	}
}

func equal(left, right project.Project) bool {
	if left.ID != right.ID || left.Name != right.Name || left.Path != right.Path || left.Writable != right.Writable ||
		left.Enabled != right.Enabled || left.Description != right.Description || len(left.Aliases) != len(right.Aliases) {
		return false
	}
	for index := range left.Aliases {
		if left.Aliases[index] != right.Aliases[index] {
			return false
		}
	}
	if (left.SystemPrompt == nil) != (right.SystemPrompt == nil) {
		return false
	}
	return left.SystemPrompt == nil || *left.SystemPrompt == *right.SystemPrompt
}
