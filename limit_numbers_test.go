package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// limitAfter matches a number followed by a unit of length or count, unless a digit, dot, slash, colon, percent sign
// or hyphen comes right before it.
var limitAfter = regexp.MustCompile(`(?i)(?:^|[^\d./:%-])(\d+)\s*(?:個)?(?:字元|字|characters?|chars|items?|項|行|lines?|筆|則|步|個)`)

// limitBefore matches a number that follows words of an upper bound.
var limitBefore = regexp.MustCompile(`(?i)(?:at most|under|up to|最多|至多|不超過|不得超過|不可超過|上限)\s*(\d+)`)

// limitSkipped are the folders whose string literals are not read: other modules, migrations that must keep the text
// they shipped with, and front-end files.
var limitSkipped = []string{".git", "contract-tests", filepath.Join("cmd", "rdbms", "migrate"), "views"}

// limitNumbers are the numbers in text that read as a length or count limit; 0, 1 and ordinals (第 N) are left out.
func limitNumbers(text string) []string {
	var numbers []string
	var seen []int
	for _, pattern := range []*regexp.Regexp{limitAfter, limitBefore} {
		for _, match := range pattern.FindAllStringSubmatchIndex(text, -1) {
			number := text[match[2]:match[3]]
			if number == "0" || number == "1" || slices.Contains(seen, match[2]) || strings.HasSuffix(strings.TrimSpace(text[:match[2]]), "第") {
				continue
			}
			seen = append(seen, match[2])
			numbers = append(numbers, number)
		}
	}
	return numbers
}

// Feature: A limit is written once
//
//	Scenario: 字串常值不寫死字數或筆數上限
//	  Given 根模組與 pkg 模組裡不是測試的 Go 檔
//	  When 讀出每個字串常值
//	  Then 沒有一個寫死大於 1 的字數、筆數、行數或項數上限；上限要用檢查端的同一個常數帶入
func Test_Repository_LimitsInTextComeFromConstants(t *testing.T) {
	fileSet := token.NewFileSet()
	var found []string
	err := filepath.WalkDir(".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if slices.Contains(limitSkipped, path) || entry.Name() == "testdata" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(fileSet, path, nil, 0)
		if err != nil {
			return err
		}
		ast.Inspect(file, func(node ast.Node) bool {
			literal, ok := node.(*ast.BasicLit)
			if !ok || literal.Kind != token.STRING {
				return true
			}
			text, err := strconv.Unquote(literal.Value)
			if err != nil {
				return true
			}
			for _, number := range limitNumbers(text) {
				found = append(found, fileSet.Position(literal.Pos()).String()+": "+number)
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(found) > 0 {
		t.Fatalf("字串裡寫死了上限數字；改用檢查端的常數帶入（strconv.Itoa 或 fmt.Sprintf 的 %%d），只給模型看的格式指引也先定成常數：\n%s", strings.Join(found, "\n"))
	}
}

// Feature: A limit is written once
//
//	Scenario: 判斷哪些數字算上限
//	  Given 幾段字串
//	  When 找出算上限的數字
//	  Then 字數、筆數、行數、項數與「最多」「at most」後的數字算；第 N 行、日期、時間、0 與 1 不算
func Test_Repository_LimitNumbers(t *testing.T) {
	for text, want := range map[string][]string{
		"標題最多 60 字":                       {"60"},
		"summary at most 150 characters":  {"150"},
		"facts must have at most 5 items": {"5"},
		"整則 10 行內":                        {"10"},
		"一次最多 10 筆":                       {"10"},
		"選項 2 到 4 個":                      {"4"},
		"第 3 行寫排程":                        nil,
		"1 到 %d 字":                        nil,
		"一行 1 到 60 字":                     {"60"},
		"2026-12-23 15:04":                nil,
		"5 分鐘後":                           nil,
		"conclusion 1 行":                  nil,
	} {
		if got := limitNumbers(text); !slices.Equal(got, want) {
			t.Errorf("limitNumbers(%q) = %v, want %v", text, got, want)
		}
	}
}
