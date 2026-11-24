package changelog_test

import (
	"reflect"
	"strings"
	"testing"

	"telebrain/domain/changelog"
)

func text(value string) *string { return &value }

// Feature: 主控台更新紀錄
//
//	Scenario: 依 Keep a Changelog 格式解析：略過首段說明與 Unreleased，版本由新到舊，分類名轉中文，日期可為空，未知分類保留原名，空分類保留（go-console-apis: Console API parity）
//	  Given 帶說明、Unreleased、兩個版本、一個沒有日期的版本、未知分類與空分類的文字
//	  When 解析
//	  Then 與 Rust 版 parse_changelog 的結果相同
func Test_Parse_ReleasesSectionsAndTitles(t *testing.T) {
	markdown := "# Changelog\n\nintro text\n\n## [Unreleased]\n\n### Added\n\n- should skip\n\n" +
		"## [0.9.0] - 2026-11-19\n\n### Added\n\n- first feature\n\n### Custom\n\n- other\n\n" +
		"## [0.8.1] - 2026-11-16\n\n### Fixed\n\n- a bug\n\n### Security\n\n## [0.8.0]\n\n### Added\n\n- x\n"

	got := changelog.Parse(markdown)

	want := []changelog.Release{
		{Version: "0.9.0", Date: text("2026-11-19"), Sections: []changelog.Section{{Title: "新增", Items: []string{"first feature"}}, {Title: "Custom", Items: []string{"other"}}}},
		{Version: "0.8.1", Date: text("2026-11-16"), Sections: []changelog.Section{{Title: "修正", Items: []string{"a bug"}}, {Title: "安全", Items: []string{}}}},
		{Version: "0.8.0", Sections: []changelog.Section{{Title: "新增", Items: []string{"x"}}}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v\nwant %+v", got, want)
	}
}

// Feature: 主控台更新紀錄
//
//	Scenario: 縮排的續行併入上一條、檔尾的連結定義不併入、標題之間不需要空行（go-console-apis: Console API parity）
//	  Given 帶續行、有縮排的連結定義、沒有空行的版本標題
//	  When 解析
//	  Then 續行以空格接在條目後；連結定義被略過；兩個版本都解析出來
func Test_Parse_ContinuationsLinksAndTightHeadings(t *testing.T) {
	continued := changelog.Parse("## [1.0.0] - 2026-01-01\n\n### Fixed\n\n- first line\n  continues here\n")
	links := changelog.Parse("## [1.0.0] - 2026-01-01\n### Fixed\n- last item\n[Unreleased]: https://example.test/a\n[1.0.0]: https://example.test/b\n  [0.9.0]: https://example.test/c\n")
	tight := changelog.Parse("## [0.9.0] - 2026-11-19\n### Added\n- newer\n## [0.8.1] - 2026-11-16\n### Fixed\n- older\n")

	if len(continued) != 1 || !reflect.DeepEqual(continued[0].Sections[0].Items, []string{"first line continues here"}) {
		t.Fatalf("continued = %+v", continued)
	}
	if len(links) != 1 || !reflect.DeepEqual(links[0].Sections[0].Items, []string{"last item"}) {
		t.Fatalf("links = %+v", links)
	}
	if len(tight) != 2 || tight[0].Version != "0.9.0" || tight[0].Sections[0].Items[0] != "newer" || tight[1].Version != "0.8.1" || tight[1].Sections[0].Items[0] != "older" {
		t.Fatalf("tight = %+v", tight)
	}
}

// Feature: 主控台更新紀錄
//
//	Scenario: 沒有任何版本標題的文字，以及條目出現在分類標題之前時，不產生版本或條目（go-console-apis: Console API parity）
//	  Given 空字串、只有說明的文字、版本底下沒有 ### 就出現的條目
//	  When 解析
//	  Then 前兩者沒有版本（空清單而不是 nil）；第三者的版本沒有分類
func Test_Parse_NothingToRead(t *testing.T) {
	empty := changelog.Parse("")
	intro := changelog.Parse("# Changelog\n\n- not a release\n")
	loose := changelog.Parse("## [1.0.0] - 2026-01-01\n\n- no heading\n")

	if empty == nil || len(empty) != 0 || intro == nil || len(intro) != 0 || len(loose) != 1 || len(loose[0].Sections) != 0 {
		t.Fatalf("empty %v, intro %v, loose %+v", empty, intro, loose)
	}
}

// Feature: 主控台更新紀錄
//
//	Scenario: 專案實際的 CHANGELOG 範例中連結定義不會被併進條目（go-console-apis: Console API parity）
//	  Given 帶 https 連結的條目與連結定義
//	  When 解析
//	  Then 條目文字保留自己的連結，連結定義的 URL 不出現在別的條目
func Test_Parse_KeepsLinksInsideAnItem(t *testing.T) {
	releases := changelog.Parse("## [1.0.0] - 2026-01-01\n### Added\n- see https://example.test/doc for more\n[1.0.0]: https://example.test/tag\n")

	if len(releases) != 1 || len(releases[0].Sections[0].Items) != 1 || !strings.Contains(releases[0].Sections[0].Items[0], "https://example.test/doc") || strings.Contains(releases[0].Sections[0].Items[0], "tag") {
		t.Fatalf("releases = %+v", releases)
	}
}
