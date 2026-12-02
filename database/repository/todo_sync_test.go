package repository

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"telebrain/domain/todo"
	"telebrain/domain/todosync"

	"pkg/taipei"
)

func newSyncFixture(t *testing.T) (context.Context, *SyncRepository, *TodoRepository, *TodoTypeRepository) {
	t.Helper()
	ctx, _, todos, types := newTodoFixture(t)
	db := todos.db
	return ctx, NewSyncRepository(db), todos, types
}

func sampleConnector(name string) todosync.Connector {
	cancelled := (*string)(nil)
	open, doing, done := "未開始", "進行中", "已完成"
	update := "update_task"
	return todosync.Connector{
		Name: name, Enabled: true, URL: "http://127.0.0.1:9/mcp", Token: "secret-abcd", CreateTool: "create_task",
		CreateArgs: map[string]any{"name": "{{title}}", "project": "{{param.project}}"}, IDPath: "id",
		UpdateTool: &update, UpdateArgs: map[string]any{"task_id": "{{external_id}}"},
		Statuses: todosync.StatusMap{Open: &open, Doing: &doing, Done: &done, Cancelled: cancelled},
		Params:   []todosync.Param{{Name: "project", Label: "專案", Description: "Notion 專案", Required: true}},
	}
}

// Feature: 連接器儲存
//
//	Scenario: 新增後讀回所有欄位（token、JSON 範本、狀態對應含 null、參數），同名被拒絕，更新與不存在（go-todo-sync: Connector and parameter parity）
//	  Given 一個帶更新工具與參數的連接器
//	  When 新增、讀取、列出、更新、用同名新增第二個、讀取與更新不存在的 id
//	  Then 讀回與寫入相同；同名是「已有同名的連接器」；不存在是 ErrNotFound
func Test_SyncRepository_ConnectorsRoundTrip(t *testing.T) {
	ctx, repository, _, _ := newSyncFixture(t)

	id, addErr := repository.Add(ctx, sampleConnector("Notion"))
	got, getErr := repository.Get(ctx, id)
	changed := sampleConnector("Notion 2")
	changed.UpdateTool, changed.UpdateArgs = nil, nil
	replaceErr := repository.Replace(ctx, id, changed)
	after, _ := repository.Get(ctx, id)
	_, duplicateErr := repository.Add(ctx, sampleConnector("Notion 2"))
	_, missingGet := repository.Get(ctx, 999)
	missingReplace := repository.Replace(ctx, 999, sampleConnector("x"))
	listed, listErr := repository.List(ctx)

	if addErr != nil || getErr != nil || got.Name != "Notion" || got.Token != "secret-abcd" || !got.Enabled || got.CreateArgs["project"] != "{{param.project}}" ||
		got.UpdateTool == nil || *got.UpdateTool != "update_task" || got.UpdateArgs["task_id"] != "{{external_id}}" || got.Statuses.Cancelled != nil ||
		got.Statuses.Done == nil || *got.Statuses.Done != "已完成" || len(got.Params) != 1 || got.Params[0].Label != "專案" || !got.Params[0].Required {
		t.Fatalf("connector %+v, add %v, get %v", got, addErr, getErr)
	}
	var invalid *todosync.InvalidError
	if replaceErr != nil || after.Name != "Notion 2" || after.UpdateTool != nil || after.UpdateArgs != nil {
		t.Fatalf("replace %v, connector %+v", replaceErr, after)
	}
	if !errors.As(duplicateErr, &invalid) || invalid.Message != "已有同名的連接器" || !errors.Is(missingGet, todosync.ErrNotFound) || !errors.Is(missingReplace, todosync.ErrNotFound) {
		t.Fatalf("duplicate %v, missing get %v, missing replace %v", duplicateErr, missingGet, missingReplace)
	}
	if listErr != nil || len(listed) != 1 || listed[0].ID != id {
		t.Fatalf("listed %+v, %v", listed, listErr)
	}
}

