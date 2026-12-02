package repository

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"telebrain/domain/todo"
	"telebrain/domain/todosync"
)

func projectsSource(tool string) *todosync.OptionsSource {
	return &todosync.OptionsSource{Tool: tool, Args: map[string]any{"archived": false}, ListPath: "projects", ValuePath: "id", LabelPath: "name"}
}

func connectorWithSource(name string, source *todosync.OptionsSource) todosync.Connector {
	connector := sampleConnector(name)
	connector.Params = []todosync.Param{{Name: "project", Label: "專案", OptionsSource: source}}
	return connector
}

// optionsFixture is a stored connector whose project parameter has an options source; hash is that source's hash as
// the connector reads back.
type optionsFixture struct {
	ctx        context.Context
	repository *SyncRepository
	id         int64
	hash       string
}

func newOptionsFixture(t *testing.T) *optionsFixture {
	t.Helper()
	ctx, repository, _, _ := newSyncFixture(t)
	id, err := repository.Add(ctx, connectorWithSource("Notion", projectsSource("list_projects")))
	if err != nil {
		t.Fatal(err)
	}
	return &optionsFixture{ctx: ctx, repository: repository, id: id, hash: hashOf(t, ctx, repository, id)}
}

func hashOf(t *testing.T, ctx context.Context, repository *SyncRepository, id int64) string {
	t.Helper()
	connector, err := repository.Get(ctx, id)
	if err != nil || len(connector.Params) == 0 || connector.Params[0].OptionsSource == nil {
		t.Fatalf("connector %+v, err %v", connector, err)
	}
	return todosync.SourceHash(*connector.Params[0].OptionsSource)
}

func (f *optionsFixture) replace(t *testing.T, options ...todosync.Option) {
	t.Helper()
	if err := f.repository.ReplaceOptions(f.ctx, f.id, "project", f.hash, options, testNow); err != nil {
		t.Fatal(err)
	}
}

func (f *optionsFixture) cached(t *testing.T) todosync.ParamOptions {
	t.Helper()
	all, err := f.repository.OptionsByConnectors(f.ctx, []int64{f.id})
	if err != nil {
		t.Fatal(err)
	}
	return all[f.id]["project"]
}

var alpha, beta = todosync.Option{Value: "p-1", Label: "Alpha"}, todosync.Option{Value: "p-2", Label: "Beta"}

// Feature: 連接器參數選項快取
//
//	Scenario: 取代選項後依抓取順序讀回，並記錄抓取時間
func Test_SyncRepository_ReplaceOptions_StoresTheListInFetchOrder(t *testing.T) {
	f := newOptionsFixture(t)

	f.replace(t, beta, alpha)

	cached := f.cached(t)
	if !slices.Equal(cached.Options, []todosync.Option{beta, alpha}) || cached.FetchedAt == nil || !cached.FetchedAt.Equal(testNow) || cached.Error != nil {
		t.Fatalf("cached %+v", cached)
	}
}

// Feature: 連接器參數選項快取
//
//	Scenario: 再次取代時整份換掉，空清單清空選項但保留抓取時間
func Test_SyncRepository_ReplaceOptions_ReplacesTheWholeList(t *testing.T) {
	f := newOptionsFixture(t)
	f.replace(t, alpha, beta)
	later := testNow.Add(time.Hour)

	err := f.repository.ReplaceOptions(f.ctx, f.id, "project", f.hash, []todosync.Option{{Value: "p-3", Label: "Gamma"}}, later)
	afterOne := f.cached(t)
	emptyErr := f.repository.ReplaceOptions(f.ctx, f.id, "project", f.hash, nil, later)
	afterEmpty := f.cached(t)

	if err != nil || !slices.Equal(afterOne.Options, []todosync.Option{{Value: "p-3", Label: "Gamma"}}) || !afterOne.FetchedAt.Equal(later) {
		t.Fatalf("after one %+v, err %v", afterOne, err)
	}
	if emptyErr != nil || len(afterEmpty.Options) != 0 || afterEmpty.FetchedAt == nil || !afterEmpty.FetchedAt.Equal(later) {
		t.Fatalf("after empty %+v, err %v", afterEmpty, emptyErr)
	}
}

