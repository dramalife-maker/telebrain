package mcp_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"telebrain/application/project/command"
	"telebrain/domain/project"
	"telebrain/services/mcp"
)

type projectsFake struct{ projects []project.Project }

func (fake projectsFake) Handle(context.Context) ([]project.Project, error) {
	return fake.projects, nil
}

type projectProposerFake struct {
	proposed command.Proposed
	err      error
	called   []string
}

func (fake *projectProposerFake) Handle(_ context.Context, name, path, description, reason string) (command.Proposed, error) {
	fake.called = append(fake.called, name+"|"+path+"|"+description+"|"+reason)
	return fake.proposed, fake.err
}

type queuedFile struct {
	chat    string
	thread  *string
	path    string
	caption string
}

type filesFake struct{ queued []queuedFile }

func (fake *filesFake) AppendFile(chatID string, threadID *string, path, caption string) {
	fake.queued = append(fake.queued, queuedFile{chatID, threadID, path, caption})
}

var taipei = time.FixedZone("+08", 8*3600)

func generalTools(t *testing.T, projects []project.Project) (*mcp.GeneralTools, *filesFake, *projectProposerFake) {
	t.Helper()
	files, proposer := &filesFake{}, &projectProposerFake{}
	now := func() time.Time { return time.Date(2026, 11, 22, 6, 5, 9, 0, time.UTC) }
	return mcp.NewGeneralTools(projectsFake{projects}, proposer, files, now), files, proposer
}

// Feature: 日期時間工具
//
//	Scenario: datetime_now 回台灣時間的現在，格式為「日期時間, 星期 in Asia/Taipei」，不依賴任何設定（remove-scheduler-timezone: Time zone is fixed to Taiwan time）
//	  Given 固定的現在（UTC 2026-11-22 06:05:09，以非台灣時區的值表示）
//	  When 呼叫 datetime_now
//	  Then 「2026-11-22 14:05:09, Sunday in Asia/Taipei」
func Test_DatetimeNow_IsTaiwanTime(t *testing.T) {
	tools, _, _ := generalTools(t, nil)

	if got := tools.DatetimeNow(t.Context()); got != "2026-11-22 14:05:09, Sunday in Asia/Taipei" {
		t.Fatalf("datetime_now = %q", got)
	}
}

// Feature: 日期時間工具
//
//	Scenario: datetime_convert 在 IANA 時區間轉換：跨日、夏令時間重複的時刻取較早者、不存在的時刻與壞輸入回固定錯誤（go-mcp-tools: Datetime, project and send_file tool parity）
//	  Given 各種日期時間與時區
//	  When 呼叫 datetime_convert
//	  Then 台北 2026-01-01 00:00 轉 UTC 為 2025-12-31 16:00（Wednesday）；紐約 2026-11-01 01:30 重複，取 EDT，UTC 為 05:30；紐約 2026-03-08 02:30 不存在回錯誤；壞時區、壞格式、空白時區各回固定錯誤
func Test_DatetimeConvert(t *testing.T) {
	tools, _, _ := generalTools(t, nil)
	cases := []struct {
		name      string
		arguments mcp.DatetimeConvertArguments
		want      string
	}{
		{"taipei to utc", mcp.DatetimeConvertArguments{DateTime: "2026-01-01 00:00:00", FromZone: "Asia/Taipei", ToZone: "UTC"}, "2025-12-31 16:00:00, Wednesday in UTC"},
		{"utc to taipei", mcp.DatetimeConvertArguments{DateTime: " 2025-12-31 16:00:00 ", FromZone: "UTC", ToZone: "Asia/Taipei"}, "2026-01-01 00:00:00, Thursday in Asia/Taipei"},
		{"taipei to new york", mcp.DatetimeConvertArguments{DateTime: "2026-08-25 14:30:00", FromZone: "Asia/Taipei", ToZone: "America/New_York"}, "2026-08-25 02:30:00, Tuesday in America/New_York"},
		{"repeated hour takes the earlier", mcp.DatetimeConvertArguments{DateTime: "2026-11-01 01:30:00", FromZone: "America/New_York", ToZone: "UTC"}, "2026-11-01 05:30:00, Sunday in UTC"},
		{"skipped hour", mcp.DatetimeConvertArguments{DateTime: "2026-03-08 02:30:00", FromZone: "America/New_York", ToZone: "UTC"}, `錯誤："2026-03-08 02:30:00" 在時區 "America/New_York" 不存在（可能落在夏令時間跳點）。`},
		{"unknown zone", mcp.DatetimeConvertArguments{DateTime: "2026-01-01 00:00:00", FromZone: "Not/AZone", ToZone: "UTC"}, `錯誤：認不得的時區 "Not/AZone"。`},
		{"unknown target zone", mcp.DatetimeConvertArguments{DateTime: "2026-01-01 00:00:00", FromZone: "UTC", ToZone: "Local"}, `錯誤：認不得的時區 "Local"。`},
		{"blank zone", mcp.DatetimeConvertArguments{DateTime: "2026-01-01 00:00:00", FromZone: "", ToZone: "UTC"}, `錯誤：認不得的時區 ""。`},
		{"bad format", mcp.DatetimeConvertArguments{DateTime: "2026/01/01", FromZone: "UTC", ToZone: "UTC"}, `錯誤：日期時間格式不對："2026/01/01"。必須是 'YYYY-MM-DD HH:MM:SS'，例如 "2026-08-25 14:30:00"。`},
	}
	for _, testCase := range cases {
		if got := tools.DatetimeConvert(t.Context(), testCase.arguments); got != testCase.want {
			t.Errorf("%s: %q, want %q", testCase.name, got, testCase.want)
		}
	}
}

