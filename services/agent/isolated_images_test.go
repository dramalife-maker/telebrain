package agent_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	domain "telebrain/domain/agent"
	agentservice "telebrain/services/agent"
)

const testTimeout = 10 * time.Second

// turnProbe is a backend whose one turn calls inside with the options of the session.
type turnProbe struct {
	inside  func(domain.OpenOptions)
	options domain.OpenOptions
	prompts []string
}

func (probe *turnProbe) ID() string                   { return "probe" }
func (probe *turnProbe) Cancel(context.Context) error { return nil }
func (probe *turnProbe) Close(context.Context) error  { return nil }

func (probe *turnProbe) Prompt(_ context.Context, text string) (domain.Finished, error) {
	probe.prompts = append(probe.prompts, text)
	if probe.inside != nil {
		probe.inside(probe.options)
	}
	return domain.Finished{}, nil
}

func (probe *turnProbe) Open(_ context.Context, options domain.OpenOptions) (domain.Session, error) {
	probe.options = options
	return probe, nil
}

func (probe *turnProbe) Resume(ctx context.Context, _ string, options domain.OpenOptions) (domain.Session, error) {
	return probe.Open(ctx, options)
}

// attachingProbe is a turnProbe whose session attaches images, as codex does.
type attachingProbe struct {
	turnProbe
	images   []string
	contents []string
}

func (probe *attachingProbe) PromptWithImages(_ context.Context, text string, images []string) (domain.Finished, error) {
	probe.prompts = append(probe.prompts, text)
	probe.images = images
	for _, image := range images {
		content, _ := os.ReadFile(image)
		probe.contents = append(probe.contents, filepath.Dir(image)+"|"+string(content))
	}
	return domain.Finished{}, nil
}

func (probe *attachingProbe) Open(_ context.Context, options domain.OpenOptions) (domain.Session, error) {
	probe.options = options
	return probe, nil
}