// Feature: 連接器儲存
//
//	Scenario: 刪除連接器時類型與預設連接器被清空、連結與 run 被刪除，不存在的 id 回 ErrNotFound（go-todo-sync: Connector and parameter parity）
//	  Given 連接器綁定一個類型、設為預設，並有連結與 run
//	  When 刪除
//	  Then 類型的 connector_id 與預設連接器為空；連結與 run 不見；待辦與類型保留
func Test_SyncRepository_DeleteConnector_ClearsReferences(t *testing.T) {
	ctx, repository, todos, types := newSyncFixture(t)
	connector, _ := repository.Add(ctx, sampleConnector("Notion"))
	work, _ := types.Add(ctx, "工作")
	if err := types.Update(ctx, work, todo.TypeUpdate{ConnectorID: todo.OptionalInt64{Set: true, Value: &connector}}); err != nil {
		t.Fatal(err)
	}
	if err := repository.SaveSettings(ctx, todosync.Settings{IntervalHours: 3, DefaultConnectorID: &connector}); err != nil {
		t.Fatal(err)
	}
	todoID, _ := todos.Create(ctx, todo.Draft{Title: "a", TypeID: &work, At: testNow})
	if err := repository.Activate(ctx, todoID, connector, "EXT-1", "hash", testNow); err != nil {
		t.Fatal(err)
	}
	if err := repository.SaveRun(ctx, todosync.Run{ConnectorID: connector, StartedAt: testNow, EndedAt: testNow, Successes: 1}); err != nil {
		t.Fatal(err)
	}

	deleteErr := repository.Delete(ctx, connector)
	missingErr := repository.Delete(ctx, connector)

	listedTypes, _ := types.List(ctx)
	settings, _ := repository.Settings(ctx)
	links, _ := repository.Links(ctx)
	runs, _ := repository.Runs(ctx)
	if deleteErr != nil || !errors.Is(missingErr, todosync.ErrNotFound) || len(listedTypes) != 1 || listedTypes[0].ConnectorID != nil ||
		settings.DefaultConnectorID != nil || len(links) != 0 || len(runs) != 0 {
		t.Fatalf("delete %v, again %v, types %+v, settings %+v, links %v, runs %v", deleteErr, missingErr, listedTypes, settings, links, runs)
	}
}

// Feature: 同步設定
//
//	Scenario: 沒有設定列時間隔為 3 小時，儲存後讀回，不存在的預設連接器被拒絕（go-todo-sync: Connector and parameter parity）
//	  Given 尚未儲存設定的資料庫與一個連接器
//	  When 讀取、儲存間隔 6 與該連接器、再儲存不存在的連接器
//	  Then 先得 3 小時；之後讀回 6 與連接器；不存在的回「找不到該連接器」且設定不變
func Test_SyncRepository_Settings(t *testing.T) {
	ctx, repository, _, _ := newSyncFixture(t)
	connector, _ := repository.Add(ctx, sampleConnector("Notion"))
	initial, _ := repository.Settings(ctx)
	saveErr := repository.SaveSettings(ctx, todosync.Settings{IntervalHours: 6, DefaultConnectorID: &connector})
	saved, _ := repository.Settings(ctx)
	missing := int64(999)
	missingErr := repository.SaveSettings(ctx, todosync.Settings{IntervalHours: 1, DefaultConnectorID: &missing})
	unchanged, _ := repository.Settings(ctx)

	var invalid *todosync.InvalidError
	if initial.IntervalHours != 3 || initial.DefaultConnectorID != nil || saveErr != nil || saved.IntervalHours != 6 || saved.DefaultConnectorID == nil || *saved.DefaultConnectorID != connector {
		t.Fatalf("initial %+v, saved %+v (%v)", initial, saved, saveErr)
	}
	if !errors.As(missingErr, &invalid) || invalid.Message != "找不到該連接器" || unchanged.IntervalHours != 6 {
		t.Fatalf("missing %v, unchanged %+v", missingErr, unchanged)
	}
}