func amount(value int64) *int64 { return &value }

// Feature: 日期時間工具
//
//	Scenario: datetime_add 先用日曆加減月與年（日數超過月底時取月底），再加減天、小時、分鐘；超出範圍與壞格式回錯誤（go-mcp-tools: Datetime, project and send_file tool parity）
//	  Given 各種起點與調整量
//	  When 呼叫 datetime_add
//	  Then 1/31 加 1 個月為 2/28；閏日加 1 年為 2/28；1/31 10:00 加 1 月 1 天 2 小時 30 分為 3/1 12:30；減 1 年 2 個月；負的分鐘跨日；加 30 萬年、調整量過大回「調整後的日期超出範圍」；壞格式回固定錯誤
func Test_DatetimeAdd(t *testing.T) {
	tools, _, _ := generalTools(t, nil)
	cases := []struct {
		name      string
		arguments mcp.DatetimeAddArguments
		want      string
	}{
		{"month end", mcp.DatetimeAddArguments{DateTime: "2026-01-31 10:00:00", Months: amount(1)}, "2026-02-28 10:00:00"},
		{"leap day plus a year", mcp.DatetimeAddArguments{DateTime: "2028-02-29 00:00:00", Years: amount(1)}, "2029-02-28 00:00:00"},
		{"months first then the rest", mcp.DatetimeAddArguments{DateTime: "2026-01-31 10:00:00", Months: amount(1), Days: amount(1), Hours: amount(2), Minutes: amount(30)}, "2026-03-01 12:30:00"},
		{"subtract a year and two months", mcp.DatetimeAddArguments{DateTime: "2026-03-15 08:00:00", Years: amount(-1), Months: amount(-2)}, "2025-01-15 08:00:00"},
		{"negative minutes cross the day", mcp.DatetimeAddArguments{DateTime: "2026-03-01 00:10:00", Minutes: amount(-30)}, "2026-02-28 23:40:00"},
		{"year boundary by months", mcp.DatetimeAddArguments{DateTime: "2026-12-15 00:00:00", Months: amount(1)}, "2027-01-15 00:00:00"},
		{"no change", mcp.DatetimeAddArguments{DateTime: "2026-12-15 00:00:00"}, "2026-12-15 00:00:00"},
		{"far future", mcp.DatetimeAddArguments{DateTime: "2026-01-01 00:00:00", Years: amount(300000)}, "錯誤：調整後的日期超出範圍。"},
		{"absurd amount", mcp.DatetimeAddArguments{DateTime: "2026-01-01 00:00:00", Days: amount(1 << 60)}, "錯誤：調整後的日期超出範圍。"},
		{"bad format", mcp.DatetimeAddArguments{DateTime: "tomorrow"}, `錯誤：日期時間格式不對："tomorrow"。必須是 'YYYY-MM-DD HH:MM:SS'，例如 "2026-08-25 14:30:00"。`},
	}
	for _, testCase := range cases {
		if got := tools.DatetimeAdd(t.Context(), testCase.arguments); got != testCase.want {
			t.Errorf("%s: %q, want %q", testCase.name, got, testCase.want)
		}
	}
}