func writeFile(t *testing.T, path, content string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func read(paths ...string) domain.PermissionAsk {
	return domain.PermissionAsk{Kind: "read", Title: "Read", Paths: paths}
}

// Feature: 帶圖片的隔離回合閘門
//
//	Scenario: 只放行讀取這則建議存好的圖片，其他全部拒絕（inbox-advice-images: Analysis turns may read only the photos of their advice）
//	  Given 建議 30 的回合帶 inbox-media/30/505.jpg；旁邊有建議 31 的 600.jpg 與 telebrain.db
//	  When agent 要求各種工具
//	  Then 只有讀那一張（含大小寫與 .. 正規化後仍是它）放行
//
// spectra-scenario: inbox-advice-images / Reading the advice photo is allowed
// spectra-scenario: inbox-advice-images / Other files stay refused
func Test_IsolatedTurn_Images_GateAllowsOnlyThose_Table(t *testing.T) {
	data := t.TempDir()
	photo := writeFile(t, filepath.Join(data, "inbox-media", "30", "505.jpg"), "jpeg 505")
	other := writeFile(t, filepath.Join(data, "inbox-media", "31", "600.jpg"), "jpeg 600")
	database := writeFile(t, filepath.Join(data, "telebrain.db"), "db")
	neighbour := writeFile(t, filepath.Join(data, "inbox-media", "30", "506.jpg"), "jpeg 506")
	folder := filepath.Dir(photo)
	up := string(filepath.Separator) + ".." + string(filepath.Separator)
	tests := []struct {
		name string
		ask  domain.PermissionAsk
		want bool
	}{
		{name: "the photo", ask: read(photo), want: true},
		{name: "the photo named twice with a detour", ask: read(photo, folder+up+filepath.Join("30", "505.jpg")), want: true},
		{name: "another advice", ask: read(other)},
		{name: "the database", ask: read(database)},
		{name: "a file of the folder that is not a photo of the turn", ask: read(neighbour)},
		{name: "climbing out", ask: read(folder + up + filepath.Join("31", "600.jpg"))},
		{name: "the photo and another file", ask: read(photo, database)},
		{name: "a relative path", ask: read("505.jpg")},
		{name: "no path", ask: read()},
		{name: "the folder", ask: read(folder)},
		{name: "write", ask: domain.PermissionAsk{Kind: "edit", Title: "Write", Paths: []string{photo}}},
		{name: "search", ask: domain.PermissionAsk{Kind: "search", Title: "Grep", Paths: []string{photo}}},
		{name: "unsafe paths", ask: domain.PermissionAsk{Kind: "read", Paths: []string{photo}, PathsUnsafe: true}},
		{name: "a command", ask: domain.PermissionAsk{Kind: "read", Paths: []string{photo}, Command: "type x"}},
		{name: "a glob", ask: domain.PermissionAsk{Kind: "read", Paths: []string{photo}, Glob: "*"}},
	}
	probe := &turnProbe{}
	var answers []bool
	probe.inside = func(options domain.OpenOptions) {
		for _, testCase := range tests {
			answers = append(answers, options.Gate.Allow(t.Context(), testCase.ask))
		}
	}

	_, err := agentservice.IsolatedTurn{DirectoryPrefix: "t-", Timeout: testTimeout, Analysis: true, Images: []string{photo}}.
		Run(t.Context(), domain.Resolved{Backend: probe}, "看圖")

	if err != nil || len(answers) != len(tests) {
		t.Fatalf("err %v, answers %v", err, answers)
	}
	for index, testCase := range tests {
		if answers[index] != testCase.want {
			t.Errorf("%s: allowed = %v", testCase.name, answers[index])
		}
	}
	if !probe.options.AskBeforeEveryTool || len(probe.options.MCPServers) != 0 || probe.prompts[0] != "看圖" {
		t.Fatalf("options %+v, prompts %q", probe.options, probe.prompts)
	}
}

// Feature: 帶圖片的隔離回合閘門
//
//	Scenario: 建議資料夾被換成連到別處的連結時拒絕（inbox-advice-images: Analysis turns may read only the photos of their advice）
//	  Given inbox-media/30 是連到別的資料夾的連結（Windows 上是 junction），裡面有 505.jpg
//	  When agent 要求讀 inbox-media/30/505.jpg
//	  Then 拒絕
func Test_IsolatedTurn_Images_GateRefusesALinkedFolder(t *testing.T) {
	data := t.TempDir()
	writeFile(t, filepath.Join(data, "elsewhere", "505.jpg"), "secret")
	media := filepath.Join(data, "inbox-media")
	if err := os.MkdirAll(media, 0o750); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(media, "30")
	linkFolder(t, filepath.Join(data, "elsewhere"), link)
	photo := filepath.Join(link, "505.jpg")
	probe := &turnProbe{}
	allowed := true
	probe.inside = func(options domain.OpenOptions) { allowed = options.Gate.Allow(t.Context(), read(photo)) }

	_, err := agentservice.IsolatedTurn{DirectoryPrefix: "t-", Timeout: testTimeout, Images: []string{photo}}.
		Run(t.Context(), domain.Resolved{Backend: probe}, "看圖")

	if err != nil || allowed {
		t.Fatalf("err %v, allowed %v", err, allowed)
	}
}

// Feature: 帶圖片的隔離回合
//
//	Scenario: 沒有圖片時閘門照舊全部拒絕；能帶圖的 agent 拿到回合暫存目錄裡的複本（inbox-advice-images: Analysis turns may read only the photos of their advice）
//	  Given 一個不帶圖的回合；一個帶一張圖、agent 能帶圖（同 codex）的回合
//	  When 執行
//	  Then 前者拒絕讀任何檔；後者以 PromptWithImages 送出，圖是回合工作目錄裡內容相同的複本
func Test_IsolatedTurn_Images_AttachedAsCopies(t *testing.T) {
	photo := writeFile(t, filepath.Join(t.TempDir(), "inbox-media", "30", "505.jpg"), "jpeg 505")
	plain := &turnProbe{}
	allowed := true
	plain.inside = func(options domain.OpenOptions) { allowed = options.Gate.Allow(t.Context(), read(photo)) }
	attaching := &attachingProbe{}

	_, plainErr := agentservice.IsolatedTurn{DirectoryPrefix: "t-", Timeout: testTimeout}.Run(t.Context(), domain.Resolved{Backend: plain}, "文字")
	_, attachErr := agentservice.IsolatedTurn{DirectoryPrefix: "t-", Timeout: testTimeout, Images: []string{photo}}.
		Run(t.Context(), domain.Resolved{Backend: attaching}, "看圖")

	if plainErr != nil || attachErr != nil || allowed {
		t.Fatalf("errors %v %v, allowed without images %v", plainErr, attachErr, allowed)
	}
	if len(attaching.images) != 1 || len(attaching.prompts) != 1 || attaching.contents[0] != attaching.options.Cwd+"|jpeg 505" {
		t.Fatalf("images %q, contents %q, cwd %q", attaching.images, attaching.contents, attaching.options.Cwd)
	}
}

// Feature: 分析回合的工具限制
//
//	Scenario: 只有帶圖片的回合告訴後端它要讀圖
//	  Given 分析回合，一次帶圖片、一次不帶
//	  When 開 session
//	  Then 帶圖片的 ReadsImages 為真，不帶的為假；兩者都是 IsolatedAnalysis
//
// spectra-scenario: inbox-proactive-advice / Tool restrictions reach the adapter session
func Test_IsolatedTurn_TellsTheBackendWhetherImagesAreRead(t *testing.T) {
	photo := writeFile(t, filepath.Join(t.TempDir(), "inbox-media", "30", "505.jpg"), "jpeg 505")
	for name, images := range map[string][]string{"with images": {photo}, "text only": nil} {
		probe := &turnProbe{}
		var opened domain.OpenOptions
		probe.inside = func(options domain.OpenOptions) { opened = options }

		_, err := agentservice.IsolatedTurn{DirectoryPrefix: "t-", Timeout: testTimeout, Analysis: true, Images: images}.
			Run(t.Context(), domain.Resolved{Backend: probe}, "x")

		if err != nil || !opened.IsolatedAnalysis || opened.ReadsImages != (len(images) > 0) {
			t.Fatalf("%s: %v, options %+v", name, err, opened)
		}
	}
}

// linkFolder makes link lead to the folder target: a junction on Windows, which needs no privilege to make, else a
// symbolic link.
func linkFolder(t *testing.T, target, link string) {
	t.Helper()
	if runtime.GOOS != "windows" {
		if err := os.Symlink(target, link); err != nil {
			t.Fatal(err)
		}
		return
	}
	if output, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput(); err != nil {
		t.Fatalf("mklink: %v %s", err, output)
	}
	t.Cleanup(func() { _ = os.Remove(link) })
}
