package command_test

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"telebrain/application/todosync/command"
	"telebrain/application/todosync/unit_test/fake"
	"telebrain/domain/event"
	"telebrain/domain/todosync"
)

const sourceParams = `[{"name":"project","label":"專案","description":"","required":false,"default":null,
	"options_source":{"tool":"list_projects","args":{"archived":false},"list_path":"projects","value_path":"id","label_path":"name"}}]`

func withSource(t *testing.T) func(*todosync.Input) {
	return func(in *todosync.Input) { in.Params = decode(t, sourceParams) }
}

// Feature: 連接器存檔觸發選項抓取
//
//	Scenario: 建立有選項來源的連接器後排一次背景抓取；沒有來源的不抓
func Test_CreateConnector_StartsAnOptionsFetchOnlyWithAnOptionsSource(t *testing.T) {
	f := newFixture()
	refresher := &fake.Refresher{}
	create := command.NewCreateConnector(f.store, f.publisher, refresher)
	plain := validInput(t)
	sourced := validInput(t)
	sourced.Name = "有來源"
	withSource(t)(&sourced)

	plainID, plainErr := create.Handle(t.Context(), plain)
	afterPlain := append([]int64(nil), refresher.Async...)
	sourcedID, sourcedErr := create.Handle(t.Context(), sourced)

	if plainErr != nil || sourcedErr != nil || len(afterPlain) != 0 || !reflect.DeepEqual(refresher.Async, []int64{sourcedID}) || plainID == sourcedID {
		t.Fatalf("plain %d %v, sourced %d %v, fetches %v", plainID, plainErr, sourcedID, sourcedErr, refresher.Async)
	}
}

// Feature: 連接器存檔觸發選項抓取
//
//	Scenario: 更新連接器後排一次背景抓取；被拒絕的更新不抓
func Test_UpdateConnector_StartsAnOptionsFetchAfterASuccessfulSave(t *testing.T) {
	f := newFixture()
	id := f.create(t, withSource(t))
	refresher := &fake.Refresher{}
	update := command.NewUpdateConnector(f.store, f.publisher, refresher)

	okErr := update.Handle(t.Context(), id, command.ConnectorPatch{Name: text("改名")})
	refusedErr := update.Handle(t.Context(), id, command.ConnectorPatch{CreateArgs: decode(t, `{"x":"{{nope}}"}`)})

	if okErr != nil || refusedErr == nil || !reflect.DeepEqual(refresher.Async, []int64{id}) {
		t.Fatalf("ok %v, refused %v, fetches %v", okErr, refusedErr, refresher.Async)
	}
}

// Feature: 連接器存檔觸發選項抓取
//
//	Scenario: 只改其他欄位的更新不會丟掉參數的 options_source
func Test_UpdateConnector_KeepsTheOptionsSourceOfParametersItDoesNotTouch(t *testing.T) {
	f := newFixture()
	id := f.create(t, withSource(t))

	err := command.NewUpdateConnector(f.store, f.publisher, nil).Handle(t.Context(), id, command.ConnectorPatch{IDPath: text("data.id")})

	stored, _ := f.store.Get(t.Context(), id)
	source := stored.Params[0].OptionsSource
	if err != nil || source == nil || source.Tool != "list_projects" || source.ListPath != "projects" || source.ValuePath != "id" || source.LabelPath != "name" || source.Args["archived"] != false {
		t.Fatalf("err %v, params %+v", err, stored.Params)
	}
}

// Feature: 連接器存檔觸發選項抓取
//
//	Scenario: 存檔結果不受抓取影響：抓取失敗（Refresh 回錯）時建立與更新仍成功
func Test_SaveConnector_DoesNotWaitForOrDependOnTheFetch(t *testing.T) {
	f := newFixture()
	refresher := &fake.Refresher{Error: errors.New("external server down")}

	id := func() int64 {
		input := validInput(t)
		withSource(t)(&input)
		id, err := command.NewCreateConnector(f.store, f.publisher, refresher).Handle(t.Context(), input)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}()
	err := command.NewUpdateConnector(f.store, f.publisher, refresher).Handle(t.Context(), id, command.ConnectorPatch{IDPath: text("x")})

	if err != nil || len(refresher.Sync) != 0 {
		t.Fatalf("err %v, blocking refreshes %v", err, refresher.Sync)
	}
}