// Feature: 同步連結
//
//	Scenario: 建立成功的寫回在一個短交易內先停用同一待辦的其他 active 連結，再 upsert；待辦或連接器已刪時回 ErrReferenceGone（go-todo-sync: Sync writes are safe under concurrency）
//	  Given 待辦 1 對連接器 A 有 active 連結
//	  When 對連接器 B 寫回成功建立；再對不存在的待辦與不存在的連接器寫回
//	  Then 對 A 的連結變 inactive、對 B 的連結 active 並帶 external_id、hash 與 +08:00 的推送時間；後兩者回 ErrReferenceGone 且沒有留下連結
func Test_SyncRepository_Activate_DeactivatesOthersAndRejectsGoneReferences(t *testing.T) {
	ctx, repository, todos, _ := newSyncFixture(t)
	first, _ := repository.Add(ctx, sampleConnector("A"))
	second, _ := repository.Add(ctx, sampleConnector("B"))
	todoID, _ := todos.Create(ctx, todo.Draft{Title: "a", At: testNow})
	if err := repository.Activate(ctx, todoID, first, "EXT-A", "h1", testNow); err != nil {
		t.Fatal(err)
	}
	pushed := time.Date(2026, 11, 22, 9, 30, 0, 0, taipei.Location)

	err := repository.Activate(ctx, todoID, second, "EXT-B", "h2", pushed)
	goneTodo := repository.Activate(ctx, 999, second, "EXT-X", "h", pushed)
	goneConnector := repository.Activate(ctx, todoID, 999, "EXT-Y", "h", pushed)

	links, _ := repository.Links(ctx)
	var pushedAt string
	_ = repository.db.WithContext(ctx).Raw("SELECT last_push_at FROM todo_sync_links WHERE connector_id = ?", second).Scan(&pushedAt).Error
	a, b := links[todosync.LinkKey{TodoID: todoID, ConnectorID: first}], links[todosync.LinkKey{TodoID: todoID, ConnectorID: second}]
	if err != nil || len(links) != 2 || a.Active || a.ExternalID == nil || *a.ExternalID != "EXT-A" || !b.Active || b.ExternalID == nil || *b.ExternalID != "EXT-B" || b.ArgsHash != "h2" || pushedAt != "2026-11-22 09:30:00+08:00" {
		t.Fatalf("err %v, links %+v, pushed %q", err, links, pushedAt)
	}
	if !errors.Is(goneTodo, todosync.ErrReferenceGone) || !errors.Is(goneConnector, todosync.ErrReferenceGone) {
		t.Fatalf("gone todo %v, gone connector %v", goneTodo, goneConnector)
	}
}

// Feature: 同步連結
//
//	Scenario: 更新的寫回以 external_id 為條件；條件不符不寫入（go-todo-sync: Sync writes are safe under concurrency）
//	  Given 一個 active 連結（external_id=EXT-1、hash=h1）
//	  When 以 EXT-1 記成功、以別的 external_id 記成功與記失敗、以 EXT-1 記失敗
//	  Then 條件符合的寫入並回 true（成功清除錯誤、換 hash；失敗寫入訊息）；條件不符回 false 且連結不變
func Test_SyncRepository_UpdateWritesAreConditionalOnTheExternalID(t *testing.T) {
	ctx, repository, todos, _ := newSyncFixture(t)
	connector, _ := repository.Add(ctx, sampleConnector("A"))
	todoID, _ := todos.Create(ctx, todo.Draft{Title: "a", At: testNow})
	_ = repository.Activate(ctx, todoID, connector, "EXT-1", "h1", testNow)
	key := todosync.LinkKey{TodoID: todoID, ConnectorID: connector}

	failedOK, failErr := repository.FailUpdate(ctx, todoID, connector, "EXT-1", "boom")
	afterFail, _ := repository.Links(ctx)
	staleOK, staleErr := repository.RecordUpdate(ctx, todoID, connector, "EXT-OLD", "h-stale", testNow)
	staleFail, _ := repository.FailUpdate(ctx, todoID, connector, "EXT-OLD", "stale")
	afterStale, _ := repository.Links(ctx)
	okOK, okErr := repository.RecordUpdate(ctx, todoID, connector, "EXT-1", "h2", testNow)
	afterOK, _ := repository.Links(ctx)

	if !failedOK || failErr != nil || afterFail[key].LastError == nil || *afterFail[key].LastError != "boom" || afterFail[key].ArgsHash != "h1" {
		t.Fatalf("fail %v %v, link %+v", failedOK, failErr, afterFail[key])
	}
	if staleOK || staleFail || staleErr != nil || afterStale[key].ArgsHash != "h1" || *afterStale[key].LastError != "boom" {
		t.Fatalf("stale %v %v %v, link %+v", staleOK, staleFail, staleErr, afterStale[key])
	}
	if !okOK || okErr != nil || afterOK[key].ArgsHash != "h2" || afterOK[key].LastError != nil {
		t.Fatalf("ok %v %v, link %+v", okOK, okErr, afterOK[key])
	}
}

