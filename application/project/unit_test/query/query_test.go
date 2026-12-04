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
//	Scenario: 列出全部（含停用）依名稱排序（go-project-system-prompt: Project API parity）
//	  Given 專案 beta（停用）與 alpha
//	  When 列出
//	  Then 依序 alpha、beta
//
// spectra-scenario: desktop-project-catalog / List shows enabled and disabled rows
func Test_ListProjects(t *testing.T) {
	repository := fake.NewProjects()
	_, _ = repository.Create(context.Background(), project.Draft{Name: "beta", Path: "b"}, time.Now())
	_, _ = repository.Create(context.Background(), project.Draft{Name: "alpha", Path: "a", Enabled: true}, time.Now())

	listed, listErr := query.NewListProjects(repository).Handle(context.Background())
	if listErr != nil || len(listed) != 2 || listed[0].Name != "alpha" || listed[1].Name != "beta" {
		t.Fatalf("listed = %+v, err = %v", listed, listErr)
	}
}