type refreshFixture struct {
	*fixture
	options   *fake.Options
	refresher *fake.Refresher
	refresh   *command.RefreshParamOptions
}

func newRefreshFixture() *refreshFixture {
	f := &refreshFixture{fixture: newFixture(), options: &fake.Options{}, refresher: &fake.Refresher{}}
	f.refresh = command.NewRefreshParamOptions(f.store, f.refresher, f.options, f.publisher)
	return f
}

// Feature: 手動刷新參數選項
//
//	Scenario: 刷新後回傳該參數目前的選項與狀態，並發布 todo-sync
func Test_RefreshParamOptions_ReturnsTheCachedStateAfterTheFetch(t *testing.T) {
	f := newRefreshFixture()
	id := f.create(t, withSource(t))
	fetchedAt := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	f.options.Set(id, "project", todosync.ParamOptions{Options: []todosync.Option{{Value: "p-1", Label: "Alpha"}}, FetchedAt: &fetchedAt})

	state, err := f.refresh.Handle(t.Context(), id, "project")

	topics := f.publisher.Topics()
	if err != nil || !reflect.DeepEqual(f.refresher.Sync, []int64{id}) || len(state.Options) != 1 || state.FetchedAt == nil || len(topics) == 0 || topics[len(topics)-1] != event.TopicTodoSync {
		t.Fatalf("state %+v, err %v, refreshes %v, topics %v", state, err, f.refresher.Sync, topics)
	}
}

// Feature: 手動刷新參數選項
//
//	Scenario: 從沒抓成功的參數刷新後選項是空陣列而不是 null
func Test_RefreshParamOptions_NeverFetchedHasEmptyOptions(t *testing.T) {
	f := newRefreshFixture()
	id := f.create(t, withSource(t))

	state, err := f.refresh.Handle(t.Context(), id, "project")

	if err != nil || state.Options == nil || len(state.Options) != 0 || state.FetchedAt != nil || state.Error != nil {
		t.Fatalf("state %+v, err %v", state, err)
	}
}

// Feature: 手動刷新參數選項
//
//	Scenario: 連接器、參數不存在，或參數沒有選項來源時被拒絕，且不呼叫外部
func Test_RefreshParamOptions_RefusesUnknownTargets(t *testing.T) {
	f := newRefreshFixture()
	plain := f.create(t, nil)

	_, missingConnector := f.refresh.Handle(t.Context(), 99, "project")
	_, missingParam := f.refresh.Handle(t.Context(), plain, "owner")
	_, noSource := f.refresh.Handle(t.Context(), plain, "project")

	var invalid *todosync.InvalidError
	if !errors.Is(missingConnector, todosync.ErrNotFound) || !errors.Is(missingParam, todosync.ErrParamNotFound) || !errors.As(noSource, &invalid) || len(f.refresher.Sync) != 0 {
		t.Fatalf("connector %v, param %v, source %v, refreshes %v", missingConnector, missingParam, noSource, f.refresher.Sync)
	}
}

// Feature: 手動刷新參數選項
//
//	Scenario: 抓取本身出錯（例如讀不到連接器）時錯誤原樣往上傳
func Test_RefreshParamOptions_PassesTheRefreshFailureOn(t *testing.T) {
	f := newRefreshFixture()
	id := f.create(t, withSource(t))
	failure := errors.New("database is locked")
	f.refresher.Error = failure

	_, err := f.refresh.Handle(context.Background(), id, "project")

	if !errors.Is(err, failure) {
		t.Fatalf("err %v", err)
	}
}
