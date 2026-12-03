package query_test

import (
	"context"
	"testing"
	"time"

	"telebrain/application/project/query"
	"telebrain/application/project/unit_test/fake"
	"telebrain/domain/project"
)

// Feature: 專案查詢
//
//	Scenario: 列出全部（含停用）依名稱排序；依名稱找（不分大小寫）只找已啟用的專案（go-project-system-prompt: Project API parity）
//	  Given 專案 beta（停用）與 alpha
//	  When 列出，並以 ALPHA、ghost 與 beta 尋找
//	  Then 依序 alpha、beta；ALPHA 找到 alpha；ghost 與停用的 beta 回找不到
//
// spectra-scenario: desktop-project-catalog / List shows enabled and disabled rows
func Test_ListAndFindProject(t *testing.T) {
	repository := fake.NewProjects()
	_, _ = repository.Create(context.Background(), project.Draft{Name: "beta", Path: "b"}, time.Now())
	_, _ = repository.Create(context.Background(), project.Draft{Name: "alpha", Path: "a", Enabled: true}, time.Now())

	listed, listErr := query.NewListProjects(repository).Handle(context.Background())
	found, foundErr := query.NewFindProject(repository).Handle(context.Background(), "ALPHA")
	_, missingErr := query.NewFindProject(repository).Handle(context.Background(), "ghost")
	_, disabledErr := query.NewFindProject(repository).Handle(context.Background(), "beta")

	if listErr != nil || len(listed) != 2 || listed[0].Name != "alpha" || listed[1].Name != "beta" {
		t.Fatalf("listed = %+v, err = %v", listed, listErr)
	}
	if foundErr != nil || found.Name != "alpha" || !project.IsNotFound(missingErr) || !project.IsNotFound(disabledErr) {
		t.Fatalf("find: %+v %v missing %v disabled %v", found, foundErr, missingErr, disabledErr)
	}
}

// Feature: 依 id 讀取專案
//
//	Scenario: session 紀錄綁定的專案以 id 讀取，不存在回找不到錯誤（go-project-system-prompt: Project switch and system prompts）
//	  Given 專案 alpha（id 1，停用）
//	  When 讀取 id 1 與 99
//	  Then id 1 回 alpha（不看啟用旗標）；id 99 回「找不到專案 #99。」
func Test_GetProject_Handle(t *testing.T) {
	repository := fake.NewProjects()
	id, _ := repository.Create(context.Background(), project.Draft{Name: "alpha", Path: "a"}, time.Now())

	found, foundErr := query.NewGetProject(repository).Handle(context.Background(), id)
	_, missingErr := query.NewGetProject(repository).Handle(context.Background(), 99)

	if foundErr != nil || found.Name != "alpha" || !project.IsNotFound(missingErr) || missingErr.Error() != "找不到專案 #99。" {
		t.Fatalf("found %+v %v missing %v", found, foundErr, missingErr)
	}
}
