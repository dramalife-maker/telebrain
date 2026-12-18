package studio_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"telebrain/domain/agent"
	studiodomain "telebrain/domain/studio"
	"telebrain/services/mcp"
	studioservice "telebrain/services/studio"
)

// holdWindow keeps every turn open until it is cancelled.
func holdWindow(session *fakeSession, ctx context.Context, _ string) error {
	return session.hold(ctx, nil)
}

// Feature: 工作室
//
//	Scenario: 建立工作室存下它並建立資料夾 <agent home>/studios/<編號>/；同名（不分大小寫）被拒且沒有多建資料夾
//	  Given 還沒有工作室
//	  When 建立「整理」，再建立「整理」
//	  Then W-1 存在、資料夾存在；第二次回 ErrNameTaken；沒有 W-2 的資料夾
//
// spectra-scenario: studios / Creating a studio makes its folder
// spectra-scenario: studios / Duplicate name is refused
func Test_Manager_CreateStudio_MakesItsFolder(t *testing.T) {
	h := newHarness(t)

	created := h.newStudio("整理")
	_, duplicate := h.manager.CreateStudio(h.ctx, studiodomain.Draft{Name: "整理"})

	folder := filepath.Join(h.home, "studios", "1")
	if info, err := os.Stat(folder); err != nil || !info.IsDir() || created.ID != 1 {
		t.Fatalf("studio %+v, folder %v", created, err)
	}
	if !errors.Is(duplicate, studiodomain.ErrNameTaken) {
		t.Errorf("duplicate: %v", duplicate)
	}
	if _, err := os.Stat(filepath.Join(h.home, "studios", "2")); err == nil {
		t.Error("a folder was made for the refused studio")
	}
}

// Feature: 指派任務
//
//	Scenario: 指派開一個新窗口：在工作室資料夾、用工作室的模型與強度、帶本角色的 token；寫 assigned 與 started；開場 prompt 帶流程 skill 名稱與任務；回合記為 studio_window 並帶工作室
//	  Given 工作室 W-1（模型 opus、強度 high），資料夾裡有流程 skill todo-flow
//	  When 指派「整理 telebrain 的 TODO 清單」
//	  Then 窗口 session 執行中、模型 opus、強度 high、工作資料夾是 studios/1；事件 assigned 與 started；開場 prompt 含「照工作室流程 skill todo-flow 做」與任務；回合的用途是 studio_window、工作室是 W-1「整理」
//
// spectra-scenario: studios / Assignment starts a window
func Test_Manager_Assign_StartsAWindow(t *testing.T) {
	h := newHarness(t)
	h.backend.script = holdWindow
	created := h.newStudio("整理")
	folder := filepath.Join(h.home, "studios", "1")
	skill := filepath.Join(folder, ".claude", "skills", "todo-flow")
	if err := os.MkdirAll(skill, 0o750); err != nil || os.WriteFile(filepath.Join(skill, "SKILL.md"), []byte("---\nname: todo-flow\ndescription: x\n---\n步驟\n"), 0o600) != nil {
		t.Fatal("could not write the skill")
	}

	window, err := h.manager.Assign(h.ctx, created.ID, "整理 telebrain 的 TODO 清單\n細節見 README")

	if err != nil {
		t.Fatal(err)
	}
	session := h.waitSession(1)
	h.waitFor("the opening prompt", func() bool { return len(session.promptTexts()) == 1 })
	prompt := session.promptTexts()[0]
	row := h.session(window.ID)
	if row.Role != studiodomain.RoleWindow || !row.Running() || row.Model != "opus" || row.Effort != "high" || row.Task != "整理 telebrain 的 TODO 清單" || !strings.Contains(row.TaskText, "細節見 README") {
		t.Fatalf("window %+v", row)
	}
	options := session.options
	if options.Cwd != folder || options.Model == nil || *options.Model != "opus" || options.Effort == nil || *options.Effort != "high" || options.Gate == nil ||
		len(options.MCPServers) != 1 || !strings.HasPrefix(options.MCPServers[0].Token, mcp.RunTokenPrefix) || options.MCPServers[0].Name != mcp.ServerName {
		t.Fatalf("options %+v", options)
	}
	if !strings.Contains(prompt, "照工作室流程 skill todo-flow 做") || !strings.Contains(prompt, "整理 telebrain 的 TODO 清單\n細節見 README") {
		t.Errorf("opening prompt %q", prompt)
	}
	if kinds := h.kinds(window.ID); !slices.Equal(kinds, []studiodomain.EventKind{studiodomain.EventAssigned, studiodomain.EventStarted}) {
		t.Errorf("events %v", kinds)
	}
	session.mutex.Lock()
	kind, ref := session.kinds[0], session.studios[0]
	session.mutex.Unlock()
	if kind != agent.RunStudioWindow || ref.ID != created.ID || ref.Name != "整理" {
		t.Errorf("turn kind %q, studio %+v", kind, ref)
	}
}

