package entityref_test

import (
	"errors"
	"testing"

	"telebrain/domain/entityref"
)

// Feature: 實體編號前綴
//
//	Scenario: 每種類型以一個大寫字母、連字號與整數顯示（entity-id-prefix: Entity ids are shown with a one-letter prefix）
//	  Given 七種類型
//	  When 格式化編號 42
//	  Then 待辦 T-42、排程 S-42、建議 A-42、followup F-42、記憶 M-42、專案 P-42、工作室 W-42
//
// spectra-scenario: entity-id-prefix / Todo list line uses the prefix
func Test_Format_UsesTheLetterOfTheKind(t *testing.T) {
	for kind, want := range map[entityref.Kind]string{
		entityref.Todo: "T-42", entityref.Schedule: "S-42", entityref.Advice: "A-42",
		entityref.Followup: "F-42", entityref.Memory: "M-42", entityref.Project: "P-42", entityref.Studio: "W-42",
	} {
		if got := entityref.Format(kind, 42); got != want {
			t.Errorf("Format(%v, 42) = %q, want %q", kind, got, want)
		}
	}
}

// Feature: 實體編號前綴
//
//	Scenario: 前綴表是 Go 與 JS 共同的唯一來源，兩邊輸出同一個固定字串（entity-id-prefix: Entity ids are shown with a one-letter prefix）
//	  Given 前綴表
//	  When 輸出表的文字
//	  Then 與 views/js/shared/entity-ref.js 的 entityRefTableText 比對用的固定字串相同
func Test_Table_IsTheFixedTextTheScriptIsComparedWith(t *testing.T) {
	const want = "T:待辦;S:排程;A:建議;F:followup;M:記憶;P:專案;W:工作室;H:主場訊息"
	if got := entityref.Table(); got != want {
		t.Fatalf("Table() = %q, want %q", got, want)
	}
}

// Feature: 實體編號前綴
//
//	Scenario: 輸入接受前綴（大小寫皆可）、#N、數字字串，前後空白忽略（entity-id-prefix: Id inputs accept prefixed and bare forms）
//	  Given 待辦編號 42 的各種寫法
//	  When 以待辦類型解析
//	  Then 都得到 42
//
// spectra-scenario: entity-id-prefix / Prefixed todo id
// spectra-scenario: entity-id-prefix / Legacy forms still work
func Test_Parse_AcceptsPrefixedAndBareForms(t *testing.T) {
	for _, input := range []string{"T-42", "t-42", "#42", "42", "  T-42 ", "\t#42\n", "T-042"} {
		got, err := entityref.Parse(entityref.Todo, input)
		if err != nil || got != 42 {
			t.Errorf("Parse(Todo, %q) = %d, %v; want 42", input, got, err)
		}
	}
	if got, err := entityref.Parse(entityref.Memory, "m-9"); err != nil || got != 9 {
		t.Errorf("Parse(Memory, m-9) = %d, %v", got, err)
	}
}

// Feature: 實體編號前綴
//
//	Scenario: 其他類型的字母回不符錯誤，訊息說明給的是哪一種、要哪一種（entity-id-prefix: Id inputs accept prefixed and bare forms）
//	  Given 待辦編號的位置收到 S-3、s-3、A-7
//	  When 以待辦類型解析
//	  Then 回 *MismatchError，訊息為「S-3 是排程編號，這裡要待辦編號（T-…）」（建議為 A-7 是建議編號）
//
// spectra-scenario: entity-id-prefix / Wrong prefix is rejected
func Test_Parse_RejectsTheLetterOfAnotherKind(t *testing.T) {
	for input, want := range map[string]string{
		"S-3": "S-3 是排程編號，這裡要待辦編號（T-…）",
		"s-3": "S-3 是排程編號，這裡要待辦編號（T-…）",
		"A-7": "A-7 是建議編號，這裡要待辦編號（T-…）",
	} {
		_, err := entityref.Parse(entityref.Todo, input)
		var mismatch *entityref.MismatchError
		if !errors.As(err, &mismatch) || err.Error() != want || mismatch.Given != entityref.Schedule && mismatch.Given != entityref.Advice || mismatch.Want != entityref.Todo {
			t.Errorf("Parse(Todo, %q) error = %v (%T), want %q", input, err, err, want)
		}
	}
	if _, err := entityref.Parse(entityref.Schedule, "T-1"); err == nil || err.Error() != "T-1 是待辦編號，這裡要排程編號（S-…）" {
		t.Errorf("a todo id where a schedule id is expected: %v", err)
	}
}