// Feature: 連接器參數選項快取
//
//	Scenario: 選項沒變時不重寫選項列，只更新抓取時間
func Test_SyncRepository_ReplaceOptions_DoesNotRewriteUnchangedOptions(t *testing.T) {
	f := newOptionsFixture(t)
	db := f.repository.db
	for _, statement := range []string{
		`CREATE TABLE option_writes (n INTEGER)`,
		`CREATE TRIGGER count_option_inserts AFTER INSERT ON todo_connector_param_options BEGIN INSERT INTO option_writes VALUES (1); END`,
		`CREATE TRIGGER count_option_deletes AFTER DELETE ON todo_connector_param_options BEGIN INSERT INTO option_writes VALUES (1); END`,
	} {
		if err := db.Exec(statement).Error; err != nil {
			t.Fatal(err)
		}
	}
	f.replace(t, alpha, beta)
	var afterFirst int
	db.Raw(`SELECT count(*) FROM option_writes`).Scan(&afterFirst)
	later := testNow.Add(time.Hour)

	err := f.repository.ReplaceOptions(f.ctx, f.id, "project", f.hash, []todosync.Option{alpha, beta}, later)

	var afterSecond int
	db.Raw(`SELECT count(*) FROM option_writes`).Scan(&afterSecond)
	cached := f.cached(t)
	if err != nil || afterFirst != 2 || afterSecond != afterFirst || !cached.FetchedAt.Equal(later) || !slices.Equal(cached.Options, []todosync.Option{alpha, beta}) {
		t.Fatalf("err %v, writes %d then %d, cached %+v", err, afterFirst, afterSecond, cached)
	}
}

// Feature: 連接器參數選項快取
//
//	Scenario: 失敗的抓取保留舊選項與上次成功時間並記錄錯誤，下次成功清掉錯誤
func Test_SyncRepository_RecordFetchError_KeepsTheOptionsAndTheLastSuccess(t *testing.T) {
	f := newOptionsFixture(t)
	f.replace(t, alpha, beta)

	err := f.repository.RecordFetchError(f.ctx, f.id, "project", f.hash, "外部 MCP 逾時", testNow.Add(time.Hour))

	failed := f.cached(t)
	if err != nil || !slices.Equal(failed.Options, []todosync.Option{alpha, beta}) || failed.FetchedAt == nil || !failed.FetchedAt.Equal(testNow) ||
		failed.Error == nil || *failed.Error != "外部 MCP 逾時" {
		t.Fatalf("failed %+v, err %v", failed, err)
	}
	f.replace(t, alpha)
	if recovered := f.cached(t); recovered.Error != nil || len(recovered.Options) != 1 {
		t.Fatalf("recovered %+v", recovered)
	}
}

// Feature: 連接器參數選項快取
//
//	Scenario: 第一次抓取就失敗時有錯誤、沒有選項、沒有成功時間
func Test_SyncRepository_RecordFetchError_FirstAttemptHasNoOptionsAndNoSuccessTime(t *testing.T) {
	f := newOptionsFixture(t)

	err := f.repository.RecordFetchError(f.ctx, f.id, "project", f.hash, "boom", testNow)

	cached := f.cached(t)
	if err != nil || len(cached.Options) != 0 || cached.FetchedAt != nil || cached.Error == nil || *cached.Error != "boom" {
		t.Fatalf("cached %+v, err %v", cached, err)
	}
}

