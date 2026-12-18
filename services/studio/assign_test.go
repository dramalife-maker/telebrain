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
	"telebrain/domain/project"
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
//	Scenario: 建立工作室存下它並建立資料夾 <資料目錄>/studios/<編號>/；同名（不分大小寫）被拒且沒有多建資料夾
//	  Given 還沒有工作室
//	  When 建立「整理」，再建立「整理」
//	  Then W-1 存在、資料夾存在；第二次回 ErrNameTaken；沒有 W-2 的資料夾
//
// spectra-scenario: studios / Creating a studio makes its folder
// spectra-scenario: studios / Duplicate name is refused
func Test_Manager_CreateStudio_MakesItsFolder(t *testing.T) {
	h := newHarness(t)

	created := h.newStudio("整理")
	_, duplicate := h.manager.CreateStudio(h.ctx, studiodomain.Draft{Name: "整理", ProviderID: claudeProviderID})

	folder := filepath.Join(h.dataDir, "studios", "1")
	if info, err := os.Stat(folder); err != nil || !info.IsDir() || created.ID != 1 {
		t.Fatalf("studio %+v, folder %v", created, err)
	}
	if !errors.Is(duplicate, studiodomain.ErrNameTaken) {
		t.Errorf("duplicate: %v", duplicate)
	}
	if _, err := os.Stat(filepath.Join(h.dataDir, "studios", "2")); err == nil {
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
	folder := filepath.Join(h.dataDir, "studios", "1")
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

// Feature: 工作室的 AI Provider
//
//	Scenario: 新增與編輯一定要帶 claude-code 的 Provider：沒選、別種 kind、不存在都被拒並點名，什麼都不存
//	  Given 假設定有 claude-code 的 Provider 7 與 codex 的 Provider 8，沒有任何 agent
//	  When 新增沒帶 Provider、帶 8、帶 99 的工作室，再用 8 編輯一個存在的工作室
//	  Then 依序是 ErrProviderRequired、ProviderRefused 點名 Codex、ProviderRefused 點名 #99、ProviderRefused；資料表沒有新的工作室，原工作室的 Provider 沒變
//
// spectra-scenario: studios / Provider of another kind is refused
func Test_Manager_CreateAndEdit_RefuseAProviderThatIsNotClaudeCode(t *testing.T) {
	h := newHarness(t)
	existing := h.newStudio("原本的")

	_, none := h.manager.CreateStudio(h.ctx, studiodomain.Draft{Name: "甲"})
	_, codex := h.manager.CreateStudio(h.ctx, studiodomain.Draft{Name: "乙", ProviderID: codexProviderID})
	_, missing := h.manager.CreateStudio(h.ctx, studiodomain.Draft{Name: "丙", ProviderID: 99})
	_, edited := h.manager.UpdateStudio(h.ctx, existing.ID, studiodomain.Edit{ProviderID: codexProviderID})

	var refused *studiodomain.ProviderRefused
	stored, _ := h.repo.Studios(h.ctx)
	kept, _ := h.repo.Studio(h.ctx, existing.ID)
	if !errors.Is(none, studiodomain.ErrProviderRequired) || !errors.As(codex, &refused) || !strings.Contains(codex.Error(), "Codex") ||
		!errors.As(missing, &refused) || !strings.Contains(missing.Error(), "#99") || !errors.As(edited, &refused) || !errors.Is(edited, agent.ErrProviderUnusable) {
		t.Fatalf("none %v, codex %v, missing %v, edited %v", none, codex, missing, edited)
	}
	if len(stored) != 1 || kept.ProviderID == nil || *kept.ProviderID != claudeProviderID {
		t.Errorf("studios %+v, kept %+v", stored, kept)
	}
}

// Feature: 工作室的 AI Provider
//
//	Scenario: 工作室的 Provider 不見、換成別的 kind 或從沒選過時，指派回錯誤並點名，不開任何 session；重新選好後可以指派
//	  Given 一個工作室，之後它的 Provider 被改成 99（已刪）、8（codex），另一個工作室從沒選過 Provider
//	  When 各指派一次，再把第一個改回 Provider 7 後指派
//	  Then 前三次都包著 ErrProviderUnusable（點名 #99、Codex、工作室名稱），沒有 session、沒有 agent session；改回後成功
//
// spectra-scenario: studios / Removed provider blocks assignment
func Test_Manager_Assign_RefusesAStudioWhoseProviderCannotRunIt(t *testing.T) {
	h := newHarness(t)
	h.backend.script = holdWindow
	first := h.newStudio("一")
	bare, err := h.repo.CreateStudio(h.ctx, studiodomain.Draft{Name: "從沒選過"}, h.clock.Now())
	if err != nil {
		t.Fatal(err)
	}
	setProvider := func(id int64) {
		t.Helper()
		if _, err := h.repo.UpdateStudio(h.ctx, first.ID, studiodomain.Edit{ProviderID: id}, h.clock.Now()); err != nil {
			t.Fatal(err)
		}
	}

	setProvider(99)
	_, gone := h.manager.Assign(h.ctx, first.ID, "任務")
	setProvider(codexProviderID)
	_, other := h.manager.Assign(h.ctx, first.ID, "任務")
	_, never := h.manager.Assign(h.ctx, bare.ID, "任務")
	sessions, _ := h.repo.Sessions(h.ctx, first.ID)
	bareSessions, _ := h.repo.Sessions(h.ctx, bare.ID)
	opened := h.backend.count()
	setProvider(claudeProviderID)
	_, fixed := h.manager.Assign(h.ctx, first.ID, "任務")

	if !errors.Is(gone, agent.ErrProviderUnusable) || !strings.Contains(gone.Error(), "#99") || !errors.Is(other, agent.ErrProviderUnusable) || !strings.Contains(other.Error(), "Codex") ||
		!errors.Is(never, agent.ErrProviderUnusable) || !strings.Contains(never.Error(), "從沒選過") {
		t.Fatalf("gone %v, other %v, never %v", gone, other, never)
	}
	if len(sessions) != 0 || len(bareSessions) != 0 || opened != 0 || fixed != nil {
		t.Errorf("sessions %d and %d, agent sessions opened %d, after the fix %v", len(sessions), len(bareSessions), opened, fixed)
	}
}

// Feature: 編輯工作室
//
//	Scenario: 編輯換掉用途、Provider、模型、強度與專案，名稱不變；執行中的窗口與它的 worker 不受影響，下一次指派才用新的專案
//	  Given 一個沒有專案的工作室，窗口在跑；專案 1 是可寫的
//	  When 加入專案 1、同時再指派一次，之後停止窗口並再指派
//	  Then 原本的窗口的閘門仍拒絕指令與專案裡的寫檔、第二次指派回 ErrWindowRunning；新窗口的閘門允許指令、允許專案裡寫檔、拒絕專案外的；工作室名稱不變
//
// spectra-scenario: studios / Adding a writable project allows commands
func Test_Manager_UpdateStudio_TakesEffectAtTheNextAssignment(t *testing.T) {
	h := newHarness(t)
	h.addProject(1)
	h.projects.projects = []project.Project{{ID: 1, Enabled: true, Writable: true, Path: `C:\writable`}}
	h.backend.script = holdWindow
	created := h.newStudio("整理")
	command := agent.PermissionAsk{Kind: "execute", Title: "dir", Command: "dir"}
	inProject := agent.PermissionAsk{Kind: "edit", Title: "Write", Paths: []string{`C:\writable\a.md`}}
	outside := agent.PermissionAsk{Kind: "edit", Title: "Write", Paths: []string{`C:\elsewhere\a.md`}}
	window, err := h.manager.Assign(h.ctx, created.ID, "第一個任務")
	if err != nil {
		t.Fatal(err)
	}
	oldGate := h.waitSession(1).options.Gate

	updated, updateErr := h.manager.UpdateStudio(h.ctx, created.ID, studiodomain.Edit{Purpose: "新用途", ProviderID: claudeProviderID, WindowModel: "sonnet", ProjectIDs: []int64{1}})
	_, running := h.manager.Assign(h.ctx, created.ID, "第二個")
	if stopped, stopErr := h.manager.Stop(h.ctx, window.ID); !stopped || stopErr != nil {
		t.Fatalf("stop %v %v", stopped, stopErr)
	}
	_, err = h.manager.Assign(h.ctx, created.ID, "第二個任務")
	newGate := h.waitSession(2).options.Gate

	ctx := context.Background()
	if updateErr != nil || updated.Name != "整理" || updated.Purpose != "新用途" || updated.WindowModel != "sonnet" || !slices.Equal(updated.ProjectIDs, []int64{1}) || !errors.Is(running, studiodomain.ErrWindowRunning) || err != nil {
		t.Fatalf("updated %+v %v, second assignment while running %v, then %v", updated, updateErr, running, err)
	}
	if oldGate.Allow(ctx, command) || oldGate.Allow(ctx, inProject) {
		t.Error("the running window got the new project")
	}
	if !newGate.Allow(ctx, command) || !newGate.Allow(ctx, inProject) || newGate.Allow(ctx, outside) {
		t.Errorf("the new window: command %v, in the project %v, outside %v", newGate.Allow(ctx, command), newGate.Allow(ctx, inProject), newGate.Allow(ctx, outside))
	}
	all, _ := h.repo.Sessions(h.ctx, created.ID)
	if len(all) != 2 || all[1].Model != "sonnet" {
		t.Errorf("sessions %+v: the new window should open with the edited model", all)
	}
}

// Feature: 編輯工作室
//
//	Scenario: 窗口開的 worker 用窗口開起來時的工作室設定：之後編輯拿掉專案，已在跑的窗口再開的 worker 仍有那個專案
//	  Given 工作室有可寫專案 1，窗口在跑
//	  When 窗口開一個 worker，工作室被編輯成沒有專案，窗口再開一個 worker
//	  Then 兩個 worker 的閘門都允許指令與專案裡寫檔
//
// spectra-scenario: studios / Adding a writable project allows commands
func Test_Spawn_WorkersKeepTheStudioOfTheirWindow(t *testing.T) {
	h := newHarness(t)
	h.addProject(1)
	h.projects.projects = []project.Project{{ID: 1, Enabled: true, Writable: true, Path: `C:\writable`}}
	h.backend.script = holdWindow
	created, err := h.manager.CreateStudio(h.ctx, studiodomain.Draft{Name: "整理", ProviderID: claudeProviderID, ProjectIDs: []int64{1}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.manager.Assign(h.ctx, created.ID, "任務"); err != nil {
		t.Fatal(err)
	}
	window := h.waitSession(1)

	first := h.call(window, "studio_spawn", `{"task":"一"}`)
	if _, err := h.manager.UpdateStudio(h.ctx, created.ID, studiodomain.Edit{ProviderID: claudeProviderID}); err != nil {
		t.Fatal(err)
	}
	second := h.call(window, "studio_spawn", `{"task":"二"}`)

	command := agent.PermissionAsk{Kind: "execute", Title: "dir", Command: "dir"}
	inProject := agent.PermissionAsk{Kind: "edit", Title: "Write", Paths: []string{`C:\writable\a.md`}}
	if !strings.Contains(first, "已開") || !strings.Contains(second, "已開") {
		t.Fatalf("spawned %s / %s", first, second)
	}
	for _, number := range []int{2, 3} {
		gate := h.waitSession(number).options.Gate
		if !gate.Allow(context.Background(), command) || !gate.Allow(context.Background(), inProject) {
			t.Errorf("worker session %d lost the project of its window", number)
		}
	}
}
