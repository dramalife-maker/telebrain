package command_test

import (
	"context"
	"testing"
	"time"

	"telebrain/application/project/command"
	"telebrain/application/project/unit_test/fake"
	todofake "telebrain/application/todo/unit_test/fake"
	"telebrain/domain/event"
	"telebrain/domain/project"
)

// Feature: 切換專案可寫旗標
//
//	Scenario: 依名稱（不分大小寫）切換 writable 並發布 projects，找不到名稱回找不到且不發布（go-project-commands: Project management command parity）
//	  Given 一個唯讀專案 alpha
//	  When 以 ALPHA 設為可寫、再設為唯讀、對 ghost 設定
//	  Then 旗標先變可寫再變唯讀，各發布一次 projects；ghost 回「找不到專案 "ghost"。」且不發布
func Test_SetProjectWritable_Handle(t *testing.T) {
	repository, publisher := fake.NewProjects(), &todofake.Publisher{}
	_, _ = repository.Create(context.Background(), project.Draft{Name: "alpha", Path: "p", Enabled: true}, time.Now())
	set := command.NewSetProjectWritable(repository, publisher)

	onErr := set.Handle(context.Background(), "ALPHA", true)
	writable, _ := repository.Find(context.Background(), "alpha")
	offErr := set.Handle(context.Background(), "alpha", false)
	readOnly, _ := repository.Find(context.Background(), "alpha")
	published := len(publisher.Topics())
	missing := set.Handle(context.Background(), "ghost", true)

	if onErr != nil || offErr != nil || !writable.Writable || readOnly.Writable || published != 2 {
		t.Fatalf("errors %v %v, writable %+v, read-only %+v, published %d", onErr, offErr, writable, readOnly, published)
	}
	if !project.IsNotFound(missing) || missing.Error() != `找不到專案 "ghost"。` || len(publisher.Topics()) != published {
		t.Fatalf("missing = %v, published %v", missing, publisher.Topics())
	}
}

// Feature: 依名稱移除專案
//
//	Scenario: 與 DELETE /api/projects/{id} 同效果：依名稱（不分大小寫、含停用的專案）移除並發布 projects，找不到名稱回找不到（go-project-commands: Project management command parity）
//	  Given 啟用的專案 alpha 與停用的專案 off
//	  When 以 ALPHA 與 off 移除、再移除 ghost
//	  Then 兩個專案都被移除，各發布一次 projects；ghost 回「找不到專案 "ghost"。」且不發布
func Test_RemoveProject_Handle(t *testing.T) {
	repository, publisher := fake.NewProjects(), &todofake.Publisher{}
	_, _ = repository.Create(context.Background(), project.Draft{Name: "alpha", Path: "p", Enabled: true}, time.Now())
	_, _ = repository.Create(context.Background(), project.Draft{Name: "off", Path: "q"}, time.Now())
	remove := command.NewRemoveProject(repository, publisher)

	firstErr := remove.Handle(context.Background(), "ALPHA")
	secondErr := remove.Handle(context.Background(), "off")
	left, _ := repository.List(context.Background())
	published := publisher.Topics()
	missing := remove.Handle(context.Background(), "ghost")

	if firstErr != nil || secondErr != nil || len(left) != 0 || len(published) != 2 || published[0] != event.TopicProjects {
		t.Fatalf("errors %v %v, left %+v, published %v", firstErr, secondErr, left, published)
	}
	if !project.IsNotFound(missing) || missing.Error() != `找不到專案 "ghost"。` || len(publisher.Topics()) != 2 {
		t.Fatalf("missing = %v, published %v", missing, publisher.Topics())
	}
}
