package command_test

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	todofake "telebrain/application/todo/unit_test/fake"
	"telebrain/application/todosync/command"
	"telebrain/application/todosync/unit_test/fake"
	"telebrain/domain/event"
	"telebrain/domain/todo"
	"telebrain/domain/todosync"
)

func decode(t *testing.T, text string) any {
	t.Helper()
	decoder := json.NewDecoder(strings.NewReader(text))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		t.Fatal(err)
	}
	return value
}

func text(value string) *string { return &value }

func validInput(t *testing.T) todosync.Input {
	t.Helper()
	return todosync.Input{
		Name: "Notion 工作", Enabled: true, URL: "http://a.example/mcp", Token: "secret-abcd", CreateTool: "create_task",
		CreateArgs: decode(t, `{"name":"{{title}}","project":"{{param.project}}"}`), IDPath: "id",
		StatusMap: decode(t, `{"open":"未開始","doing":"進行中","done":"已完成","cancelled":null}`),
		Params:    decode(t, `[{"name":"project","label":"專案","description":"","required":true,"default":"MIR"}]`),
	}
}

type fixture struct {
	store     *fake.Connectors
	publisher *todofake.Publisher
}

func newFixture() *fixture {
	return &fixture{store: fake.NewConnectors(), publisher: &todofake.Publisher{}}
}

