package command_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"telebrain/application/todo/unit_test/fake"
	"telebrain/application/todotype/command"
	"telebrain/application/todotype/dto"
	"telebrain/domain/event"
	"telebrain/domain/todo"
)

func pointerTo[T any](value T) *T { return &value }

// Feature: 待辦類型寫入
//
//	Scenario: 新增類型去空白並發布 todos（go-todos-mcp-events: Todo and todo type API parity）
//	  Given 空的類型清單
//	  When 新增「 工作 」與重複的「工作」、空白名稱與 21 字名稱
//	  Then 第一次成功並發布一次；其餘依序回 ErrTypeDuplicate、ErrTypeEmpty、ErrTypeTooLong 且不發布
func Test_CreateTodoType_Handle_ValidatesAndPublishes(t *testing.T) {
	store, publisher := fake.NewTypeStore(), &fake.Publisher{}
	handler := command.NewCreateTodoType(store, publisher)

	id, firstErr := handler.Handle(context.Background(), " 工作 ")
	_, duplicateErr := handler.Handle(context.Background(), "工作")
	_, emptyErr := handler.Handle(context.Background(), "   ")
	_, longErr := handler.Handle(context.Background(), strings.Repeat("字", 21))

	types, _ := store.List(context.Background())
	if firstErr != nil || id == 0 || len(types) != 1 || types[0].Name != "工作" {
		t.Fatalf("first=%v id=%d types=%+v", firstErr, id, types)
	}
	if !errors.Is(duplicateErr, todo.ErrTypeDuplicate) || !errors.Is(emptyErr, todo.ErrTypeEmpty) || !errors.Is(longErr, todo.ErrTypeTooLong) {
		t.Fatalf("errors: %v %v %v", duplicateErr, emptyErr, longErr)
	}
	if topics := publisher.Topics(); len(topics) != 1 || topics[0] != event.TopicTodos {
		t.Fatalf("published %v", topics)
	}
}

// Feature: 待辦類型寫入
//
//	Scenario: 更新名稱、排序、連接器與給大腦的說明（go-todos-mcp-events: Todo and todo type API parity）
//	  Given 一個類型與一個已存在的連接器
//	  When 一次更新全部欄位、再用不存在的連接器、過長的說明、不存在的類型更新
//	  Then 第一次成功；其餘回對應錯誤；成功的寫入各發布 todos
func Test_UpdateTodoType_Handle_AppliesFields_AndRejectsInvalid(t *testing.T) {
	store, publisher := fake.NewTypeStore(), &fake.Publisher{}
	store.Connectors[5] = true
	id, _ := store.Add(context.Background(), "工作")
	handler := command.NewUpdateTodoType(store, publisher)

	okErr := handler.Handle(context.Background(), dto.UpdateTodoTypeInput{
		ID: id, Name: pointerTo(" 日常 "), SortOrder: pointerTo(int64(3)),
		ConnectorID: todo.OptionalInt64{Set: true, Value: pointerTo(int64(5))}, Instruction: pointerTo("說明"),
	})
	badConnector := handler.Handle(context.Background(), dto.UpdateTodoTypeInput{ID: id, ConnectorID: todo.OptionalInt64{Set: true, Value: pointerTo(int64(99))}})
	longInstruction := handler.Handle(context.Background(), dto.UpdateTodoTypeInput{ID: id, Instruction: pointerTo(strings.Repeat("字", 1001))})
	blankName := handler.Handle(context.Background(), dto.UpdateTodoTypeInput{ID: id, Name: pointerTo("  ")})
	missing := handler.Handle(context.Background(), dto.UpdateTodoTypeInput{ID: 404, Name: pointerTo("x")})

	types, _ := store.List(context.Background())
	if okErr != nil || types[0].Name != "日常" || types[0].SortOrder != 3 || types[0].ConnectorID == nil || *types[0].ConnectorID != 5 || types[0].AIInstruction != "說明" {
		t.Fatalf("err=%v types=%+v", okErr, types)
	}
	if !errors.Is(badConnector, todo.ErrUnknownConnector) || !errors.Is(longInstruction, todo.ErrInstructionTooLong) ||
		!errors.Is(blankName, todo.ErrTypeEmpty) || !errors.Is(missing, todo.ErrTypeNotFound) {
		t.Fatalf("errors: %v %v %v %v", badConnector, longInstruction, blankName, missing)
	}
	if len(publisher.Topics()) < 1 {
		t.Fatal("successful update did not publish")
	}
}

// Feature: 待辦類型寫入
//
//	Scenario: 刪除類型並發布
//	  Given 一個類型
//	  When 刪除它、再刪除不存在的類型
//	  Then 第一次成功並發布；第二次回 ErrTypeNotFound 且不再發布
func Test_DeleteTodoType_Handle_PublishesOnSuccess(t *testing.T) {
	store, publisher := fake.NewTypeStore(), &fake.Publisher{}
	id, _ := store.Add(context.Background(), "工作")
	handler := command.NewDeleteTodoType(store, publisher, time.Now)

	_, firstErr := handler.Handle(context.Background(), id)
	_, secondErr := handler.Handle(context.Background(), id)

	if firstErr != nil || !errors.Is(secondErr, todo.ErrTypeNotFound) || len(publisher.Topics()) != 1 {
		t.Fatalf("first=%v second=%v published=%v", firstErr, secondErr, publisher.Topics())
	}
}

// Feature: 待辦類型事件發布
//
//	Scenario: 寫入失敗時不發布 todos（go-todos-mcp-events: Server-sent events parity）
//	  Given 寫入會失敗的類型儲存庫
//	  When 呼叫 CreateTodoType
//	  Then 回傳錯誤且沒有發布任何主題
func Test_CreateTodoType_Handle_FailsWithoutPublishing(t *testing.T) {
	store, publisher := fake.NewTypeStore(), &fake.Publisher{}
	store.FailWith = errors.New("disk full")

	_, err := command.NewCreateTodoType(store, publisher).Handle(context.Background(), "工作")

	if err == nil || len(publisher.Topics()) != 0 {
		t.Fatalf("err=%v published=%v", err, publisher.Topics())
	}
}
