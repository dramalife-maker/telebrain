package project_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"telebrain/domain/project"
)

// linkDirectory makes link lead to the directory target: a junction on Windows, which needs no privilege, else a
// symbolic link.
func linkDirectory(t *testing.T, target, link string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		if output, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput(); err != nil {
			t.Fatalf("mklink: %v: %s", err, output)
		}
		t.Cleanup(func() { _ = os.Remove(link) })
		return
	}
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
}

// Feature: 最終路徑
//
//	Scenario: 路徑穿過資料夾連結時回傳最終路徑，解析不了的回傳沒有（go-mcp-tools: send_file resolves the final path before the project check）
//	  Given 專案資料夾裡有指向專案外與專案內的連結、連到連結的連結、互相指向的連結、指向不存在處的連結、超過上限的連結串
//	  When 解析各種路徑
//	  Then 穿過連結的路徑回傳目標底下的路徑，含目標上不存在的尾段；迴圈、超過上限、相對路徑、含 .. 而不存在的路徑沒有最終路徑
//
// spectra-scenario: go-mcp-tools / Junction pointing outside the project
func Test_RealPath_FollowsLinks(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	for _, folder := range []string{filepath.Join(root, "docs"), filepath.Join(outside, "deep")} {
		if err := os.MkdirAll(folder, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	finalRoot, _ := filepath.EvalSymlinks(root)
	finalOutside, _ := filepath.EvalSymlinks(outside)
	linkDirectory(t, outside, filepath.Join(root, "shared"))
	linkDirectory(t, filepath.Join(root, "docs"), filepath.Join(root, "alias"))
	linkDirectory(t, filepath.Join(root, "shared"), filepath.Join(root, "chain"))
	linkDirectory(t, filepath.Join(root, "loop-b"), filepath.Join(root, "loop-a"))
	linkDirectory(t, filepath.Join(root, "loop-a"), filepath.Join(root, "loop-b"))
	linkDirectory(t, filepath.Join(outside, "missing"), filepath.Join(root, "gone"))
	previous := filepath.Join(root, "docs")
	for index := range 40 {
		link := filepath.Join(root, fmt.Sprintf("hop-%02d", index))
		linkDirectory(t, previous, link)
		previous = link
	}

	type realPathCase struct {
		name, path, want string
		ok               bool
	}
	tests := []realPathCase{
		{"a plain file", filepath.Join(root, "docs", "a.txt"), filepath.Join(finalRoot, "docs", "a.txt"), true},
		{"through a link out of the folder", filepath.Join(root, "shared", "deep", "a.txt"), filepath.Join(finalOutside, "deep", "a.txt"), true},
		{"through a link inside the folder", filepath.Join(root, "alias", "a.txt"), filepath.Join(finalRoot, "docs", "a.txt"), true},
		{"through a link to a link", filepath.Join(root, "chain", "deep"), filepath.Join(finalOutside, "deep"), true},
		{"a link that is the path", filepath.Join(root, "shared"), finalOutside, true},
		{"through a link to nowhere", filepath.Join(root, "gone", "a.txt"), filepath.Join(finalOutside, "missing", "a.txt"), true},
		{"through links that lead to each other", filepath.Join(root, "loop-a", "a.txt"), "", false},
		{"through a few links", filepath.Join(root, "hop-01", "a.txt"), filepath.Join(finalRoot, "docs", "a.txt"), true},
		{"a relative path", filepath.Join("docs", "a.txt"), "", false},
		{"climbing out of a folder that does not exist", root + string(filepath.Separator) + "nope" + string(filepath.Separator) + ".." + string(filepath.Separator) + "a.txt", "", false},
	}
	// junctions are followed one at a time, at most maxLinkHops; elsewhere filepath.EvalSymlinks follows symbolic links
	// itself, with its own limit of 255
	if runtime.GOOS == "windows" {
		tests = append(tests, realPathCase{"through more links than allowed", filepath.Join(root, "hop-39", "a.txt"), "", false})
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, ok := project.RealPath(test.path)

			if ok != test.ok || (ok && !samePath(got, test.want)) {
				t.Fatalf("RealPath(%q) = %q, %v; want %q, %v", test.path, got, ok, test.want, test.ok)
			}
		})
	}
}

// samePath compares paths the way the file system does: Windows ignores letter case.
func samePath(left, right string) bool {
	if runtime.GOOS == "windows" {
		return strings.EqualFold(filepath.Clean(left), filepath.Clean(right))
	}
	return filepath.Clean(left) == filepath.Clean(right)
}

// Feature: 最終路徑
//
//	Scenario: 登記專案時用最終路徑，登記在連結上的專案存的是目標（go-mcp-tools: send_file resolves the final path before the project check）
//	  Given 指向一個資料夾的連結
//	  When 解析專案路徑
//	  Then 回傳目標資料夾
//
// spectra-scenario: go-mcp-tools / Junction pointing outside the project
func Test_ResolvePath_FollowsALinkedFolder(t *testing.T) {
	target := t.TempDir()
	link := filepath.Join(t.TempDir(), "link")
	linkDirectory(t, target, link)
	want, _ := filepath.EvalSymlinks(target)

	got, err := project.ResolvePath(link)

	if err != nil || !samePath(got, want) {
		t.Fatalf("ResolvePath(%q) = %q, %v; want %q", link, got, err, want)
	}
}
