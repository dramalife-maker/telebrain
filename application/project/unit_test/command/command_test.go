package command_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"telebrain/application/project/command"
	"telebrain/application/project/unit_test/fake"
	todofake "telebrain/application/todo/unit_test/fake"
	"telebrain/domain/event"
	"telebrain/domain/project"
)

func text(value string) *string { return &value }

// Feature: 建立專案
//
//	Scenario: 名稱去空白、路徑解析為絕對目錄（go-project-system-prompt: Project API parity）
//	  Given 一個存在的目錄
//	  When 以空白名稱、不存在的路徑、有效資料、重複名稱建立
//	  Then 空名稱回 ErrEmptyName、壞路徑被拒；有效者存入去空白的名稱並發布 projects；重複名稱被拒且不發布
func Test_CreateProject_Handle_Table(t *testing.T) {
	directory := t.TempDir()
	repository, publisher := fake.NewProjects(), &todofake.Publisher{}
	create := command.NewCreateProject(repository, publisher, time.Now)

	_, emptyErr := create.Handle(context.Background(), project.Draft{Name: "  ", Path: directory})
	_, pathErr := create.Handle(context.Background(), project.Draft{Name: "a", Path: directory + "/nope"})
	topicsAfterFailures := len(publisher.Topics())
	id, err := create.Handle(context.Background(), project.Draft{Name: " alpha ", Path: directory, Enabled: true})
	_, blankErr := create.Handle(context.Background(), project.Draft{Name: "beta", Path: directory})
	_, duplicateErr := create.Handle(context.Background(), project.Draft{Name: "ALPHA", Path: directory})

	stored, _ := repository.Get(context.Background(), id)
	if !errors.Is(emptyErr, project.ErrEmptyName) || pathErr == nil || topicsAfterFailures != 0 {
		t.Fatalf("failures: %v %v topics %d", emptyErr, pathErr, topicsAfterFailures)
	}
	if err != nil || blankErr != nil || stored.Name != "alpha" {
		t.Fatalf("stored: %+v %v %v", stored, err, blankErr)
	}
	if duplicateErr == nil || duplicateErr.Error() != `已經有一個專案叫 "ALPHA" 了。` {
		t.Fatalf("duplicate: %v", duplicateErr)
	}
	if topics := publisher.Topics(); len(topics) != 2 || topics[0] != event.TopicProjects {
		t.Fatalf("topics = %v", topics)
	}
}

// Feature: 更新與刪除專案
//
//	Scenario: 更新換掉全部欄位、刪除移除，缺少的 id 回找不到且不發布（go-project-system-prompt: Project API parity）
//	  Given 一個專案
//	  When 更新它、更新與刪除不存在的 id、刪除它
//	  Then 更新後欄位改變並發布；不存在的 id 回找不到；刪除後列表為空並發布
func Test_UpdateAndDeleteProject_Handle(t *testing.T) {
	directory := t.TempDir()
	repository, publisher := fake.NewProjects(), &todofake.Publisher{}
	id, _ := command.NewCreateProject(repository, publisher, time.Now).Handle(context.Background(), project.Draft{Name: "alpha", Path: directory})
	update, remove := command.NewUpdateProject(repository, publisher), command.NewDeleteProject(repository, publisher)
	before := len(publisher.Topics())

	updateErr := update.Handle(context.Background(), id, project.Draft{Name: "alpha2", Path: directory, Writable: true, Description: "d"})
	missingUpdate := update.Handle(context.Background(), 99, project.Draft{Name: "x", Path: directory})
	missingDelete := remove.Handle(context.Background(), 99)
	afterUpdate := len(publisher.Topics())
	stored, _ := repository.Get(context.Background(), id)
	deleteErr := remove.Handle(context.Background(), id)
	left, _ := repository.List(context.Background())

	if updateErr != nil || stored.Name != "alpha2" || !stored.Writable || stored.Description != "d" || before+1 != afterUpdate {
		t.Fatalf("update: %v %+v topics %d→%d", updateErr, stored, before, afterUpdate)
	}
	if !project.IsNotFound(missingUpdate) || !project.IsNotFound(missingDelete) {
		t.Fatalf("missing: %v %v", missingUpdate, missingDelete)
	}
	if deleteErr != nil || len(left) != 0 || len(publisher.Topics()) != afterUpdate+1 {
		t.Fatalf("delete: %v left %d", deleteErr, len(left))
	}
}
