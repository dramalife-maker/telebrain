package todosync_test

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"telebrain/domain/todosync"
)

func decode(t *testing.T, text string) any {
	t.Helper()
	decoder := json.NewDecoder(strings.NewReader(text))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		t.Fatalf("decode %q: %v", text, err)
	}
	return value
}

func text(value string) *string { return &value }

func statuses() todosync.StatusMap {
	return todosync.StatusMap{Open: text("未開始"), Doing: text("進行中"), Done: text("已完成")}
}

func fields(title, status string) todosync.Fields {
	return todosync.Fields{Title: title, Status: status, ExternalID: "ext-1"}
}

func render(t *testing.T, template string, values todosync.Fields, kind todosync.Kind) map[string]any {
	t.Helper()
	rendered, err := todosync.Render(decode(t, template), values, statuses(), kind)
	if err != nil {
		t.Fatalf("render %s: %v", template, err)
	}
	return rendered
}

// Feature: 參數範本
//
//	Scenario: 整串佔位符代入型別值、嵌入的代入文字、空日期為 null、其餘照原樣（go-todo-sync: Connector and parameter parity）
//	  Given 標題「報價單」、沒有期限的待辦與帶 name、note、due、difficulty 的範本
//	  When 渲染
//	  Then 結果是 name=報價單、note=待辦：報價單、due=null、difficulty=中
func Test_Render_TypedAndEmbeddedValues(t *testing.T) {
	rendered := render(t, `{"name": "{{title}}", "note": "待辦：{{title}}", "due": "{{due_date}}", "difficulty": "中"}`, fields("報價單", "open"), todosync.Create)

	want := map[string]any{"name": "報價單", "note": "待辦：報價單", "due": nil, "difficulty": "中"}
	if !reflect.DeepEqual(rendered, want) {
		t.Fatalf("rendered = %v", rendered)
	}
}

// Feature: 參數範本
//
//	Scenario: 狀態對應為 null 時移除正好是 {{status}} 的鍵；對應有值時代入（go-todo-sync: Connector and parameter parity）
//	  Given cancelled 對應 null、done 對應「已完成」
//	  When 渲染含 task_id 與 status 的更新範本
//	  Then 已取消的結果只有 task_id；已完成的 status 是「已完成」
func Test_Render_StatusMappedToNullRemovesTheKey(t *testing.T) {
	template := `{"task_id": "{{external_id}}", "status": "{{status}}"}`

	cancelled := render(t, template, fields("x", "cancelled"), todosync.Update)
	done := render(t, template, fields("x", "done"), todosync.Update)

	if !reflect.DeepEqual(cancelled, map[string]any{"task_id": "ext-1"}) || !reflect.DeepEqual(done, map[string]any{"task_id": "ext-1", "status": "已完成"}) {
		t.Fatalf("cancelled %v, done %v", cancelled, done)
	}
}

// Feature: 參數範本
//
//	Scenario: 非字串的值照原樣保留，todo_id 是數字，陣列內的移除變 null（go-todo-sync: Connector and parameter parity）
//	  Given 範本含數字、布林、巢狀物件、陣列與 {{todo_id}}
//	  When 渲染 todo 7
//	  Then 數字與布林原樣；todo_id 為 7（嵌入時為文字）；陣列裡被移除的狀態成為 null
func Test_Render_KeepsNonStringValues(t *testing.T) {
	id := int64(7)
	values := fields("x", "cancelled")
	values.TodoID = &id

	rendered := render(t, `{"n": 3, "flag": true, "nested": {"id": "{{todo_id}}"}, "list": ["{{status}}", "a"], "note": "no.{{todo_id}}"}`, values, todosync.Create)

	encoded, _ := json.Marshal(rendered)
	want := `{"flag":true,"list":[null,"a"],"n":3,"nested":{"id":7},"note":"no.7"}`
	if string(encoded) != want {
		t.Fatalf("rendered = %s, want %s", encoded, want)
	}
}

// Feature: 參數範本
//
//	Scenario: param 佔位符取待辦值或連接器預設，空白時整串為 null、嵌入為空字串（go-todo-sync: Connector and parameter parity）
//	  Given project 為 TOP、為預設 MIR、為空白三種情況
//	  When 渲染 {"project": "{{param.project}}", "note": "專案 {{param.project}}"}
//	  Then 依序是 TOP／MIR／（null 與「專案 」）
func Test_Render_ParamPlaceholders(t *testing.T) {
	template := `{"project": "{{param.project}}", "note": "專案 {{param.project}}"}`
	with := func(value string) todosync.Fields {
		values := fields("報價單", "open")
		values.Params = map[string]string{"project": value}
		return values
	}

	top := render(t, template, with("TOP"), todosync.Create)
	blank := render(t, template, with(""), todosync.Create)

	if !reflect.DeepEqual(top, map[string]any{"project": "TOP", "note": "專案 TOP"}) || !reflect.DeepEqual(blank, map[string]any{"project": nil, "note": "專案 "}) {
		t.Fatalf("top %v, blank %v", top, blank)
	}
}

