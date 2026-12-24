package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"telebrain/domain/untrusted"
)

// markerSkipped are the folders whose Go files are not read: other modules, migrations, front-end files, and the
// untrusted package, whose Block takes its tag as a parameter and whose test helpers write forged tags.
var markerSkipped = []string{".git", "contract-tests", filepath.Join("cmd", "rdbms", "migrate"), "views", filepath.Join("domain", "untrusted")}

// closingTag matches a closing tag written in a string literal.
var closingTag = regexp.MustCompile(`</([A-Za-z][A-Za-z0-9_]*)>`)

// untrustedTagName matches a string literal that is only a tag name of an untrusted block.
var untrustedTagName = regexp.MustCompile(`^UNTRUSTED_[A-Z0-9_]+$`)

// markerUse is a tag a prompt writes as a block marker, with where it is written.
type markerUse struct{ tag, at string }

// markerUses are the block marker tags the non-test Go files of the folder dir write: the tag of every call to
// untrusted.Block or untrusted.LinesBlock and of every one-argument call to a method Block or LinesBlock (Text.Block,
// Text.LinesBlock), resolved from a string literal or a constant of the folder; every closing tag inside a string
// literal; every string literal that is only an UNTRUSTED_ tag name; and every constant concatenated right after a
// string ending in < or </. A tag argument that is neither a literal nor a constant of the folder is reported in
// unresolved.
func markerUses(t *testing.T, fileSet *token.FileSet, dir string, paths []string) (uses []markerUse, unresolved []string) {
	t.Helper()
	files := make([]*ast.File, 0, len(paths))
	constants := map[string]string{}
	for _, path := range paths {
		file, err := parser.ParseFile(fileSet, path, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, file)
		ast.Inspect(file, func(node ast.Node) bool {
			spec, ok := node.(*ast.ValueSpec)
			if !ok {
				return true
			}
			for index, name := range spec.Names {
				if index >= len(spec.Values) {
					break
				}
				if literal, isLiteral := spec.Values[index].(*ast.BasicLit); isLiteral && literal.Kind == token.STRING {
					if value, err := strconv.Unquote(literal.Value); err == nil {
						constants[name.Name] = value
					}
				}
			}
			return true
		})
	}
	resolve := func(expression ast.Expr) (string, bool) {
		switch value := expression.(type) {
		case *ast.BasicLit:
			text, err := strconv.Unquote(value.Value)
			return text, err == nil && value.Kind == token.STRING
		case *ast.Ident:
			text, found := constants[value.Name]
			return text, found
		}
		return "", false
	}
	for _, file := range files {
		ast.Inspect(file, func(node ast.Node) bool {
			if node == nil {
				return false
			}
			at := fileSet.Position(node.Pos()).String()
			switch current := node.(type) {
			case *ast.CallExpr:
				selector, ok := current.Fun.(*ast.SelectorExpr)
				if !ok || (selector.Sel.Name != "Block" && selector.Sel.Name != "LinesBlock") || len(current.Args) == 0 {
					return true
				}
				pkg, isPackage := selector.X.(*ast.Ident)
				packageCall := isPackage && pkg.Name == "untrusted" && len(current.Args) == 2
				if !packageCall && len(current.Args) != 1 {
					return true
				}
				if tag, found := resolve(current.Args[0]); found {
					uses = append(uses, markerUse{tag: tag, at: at})
				} else {
					unresolved = append(unresolved, at)
				}
			case *ast.BasicLit:
				text, err := strconv.Unquote(current.Value)
				if current.Kind != token.STRING || err != nil {
					return true
				}
				for _, match := range closingTag.FindAllStringSubmatch(text, -1) {
					uses = append(uses, markerUse{tag: match[1], at: at})
				}
				if untrustedTagName.MatchString(text) {
					uses = append(uses, markerUse{tag: text, at: at})
				}
			case *ast.BinaryExpr:
				if current.Op != token.ADD {
					return true
				}
				left, right := concatenated(current.X), concatenated(current.Y)
				before, isText := resolveLiteral(left[len(left)-1])
				name, isName := right[0].(*ast.Ident)
				if isText && isName && (strings.HasSuffix(before, "<") || strings.HasSuffix(before, "</")) {
					if tag, found := constants[name.Name]; found {
						uses = append(uses, markerUse{tag: tag, at: fileSet.Position(name.Pos()).String()})
					}
				}
			}
			return true
		})
	}
	return uses, unresolved
}

// concatenated are the operands of a chain of + in order; each pair of neighbours is checked once, at the + between them.
func concatenated(expression ast.Expr) []ast.Expr {
	if binary, ok := expression.(*ast.BinaryExpr); ok && binary.Op == token.ADD {
		return append(concatenated(binary.X), concatenated(binary.Y)...)
	}
	return []ast.Expr{expression}
}

// resolveLiteral is the text of a string literal.
func resolveLiteral(expression ast.Expr) (string, bool) {
	literal, ok := expression.(*ast.BasicLit)
	if !ok || literal.Kind != token.STRING {
		return "", false
	}
	text, err := strconv.Unquote(literal.Value)
	return text, err == nil
}

// Feature: 區塊標記標籤只列在一個地方
//
//	Scenario: prompt 拿來當區塊標記的每個標籤都在 untrusted.MarkerTags 裡，清單裡也沒有沒人用的標籤
//	  Given 根模組與 pkg 模組裡不是測試的 Go 檔（不含 domain/untrusted）
//	  When 找出 untrusted.Block、LinesBlock 與 Text 的 Block、LinesBlock 帶的標籤，字串常值裡的結束標籤、
//	       只有 UNTRUSTED_ 標籤名的字串常值、接在 < 或 </ 後面的常數
//	  Then 每個標籤都在 untrusted.MarkerTags 裡；標籤參數都是字串常值或同資料夾的常數；MarkerTags 的每個標籤都有人用
func Test_Repository_MarkerTagsAreListed(t *testing.T) {
	byDir := map[string][]string{}
	err := filepath.WalkDir(".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if slices.Contains(markerSkipped, path) || entry.Name() == "testdata" {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(path, ".go") && !strings.HasSuffix(path, "_test.go") {
			byDir[filepath.Dir(path)] = append(byDir[filepath.Dir(path)], path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	listed := untrusted.MarkerTags()
	used := map[string]bool{}
	fileSet := token.NewFileSet()
	for _, dir := range slices.Sorted(maps.Keys(byDir)) {
		uses, unresolved := markerUses(t, fileSet, dir, byDir[dir])
		for _, at := range unresolved {
			t.Errorf("%s: the tag of Block or LinesBlock must be a string literal or a constant of the folder", at)
		}
		for _, use := range uses {
			used[use.tag] = true
			if !slices.Contains(listed, use.tag) {
				t.Errorf("%s: block marker tag %q is not in untrusted.MarkerTags", use.at, use.tag)
			}
		}
	}
	for _, tag := range listed {
		if !used[tag] {
			t.Errorf("untrusted.MarkerTags lists %q, which no prompt writes", tag)
		}
	}
}