// Feature: 專案工具
//
//	Scenario: project_list 以 JSON 列出已啟用專案的名稱、路徑、可寫與描述；沒有專案時帶提示（go-mcp-tools: project_list shows each project's path）
//	  Given 可寫且有描述、唯讀無描述、停用的專案；另一組沒有專案
//	  When 呼叫 project_list
//	  Then projects 依序是兩個啟用專案的四個欄位，沒有 hint；沒有專案時 projects 為空陣列並帶 hint
//
// spectra-scenario: go-mcp-tools / Projects are listed with their paths
// spectra-scenario: go-mcp-tools / No project
func Test_ProjectList(t *testing.T) {
	full, _, _ := generalTools(t, []project.Project{
		{Name: "notes", Path: `D:\work\notes`, Enabled: true, Writable: true, Description: "筆記"},
		{Name: "docs", Path: `D:\work\docs`, Enabled: true, Description: " \n"},
		{Name: "off", Path: `D:\work\off`, Enabled: false, Description: "停用"},
	})
	empty, _, _ := generalTools(t, nil)

	listed, none := decodeProjects(t, full.ProjectList(t.Context())), empty.ProjectList(t.Context())

	want := map[string]any{"projects": []any{
		map[string]any{"name": "notes", "path": `D:\work\notes`, "writable": true, "description": "筆記"},
		map[string]any{"name": "docs", "path": `D:\work\docs`, "writable": false, "description": ""},
	}}
	if !reflect.DeepEqual(listed, want) {
		t.Errorf("listed = %v", listed)
	}
	if none != `{"projects":[],"hint":"還沒有註冊任何專案。可以用 project_propose 提議一個。"}` {
		t.Errorf("empty = %q", none)
	}
}

func decodeProjects(t *testing.T, answer string) map[string]any {
	t.Helper()
	var decoded map[string]any
	if err := json.Unmarshal([]byte(answer), &decoded); err != nil {
		t.Fatalf("not JSON: %q", answer)
	}
	return decoded
}

// Feature: 專案工具
//
//	Scenario: 列出的路徑是 send_file 判斷用的解析結果
//	  Given 一個以未整理過的寫法登記、資料夾存在的專案
//	  When 呼叫 project_list
//	  Then 路徑是 project.ResolvePath 的結果
func Test_ProjectList_ShowsTheResolvedPath(t *testing.T) {
	registered := t.TempDir() + string(filepath.Separator) + "."
	resolved, err := project.ResolvePath(registered)
	if err != nil || resolved == registered {
		t.Fatalf("resolve %q = %q, %v", registered, resolved, err)
	}
	tools, _, _ := generalTools(t, []project.Project{{Name: "alpha", Path: registered, Enabled: true}})

	entries, _ := decodeProjects(t, tools.ProjectList(t.Context()))["projects"].([]any)

	if len(entries) != 1 || entries[0].(map[string]any)["path"] != resolved {
		t.Errorf("listed = %v, want path %q", entries, resolved)
	}
}