// Feature: 同步連結
//
//	Scenario: 暫緩、建立失敗與停用的寫入，以及待處理計數（go-todo-sync: Sync engine parity）
//	  Given 兩個待辦與一個連接器
//	  When 對新待辦暫緩、對另一待辦建立失敗兩次、對有 active 連結的待辦暫緩並停用
//	  Then 暫緩新增 inactive 且沒有 external_id 的連結帶訊息；建立失敗後連結 inactive 帶訊息；暫緩既有連結只改訊息；停用後 inactive；待處理計數只算有錯誤且（active 或沒有 external_id）的連結
func Test_SyncRepository_HoldFailAndDeactivate(t *testing.T) {
	ctx, repository, todos, _ := newSyncFixture(t)
	connector, _ := repository.Add(ctx, sampleConnector("A"))
	held, _ := todos.Create(ctx, todo.Draft{Title: "held", At: testNow})
	failing, _ := todos.Create(ctx, todo.Draft{Title: "failing", At: testNow})
	linked, _ := todos.Create(ctx, todo.Draft{Title: "linked", At: testNow})
	_ = repository.Activate(ctx, linked, connector, "EXT-L", "h", testNow)

	holdNew := repository.Hold(ctx, held, connector, "缺少參數：指派人")
	failOne := repository.FailCreate(ctx, failing, connector, "first")
	failTwo := repository.FailCreate(ctx, failing, connector, "second")
	holdExisting := repository.Hold(ctx, linked, connector, "缺少參數：專案")
	pending, pendingErr := repository.Pending(ctx)
	deactivate := repository.Deactivate(ctx, linked, connector)
	holdGone := repository.Hold(ctx, 999, connector, "x")

	links, _ := repository.Links(ctx)
	heldLink, failingLink, linkedLink := links[todosync.LinkKey{TodoID: held, ConnectorID: connector}], links[todosync.LinkKey{TodoID: failing, ConnectorID: connector}], links[todosync.LinkKey{TodoID: linked, ConnectorID: connector}]
	if holdNew != nil || failOne != nil || failTwo != nil || holdExisting != nil || deactivate != nil || pendingErr != nil {
		t.Fatalf("errors %v %v %v %v %v %v", holdNew, failOne, failTwo, holdExisting, deactivate, pendingErr)
	}
	if heldLink.Active || heldLink.ExternalID != nil || heldLink.LastError == nil || *heldLink.LastError != "缺少參數：指派人" ||
		failingLink.Active || *failingLink.LastError != "second" || linkedLink.Active || *linkedLink.ExternalID != "EXT-L" || *linkedLink.LastError != "缺少參數：專案" {
		t.Fatalf("links %+v", links)
	}
	if pending[connector] != 3 || !errors.Is(holdGone, todosync.ErrReferenceGone) {
		t.Fatalf("pending %v, hold of a deleted todo %v", pending, holdGone)
	}
}

// Feature: todo-sync-connectors（external sync card）
//
//	Scenario: 暫緩訊息只列仍是 open／doing 的待辦，依連接器分組
//	  Given 連接器 A 有三筆連結：open 待辦暫緩「缺少參數：專案」、已完成待辦同樣暫緩、doing 待辦建立失敗「逾時」
//	  When 讀暫緩訊息
//	  Then 只有 open 那筆的訊息在 A 下
func Test_SyncRepository_HeldMessages_OnlyOpenAndDoingTodosWithAHoldMessage(t *testing.T) {
	ctx, repository, todos, _ := newSyncFixture(t)
	connector, _ := repository.Add(ctx, sampleConnector("A"))
	open, _ := todos.Create(ctx, todo.Draft{Title: "open", At: testNow})
	finished, _ := todos.Create(ctx, todo.Draft{Title: "finished", At: testNow})
	failing, _ := todos.Create(ctx, todo.Draft{Title: "failing", At: testNow})
	done := todo.StatusDone
	patchTodo(ctx, t, todos, finished, todo.Patch{Status: &done, Completed: todo.CompletedNow, At: testNow})
	_ = repository.Hold(ctx, open, connector, "缺少參數：專案")
	_ = repository.Hold(ctx, finished, connector, "缺少參數：專案")
	_ = repository.FailCreate(ctx, failing, connector, "逾時")

	held, err := repository.HeldMessages(ctx)

	if err != nil || len(held) != 1 || len(held[connector]) != 1 || held[connector][0] != "缺少參數：專案" {
		t.Fatalf("held %v, err %v", held, err)
	}
}

