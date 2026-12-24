package views_test

import (
	"cmp"
	"io/fs"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"
	"testing"

	"golang.org/x/net/html"

	"telebrain/views"
)

// frontendDoc is the front-end design document, relative to this package.
const frontendDoc = "../docs/design/frontend.md"

// consoleScriptPrefix and miniSharedPrefix are the URL prefixes under which the two pages load views/js files.
const (
	consoleScriptPrefix = "/static/"
	miniSharedPrefix    = "/shared/"
	miniScriptPrefix    = "/mini/"
)

// topLevelDeclaration matches a function, class, const, let or var declared at the start of a line.
var topLevelDeclaration = regexp.MustCompile(`(?m)^(?:async\s+)?function\s*\*?\s*([A-Za-z_$][\w$]*)|^(?:const|let|var|class)\s+([A-Za-z_$][\w$]*)`)

// identifier matches a JavaScript identifier, with the character before it when there is one.
var identifier = regexp.MustCompile(`(^|[^\w$])([A-Za-z_$][\w$]*)`)

// pageScript is one <script> tag of a page.
type pageScript struct {
	src   string
	attrs map[string]string
}

// readFrontendDoc returns docs/design/frontend.md.
func readFrontendDoc(t *testing.T) string {
	t.Helper()
	content, err := os.ReadFile(frontendDoc)
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

// readView returns a file of the embedded front end.
func readView(t *testing.T, name string) string {
	t.Helper()
	content, err := fs.ReadFile(views.FS, name)
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

// parsePage parses an embedded HTML page.
func parsePage(t *testing.T, name string) *html.Node {
	t.Helper()
	root, err := html.Parse(strings.NewReader(readView(t, name)))
	if err != nil {
		t.Fatal(err)
	}
	return root
}

// walk calls visit for every element node under root, in document order, with its ancestors.
func walk(root *html.Node, visit func(node *html.Node, ancestors []*html.Node)) {
	var step func(node *html.Node, ancestors []*html.Node)
	step = func(node *html.Node, ancestors []*html.Node) {
		if node.Type == html.ElementNode {
			visit(node, ancestors)
			ancestors = append(ancestors, node)
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			step(child, ancestors)
		}
	}
	step(root, nil)
}

// attributes returns the attributes of an element node.
func attributes(node *html.Node) map[string]string {
	values := map[string]string{}
	for _, attribute := range node.Attr {
		values[attribute.Key] = attribute.Val
	}
	return values
}

// textOf returns the text under a node.
func textOf(node *html.Node) string {
	var parts []string
	var step func(node *html.Node)
	step = func(node *html.Node) {
		if node.Type == html.TextNode {
			parts = append(parts, node.Data)
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			step(child)
		}
	}
	step(node)
	return strings.TrimSpace(strings.Join(parts, ""))
}

// scriptsOf returns the <script> tags of an embedded page in document order.
func scriptsOf(t *testing.T, name string) []pageScript {
	t.Helper()
	var scripts []pageScript
	walk(parsePage(t, name), func(node *html.Node, _ []*html.Node) {
		if node.Data == "script" {
			attrs := attributes(node)
			scripts = append(scripts, pageScript{src: attrs["src"], attrs: attrs})
		}
	})
	if len(scripts) == 0 {
		t.Fatalf("%s has no script tags", name)
	}
	return scripts
}

// scriptFiles returns the embedded .js files under a folder, as paths relative to the views folder.
func scriptFiles(t *testing.T, root string) []string {
	t.Helper()
	var files []string
	err := fs.WalkDir(views.FS, root, func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !entry.IsDir() && strings.HasSuffix(name, ".js") {
			files = append(files, name)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// consoleFiles returns the views paths the console page loads, in order.
func consoleFiles(t *testing.T) []string {
	t.Helper()
	var files []string
	for _, script := range scriptsOf(t, "index.html") {
		name, ok := strings.CutPrefix(script.src, consoleScriptPrefix)
		if !ok {
			t.Errorf("index.html loads %q, which is not under %s", script.src, consoleScriptPrefix)
			continue
		}
		files = append(files, name)
	}
	return files
}

// miniFiles returns the views paths the Mini App page loads after the Telegram script, in order.
func miniFiles(t *testing.T) []string {
	t.Helper()
	scripts := scriptsOf(t, "mini/index.html")
	if !strings.HasPrefix(scripts[0].src, "https://telegram.org/") {
		t.Errorf("mini/index.html loads %q first; the Telegram script comes first", scripts[0].src)
	}
	var files []string
	for _, script := range scripts[1:] {
		if name, ok := strings.CutPrefix(script.src, miniSharedPrefix); ok {
			files = append(files, "js/shared/"+name)
		} else if name, ok := strings.CutPrefix(script.src, miniScriptPrefix); ok {
			files = append(files, "mini/"+name)
		} else {
			t.Errorf("mini/index.html loads %q, which is neither /shared/ nor /mini/", script.src)
		}
	}
	return files
}

// documentedChains returns the "a.js → b.js → …" load orders written in section 2 of frontend.md.
func documentedChains(t *testing.T) [][]string {
	t.Helper()
	doc := readFrontendDoc(t)
	start, end := strings.Index(doc, "## 2."), strings.Index(doc, "## 3.")
	if start < 0 || end < start {
		t.Fatal("frontend.md has no section 2 and 3")
	}
	var chains [][]string
	for _, chain := range regexp.MustCompile(`[\w-]+\.js(?:\s*→\s*[\w-]+\.js)+`).FindAllString(doc[start:end], -1) {
		var files []string
		for _, file := range strings.Split(chain, "→") {
			files = append(files, strings.TrimSpace(file))
		}
		chains = append(chains, files)
	}
	if len(chains) < 3 {
		t.Fatalf("found %d load orders in section 2 of frontend.md, want the shared, automation and inbox ones", len(chains))
	}
	return chains
}

// Feature: 控制台前端的載入順序
//
//	Scenario: 控制台照 frontend.md 的順序載入腳本
//	  Given views/index.html 的 script 標籤與 frontend.md 第 2 節
//	  When 列出載入的檔案
//	  Then 每個 views/js 的檔案都載入一次且都存在；沒有 async、defer、type=module；shared/ 最先、core/ 緊接、app.js 最後；第 2 節寫的每串「a.js → b.js」正好是某個資料夾的載入順序
func Test_ConsolePage_LoadsScriptsInTheDocumentedOrder(t *testing.T) {
	for _, script := range scriptsOf(t, "index.html") {
		for _, forbidden := range []string{"async", "defer"} {
			if _, ok := script.attrs[forbidden]; ok {
				t.Errorf("%s has %s", script.src, forbidden)
			}
		}
		if script.attrs["type"] == "module" {
			t.Errorf("%s is a module", script.src)
		}
	}
	loaded := consoleFiles(t)
	for _, file := range loaded {
		if _, err := fs.Stat(views.FS, file); err != nil {
			t.Errorf("index.html loads %s, which is not embedded", file)
		}
	}
	for _, file := range scriptFiles(t, "js") {
		if count := countOf(loaded, file); count != 1 {
			t.Errorf("index.html loads %s %d times, want once", file, count)
		}
	}

	folderOf := func(file string) string { return path.Dir(file) }
	afterShared, afterCore := "", ""
	for _, file := range loaded {
		switch folder := folderOf(file); {
		case folder == "js/shared" && afterShared != "":
			t.Errorf("%s loads after %s; js/shared/ loads first", file, afterShared)
		case folder == "js/core" && afterCore != "":
			t.Errorf("%s loads after %s; js/core/ loads right after js/shared/", file, afterCore)
		case folder == "js/core":
			afterShared = cmp.Or(afterShared, file)
		case folder != "js/shared":
			afterShared, afterCore = cmp.Or(afterShared, file), cmp.Or(afterCore, file)
		}
	}
	if last := loaded[len(loaded)-1]; last != "js/app.js" {
		t.Errorf("index.html loads %s last, want js/app.js", last)
	}

	byFolder := map[string][]string{}
	for _, file := range loaded {
		byFolder[folderOf(file)] = append(byFolder[folderOf(file)], path.Base(file))
	}
	for _, chain := range documentedChains(t) {
		found := false
		for _, files := range byFolder {
			found = found || slices.Equal(files, chain)
		}
		if !found {
			t.Errorf("frontend.md says %s load in this order, but no folder in index.html loads exactly these files in it", strings.Join(chain, " → "))
		}
	}
}

// Feature: 控制台前端的載入順序
//
//	Scenario: 手機 Mini App 先載入共用檔，順序與控制台相同
//	  Given views/mini/index.html 的 script 標籤
//	  When 列出載入的檔案
//	  Then Telegram 腳本最先，接著 /shared/ 再接 /mini/，app.js 最後；/shared/ 的順序與控制台相同；每個 views/mini 的腳本都載入一次
func Test_MiniAppPage_LoadsSharedScriptsFirstInTheConsoleOrder(t *testing.T) {
	loaded := miniFiles(t)
	var consoleShared []string
	for _, file := range consoleFiles(t) {
		if strings.HasPrefix(file, "js/shared/") {
			consoleShared = append(consoleShared, file)
		}
	}
	next := 0
	seenMini := false
	for _, file := range loaded {
		if !strings.HasPrefix(file, "js/shared/") {
			seenMini = true
			continue
		}
		if seenMini {
			t.Errorf("mini/index.html loads %s after a /mini/ script; /shared/ loads first", file)
		}
		position := slices.Index(consoleShared, file)
		if position < next {
			t.Errorf("mini/index.html loads %s out of the console's shared order %v", file, consoleShared)
		}
		next = max(next, position+1)
	}
	if last := loaded[len(loaded)-1]; last != "mini/app.js" {
		t.Errorf("mini/index.html loads %s last, want mini/app.js", last)
	}
	for _, file := range scriptFiles(t, "mini") {
		if count := countOf(loaded, file); count != 1 {
			t.Errorf("mini/index.html loads %s %d times, want once", file, count)
		}
	}
}

// countOf returns how many times value is in values.
func countOf(values []string, value string) int {
	count := 0
	for _, each := range values {
		if each == value {
			count++
		}
	}
	return count
}

// topLevelNames returns the names a script declares at the start of a line.
func topLevelNames(source string) []string {
	var names []string
	for _, match := range topLevelDeclaration.FindAllStringSubmatch(source, -1) {
		names = append(names, match[1]+match[2])
	}
	return names
}

// withoutComments blanks comments that take whole lines and block comments.
func withoutComments(source string) string {
	source = regexp.MustCompile(`(?s)/\*.*?\*/`).ReplaceAllString(source, "")
	return regexp.MustCompile(`(?m)^\s*//.*$`).ReplaceAllString(source, "")
}

// identifiersUsed returns the identifiers a script uses that are not a property after a dot.
func identifiersUsed(source string) map[string]bool {
	used := map[string]bool{}
	for _, match := range identifier.FindAllStringSubmatch(withoutComments(source), -1) {
		if match[1] != "." {
			used[match[2]] = true
		}
	}
	return used
}

// localNames returns the names a script binds inside functions: const/let/var, parameters and catch bindings.
func localNames(source string) map[string]bool {
	names := map[string]bool{}
	for _, pattern := range []string{
		`(?:const|let|var)\s+([A-Za-z_$][\w$]*)`,
		`(?:const|let|var)\s*[\[{]([^\]}]*)[\]}]`,
		`function\s*[\w$]*\s*\(([^)]*)\)`,
		`\(([^()]*)\)\s*=>`,
		`([A-Za-z_$][\w$]*)\s*=>`,
		`catch\s*\(([^)]*)\)`,
	} {
		for _, match := range regexp.MustCompile(pattern).FindAllStringSubmatch(source, -1) {
			for _, name := range regexp.MustCompile(`[A-Za-z_$][\w$]*`).FindAllString(match[1], -1) {
				names[name] = true
			}
		}
	}
	return names
}

// declarations returns, for every embedded script under views/js and views/mini, the names it declares at top level.
func declarations(t *testing.T) map[string][]string {
	t.Helper()
	declared := map[string][]string{}
	for _, file := range append(scriptFiles(t, "js"), scriptFiles(t, "mini")...) {
		declared[file] = topLevelNames(readView(t, file))
	}
	return declared
}

// Feature: 共用元件只依賴共用元件
//
//	Scenario: shared/ 的檔案不用 shared/ 以外宣告的名稱，也不呼叫 API
//	  Given views/js/shared 的每個檔案與其他前端腳本的頂層宣告
//	  When 找出 shared 檔案用到的識別字（扣掉自己綁定的區域名稱）
//	  Then 沒有一個是 core/、各工具或 mini/ 宣告的頂層名稱；沒有 fetch、XMLHttpRequest、EventSource
func Test_SharedScripts_UseOnlySharedNames(t *testing.T) {
	declared := declarations(t)
	owner := map[string]string{}
	for file, names := range declared {
		if strings.HasPrefix(file, "js/shared/") {
			continue
		}
		for _, name := range names {
			owner[name] = file
		}
	}
	for file := range declared {
		if !strings.HasPrefix(file, "js/shared/") {
			continue
		}
		source := readView(t, file)
		local := localNames(source)
		for name := range identifiersUsed(source) {
			if from, ok := owner[name]; ok && !local[name] {
				t.Errorf("%s uses %s, declared in %s; shared files depend only on js/shared/", file, name, from)
			}
		}
		for _, call := range []string{"fetch(", "XMLHttpRequest", "EventSource"} {
			if strings.Contains(withoutComments(source), call) {
				t.Errorf("%s uses %s; shared files call no API", file, call)
			}
		}
	}
}

// tableRow is one row of the shared component table at the top of frontend.md.
type tableRow struct {
	names []string
	file  string
	usage string
	line  string
}

// sharedTable reads the shared component table: the rows before section 1 whose third cell names a .js file.
func sharedTable(t *testing.T) []tableRow {
	t.Helper()
	doc := readFrontendDoc(t)
	head, _, found := strings.Cut(doc, "## 1.")
	if !found {
		t.Fatal("frontend.md has no section 1")
	}
	notes := regexp.MustCompile(`（[^）]*）`)
	var rows []tableRow
	for _, line := range strings.Split(head, "\n") {
		if !strings.HasPrefix(line, "|") {
			continue
		}
		cells := strings.Split(strings.Trim(line, "| "), "|")
		if len(cells) != 4 {
			continue
		}
		file := regexp.MustCompile("`([\\w/.-]+\\.js)`").FindStringSubmatch(cells[2])
		if file == nil {
			continue
		}
		row := tableRow{file: file[1], usage: strings.TrimSpace(cells[3]), line: line}
		for _, code := range regexp.MustCompile("`([^`]+)`").FindAllStringSubmatch(notes.ReplaceAllString(cells[0], ""), -1) {
			if name := regexp.MustCompile(`^[A-Za-z_$][\w$]*`).FindString(code[1]); name != "" {
				row.names = append(row.names, name)
			}
		}
		rows = append(rows, row)
	}
	if len(rows) < 30 {
		t.Fatalf("read %d rows of the shared component table in frontend.md", len(rows))
	}
	return rows
}

// viewsPath maps a file as the table names it (shared/x.js, mini/x.js, core/x.js) to its path under views.
func viewsPath(file string) string {
	if strings.HasPrefix(file, "mini/") {
		return file
	}
	return "js/" + file
}

// Feature: 共用元件表與原始碼一致
//
//	Scenario: frontend.md 開頭的共用元件表寫的名稱、檔案與「用在」都對得上原始碼
//	  Given frontend.md 開頭的表與前端腳本
//	  When 逐列比對
//	  Then 每個名稱都在該列的檔案頂層宣告；「兩邊」的檔案兩個頁面都載入，「控制台」的只有控制台載入，「Mini」的手機版載入；每個 shared/ 檔案都有一列；控制台或手機版用到的 shared/ 名稱都寫在 frontend.md 裡
func Test_FrontendDoc_SharedTableMatchesTheCode(t *testing.T) {
	declared := declarations(t)
	console, mini := consoleFiles(t), miniFiles(t)
	listed := map[string]bool{}
	for _, row := range sharedTable(t) {
		file := viewsPath(row.file)
		names, ok := declared[file]
		if !ok {
			t.Errorf("the table names %s, which does not exist: %s", row.file, row.line)
			continue
		}
		listed[file] = true
		for _, name := range row.names {
			if !slices.Contains(names, name) {
				t.Errorf("the table lists %s in %s, which does not declare it", name, row.file)
			}
		}
		inConsole, inMini := slices.Contains(console, file), slices.Contains(mini, file)
		switch {
		case strings.HasPrefix(row.usage, "兩邊") && (!inConsole || !inMini):
			t.Errorf("the table says both pages use %s, but console=%v mini=%v", row.file, inConsole, inMini)
		case strings.HasPrefix(row.usage, "控制台") && (!inConsole || inMini):
			t.Errorf("the table says only the console uses %s, but console=%v mini=%v", row.file, inConsole, inMini)
		case strings.HasPrefix(row.usage, "Mini") && !inMini:
			t.Errorf("the table says the Mini App uses %s, but it does not load it", row.file)
		}
	}

	doc := readFrontendDoc(t)
	usedOutside := map[string]bool{}
	for file := range declared {
		if !strings.HasPrefix(file, "js/shared/") {
			for name := range identifiersUsed(readView(t, file)) {
				usedOutside[name] = true
			}
		}
	}
	for file, names := range declared {
		if !strings.HasPrefix(file, "js/shared/") {
			continue
		}
		if !listed[file] {
			t.Errorf("%s has no row in the shared component table of frontend.md", file)
		}
		for _, name := range names {
			if usedOutside[name] && !regexp.MustCompile(`(^|[^\w$])`+regexp.QuoteMeta(name)+`($|[^\w$])`).MatchString(doc) {
				t.Errorf("%s declares %s, which the console or Mini App uses; name it in frontend.md (the table or section 1)", file, name)
			}
		}
	}
}

// destructiveName matches a button name that starts with a destructive verb.
var destructiveName = regexp.MustCompile(`^(刪除|移除|取消|放棄|停用)`)

// dangerByScript matches a script giving the button with an id the danger tone.
var dangerByScript = regexp.MustCompile(`(?:setButtonTone|decorateButton)\(el\('([\w-]+)'\),\s*(?:'danger'|\{[^}]*tone:\s*'danger')`)

// buttonCall matches iconButton({…}) and decorateButton(target, {…}) with a one-level object literal.
var buttonCall = regexp.MustCompile(`(?:iconButton\(|decorateButton\([^{;]*?,\s*)(\{[^{}]*\})`)

// miniButtonCall matches miniButton('text', 'classes' with literal text and classes.
var miniButtonCall = regexp.MustCompile(`miniButton\('([^']*)',\s*'([^']*)'`)

// toneSetLater lists script buttons whose literal label is destructive but whose tone a later setButtonTone sets
// together with the label: file and label.
var toneSetLater = map[string]string{"js/settings/agents.js": "停用"}

// Feature: 破壞性的動作鈕是紅色
//
//	Scenario: 名稱以刪除、移除、取消、放棄、停用開頭的按鈕帶 danger 色調
//	  Given 兩個頁面的靜態按鈕與腳本裡用 iconButton、decorateButton、miniButton 以字面文字建的按鈕
//	  When 找出名稱（aria-label 或文字）以這些字開頭的按鈕
//	  Then 控制台的帶 tone-danger（或腳本以 setButtonTone／decorateButton 給它 danger），Mini App 的帶 danger；狀態選項、選單項目、停用中的按鈕與確認框的確認鈕除外
func Test_Pages_DestructiveButtonsAreRed(t *testing.T) {
	scripts := append(scriptFiles(t, "js"), scriptFiles(t, "mini")...)
	dangerIDs := map[string]bool{}
	for _, file := range scripts {
		for _, match := range dangerByScript.FindAllStringSubmatch(readView(t, file), -1) {
			dangerIDs[match[1]] = true
		}
	}
	checked := 0
	for page, toneClass := range map[string]string{"index.html": "tone-danger", "mini/index.html": "danger"} {
		walk(parsePage(t, page), func(node *html.Node, ancestors []*html.Node) {
			if node.Data != "button" {
				return
			}
			attrs := attributes(node)
			name := strings.TrimSpace(attrs["aria-label"])
			if name == "" {
				name = textOf(node)
			}
			if !destructiveName.MatchString(name) {
				return
			}
			_, hasStatus := attrs["data-status"]
			_, disabled := attrs["disabled"]
			inMenu := slices.ContainsFunc(ancestors, func(ancestor *html.Node) bool { return attributes(ancestor)["role"] == "menu" })
			if hasStatus || disabled || inMenu || attrs["id"] == "confirm-settings-apply" {
				return
			}
			checked++
			if !slices.Contains(strings.Fields(attrs["class"]), toneClass) && !dangerIDs[attrs["id"]] {
				t.Errorf("%s: button %q (id %q, class %q) has no %s", page, name, attrs["id"], attrs["class"], toneClass)
			}
		})
	}
	label := regexp.MustCompile(`label:\s*'([^']*)'`)
	tone := regexp.MustCompile(`tone:\s*'danger'`)
	for _, file := range scripts {
		source := readView(t, file)
		for _, match := range buttonCall.FindAllStringSubmatch(source, -1) {
			text := label.FindStringSubmatch(match[1])
			if text == nil || !destructiveName.MatchString(text[1]) || toneSetLater[file] == text[1] {
				continue
			}
			checked++
			if !tone.MatchString(match[1]) {
				t.Errorf("%s: button %q has no tone: 'danger' in %s", file, text[1], match[1])
			}
		}
		for _, match := range miniButtonCall.FindAllStringSubmatch(source, -1) {
			if !destructiveName.MatchString(match[1]) {
				continue
			}
			checked++
			if !slices.Contains(strings.Fields(match[2]), "danger") {
				t.Errorf("%s: miniButton %q has class %q without danger", file, match[1], match[2])
			}
		}
	}
	if checked < 20 {
		t.Fatalf("checked %d destructive buttons; the scan found too few", checked)
	}
}