// Feature: 專案工具
//
//	Scenario: project_propose 把提議的結果轉成大腦讀的文字：成功、已有待確認的提議、各種拒絕（go-mcp-tools: Datetime, project and send_file tool parity）
//	  Given 可編排結果的提議指令
//	  When 呼叫 project_propose
//	  Then 成功為「已送出提議 P-7：demo → <路徑>（唯讀）。使用者確認之前不能派工到這個專案。」；待確認為「"demo" 已經有一則待確認的提議了，等使用者回覆。」；其他拒絕以「錯誤：」開頭；描述省略時以空字串交給指令
func Test_ProjectPropose(t *testing.T) {
	tools, _, proposer := generalTools(t, nil)
	arguments := mcp.ProjectProposeArguments{Name: "demo", Path: "/work/demo", Reason: "要放報告檔"}

	proposer.proposed = command.Proposed{ID: 7, Name: "demo", Path: "/work/demo"}
	ok := tools.ProjectPropose(t.Context(), arguments)
	proposer.proposed, proposer.err = command.Proposed{Name: "demo"}, command.ErrProposalPending
	pending := tools.ProjectPropose(t.Context(), arguments)
	proposer.proposed, proposer.err = command.Proposed{}, project.ErrEmptyName
	refused := tools.ProjectPropose(t.Context(), arguments)
	proposer.err = errors.New("database is locked")
	failed := tools.ProjectPropose(t.Context(), arguments)

	if ok != "已送出提議 P-7：demo → /work/demo（唯讀）。使用者確認之前不能派工到這個專案。" || pending != `"demo" 已經有一則待確認的提議了，等使用者回覆。` ||
		refused != "錯誤：name 不能是空的。" || failed != "錯誤：database is locked" || proposer.called[0] != "demo|/work/demo||要放報告檔" {
		t.Fatalf("texts: %q / %q / %q / %q; called %q", ok, pending, refused, failed, proposer.called)
	}
}