// Feature: 同步執行紀錄
//
//	Scenario: 每個連接器保留最近一輪，覆寫時更新，連接器已刪回 ErrReferenceGone（go-todo-sync: Sync engine parity）
//	  Given 一個連接器
//	  When 先後儲存兩輪、再對不存在的連接器儲存
//	  Then 讀回第二輪（含錯誤與時間）；不存在的回 ErrReferenceGone
func Test_SyncRepository_SaveRun_KeepsTheLastRun(t *testing.T) {
	ctx, repository, _, _ := newSyncFixture(t)
	connector, _ := repository.Add(ctx, sampleConnector("A"))
	message := "boom"
	started := time.Date(2026, 11, 22, 9, 0, 0, 0, taipei.Location)

	_ = repository.SaveRun(ctx, todosync.Run{ConnectorID: connector, StartedAt: started, EndedAt: started, Successes: 1})
	second := repository.SaveRun(ctx, todosync.Run{ConnectorID: connector, StartedAt: started.Add(time.Hour), EndedAt: started.Add(time.Hour + time.Minute), Successes: 2, Failures: 1, LastError: &message})
	gone := repository.SaveRun(ctx, todosync.Run{ConnectorID: 999, StartedAt: started, EndedAt: started})

	runs, _ := repository.Runs(ctx)
	run := runs[connector]
	if second != nil || !errors.Is(gone, todosync.ErrReferenceGone) || len(runs) != 1 || run.Successes != 2 || run.Failures != 1 || run.LastError == nil || *run.LastError != "boom" ||
		!run.StartedAt.Equal(started.Add(time.Hour)) || !run.EndedAt.Equal(started.Add(time.Hour+time.Minute)) {
		t.Fatalf("second %v, gone %v, runs %+v", second, gone, runs)
	}
}

// Feature: 待同步的待辦
//
//	Scenario: 只列出需要處理的待辦：open／doing 且有目標連接器，或有 active 連結（go-todo-sync: Sync engine parity）
//	  Given 預設連接器 A、類型「工作」綁 B、類型「無」沒有連接器；各種待辦：無類型 open、工作 doing、無類型別 open、已完成沒連結、已完成有 active 連結、已取消沒連結、沒有目標也沒連結的 open
//	  When 列出待同步的待辦
//	  Then 只有無類型 open、工作 doing、已完成有 active 連結的三筆，並帶出類型名稱與 params
func Test_SyncRepository_PendingTodos_ExcludesRowsThatNeedNoWork(t *testing.T) {
	ctx, repository, todos, types := newSyncFixture(t)
	a, _ := repository.Add(ctx, sampleConnector("A"))
	b, _ := repository.Add(ctx, sampleConnector("B"))
	if err := repository.SaveSettings(ctx, todosync.Settings{IntervalHours: 3, DefaultConnectorID: &a}); err != nil {
		t.Fatal(err)
	}
	work, _ := types.Add(ctx, "工作")
	none, _ := types.Add(ctx, "無")
	if err := types.Update(ctx, work, todo.TypeUpdate{ConnectorID: todo.OptionalInt64{Set: true, Value: &b}}); err != nil {
		t.Fatal(err)
	}
	params := `{"project":"TOP"}`
	create := func(title string, typeID *int64, status string) int64 {
		id, err := todos.Create(ctx, todo.Draft{Title: title, TypeID: typeID, Params: &params, At: testNow})
		if err != nil {
			t.Fatal(err)
		}
		if status != todo.StatusOpen {
			patchTodo(ctx, t, todos, id, todo.Patch{Status: &status, Completed: todo.CompletedNow, At: testNow})
		}
		return id
	}
	untyped := create("untyped open", nil, todo.StatusOpen)
	typed := create("work doing", &work, todo.StatusDoing)
	create("no connector open", &none, todo.StatusOpen)
	create("done without link", nil, todo.StatusDone)
	doneLinked := create("done with link", nil, todo.StatusDone)
	create("cancelled without link", &work, todo.StatusCancelled)
	_ = repository.Activate(ctx, doneLinked, a, "EXT-D", "h", testNow)

	pending, err := repository.PendingTodos(ctx)

	var got []int64
	for _, row := range pending {
		got = append(got, row.ID)
	}
	if err != nil || len(got) != 3 || got[0] != untyped || got[1] != typed || got[2] != doneLinked {
		t.Fatalf("pending %v, err %v", got, err)
	}
	if pending[1].TypeName == nil || *pending[1].TypeName != "工作" || pending[1].Params == nil || !strings.Contains(*pending[1].Params, "TOP") {
		t.Fatalf("pending todo %+v", pending[1])
	}
}