// Feature: 參數範本
//
//	Scenario: 其他語法不求值，不是佔位符的 {{ }} 照原樣（go-todo-sync: Connector and parameter parity）
//	  Given 含 {{ title }}、{{Param.x}}、{{a-b}}、未閉合的 {{title 的範本
//	  When 渲染
//	  Then 全部原樣保留
func Test_Render_LeavesOtherSyntaxAlone(t *testing.T) {
	rendered := render(t, `{"a": "{{ title }}", "b": "{{Param.x}}", "c": "{{a-b}}", "d": "{{title"}`, fields("T", "open"), todosync.Create)

	want := map[string]any{"a": "{{ title }}", "b": "{{Param.x}}", "c": "{{a-b}}", "d": "{{title"}
	if !reflect.DeepEqual(rendered, want) {
		t.Fatalf("rendered = %v", rendered)
	}
}

// Feature: 參數範本驗證
//
//	Scenario: 未知佔位符、create 用 external_id、未定義的 param、非物件範本都被拒絕並點名（go-todo-sync: Connector and parameter parity）
//	  Given 各種壞範本
//	  When 驗證
//	  Then 錯誤訊息點名佔位符或說明必須是物件；定義過的 param 與 update 的 external_id 通過
func Test_ValidateTemplate_Table(t *testing.T) {
	tests := []struct {
		name     string
		template string
		kind     todosync.Kind
		defined  []string
		wantErr  string
	}{
		{name: "unknown", template: `{"name": "{{titel}}"}`, kind: todosync.Create, wantErr: "未知的佔位符 titel"},
		{name: "external id in create", template: `{"task_id": "{{external_id}}"}`, kind: todosync.Create, wantErr: "external_id"},
		{name: "external id in update", template: `{"task_id": "{{external_id}}"}`, kind: todosync.Update},
		{name: "undefined param", template: `{"owner": "{{param.owner}}"}`, kind: todosync.Create, wantErr: "param.owner"},
		{name: "defined param", template: `{"owner": "{{param.owner}}"}`, kind: todosync.Create, defined: []string{"owner"}},
		{name: "nested unknown", template: `{"a": [{"b": "x {{nope}}"}]}`, kind: todosync.Update, wantErr: "nope"},
		{name: "not an object", template: `["{{title}}"]`, kind: todosync.Create, wantErr: "參數範本必須是 JSON 物件"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			err := todosync.ValidateTemplate(decode(t, testCase.template), testCase.kind, testCase.defined)

			if testCase.wantErr == "" && err != nil {
				t.Fatalf("err = %v", err)
			}
			if testCase.wantErr != "" && (err == nil || !strings.Contains(err.Error(), testCase.wantErr)) {
				t.Fatalf("err = %v, want %q", err, testCase.wantErr)
			}
		})
	}
}

// Feature: 狀態對應
//
//	Scenario: 必須剛好四個狀態、值是字串或 null（go-todo-sync: Connector and parameter parity）
//	  Given 缺 doing、多一個鍵、值是數字、不是物件，以及合法的對應
//	  When 解析
//	  Then 壞的回錯誤；合法的得到對應，null 的狀態不同步
func Test_ParseStatusMap_Table(t *testing.T) {
	tests := []struct {
		name    string
		value   string
		wantErr string
	}{
		{name: "valid", value: `{"open":"a","doing":"b","done":"c","cancelled":null}`},
		{name: "missing", value: `{"open":"a","done":"c","cancelled":null}`, wantErr: "缺少 doing"},
		{name: "extra", value: `{"open":"a","doing":"b","done":"c","cancelled":null,"x":"y"}`, wantErr: "只能包含"},
		{name: "number", value: `{"open":1,"doing":"b","done":"c","cancelled":null}`, wantErr: "字串或 null"},
		{name: "not an object", value: `[]`, wantErr: "JSON 物件"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			parsed, err := todosync.ParseStatusMap(decode(t, testCase.value))

			if testCase.wantErr == "" && (err != nil || !parsed.Unsynced("cancelled") || parsed.Unsynced("open") || parsed.Unsynced("weird")) {
				t.Fatalf("parsed %+v, err %v", parsed, err)
			}
			if testCase.wantErr != "" && (err == nil || !strings.Contains(err.Error(), testCase.wantErr)) {
				t.Fatalf("err = %v, want %q", err, testCase.wantErr)
			}
		})
	}
}