// Feature: send_file 工具
//
//	Scenario: 只送已啟用專案內的普通檔；專案外、專案根目錄本身、目錄、不存在、停用專案內的檔、空參數都被拒絕且不排入佇列；成功時帶 caption（截成 1024 字）與 thread（go-mcp-tools: Datetime, project and send_file tool parity）
//	  Given 一個已啟用專案（含檔案與子目錄）、一個停用專案、專案外的檔案
//	  When 呼叫 send_file
//	  Then 專案內的檔案回「已排入檔案。」並以解析後的路徑、去空白的 caption、thread 排入；其餘依序回「路徑不在任何已啟用的專案內。」「路徑是目錄，不是檔案。」「檔案不存在。」「chat_id 不能是空的。」「path 不能是空的。」，佇列不變
func Test_SendFile(t *testing.T) {
	root, disabled, outside := t.TempDir(), t.TempDir(), t.TempDir()
	inside := filepath.Join(root, "out.pdf")
	hidden := filepath.Join(disabled, "x.txt")
	secret := filepath.Join(outside, "secret.txt")
	for _, path := range []string{inside, hidden, secret} {
		if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	tools, files, _ := generalTools(t, []project.Project{{Name: "alpha", Path: root, Enabled: true}, {Name: "off", Path: disabled, Enabled: false}})
	caption := "  " + strings.Repeat("字", 1100) + "  "
	thread := mcp.FlexibleID("9")

	ok := tools.SendFile(t.Context(), mcp.SendFileArguments{ChatID: "1001", Path: inside, ThreadID: thread, Caption: &caption})
	queued := len(files.queued)
	refused := map[string]string{
		"outside":   tools.SendFile(t.Context(), mcp.SendFileArguments{ChatID: "1001", Path: secret}),
		"disabled":  tools.SendFile(t.Context(), mcp.SendFileArguments{ChatID: "1001", Path: hidden}),
		"root":      tools.SendFile(t.Context(), mcp.SendFileArguments{ChatID: "1001", Path: root}),
		"missing":   tools.SendFile(t.Context(), mcp.SendFileArguments{ChatID: "1001", Path: filepath.Join(root, "nope.txt")}),
		"no chat":   tools.SendFile(t.Context(), mcp.SendFileArguments{ChatID: " ", Path: inside}),
		"no path":   tools.SendFile(t.Context(), mcp.SendFileArguments{ChatID: "1001", Path: " "}),
		"climbing":  tools.SendFile(t.Context(), mcp.SendFileArguments{ChatID: "1001", Path: filepath.Join(root, "..", filepath.Base(outside), "secret.txt")}),
		"directory": tools.SendFile(t.Context(), mcp.SendFileArguments{ChatID: "1001", Path: root}),
	}
	want := map[string]string{
		"outside": "錯誤：路徑不在任何已啟用的專案內。", "disabled": "錯誤：路徑不在任何已啟用的專案內。", "root": "錯誤：路徑是目錄，不是檔案。",
		"missing": "錯誤：無法解析路徑；請傳絕對路徑。", "no chat": "錯誤：chat_id 不能是空的。", "no path": "錯誤：path 不能是空的。",
		"climbing": "錯誤：路徑不在任何已啟用的專案內。", "directory": "錯誤：路徑是目錄，不是檔案。",
	}
	for name, text := range want {
		if refused[name] != text {
			t.Errorf("%s: %q, want %q", name, refused[name], text)
		}
	}
	if ok != "已排入檔案。" || queued != 1 || len(files.queued) != 1 {
		t.Fatalf("ok %q, queued %d then %d", ok, queued, len(files.queued))
	}
	got := files.queued[0]
	resolvedInside, _ := filepath.EvalSymlinks(inside)
	if got.chat != "1001" || got.thread == nil || *got.thread != "9" || got.path != resolvedInside || got.caption != strings.Repeat("字", 1024) {
		t.Fatalf("queued = %+v", got)
	}
}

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

// Feature: send_file 工具
//
//	Scenario: 路徑穿過資料夾連結時以最終路徑判斷是否在專案內（go-mcp-tools: send_file resolves the final path before the project check）
//	  Given 一個已啟用專案，裡面有指向專案外的連結、指向專案內資料夾的連結、連到前者的連結、互相指向的連結，以及專案外的檔案
//	  When 呼叫 send_file 帶穿過這些連結的路徑；另一個專案登記在連結路徑上
//	  Then 最終在專案外或解析不了的拒絕且不排入佇列；最終在專案內的以最終路徑排入；登記在連結上的專案也能送其下的檔案
//
// spectra-scenario: go-mcp-tools / Junction pointing outside the project
func Test_SendFile_FollowsLinksToTheFinalPath(t *testing.T) {
	root, outside, linked := t.TempDir(), t.TempDir(), t.TempDir()
	for _, path := range []string{filepath.Join(root, "docs", "report.pdf"), filepath.Join(outside, "secret.txt"), filepath.Join(linked, "x.txt")} {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	linkDirectory(t, outside, filepath.Join(root, "shared"))
	linkDirectory(t, filepath.Join(root, "docs"), filepath.Join(root, "alias"))
	linkDirectory(t, filepath.Join(root, "shared"), filepath.Join(root, "chain"))
	linkDirectory(t, filepath.Join(root, "loop-b"), filepath.Join(root, "loop-a"))
	linkDirectory(t, filepath.Join(root, "loop-a"), filepath.Join(root, "loop-b"))
	projectLink := filepath.Join(t.TempDir(), "project-link")
	linkDirectory(t, linked, projectLink)
	tools, files, _ := generalTools(t, []project.Project{{Name: "alpha", Path: root, Enabled: true}, {Name: "linked", Path: projectLink, Enabled: true}})
	send := func(path string) string {
		return tools.SendFile(t.Context(), mcp.SendFileArguments{ChatID: "1001", Path: path})
	}

	refused := map[string]string{
		"through a link out of the project":     send(filepath.Join(root, "shared", "secret.txt")),
		"through a link to that link":           send(filepath.Join(root, "chain", "secret.txt")),
		"through links that lead to each other": send(filepath.Join(root, "loop-a", "x.txt")),
		"the link itself":                       send(filepath.Join(root, "shared")),
	}
	allowed := send(filepath.Join(root, "alias", "report.pdf"))
	underLink := send(filepath.Join(projectLink, "x.txt"))

	for name, text := range refused {
		if !strings.HasPrefix(text, "錯誤：") {
			t.Errorf("%s: %q", name, text)
		}
	}
	for name, want := range map[string]string{"through a link out of the project": "錯誤：路徑不在任何已啟用的專案內。", "through a link to that link": "錯誤：路徑不在任何已啟用的專案內。"} {
		if refused[name] != want {
			t.Errorf("%s: %q, want %q", name, refused[name], want)
		}
	}
	finalInside, _ := filepath.EvalSymlinks(filepath.Join(root, "docs", "report.pdf"))
	finalLinked, _ := filepath.EvalSymlinks(filepath.Join(linked, "x.txt"))
	if allowed != "已排入檔案。" || underLink != "已排入檔案。" || len(files.queued) != 2 || files.queued[0].path != finalInside || files.queued[1].path != finalLinked {
		t.Fatalf("through a link inside: %q, under a project that is a link: %q, queued %+v", allowed, underLink, files.queued)
	}
}