// Feature: 連接器參數選項快取
//
//	Scenario: 抓取期間來源被改掉時，結果與錯誤都被丟棄，不留下舊來源的選項
func Test_SyncRepository_StaleHash_DiscardsResultsAndErrors(t *testing.T) {
	f := newOptionsFixture(t)
	if err := f.repository.Replace(f.ctx, f.id, connectorWithSource("Notion", projectsSource("list_other"))); err != nil {
		t.Fatal(err)
	}

	replaceErr := f.repository.ReplaceOptions(f.ctx, f.id, "project", f.hash, []todosync.Option{alpha}, testNow)
	recordErr := f.repository.RecordFetchError(f.ctx, f.id, "project", f.hash, "late failure", testNow)

	all, _ := f.repository.OptionsByConnectors(f.ctx, []int64{f.id})
	if !errors.Is(replaceErr, todosync.ErrOptionsStale) || !errors.Is(recordErr, todosync.ErrOptionsStale) || len(all) != 0 {
		t.Fatalf("replace %v, record %v, cached %+v", replaceErr, recordErr, all)
	}
}

// Feature: 連接器參數選項快取
//
//	Scenario: 連接器在抓取期間被刪除時回「已不存在」而不是外鍵錯誤，不留下任何列
func Test_SyncRepository_DeletedConnector_IsGoneNotAFailure(t *testing.T) {
	f := newOptionsFixture(t)
	if err := f.repository.Delete(f.ctx, f.id); err != nil {
		t.Fatal(err)
	}

	replaceErr := f.repository.ReplaceOptions(f.ctx, f.id, "project", f.hash, []todosync.Option{alpha}, testNow)
	recordErr := f.repository.RecordFetchError(f.ctx, f.id, "project", f.hash, "x", testNow)

	var fetches int
	f.repository.db.Raw(`SELECT count(*) FROM todo_connector_param_option_fetches`).Scan(&fetches)
	if !errors.Is(replaceErr, todosync.ErrOptionsGone) || !errors.Is(recordErr, todosync.ErrOptionsGone) || fetches != 0 {
		t.Fatalf("replace %v, record %v, fetch rows %d", replaceErr, recordErr, fetches)
	}
}

// Feature: 連接器參數選項快取
//
//	Scenario: 參數已被移除時回「已不存在」
func Test_SyncRepository_RemovedParam_IsGone(t *testing.T) {
	f := newOptionsFixture(t)
	if err := f.repository.Replace(f.ctx, f.id, sampleConnector("Notion")); err != nil {
		t.Fatal(err)
	}

	err := f.repository.ReplaceOptions(f.ctx, f.id, "project", f.hash, []todosync.Option{alpha}, testNow)

	if !errors.Is(err, todosync.ErrOptionsGone) {
		t.Fatalf("err %v", err)
	}
}

// Feature: 連接器參數選項快取
//
//	Scenario: 存檔時來源沒變的參數保留選項；來源改變、參數改名、參數移除、來源移除的都清掉；其他參數不受影響
func Test_SyncRepository_Replace_PrunesOptionsOfChangedParameters(t *testing.T) {
	tests := []struct {
		name     string
		params   func(unchanged *todosync.OptionsSource) []todosync.Param
		wantKept bool
	}{
		{"same source", func(source *todosync.OptionsSource) []todosync.Param {
			return []todosync.Param{{Name: "project", Label: "專案", OptionsSource: source}}
		}, true},
		{"label edited only", func(source *todosync.OptionsSource) []todosync.Param {
			return []todosync.Param{{Name: "project", Label: "新名稱", Description: "說明", OptionsSource: source}}
		}, true},
		{"tool changed", func(*todosync.OptionsSource) []todosync.Param {
			return []todosync.Param{{Name: "project", Label: "專案", OptionsSource: projectsSource("list_other")}}
		}, false},
		{"args changed", func(source *todosync.OptionsSource) []todosync.Param {
			changed := *source
			changed.Args = map[string]any{"archived": true}
			return []todosync.Param{{Name: "project", Label: "專案", OptionsSource: &changed}}
		}, false},
		{"path changed", func(source *todosync.OptionsSource) []todosync.Param {
			changed := *source
			changed.LabelPath = "title"
			return []todosync.Param{{Name: "project", Label: "專案", OptionsSource: &changed}}
		}, false},
		{"renamed", func(source *todosync.OptionsSource) []todosync.Param {
			return []todosync.Param{{Name: "workspace", Label: "專案", OptionsSource: source}}
		}, false},
		{"removed", func(*todosync.OptionsSource) []todosync.Param { return nil }, false},
		{"source removed", func(*todosync.OptionsSource) []todosync.Param {
			return []todosync.Param{{Name: "project", Label: "專案"}}
		}, false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			f := newOptionsFixture(t)
			f.replace(t, alpha, beta)
			connector := sampleConnector("Notion")
			connector.Params = test.params(projectsSource("list_projects"))

			err := f.repository.Replace(f.ctx, f.id, connector)

			cached := f.cached(t)
			kept := len(cached.Options) == 2 && cached.FetchedAt != nil
			if err != nil || kept != test.wantKept || (!test.wantKept && (cached.FetchedAt != nil || cached.Error != nil || len(cached.Options) != 0)) {
				t.Fatalf("err %v, cached %+v", err, cached)
			}
		})
	}
}