func (f *fixture) create(t *testing.T, mutate func(*todosync.Input)) int64 {
	t.Helper()
	input := validInput(t)
	if mutate != nil {
		mutate(&input)
	}
	id, err := command.NewCreateConnector(f.store, f.publisher, nil).Handle(t.Context(), input)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// Feature: 連接器建立
//
//	Scenario: 合法的連接器存下並發布 todo-sync，不合格的被拒絕且不寫入也不發布（go-todo-sync: Connector and parameter parity）
//	  Given 合法的輸入、未知佔位符的輸入、同名的輸入
//	  When 建立
//	  Then 合法的得到 id 並發布一次；未知佔位符回點名 titel 的 *InvalidError；同名回「已有同名的連接器」；後兩者沒有發布
func Test_CreateConnector_Handle(t *testing.T) {
	f := newFixture()
	create := command.NewCreateConnector(f.store, f.publisher, nil)
	unknown := validInput(t)
	unknown.Name, unknown.CreateArgs = "other", decode(t, `{"name":"{{titel}}"}`)
	duplicate := validInput(t)

	id, err := create.Handle(t.Context(), validInput(t))
	published := f.publisher.Topics()
	_, unknownErr := create.Handle(t.Context(), unknown)
	_, duplicateErr := create.Handle(t.Context(), duplicate)

	var invalid *todosync.InvalidError
	if err != nil || id != 1 || len(published) != 1 || published[0] != event.TopicTodoSync {
		t.Fatalf("id %d, err %v, published %v", id, err, published)
	}
	if !errors.As(unknownErr, &invalid) || !strings.Contains(invalid.Message, "titel") || duplicateErr == nil || duplicateErr.Error() != "已有同名的連接器" || len(f.publisher.Topics()) != 1 {
		t.Fatalf("unknown %v, duplicate %v, published %v", unknownErr, duplicateErr, f.publisher.Topics())
	}
}

// Feature: 連接器更新
//
//	Scenario: 沒帶 token 時保留原值；只改名稱不動 token；改網址沒帶 token 就清掉，帶了就存新的（go-todo-sync: Connector and parameter parity）
//	  Given 網址 a、token secret-abcd 的連接器
//	  When 只改名稱、改網址不帶 token、再帶新網址與新 token、再只改回同一網址
//	  Then token 依序是 secret-abcd、（空）、new-token、new-token
func Test_UpdateConnector_TokenFollowsTheURL(t *testing.T) {
	f := newFixture()
	id := f.create(t, nil)
	update := command.NewUpdateConnector(f.store, f.publisher, nil)
	token := func() string { connector, _ := f.store.Get(t.Context(), id); return connector.Token }

	renameErr := update.Handle(t.Context(), id, command.ConnectorPatch{Name: text("改名")})
	afterRename := token()
	moveErr := update.Handle(t.Context(), id, command.ConnectorPatch{URL: text("http://b.example/mcp")})
	afterMove := token()
	replaceErr := update.Handle(t.Context(), id, command.ConnectorPatch{URL: text("http://c.example/mcp"), Token: text("new-token")})
	afterReplace := token()
	sameErr := update.Handle(t.Context(), id, command.ConnectorPatch{URL: text(" http://c.example/mcp ")})
	afterSame := token()

	if renameErr != nil || moveErr != nil || replaceErr != nil || sameErr != nil || afterRename != "secret-abcd" || afterMove != "" || afterReplace != "new-token" || afterSame != "new-token" {
		t.Fatalf("errors %v %v %v %v, tokens %q %q %q %q", renameErr, moveErr, replaceErr, sameErr, afterRename, afterMove, afterReplace, afterSame)
	}
}

// Feature: 連接器更新
//
//	Scenario: 沒帶的欄位保留原值，params 沒帶時保留，更新工具的規則（go-todo-sync: Connector and parameter parity）
//	  Given 帶參數 project 的連接器
//	  When 只改 id_path、設更新工具與範本、再把更新工具設成 null、設更新工具但不給範本、改範本用到未定義的參數
//	  Then 參數與其他欄位原樣；更新工具與範本成對出現、設 null 兩者都清掉；缺範本回「有更新工具時必須提供更新參數範本」；未定義參數被拒絕；失敗時連接器不變
func Test_UpdateConnector_KeepsOmittedFields_AndPairsTheUpdateTool(t *testing.T) {
	f := newFixture()
	id := f.create(t, nil)
	update := command.NewUpdateConnector(f.store, f.publisher, nil)
	get := func() todosync.Connector { connector, _ := f.store.Get(t.Context(), id); return connector }

	idErr := update.Handle(t.Context(), id, command.ConnectorPatch{IDPath: text("data.id")})
	afterID := get()
	setErr := update.Handle(t.Context(), id, command.ConnectorPatch{UpdateTool: command.OptionalString{Set: true, Value: text("update_task")}, UpdateArgs: command.OptionalValue{Set: true, Value: decode(t, `{"task_id":"{{external_id}}"}`)}})
	afterSet := get()
	clearErr := update.Handle(t.Context(), id, command.ConnectorPatch{UpdateTool: command.OptionalString{Set: true}})
	afterClear := get()
	missingErr := update.Handle(t.Context(), id, command.ConnectorPatch{UpdateTool: command.OptionalString{Set: true, Value: text("update_task")}})
	undefinedErr := update.Handle(t.Context(), id, command.ConnectorPatch{CreateArgs: decode(t, `{"owner":"{{param.owner}}"}`)})
	missingConnector := update.Handle(t.Context(), 99, command.ConnectorPatch{})

	if idErr != nil || afterID.IDPath != "data.id" || len(afterID.Params) != 1 || afterID.Params[0].Default == nil || *afterID.Params[0].Default != "MIR" || afterID.Name != "Notion 工作" {
		t.Fatalf("after id: %v %+v", idErr, afterID)
	}
	if setErr != nil || afterSet.UpdateTool == nil || *afterSet.UpdateTool != "update_task" || afterSet.UpdateArgs["task_id"] != "{{external_id}}" {
		t.Fatalf("after set: %v %+v", setErr, afterSet)
	}
	if clearErr != nil || afterClear.UpdateTool != nil || afterClear.UpdateArgs != nil {
		t.Fatalf("after clear: %v %+v", clearErr, afterClear)
	}
	if missingErr == nil || missingErr.Error() != "有更新工具時必須提供更新參數範本" || undefinedErr == nil || !strings.Contains(undefinedErr.Error(), "param.owner") ||
		!errors.Is(missingConnector, todosync.ErrNotFound) || !reflect.DeepEqual(get(), afterClear) {
		t.Fatalf("missing %v, undefined %v, missing connector %v", missingErr, undefinedErr, missingConnector)
	}
}

// Feature: 連接器刪除
//
//	Scenario: 刪除發布 todo-sync 與 todos；不存在的 id 回 ErrNotFound 且不發布（go-todo-sync: Connector and parameter parity）
//	  Given 一個連接器
//	  When 刪除、再刪一次
//	  Then 第一次成功並發布兩個主題；第二次 ErrNotFound 沒有再發布
func Test_DeleteConnector_Handle(t *testing.T) {
	f := newFixture()
	id := f.create(t, nil)
	deleteConnector := command.NewDeleteConnector(f.store, f.publisher)
	before := len(f.publisher.Topics())

	first := deleteConnector.Handle(t.Context(), id)
	published := f.publisher.Topics()[before:]
	second := deleteConnector.Handle(t.Context(), id)

	if first != nil || !errors.Is(second, todosync.ErrNotFound) || len(published) != 2 || published[0] != event.TopicTodoSync || published[1] != event.TopicTodos || len(f.publisher.Topics()) != before+2 {
		t.Fatalf("first %v, second %v, published %v", first, second, f.publisher.Topics())
	}
}

// Feature: 同步設定
//
//	Scenario: 間隔 1 到 24、預設連接器必須存在，只改帶的欄位（go-todo-sync: Connector and parameter parity）
//	  Given 一個連接器
//	  When 設間隔 0、設不存在的預設連接器、設間隔 6 與該連接器、只改間隔 12、把預設連接器設成 null
//	  Then 前兩者被拒絕且設定不變；之後依序得到 6＋連接器、12＋連接器、12＋無
func Test_SaveSettings_Handle(t *testing.T) {
	f := newFixture()
	connector := f.create(t, nil)
	save := command.NewSaveSettings(f.store, f.publisher)
	hours := func(value int64) *int64 { return &value }
	missing := int64(99)

	_, zeroErr := save.Handle(t.Context(), command.SettingsPatch{IntervalHours: hours(0)})
	_, missingErr := save.Handle(t.Context(), command.SettingsPatch{DefaultConnector: todo.OptionalInt64{Set: true, Value: &missing}})
	unchanged, _ := f.store.Settings(t.Context())
	first, firstErr := save.Handle(t.Context(), command.SettingsPatch{IntervalHours: hours(6), DefaultConnector: todo.OptionalInt64{Set: true, Value: &connector}})
	second, secondErr := save.Handle(t.Context(), command.SettingsPatch{IntervalHours: hours(12)})
	third, thirdErr := save.Handle(t.Context(), command.SettingsPatch{DefaultConnector: todo.OptionalInt64{Set: true}})

	var invalid *todosync.InvalidError
	if !errors.As(zeroErr, &invalid) || !errors.As(missingErr, &invalid) || unchanged.IntervalHours != 3 || unchanged.DefaultConnectorID != nil {
		t.Fatalf("zero %v, missing %v, unchanged %+v", zeroErr, missingErr, unchanged)
	}
	if firstErr != nil || secondErr != nil || thirdErr != nil || first.IntervalHours != 6 || *first.DefaultConnectorID != connector ||
		second.IntervalHours != 12 || *second.DefaultConnectorID != connector || third.IntervalHours != 12 || third.DefaultConnectorID != nil {
		t.Fatalf("results %+v %+v %+v (%v %v %v)", first, second, third, firstErr, secondErr, thirdErr)
	}
}
