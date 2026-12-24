package studio_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"telebrain/domain/studio"
)

// codeName is an identifier in the code column of a transition: Repository.<method>, or a function of this package.
var codeName = regexp.MustCompile(`(Repository\.)?([A-Za-z][A-Za-z0-9]+)`)

// Feature: 工作室任務狀態表對得上程式
//
//	Scenario: 狀態表每個轉換寫的程式位置都還在
//	  Given domain/studio 的 TaskTransitions 的 Code 欄
//	  When 讀出裡面的名字
//	  Then Repository.<方法> 是 studio.Repository 的方法，其他名字（Manager 與狀態字除外）是 services/studio 裡的函式或方法
func Test_TaskTransitions_CodeNamesExist(t *testing.T) {
	fileSet := token.NewFileSet()
	declared := map[string]bool{}
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fileSet, name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, declaration := range file.Decls {
			if function, ok := declaration.(*ast.FuncDecl); ok {
				declared[function.Name.Name] = true
			}
		}
	}
	repository := reflect.TypeFor[studio.Repository]()
	skipped := map[string]bool{"Manager": true, "done": true, "failed": true, "stopped": true}
	for _, transition := range studio.TaskTransitions {
		for _, match := range codeName.FindAllStringSubmatch(transition.Code, -1) {
			name := match[2]
			switch {
			case match[1] != "":
				if _, ok := repository.MethodByName(name); !ok {
					t.Errorf("%s × %s: studio.Repository has no method %s", transition.From, transition.Event, name)
				}
			case skipped[name]:
			case !declared[name]:
				t.Errorf("%s × %s: services/studio declares no %s", transition.From, transition.Event, name)
			}
		}
	}
}