// Feature: 連接器參數選項快取
//
//	Scenario: 存檔只動有變的參數，另一個參數的選項保留
func Test_SyncRepository_Replace_KeepsTheOptionsOfOtherParameters(t *testing.T) {
	ctx, repository, _, _ := newSyncFixture(t)
	connector := sampleConnector("Notion")
	connector.Params = []todosync.Param{
		{Name: "project", Label: "專案", OptionsSource: projectsSource("list_projects")},
		{Name: "owner", Label: "負責人", OptionsSource: projectsSource("list_owners")},
	}
	id, err := repository.Add(ctx, connector)
	if err != nil {
		t.Fatal(err)
	}
	stored, _ := repository.Get(ctx, id)
	for _, param := range stored.Params {
		if err := repository.ReplaceOptions(ctx, id, param.Name, todosync.SourceHash(*param.OptionsSource), []todosync.Option{alpha}, testNow); err != nil {
			t.Fatal(err)
		}
	}
	connector.Params[1].OptionsSource = projectsSource("list_users")

	err = repository.Replace(ctx, id, connector)

	all, _ := repository.OptionsByConnectors(ctx, []int64{id})
	if err != nil || len(all[id]["project"].Options) != 1 || len(all[id]["owner"].Options) != 0 {
		t.Fatalf("err %v, cached %+v", err, all[id])
	}
}

// Feature: 連接器參數選項快取
//
//	Scenario: args 含 1.0 這種數字時，存檔寫入的與之後讀回的來源 hash 相同，選項不會因再次存檔被清掉
func Test_SyncRepository_Replace_HashIsStableForNumbersWrittenWithADecimalPoint(t *testing.T) {
	ctx, repository, _, _ := newSyncFixture(t)
	source := &todosync.OptionsSource{Tool: "list_projects", Args: map[string]any{"limit": json.Number("1.0")}, ListPath: "projects", ValuePath: "id", LabelPath: "name"}
	connector := connectorWithSource("Notion", source)
	id, err := repository.Add(ctx, connector)
	if err != nil {
		t.Fatal(err)
	}
	hash := hashOf(t, ctx, repository, id)
	if err := repository.ReplaceOptions(ctx, id, "project", hash, []todosync.Option{alpha}, testNow); err != nil {
		t.Fatal(err)
	}

	err = repository.Replace(ctx, id, connector)

	all, _ := repository.OptionsByConnectors(ctx, []int64{id})
	if err != nil || len(all[id]["project"].Options) != 1 {
		t.Fatalf("err %v, cached %+v", err, all[id])
	}
}

// Feature: 連接器參數選項快取
//
//	Scenario: 連接器讀寫往返保留 options_source，沒有來源的參數編碼裡沒有該欄位
func Test_SyncRepository_ConnectorRoundTripKeepsTheOptionsSource(t *testing.T) {
	ctx, repository, _, _ := newSyncFixture(t)
	connector := connectorWithSource("Notion", projectsSource("list_projects"))
	connector.Params = append(connector.Params, todosync.Param{Name: "note", Label: "備註"})

	id, err := repository.Add(ctx, connector)
	got, getErr := repository.Get(ctx, id)

	var raw string
	repository.db.Raw(`SELECT params FROM todo_connectors WHERE id = ?`, id).Scan(&raw)
	if err != nil || getErr != nil || got.Params[0].OptionsSource == nil || todosync.SourceHash(*got.Params[0].OptionsSource) != todosync.SourceHash(*projectsSource("list_projects")) ||
		got.Params[1].OptionsSource != nil || strings.Count(raw, "options_source") != 1 {
		t.Fatalf("got %+v, raw %s, err %v %v", got.Params, raw, err, getErr)
	}
}