// Feature: 指派任務
//
//	Scenario: 資料夾裡沒有流程 skill 時，開場 prompt 寫明沒有、直接照任務做
//	  Given 資料夾沒有 .claude/skills
//	  When 指派
//	  Then 開場 prompt 含「沒有流程 skill」
//
// spectra-scenario: studios / Assignment starts a window
func Test_Manager_Assign_WithoutAFlowSkill(t *testing.T) {
	h := newHarness(t)
	h.backend.script = holdWindow
	created := h.newStudio("整理")

	_, err := h.manager.Assign(h.ctx, created.ID, "整理 TODO")

	session := h.waitSession(1)
	h.waitFor("the opening prompt", func() bool { return len(session.promptTexts()) == 1 })
	if err != nil || !strings.Contains(session.promptTexts()[0], "沒有流程 skill") {
		t.Fatalf("err %v, prompt %q", err, session.promptTexts())
	}
}

// Feature: 指派任務
//
//	Scenario: 已有執行中的窗口、同時兩次指派、空白任務、不存在的工作室、開不起來的 agent
//	  Given 工作室 W-1 與 W-2
//	  When 對 W-1 指派兩次；對 W-2 同時指派兩次；空白任務；工作室 99；agent 開不起來
//	  Then 第二次 ErrWindowRunning；W-2 恰好一個成功；ErrTask；ErrNotFound；開不起來的那次回錯誤、窗口標為 failed、事後可以再指派
//
// spectra-scenario: studios / Second assignment while a window runs
func Test_Manager_Assign_Refusals(t *testing.T) {
	h := newHarness(t)
	h.backend.script = holdWindow
	first, second := h.newStudio("一"), h.newStudio("二")

	_, ok := h.manager.Assign(h.ctx, first.ID, "任務")
	_, again := h.manager.Assign(h.ctx, first.ID, "另一個任務")
	var group sync.WaitGroup
	results := make(chan error, 2)
	start := make(chan struct{})
	for range 2 {
		group.Add(1)
		go func() {
			defer group.Done()
			<-start
			_, err := h.manager.Assign(h.ctx, second.ID, "同時的任務")
			results <- err
		}()
	}
	close(start)
	group.Wait()
	close(results)
	succeeded := 0
	for err := range results {
		if err == nil {
			succeeded++
		} else if !errors.Is(err, studiodomain.ErrWindowRunning) {
			t.Errorf("simultaneous assignment: %v", err)
		}
	}

	if ok != nil || !errors.Is(again, studiodomain.ErrWindowRunning) || succeeded != 1 {
		t.Fatalf("first %v, again %v, succeeded %d", ok, again, succeeded)
	}
	if _, err := h.manager.Assign(h.ctx, first.ID+10, "任務"); !errors.Is(err, studiodomain.ErrNotFound) {
		t.Errorf("unknown studio: %v", err)
	}
	third := h.newStudio("三")
	if _, err := h.manager.Assign(h.ctx, third.ID, "  \n "); !errors.Is(err, studiodomain.ErrTask) {
		t.Errorf("blank task: %v", err)
	}
	h.backend.mutex.Lock()
	h.backend.openErr = errors.New("agent not found")
	h.backend.mutex.Unlock()
	if _, err := h.manager.Assign(h.ctx, third.ID, "任務"); err == nil {
		t.Fatal("an assignment whose agent cannot open succeeded")
	}
	sessions, _ := h.repo.Sessions(h.ctx, third.ID)
	if len(sessions) != 1 || sessions[0].Running() || sessions[0].Status != studiodomain.SessionFailed {
		t.Fatalf("sessions of the studio whose agent failed: %+v", sessions)
	}
	h.backend.mutex.Lock()
	h.backend.openErr = nil
	h.backend.mutex.Unlock()
	if _, err := h.manager.Assign(h.ctx, third.ID, "再試一次"); err != nil {
		t.Errorf("assignment after the failed one: %v", err)
	}
}

// Feature: 重啟
//
//	Scenario: 啟動完成前不接受指派
//	  Given 還沒啟動的 manager
//	  When 指派
//	  Then 回 ErrNotRunning，沒有 session
//
// spectra-scenario: studios / Window interrupted by a restart
func Test_Manager_Assign_BeforeStartIsRefused(t *testing.T) {
	h := newHarness(t, func(options *harnessOptions) { options.unstarted = true })
	created, err := h.repo.CreateStudio(h.ctx, studiodomain.Draft{Name: "整理"}, h.clock.Now())
	if err != nil {
		t.Fatal(err)
	}

	_, assignErr := h.manager.Assign(h.ctx, created.ID, "任務")

	if !errors.Is(assignErr, studioservice.ErrNotRunning) || len(h.running()) != 0 {
		t.Fatalf("assign %v, running %v", assignErr, h.running())
	}
}
