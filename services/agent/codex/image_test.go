package codex_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	domain "telebrain/domain/agent"
	"telebrain/services/agent/codex"
)

const exampleThread = "019f35d2-aaaa"

// promptWithImages opens a session in cwd, resumed when thread is not blank, and runs one turn with the images.
func promptWithImages(t *testing.T, backend *codex.Backend, options domain.OpenOptions, thread string, images []string) error {
	t.Helper()
	session, err := backend.Resume(t.Context(), thread, options)
	if err != nil {
		t.Fatal(err)
	}
	attaching, ok := session.(domain.ImageSession)
	if !ok {
		t.Fatal("a codex session does not take images")
	}
	_, err = attaching.PromptWithImages(t.Context(), "看圖", images)
	return err
}

// Feature: codex 帶圖片的回合
//
//	Scenario: 該輪的圖片以 --image 與絕對路徑帶給 codex exec（telegram-document-upload: Attachment Notice in Agent Prompt）
//	  Given 工作目錄下的 .brain\temp\555_photo.jpg 與 556_photo.jpg
//	  When 新回合與續接回合各帶兩張圖送出，另一個回合不帶圖
//	  Then 每張圖是一組 --image 與絕對路徑，排在 --json 之前，最後一個參數仍是 -；沒有圖片時不帶 --image
//
// spectra-scenario: telegram-document-upload / Codex receives the image
func Test_Backend_PromptWithImages_CommandLine_Table(t *testing.T) {
	tests := []struct {
		name   string
		thread string
		prefix []string
		count  int
	}{
		{name: "new turn", prefix: []string{"exec"}, count: 2},
		{name: "resumed turn", thread: exampleThread, prefix: []string{"exec", "resume", exampleThread}, count: 2},
		{name: "without images", prefix: []string{"exec"}},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			h := newHarness(t, nil)
			workDir := t.TempDir()
			var images, flags []string
			for _, name := range []string{"555_photo.jpg", "556_photo.jpg"}[:testCase.count] {
				path := filepath.Join(workDir, ".brain", "temp", name)
				images, flags = append(images, path), append(flags, "--image", path)
			}

			err := promptWithImages(t, h.backend, domain.OpenOptions{Cwd: workDir}, testCase.thread, images)

			want := slices.Concat(testCase.prefix, flags, []string{"--json", "--skip-git-repo-check", "--dangerously-bypass-approvals-and-sandbox", "-"})
			calls := h.calls()
			if err != nil || len(calls) != 1 || !slices.Equal(calls[0].Args, want) || calls[0].Stdin != "看圖" {
				t.Fatalf("err = %v calls = %+v, want %q", err, calls, want)
			}
		})
	}
}

// Feature: codex 帶圖片的回合
//
//	Scenario: codex.cmd 且工作目錄含空格與中文時，圖片改用相對工作目錄的路徑，回合照常（telegram-document-upload: Attachment Notice in Agent Prompt）
//	  Given 名稱是「R&D 專案」的工作目錄，經 .cmd 啟動的假 codex
//	  When 帶該目錄下的一張圖送出
//	  Then 回合成功；--image 後是 .brain\temp\555_photo.jpg，參數不含目錄名
func Test_Backend_BatchCommand_ImageInAnUnsafeDirectory(t *testing.T) {
	h := newHarness(t, nil)
	project := filepath.Join(t.TempDir(), "R&D 專案")
	if err := os.Mkdir(project, 0o700); err != nil {
		t.Fatal(err)
	}
	image := filepath.Join(project, ".brain", "temp", "555_photo.jpg")

	err := promptWithImages(t, codex.NewBackend(npmShim(t, t.TempDir()), nil), domain.OpenOptions{Cwd: project}, "", []string{image})

	calls := h.calls()
	if err != nil || len(calls) != 1 {
		t.Fatalf("err = %v calls = %+v", err, calls)
	}
	at := slices.Index(calls[0].Args, "--image")
	if at < 0 || calls[0].Args[at+1] != `.brain\temp\555_photo.jpg` || strings.Contains(strings.Join(calls[0].Args, " "), "R&D") {
		t.Fatalf("args = %q", calls[0].Args)
	}
}

// Feature: codex 帶圖片的回合
//
//	Scenario: 隔離分析回合也以 --image 帶圖，隔離旗標不變（inbox-advice-images: Analysis turns may read only the photos of their advice）
//	  Given 隔離分析的 session
//	  When 帶一張圖送出
//	  Then exec 之後是 --image 與絕對路徑，接著 --json；唯讀 sandbox 與停用 shell_tool 照舊；最後一個參數是 -
func Test_Backend_PromptWithImages_IsolatedAnalysisCarriesThem(t *testing.T) {
	h := newHarness(t, nil)
	workDir := t.TempDir()
	image := filepath.Join(workDir, "0_505.jpg")

	err := promptWithImages(t, h.backend, isolatedOptions(workDir), "", []string{image})

	calls := h.calls()
	if err != nil || len(calls) != 1 {
		t.Fatalf("err = %v calls = %+v", err, calls)
	}
	args := calls[0].Args
	if !slices.Equal(args[:4], []string{"exec", "--image", image, "--json"}) || args[len(args)-1] != "-" ||
		!slices.Contains(args, "read-only") || !slices.Contains(args, "shell_tool") || slices.Contains(args, "--dangerously-bypass-approvals-and-sandbox") {
		t.Fatalf("args = %q", args)
	}
}