// Feature: 外部編號擷取
//
//	Scenario: 路徑讀物件鍵與陣列索引，結構化內容優先，文字要是 JSON，讀不到時帶出截斷的原文（go-todo-sync: Sync engine parity）
//	  Given 結構化內容、JSON 文字、非 JSON 文字與很長的文字
//	  When 依 id、data.id、results.0.id 擷取
//	  Then 字串與數字都轉成文字；非 JSON 與路徑不存在得到「無法讀取外部編號」與原文（最多 500 字）
func Test_ExtractExternalID(t *testing.T) {
	structured := map[string]any{"data": map[string]any{"id": float64(15)}, "results": []any{map[string]any{"id": "abc"}}}

	number, numberErr := todosync.ExtractExternalID(structured, "", "data.id")
	indexed, indexedErr := todosync.ExtractExternalID(structured, "", "results.0.id")
	parsed, parsedErr := todosync.ExtractExternalID(nil, `{"id": "EXT-9"}`, "id")
	bigNumber, bigErr := todosync.ExtractExternalID(nil, `{"id": 12345678901234567890}`, "id")
	_, notJSON := todosync.ExtractExternalID(nil, "已建立任務", "id")
	_, missing := todosync.ExtractExternalID(structured, "", "nope.id")
	_, emptyID := todosync.ExtractExternalID(nil, `{"id": ""}`, "id")
	_, long := todosync.ExtractExternalID(nil, strings.Repeat("字", 600), "id")

	if numberErr != nil || number != "15" || indexedErr != nil || indexed != "abc" || parsedErr != nil || parsed != "EXT-9" || bigErr != nil || bigNumber != "12345678901234567890" {
		t.Fatalf("number %q (%v), indexed %q (%v), parsed %q (%v), big %q (%v)", number, numberErr, indexed, indexedErr, parsed, parsedErr, bigNumber, bigErr)
	}
	var extractErr *todosync.ExtractError
	if !asExtract(notJSON, &extractErr) || extractErr.Message != "無法讀取外部編號" || extractErr.Raw != "已建立任務" {
		t.Fatalf("not json = %v", notJSON)
	}
	if missing == nil || emptyID == nil || !asExtract(long, &extractErr) || len([]rune(extractErr.Raw)) != 500 {
		t.Fatalf("missing %v, empty id %v, long %v", missing, emptyID, long)
	}
}

func asExtract(err error, target **todosync.ExtractError) bool {
	extractErr, isExtract := err.(*todosync.ExtractError)
	if isExtract {
		*target = extractErr
	}
	return isExtract
}

// Feature: 參數值
//
//	Scenario: 待辦的非空白值優先，其次連接器預設，都沒有則空白（go-todo-sync: Connector and parameter parity）
//	  Given 待辦值 TOP、空字串、空白與連接器預設 MIR 的各種組合
//	  When 解析
//	  Then TOP／MIR／MIR／空白；兩邊都會去掉前後空白
func Test_ResolveParam(t *testing.T) {
	if todosync.ResolveParam(text("TOP"), text("MIR")) != "TOP" || todosync.ResolveParam(nil, text("MIR")) != "MIR" ||
		todosync.ResolveParam(text("  "), text(" MIR ")) != "MIR" || todosync.ResolveParam(nil, nil) != "" {
		t.Fatal("parameter values were not resolved")
	}
}

// Feature: 同步輔助
//
//	Scenario: 日期時間拆分、token 提示與遮蔽、網址檢查、雜湊穩定（go-todo-sync: Sync engine parity）
//	  Given 各種輸入
//	  When 呼叫輔助函式
//	  Then 結果符合 Rust 版；雜湊與鍵順序無關且對相同參數固定
func Test_Helpers(t *testing.T) {
	date, clock := todosync.SplitWhen("2026-12-01 09:30")
	onlyDate, noClock := todosync.SplitWhen(" 2026-12-01 ")
	blankDate, blankClock := todosync.SplitWhen("  ")
	urls := map[string]bool{
		"https://a.example/mcp": true, "http://127.0.0.1:1/mcp": true, "ftp://a": false, "https://": false, "https:///x": false,
		"http://a b": false, "http://.x": false, "": false,
	}

	if date != "2026-12-01" || clock != "09:30" || onlyDate != "2026-12-01" || noClock != "" || blankDate != "" || blankClock != "" {
		t.Fatalf("split %q %q, %q %q, %q %q", date, clock, onlyDate, noClock, blankDate, blankClock)
	}
	for url, want := range urls {
		if todosync.ValidMCPURL(url) != want {
			t.Errorf("ValidMCPURL(%q) = %v", url, !want)
		}
	}
	if todosync.TokenHint("secret-abcd") != "abcd" || todosync.TokenHint("ab") != "ab" || todosync.TokenHint("") != "" ||
		todosync.ScrubSecret("bad secret-abcd here", "secret-abcd") != "bad •••• here" || todosync.ScrubSecret("x", "") != "x" {
		t.Fatal("token helpers")
	}
	first := todosync.ArgsHash(decode(t, `{"b": [1, "x"], "a": {"d": null, "c": true}}`))
	second := todosync.ArgsHash(decode(t, `{"a": {"c": true, "d": null}, "b": [1, "x"]}`))
	other := todosync.ArgsHash(decode(t, `{"a": 1}`))
	if first != second || first == other || len(first) != 16 {
		t.Fatalf("hashes %q %q %q", first, second, other)
	}
	pinned := todosync.ArgsHash(map[string]any{"a": 1})
	unicode := todosync.ArgsHash(map[string]any{"status": "未開始", "name": "報價單"})
	if pinned != "9c3e82dd6fcae8b1" || unicode != "442c25625db6ba8d" {
		t.Fatalf("hashes of known arguments: %q %q", pinned, unicode)
	}
}
