package event

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// topicConstants returns the names of the Topic constants declared in the Go file at path.
func topicConstants(t *testing.T, path string) []string {
	t.Helper()
	parsed, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
	if err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	var names []string
	for _, declaration := range parsed.Decls {
		general, isGeneral := declaration.(*ast.GenDecl)
		if !isGeneral || general.Tok != token.CONST {
			continue
		}
		for _, spec := range general.Specs {
			value := spec.(*ast.ValueSpec)
			if kind, isIdent := value.Type.(*ast.Ident); isIdent && kind.Name == "Topic" {
				for _, name := range value.Names {
					names = append(names, name.Name)
				}
			}
		}
	}
	return names
}

// referencedTopics returns the topic constants that production code under root refers to as `package.Name`;
// the files of this package and every _test.go file do not count.
func referencedTopics(t *testing.T, root string, topics []string) map[string]bool {
	t.Helper()
	referenced := map[string]bool{}
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			if name := entry.Name(); name == ".git" || name == "node_modules" || name == "openspec" || filepath.Base(path) == "event" && filepath.Base(filepath.Dir(path)) == "domain" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			return nil // a file that does not parse is not a publisher
		}
		ast.Inspect(parsed, func(node ast.Node) bool {
			if selector, isSelector := node.(*ast.SelectorExpr); isSelector && slices.Contains(topics, selector.Sel.Name) {
				referenced[selector.Sel.Name] = true
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatalf("walk %s: %v", root, err)
	}
	return referenced
}

// unpublished returns the topics of the event.go at eventFile that no production code under root refers to.
func unpublished(t *testing.T, eventFile, root string) []string {
	t.Helper()
	topics := topicConstants(t, eventFile)
	referenced := referencedTopics(t, root, topics)
	var missing []string
	for _, topic := range topics {
		if !referenced[topic] {
			missing = append(missing, topic)
		}
	}
	return missing
}

// Feature: 控制台即時事件
//
//	Scenario: 每個主題在正式程式碼都有發布點（go-live-events-missing-topics: Every console topic has a publisher）
//	  Given domain/event/event.go 宣告的每個 Topic 常數
//	  When 掃描 repo 內非測試的 Go 程式碼對它們的引用
//	  Then 每個主題至少被 domain/event 以外的正式程式碼引用一次；新增主題沒有引用時此測試失敗
func Test_EveryTopic_HasAProductionReference(t *testing.T) {
	root := filepath.Join("..", "..")

	missing := unpublished(t, "event.go", root)

	if len(missing) != 0 {
		t.Fatalf("topics without a publish point in production code: %v", missing)
	}
}

// Feature: 控制台即時事件
//
//	Scenario: 守門測試認得沒有發布點的主題（go-live-events-missing-topics: Every console topic has a publisher）
//	  Given 宣告三個主題的 event.go，正式程式碼只引用其中兩個，第三個只出現在測試檔與同名字串裡
//	  When 掃描
//	  Then 只回報第三個主題
func Test_Unpublished_ReportsTopicWithoutProductionReference(t *testing.T) {
	root := t.TempDir()
	write := func(name, source string) {
		t.Helper()
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(source), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("domain/event/event.go", "package event\n\ntype Topic string\n\nconst (\n\tTopicA Topic = \"a\"\n\tTopicB Topic = \"b\"\n\tTopicC Topic = \"c\"\n)\n")
	write("application/a/publish.go", "package a\n\nimport \"x/domain/event\"\n\nfunc Run(p event.Publisher) { p.Publish(event.TopicA) }\n")
	write("services/b/tables.go", "package b\n\nimport \"x/domain/event\"\n\nvar topics = []event.Topic{event.TopicB}\n")
	write("services/c/publish_test.go", "package c\n\nimport \"x/domain/event\"\n\nvar _ = event.TopicC\n")
	write("services/c/text.go", "package c\n\nconst name = \"TopicC\"\n")

	missing := unpublished(t, filepath.Join(root, "domain", "event", "event.go"), root)

	if !slices.Equal(missing, []string{"TopicC"}) {
		t.Fatalf("unpublished = %v, want [TopicC]", missing)
	}
}
