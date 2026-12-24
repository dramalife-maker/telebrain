package main

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// openspecChanges is the folder of Spectra change proposals; archived ones sit in its archive folder.
const openspecChanges = "openspec/changes"

// archivedCompleteFrom is the first archive date from which an archived change must have every task ticked;
// archive folder names start with their YYYY-MM-DD date.
const archivedCompleteFrom = "2026-12-24"

// openspecTask matches a task line of tasks.md: its checkbox, its number and the tasks named in [after: …].
var openspecTask = regexp.MustCompile(`^\s*- \[([ xX])\] (\d+\.\d+[a-z]?)\b(?:\s*\[after:\s*([^\]]*)\])?`)

// openspecTaskID matches a task number such as 2.3 or 1.0b.
var openspecTaskID = regexp.MustCompile(`^\d+\.\d+[a-z]?$`)

// openspecTaskEntry is one task of a tasks.md.
type openspecTaskEntry struct {
	id    string
	done  bool
	after []string
}

// readOpenspecTasks returns the numbered tasks of a tasks.md in file order.
func readOpenspecTasks(t *testing.T, path string) []openspecTaskEntry {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var tasks []openspecTaskEntry
	for _, line := range strings.Split(string(content), "\n") {
		match := openspecTask.FindStringSubmatch(line)
		if match == nil {
			continue
		}
		task := openspecTaskEntry{id: match[2], done: match[1] != " "}
		for _, name := range strings.Split(match[3], ",") {
			if name = strings.TrimSpace(name); name != "" {
				task.after = append(task.after, name)
			}
		}
		tasks = append(tasks, task)
	}
	return tasks
}

// openspecTaskFiles returns every tasks.md under openspec/changes, archived ones included.
func openspecTaskFiles(t *testing.T) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(openspecChanges, "*", "tasks.md"))
	if err != nil {
		t.Fatal(err)
	}
	archived, err := filepath.Glob(filepath.Join(openspecChanges, "archive", "*", "tasks.md"))
	if err != nil {
		t.Fatal(err)
	}
	files = append(files, archived...)
	if len(archived) < 100 {
		t.Fatalf("found %d archived tasks.md under %s", len(archived), openspecChanges)
	}
	return files
}

// Feature: openspec 的任務勾選前後一致
//
//	Scenario: 勾了的任務，它 [after: …] 等的任務也勾了
//	  Given openspec/changes 底下每個 tasks.md（含已封存）
//	  When 讀出每個任務的勾選與 [after: …] 裡的任務編號
//	  Then 每個編號都是同一份 tasks.md 裡的任務；勾了的任務等的任務沒有一個還沒勾
func Test_Openspec_TickedTasksFollowTheirDependencies(t *testing.T) {
	for _, file := range openspecTaskFiles(t) {
		tasks := readOpenspecTasks(t, file)
		done := map[string]bool{}
		for _, task := range tasks {
			done[task.id] = task.done
		}
		for _, task := range tasks {
			for _, before := range task.after {
				if !openspecTaskID.MatchString(before) {
					continue
				}
				finished, ok := done[before]
				switch {
				case !ok:
					t.Errorf("%s: %s waits for %s, which is not a task in this file", file, task.id, before)
				case task.done && !finished:
					t.Errorf("%s: %s is ticked but %s, which it waits for, is not; tick %s or untick %s", file, task.id, before, before, task.id)
				}
			}
		}
	}
}

// Feature: openspec 的任務勾選前後一致
//
//	Scenario: 封存的變更每個任務都勾了
//	  Given openspec/changes/archive 底下封存日期不早於 archivedCompleteFrom 的變更
//	  When 讀出它的 tasks.md
//	  Then 沒有還沒勾的任務；沒做的任務要先做完或從 tasks.md 拿掉再封存
func Test_Openspec_ArchivedChangesHaveEveryTaskTicked(t *testing.T) {
	entries, err := os.ReadDir(filepath.Join(openspecChanges, "archive"))
	if err != nil {
		t.Fatal(err)
	}
	dated := regexp.MustCompile(`^\d{4}-\d{2}-\d{2}-`)
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		if !dated.MatchString(entry.Name()) {
			t.Errorf("archive folder %s does not start with its YYYY-MM-DD date", entry.Name())
			continue
		}
		if entry.Name()[:10] < archivedCompleteFrom {
			continue
		}
		file := filepath.Join(openspecChanges, "archive", entry.Name(), "tasks.md")
		if _, err := os.Stat(file); err != nil {
			continue
		}
		var open []string
		for _, task := range readOpenspecTasks(t, file) {
			if !task.done {
				open = append(open, task.id)
			}
		}
		if len(open) > 0 {
			t.Errorf("%s is archived with tasks not ticked: %s", file, strings.Join(open, ", "))
		}
	}
}

// Feature: openspec 的任務勾選前後一致
//
//	Scenario: 讀得出任務編號、勾選與 [after: …]
//	  Given 幾行 tasks.md
//	  When 讀出任務
//	  Then 編號、勾選與等的任務都對；不是任務的行略過
func Test_Openspec_ReadsTasks(t *testing.T) {
	file := filepath.Join(t.TempDir(), "tasks.md")
	text := "## 1. 資料\n\n- [x] 1.1 migration。\n- [ ] 1.2 [after: 1.1] repository。\n- [X] 1.0b 補做。\n  - [ ] 子項目沒有編號\n- [x] 2.1 [after: 1.2, other-change] 畫面。\n"
	if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	got := readOpenspecTasks(t, file)
	want := []openspecTaskEntry{
		{id: "1.1", done: true},
		{id: "1.2", after: []string{"1.1"}},
		{id: "1.0b", done: true},
		{id: "2.1", done: true, after: []string{"1.2", "other-change"}},
	}
	if !slices.EqualFunc(got, want, func(a, b openspecTaskEntry) bool {
		return a.id == b.id && a.done == b.done && slices.Equal(a.after, b.after)
	}) {
		t.Fatalf("readOpenspecTasks = %+v, want %+v", got, want)
	}
}
