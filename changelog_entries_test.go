package main

import (
	"fmt"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// changelogCheckedAfter is the newest release whose entries are left as written; entries under [Unreleased] and under
// any newer release are checked.
const changelogCheckedAfter = "0.42.0"

// changelogRelease matches a release heading such as "## [0.42.0] - 2026-12-23" or "## [Unreleased]".
var changelogRelease = regexp.MustCompile(`^## \[([^\]]+)\]`)

// changelogProductNames are product names written in CamelCase that an entry may use.
var changelogProductNames = []string{"GitHub", "GitLab", "PowerShell", "OpenAI", "ChatGPT", "JavaScript", "TypeScript", "WebView2", "YouTube", "iPhone", "iPad", "macOS", "MarkdownV2"}

// changelogEnvironmentVariable matches an all-caps environment variable name with an underscore, such as CODEX_HOME, that
// an entry may use; a single all-caps word such as TZ is not flagged by any check.
var changelogEnvironmentVariable = regexp.MustCompile(`\b[A-Z][A-Z0-9]*(?:_[A-Z0-9]+)+\b`)

// changelogImplementationText lists what an entry for the owner does not carry, with what it is called.
var changelogImplementationText = []struct {
	name    string
	pattern *regexp.Regexp
}{
	{"反引號", regexp.MustCompile("`")},
	{"API 路徑", regexp.MustCompile(`(?:^|[^\w])/?api/`)},
	{"程式路徑", regexp.MustCompile(`[\w.{}-]*/[\w.{}-]+/[\w.{}-]`)},
	{"底線名稱", regexp.MustCompile(`\b[A-Za-z][A-Za-z0-9]*_[A-Za-z0-9_]*[A-Za-z0-9]\b`)},
	{"駝峰名稱", regexp.MustCompile(`\b(?:[a-z]+[A-Z]|[A-Z][a-z0-9]+[A-Z])[A-Za-z0-9]*\b`)},
	{"函式呼叫", regexp.MustCompile(`\b[A-Za-z_]\w*\(\)`)},
	{"函式宣告", regexp.MustCompile(`\bfunc `)},
	{"測試名稱", regexp.MustCompile(`_test\b|\bTest[A-Z_]`)},
}

// changelogVersion parses "x.y.z" into numbers; ok is false for anything else.
func changelogVersion(text string) (version [3]int, ok bool) {
	parts := strings.Split(text, ".")
	if len(parts) != 3 {
		return version, false
	}
	for index, part := range parts {
		number, err := strconv.Atoi(part)
		if err != nil {
			return version, false
		}
		version[index] = number
	}
	return version, true
}

// newChangelogEntries returns the entries under [Unreleased] and under releases newer than changelogCheckedAfter,
// each with its continuation lines joined; found is false when the file has no changelogCheckedAfter release.
func newChangelogEntries(markdown string) (entries []string, found bool) {
	after, _ := changelogVersion(changelogCheckedAfter)
	checked := false
	for _, raw := range strings.Split(markdown, "\n") {
		line := strings.TrimRight(raw, " \t\r")
		if match := changelogRelease.FindStringSubmatch(line); match != nil {
			version, isVersion := changelogVersion(match[1])
			found = found || match[1] == changelogCheckedAfter
			checked = match[1] == "Unreleased" || isVersion && slices.Compare(version[:], after[:]) > 0
			continue
		}
		if !checked {
			continue
		}
		if entry, isEntry := strings.CutPrefix(line, "- "); isEntry {
			entries = append(entries, strings.TrimSpace(entry))
		} else if strings.HasPrefix(line, "  ") && len(entries) > 0 && strings.TrimSpace(line) != "" {
			entries[len(entries)-1] += " " + strings.TrimSpace(line)
		}
	}
	return entries, found
}

// changelogProblems returns what an entry carries that belongs in a commit message rather than the changelog.
func changelogProblems(entry string) []string {
	text := entry
	for _, name := range changelogProductNames {
		text = strings.ReplaceAll(text, name, "")
	}
	text = changelogEnvironmentVariable.ReplaceAllString(text, "")
	var problems []string
	for _, check := range changelogImplementationText {
		if found := check.pattern.FindString(text); found != "" {
			problems = append(problems, check.name+"「"+strings.TrimSpace(found)+"」")
		}
	}
	return problems
}

// Feature: 更新紀錄寫給擁有者看
//
//	Scenario: 新的更新紀錄不寫程式細節
//	  Given CHANGELOG.md 的 [Unreleased] 與比 changelogCheckedAfter 新的版本
//	  When 逐條讀出
//	  Then 沒有反引號、API 或程式路徑、底線或駝峰名稱（全大寫的環境變數名稱除外）、函式與測試名稱；這些寫在 commit 訊息
func Test_Changelog_NewEntriesCarryNoImplementationDetails(t *testing.T) {
	content, err := os.ReadFile("CHANGELOG.md")
	if err != nil {
		t.Fatal(err)
	}
	entries, found := newChangelogEntries(string(content))
	if !found {
		t.Fatalf("CHANGELOG.md has no [%s] release; changelogCheckedAfter must name one", changelogCheckedAfter)
	}
	for _, entry := range entries {
		if problems := changelogProblems(entry); len(problems) > 0 {
			t.Errorf("更新紀錄是一句擁有者看得懂的白話，不寫%s：\n%s", strings.Join(problems, "、"), entry)
		}
	}
}

// Feature: 更新紀錄寫給擁有者看
//
//	Scenario: 判斷哪些寫法是程式細節
//	  Given 幾則更新紀錄與一段 CHANGELOG
//	  When 檢查與挑出要檢查的條目
//	  Then 反引號、API 路徑、底線與駝峰名稱、函式與測試名稱算；Telegram 指令、設定檔名、產品名稱、全大寫的環境變數名稱與一般的「A/B」不算；只挑 [Unreleased] 與較新版本的條目
func Test_Changelog_Problems(t *testing.T) {
	for entry, want := range map[string]int{
		"可在設定 → 實驗功能打開外部同步。":                        0,
		"在 Telegram 傳 /lockdown 會暫停外部 AI。":          0,
		"改 config.yaml 後重新啟動就會生效。":                  0,
		"GitHub 與 PowerShell 的說明更新，Ask/Plan 模式可切換。": 0,
		"`/api/todos` 多了欄位。":                        3,
		"GET /api/status 回傳 startup_complete。":      3,
		"settings/api/config 存檔。":                   2,
		"送出時帶 richMessage。":                         1,
		"新增 CompleteTask 方法。":                       1,
		"呼叫 refreshShell() 重畫。":                     2,
		"Test_Foo_Bar 改名。":                          2,
		"環境變數 CODEX_HOME 也讀得到。":                     0,
		"設好 TELEBRAIN_DATA_DIR2 或 TZ 後重新啟動。":        0,
		"環境變數 Codex_Home 也讀得到。":                     1,
		"環境變數 codex_home 也讀得到。":                     1,
		"讀 CODEX_HOME/sessions/x 的紀錄。":              1,
	} {
		if got := changelogProblems(entry); len(got) != want {
			t.Errorf("changelogProblems(%q) = %v, want %d problems", entry, got, want)
		}
	}

	after, _ := changelogVersion(changelogCheckedAfter)
	newer := fmt.Sprintf("%d.%d.0", after[0], after[1]+1)
	markdown := "# Changelog\n\n## [Unreleased]\n\n### Added\n\n- 新的一則\n  接著寫。\n\n## [" + newer + "] - 2026-12-24\n\n- 較新版本\n\n## [" + changelogCheckedAfter + "] - 2026-12-23\n\n- 舊的 `x`\n"
	entries, found := newChangelogEntries(markdown)
	if !found || !slices.Equal(entries, []string{"新的一則 接著寫。", "較新版本"}) {
		t.Fatalf("newChangelogEntries = %q, %v", entries, found)
	}
}