// Feature: 實體編號前綴
//
//	Scenario: 不是正整數或格式不認得的輸入都被拒絕，訊息帶原始輸入（entity-id-prefix: Id inputs accept prefixed and bare forms）
//	  Given T-0、T-、abc、負數、小數、空字串、未知字母、重複的符號
//	  When 以待辦類型解析
//	  Then 都回「無法辨識的待辦編號：<輸入>」且不是 *MismatchError
func Test_Parse_RejectsWhatIsNotAPositiveInteger(t *testing.T) {
	for _, input := range []string{"T-0", "0", "T-", "T", "-", "abc", "-5", "T--5", "4.2", "", "   ", "X-3", "##3", "T-#3", "T-3x", "+3", "99999999999999999999"} {
		got, err := entityref.Parse(entityref.Todo, input)
		var mismatch *entityref.MismatchError
		want := "無法辨識的待辦編號：" + input
		if err == nil || errors.As(err, &mismatch) || err.Error() != want || got != 0 {
			t.Errorf("Parse(Todo, %q) = %d, %v; want error %q", input, got, err, want)
		}
	}
}

// Feature: 實體編號前綴
//
//	Scenario: 錯誤訊息的類型名稱隨預期類型改變（entity-id-prefix: Id inputs accept prefixed and bare forms）
//	  Given 各類型的預期位置收到 abc
//	  When 解析
//	  Then 訊息分別是無法辨識的待辦／排程／建議／followup／記憶／專案編號
func Test_Parse_NamesTheExpectedKindInTheError(t *testing.T) {
	for kind, want := range map[entityref.Kind]string{
		entityref.Todo: "無法辨識的待辦編號：abc", entityref.Schedule: "無法辨識的排程編號：abc", entityref.Advice: "無法辨識的建議編號：abc",
		entityref.Followup: "無法辨識的followup編號：abc", entityref.Memory: "無法辨識的記憶編號：abc", entityref.Project: "無法辨識的專案編號：abc", entityref.Studio: "無法辨識的工作室編號：abc",
	} {
		if _, err := entityref.Parse(kind, "abc"); err == nil || err.Error() != want {
			t.Errorf("Parse(%v, abc) error = %v, want %q", kind, err, want)
		}
	}
}

// Feature: 工作室編號
//
//	Scenario: 工作室編號以 W 顯示，W-1、w-1、#1、1 都讀成 1；別種類型的字母被拒並說明要工作室編號
//	  Given 工作室編號 1 的各種寫法與 S-1、T-1
//	  When 以工作室類型解析，並以排程、待辦類型解析 W-1
//	  Then 工作室寫法都得到 1；S-1 回「S-1 是排程編號，這裡要工作室編號（W-…）」；W-1 在排程位置回「W-1 是工作室編號，這裡要排程編號（S-…）」
//
// spectra-scenario: studios / Creating a studio makes its folder
func Test_Parse_ReadsStudioIds(t *testing.T) {
	for _, input := range []string{"W-1", "w-1", "#1", "1", " W-001 "} {
		if got, err := entityref.Parse(entityref.Studio, input); err != nil || got != 1 {
			t.Errorf("Parse(Studio, %q) = %d, %v; want 1", input, got, err)
		}
	}
	var mismatch *entityref.MismatchError
	if _, err := entityref.Parse(entityref.Studio, "S-1"); !errors.As(err, &mismatch) || err.Error() != "S-1 是排程編號，這裡要工作室編號（W-…）" {
		t.Errorf("a schedule id as a studio id: %v", err)
	}
	if _, err := entityref.Parse(entityref.Studio, "T-1"); !errors.As(err, &mismatch) || mismatch.Given != entityref.Todo {
		t.Errorf("a todo id as a studio id: %v", err)
	}
	if _, err := entityref.Parse(entityref.Schedule, "W-1"); err == nil || err.Error() != "W-1 是工作室編號，這裡要排程編號（S-…）" {
		t.Errorf("a studio id as a schedule id: %v", err)
	}
}
