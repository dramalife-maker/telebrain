package studio_test

import (
	"context"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"telebrain/domain/agent"
	"telebrain/domain/project"
	studiodomain "telebrain/domain/studio"
)

const noticeMark = "擁有者改了這個工作室的專案"

// The project folders are absolute on the system the tests run on: under E:\ on Windows, under / elsewhere.
var (
	telebrainPath = absolute("workspace", "github", "telebrain")
	docsPath      = absolute("docs")
	otherPath     = absolute("other")
	telebrainLine = "- telebrain（可寫）" + telebrainPath
	docsLine      = "- docs（唯讀）" + docsPath
)

func absolute(parts ...string) string {
	root := "/"
	if runtime.GOOS == "windows" {
		root = `E:\`
	}
	return filepath.Join(append([]string{root}, parts...)...)
}

// withProjects is a harness that knows the writable project 1 and the read-only project 2, and a studio with the given
// ones.
func withProjects(t *testing.T, ids ...int64) (*harness, studiodomain.Studio) {
	t.Helper()
	h := newHarness(t)
	h.addProject(1)
	h.addProject(2)
	h.projects.projects = []project.Project{
		{ID: 1, Name: "telebrain", Path: telebrainPath, Enabled: true, Writable: true},
		{ID: 2, Name: "docs", Path: docsPath, Enabled: true},
		{ID: 3, Name: "別人的", Path: otherPath, Enabled: true, Writable: true},
	}
	created, err := h.manager.CreateStudio(h.ctx, studiodomain.Draft{Name: "整理", ProviderID: claudeProviderID, ProjectIDs: ids})
	if err != nil {
		t.Fatal(err)
	}
	return h, created
}

func (h *harness) edit(studioID int64, purpose string, projectIDs ...int64) {
	h.t.Helper()
	if _, err := h.manager.UpdateStudio(h.ctx, studioID, studiodomain.Edit{Purpose: purpose, ProviderID: claudeProviderID, ProjectIDs: projectIDs}); err != nil {
		h.t.Fatal(err)
	}
}

func notices(session *fakeSession) []string {
	var found []string
	for _, prompt := range session.promptTexts() {
		if strings.Contains(prompt, noticeMark) {
			found = append(found, prompt)
		}
	}
	return found
}

// Feature: 工作室的資料夾與專案
//
//	Scenario: PM 第一次開起來就知道工作室資料夾與專案：名稱、路徑、可寫或唯讀，只列工作室的專案，跟閘門放行的一致
//	  Given 工作室有可寫的 telebrain 與唯讀的 docs，另有一個不屬於它的專案
//	  When 擁有者傳第一則訊息
//	  Then 開場 prompt 含資料夾路徑、兩個專案各一行、權限說明，不含另一個專案；閘門允許改 telebrain、拒絕改 docs 與另一個專案
//
// spectra-scenario: studios / PM knows its projects at the first message
func Test_PM_IsToldItsFolderAndProjects(t *testing.T) {
	h, created := withProjects(t, 1, 2)

	h.say(created.ID, "有哪些專案？")

	pm := h.waitRole(rolePM, 1)
	prompt := h.waitPrompt(pm, "有哪些專案？")
	folder := filepath.Join(h.dataDir, "studios", "1")
	for _, want := range []string{"工作室資料夾：" + folder, telebrainLine, docsLine, "有可寫專案才能執行指令"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("the opening prompt lacks %q:\n%s", want, prompt)
		}
	}
	if strings.Contains(prompt, "別人的") {
		t.Errorf("the opening prompt names a project the studio does not have:\n%s", prompt)
	}
	edit := func(path string) bool {
		return pm.options.Gate.Allow(context.Background(), agent.PermissionAsk{Kind: "edit", Title: "Write", Paths: []string{path}})
	}
	inTelebrain, inDocs, inOther := filepath.Join(telebrainPath, "a.md"), filepath.Join(docsPath, "a.md"), filepath.Join(otherPath, "a.md")
	if !edit(inTelebrain) || edit(inDocs) || edit(inOther) {
		t.Errorf("the gate disagrees with the prompt: telebrain %v, docs %v, other %v", edit(inTelebrain), edit(inDocs), edit(inOther))
	}
}

// Feature: 工作室的資料夾與專案
//
//	Scenario: worker 與子 worker 的第一個 prompt 帶同樣的清單
//	  Given 工作室有可寫的 telebrain
//	  When PM 開一件任務，worker 再開一個子 worker
//	  Then 兩個第一個 prompt 都以任務開頭，含工作室資料夾與 telebrain 可寫那一行
//
// spectra-scenario: studios / Worker knows its projects
func Test_Workers_AreToldTheirFolderAndProjects(t *testing.T) {
	h, created := withProjects(t, 1)
	h.useScripts(func(session *fakeSession, _ context.Context, prompt string) error {
		if strings.Contains(prompt, "開工") {
			h.call(session, "studio_task_new", `{"task":"掃描專案"}`)
		}
		return nil
	}, func(session *fakeSession, ctx context.Context, _ string) error {
		h.call(session, "studio_spawn", `{"task":"列出檔案"}`)
		return session.hold(ctx, nil)
	}, func(session *fakeSession, ctx context.Context, _ string) error {
		return session.hold(ctx, nil)
	})

	h.say(created.ID, "開工")

	folder := filepath.Join(h.dataDir, "studios", "1")
	for _, task := range []string{"掃描專案", "列出檔案"} {
		prompt := h.waitWorker(task).promptTexts()[0]
		for _, want := range []string{"工作室資料夾：" + folder, telebrainLine, "讀檔不限位置"} {
			if !strings.Contains(prompt, want) {
				t.Errorf("the first prompt of %s lacks %q:\n%s", task, want, prompt)
			}
		}
	}
}

// Feature: 工作室的資料夾與專案
//
//	Scenario: PM 開著時改專案，PM 收到一則帶新清單的通知；只改用途不通知
//	  Given PM 開著，工作室只有 telebrain
//	  When 只改用途，之後加入 docs
//	  Then 恰好一則通知，含兩個專案與「沿用」的說明
//
// spectra-scenario: studios / Changing projects tells the open PM
func Test_UpdateStudio_TellsTheOpenPMOfNewProjects(t *testing.T) {
	h, created := withProjects(t, 1)
	h.say(created.ID, "嗨")
	pm := h.waitRole(rolePM, 1)
	h.waitPrompt(pm, "嗨")

	h.edit(created.ID, "新用途", 1)
	h.edit(created.ID, "新用途", 1, 2)
	h.say(created.ID, "之後的話")

	h.waitPrompt(pm, "之後的話")
	found := notices(pm)
	if len(found) != 1 || !strings.Contains(found[0], telebrainLine) || !strings.Contains(found[0], docsLine) || !strings.Contains(found[0], "進行中的 worker 沿用") {
		t.Fatalf("notices %q", found)
	}
}

// Feature: 工作室的資料夾與專案
//
//	Scenario: PM 沒開時改專案不排通知，之後開起來的 PM 由開場知道新清單
//	  Given 工作室只有 telebrain，PM 沒開
//	  When 加入 docs，之後擁有者傳訊息
//	  Then PM 的開場含 docs，沒有任何專案通知
//
// spectra-scenario: studios / Changing projects tells the open PM
func Test_UpdateStudio_QueuesNothingWithoutAPM(t *testing.T) {
	h, created := withProjects(t, 1)

	h.edit(created.ID, "", 1, 2)
	h.say(created.ID, "嗨")

	pm := h.waitRole(rolePM, 1)
	prompt := h.waitPrompt(pm, "嗨")
	if !strings.Contains(prompt, docsLine) || len(notices(pm)) != 0 {
		t.Fatalf("opening %q, notices %q", prompt, notices(pm))
	}
}

// Feature: 工作室的資料夾與專案
//
//	Scenario: 暫停中的工作室改專案，通知排著，繼續後送到 PM
//	  Given PM 開著，工作室暫停
//	  When 拿掉所有專案，之後繼續
//	  Then 暫停中沒有通知送出；繼續後收到一則寫明沒有專案的通知
//
// spectra-scenario: studios / Changing projects tells the open PM
func Test_UpdateStudio_NoticeWaitsWhilePaused(t *testing.T) {
	h, created := withProjects(t, 1)
	h.say(created.ID, "嗨")
	pm := h.waitRole(rolePM, 1)
	h.waitPrompt(pm, "嗨")
	if _, err := h.manager.SetPaused(h.ctx, created.ID, true); err != nil {
		t.Fatal(err)
	}

	h.edit(created.ID, "")
	queued, _ := h.repo.PMQueue(h.ctx)
	while := len(notices(pm))
	if _, err := h.manager.SetPaused(h.ctx, created.ID, false); err != nil {
		t.Fatal(err)
	}

	prompt := h.waitPrompt(pm, noticeMark)
	if while != 0 || len(queued) == 0 || !strings.Contains(prompt, "這個工作室沒有專案") {
		t.Fatalf("delivered while paused %d, queued %d, notice %q", while, len(queued), prompt)
	}
}