// Feature: 連接器參數選項快取
//
//	Scenario: 一次查詢取回多個連接器的選項與狀態；沒有連接器 id 時不查詢；沒抓過的連接器不在結果裡
func Test_SyncRepository_OptionsByConnectors_ReadsManyConnectorsAtOnce(t *testing.T) {
	ctx, repository, _, _ := newSyncFixture(t)
	first, _ := repository.Add(ctx, connectorWithSource("A", projectsSource("list_projects")))
	second, _ := repository.Add(ctx, connectorWithSource("B", projectsSource("list_projects")))
	untouched, _ := repository.Add(ctx, connectorWithSource("C", projectsSource("list_projects")))
	hash := hashOf(t, ctx, repository, first)
	if err := repository.ReplaceOptions(ctx, first, "project", hash, []todosync.Option{alpha, beta}, testNow); err != nil {
		t.Fatal(err)
	}
	if err := repository.RecordFetchError(ctx, second, "project", hash, "boom", testNow); err != nil {
		t.Fatal(err)
	}

	all, err := repository.OptionsByConnectors(ctx, []int64{first, second, untouched})
	none, noneErr := repository.OptionsByConnectors(ctx, nil)

	if err != nil || noneErr != nil || len(none) != 0 || len(all) != 2 || len(all[first]["project"].Options) != 2 ||
		all[second]["project"].Error == nil || all[second]["project"].Options == nil || len(all[second]["project"].Options) != 0 {
		t.Fatalf("all %+v, none %+v, err %v %v", all, none, err, noneErr)
	}
}

// Feature: 連接器參數選項快取
//
//	Scenario: 給大腦的連接器目錄帶有來源參數的快取選項；沒有來源或沒抓過的參數沒有選項；只為有來源的連接器查一次
//
// spectra-scenario: todo-connector-params / Projects become choices for the brain
func Test_ConnectorRepository_Catalog_CarriesTheCachedOptions(t *testing.T) {
	ctx, sync, _, _ := newSyncFixture(t)
	connector := sampleConnector("Notion")
	connector.Params = []todosync.Param{
		{Name: "project", Label: "專案", OptionsSource: projectsSource("list_projects")},
		{Name: "owner", Label: "負責人", OptionsSource: projectsSource("list_owners")},
		{Name: "note", Label: "備註"},
	}
	id, err := sync.Add(ctx, connector)
	if err != nil {
		t.Fatal(err)
	}
	plain, _ := sync.Add(ctx, sampleConnector("Plain"))
	stored, _ := sync.Get(ctx, id)
	hash := todosync.SourceHash(*stored.Params[0].OptionsSource)
	if err := sync.ReplaceOptions(ctx, id, "project", hash, []todosync.Option{alpha, beta}, testNow); err != nil {
		t.Fatal(err)
	}

	catalog, err := NewConnectorRepository(sync.db).Catalog(ctx)

	notion, _ := catalog.Find(id)
	other, _ := catalog.Find(plain)
	if err != nil || len(notion.Params) != 3 || len(notion.Params[0].Options) != 2 || notion.Params[0].Options[0] != (todo.ConnectorOption{Value: "p-1", Label: "Alpha"}) ||
		notion.Params[0].Options[1].Label != "Beta" || len(notion.Params[1].Options) != 0 || len(notion.Params[2].Options) != 0 || len(other.Params) != 1 || len(other.Params[0].Options) != 0 {
		t.Fatalf("catalog %+v, err %v", catalog, err)
	}
}
