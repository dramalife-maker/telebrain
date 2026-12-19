package studio_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"telebrain/domain/agent"
	"telebrain/domain/project"
	studiodomain "telebrain/domain/studio"
	studioservice "telebrain/services/studio"
)

// Feature: 工作室
//
//	Scenario: 建立工作室存下它並建立資料夾 <資料目錄>/studios/<編號>/；同名（不分大小寫）被拒且沒有多建資料夾
//	  Given 還沒有工作室
//	  When 建立「整理」，再建立「整理」
//	  Then 工作室 1 存在、資料夾存在；第二次回 ErrNameTaken；沒有工作室 2 的資料夾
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

// Feature: 工作室
//
//	Scenario: 新增工作室時 PM 模型或強度不合格就拒絕，什麼都不存
//	  Given 模型規則只收 sonnet 與 opus
//	  When 新增 PM 模型是 gpt-x 的工作室，再新增強度含空白的
//	  Then 兩次都回 ModelRefused；資料表沒有工作室；合格的新增成功
//
// spectra-scenario: studios / Creating a studio makes its folder
func Test_Manager_CreateStudio_RefusesAPMModelTheRulesRefuse(t *testing.T) {
	h := newHarness(t)

	_, modelErr := h.manager.CreateStudio(h.ctx, studiodomain.Draft{Name: "甲", ProviderID: claudeProviderID, WindowModel: "gpt-x"})
	_, effortErr := h.manager.CreateStudio(h.ctx, studiodomain.Draft{Name: "乙", ProviderID: claudeProviderID, WindowEffort: "high; rm"})
	stored, _ := h.repo.Studios(h.ctx)
	_, okErr := h.manager.CreateStudio(h.ctx, studiodomain.Draft{Name: "丙", ProviderID: claudeProviderID, WindowModel: "sonnet", WindowEffort: "high"})

	var refused *studiodomain.ModelRefused
	if !errors.As(modelErr, &refused) || refused.Error() == "" || !errors.As(effortErr, &refused) || len(stored) != 0 || okErr != nil {
		t.Fatalf("model %v, effort %v, stored %d, ok %v", modelErr, effortErr, len(stored), okErr)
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
// spectra-scenario: studios / Studio works without an agent named claude-code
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
//	Scenario: 工作室的 Provider 不見、換成別的 kind 或從沒選過時，擁有者的訊息回錯誤並點名，不存訊息、不開 PM；重新選好後可以傳
//	  Given 一個工作室，之後它的 Provider 被改成 99（已刪）、8（codex），另一個工作室從沒選過 Provider
//	  When 各傳一句話，再把第一個改回 Provider 7 後傳
//	  Then 前三次都包著 ErrProviderUnusable（點名 #99、Codex、工作室名稱），沒有訊息、沒有 session、沒有 agent session；改回後成功並開 PM
//
// spectra-scenario: studios / Removed provider blocks messages
func Test_Manager_OwnerMessage_RefusesAStudioWhoseProviderCannotRunIt(t *testing.T) {
	h := newHarness(t)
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
	_, gone := h.manager.OwnerMessage(h.ctx, first.ID, "你好")
	setProvider(codexProviderID)
	_, other := h.manager.OwnerMessage(h.ctx, first.ID, "你好")
	_, never := h.manager.OwnerMessage(h.ctx, bare.ID, "你好")
	stored := len(h.messages(first.ID)) + len(h.messages(bare.ID))
	sessions := len(h.sessionsOf(first.ID)) + len(h.sessionsOf(bare.ID))
	opened := h.backend.count()
	setProvider(claudeProviderID)
	_, fixed := h.manager.OwnerMessage(h.ctx, first.ID, "你好")

	if !errors.Is(gone, agent.ErrProviderUnusable) || !strings.Contains(gone.Error(), "#99") || !errors.Is(other, agent.ErrProviderUnusable) || !strings.Contains(other.Error(), "Codex") ||
		!errors.Is(never, agent.ErrProviderUnusable) || !strings.Contains(never.Error(), "從沒選過") {
		t.Fatalf("gone %v, other %v, never %v", gone, other, never)
	}
	if stored != 0 || sessions != 0 || opened != 0 || fixed != nil {
		t.Fatalf("messages %d, sessions %d, agent sessions opened %d, after the fix %v", stored, sessions, opened, fixed)
	}
	h.waitRole(rolePM, 1)
}

// Feature: 工作室
//
//	Scenario: 管理員還沒啟動工作室時擁有者的訊息被拒，什麼都不存
//	  Given 還沒啟動的 manager
//	  When 擁有者傳訊息
//	  Then ErrNotRunning，沒有訊息、沒有 session
//
// spectra-scenario: studios / Task interrupted by a restart
func Test_Manager_OwnerMessage_BeforeStartIsRefused(t *testing.T) {
	h := newHarness(t, func(options *harnessOptions) { options.unstarted = true })
	created, err := h.repo.CreateStudio(h.ctx, studiodomain.Draft{Name: "整理", ProviderID: claudeProviderID}, h.clock.Now())
	if err != nil {
		t.Fatal(err)
	}

	_, sendErr := h.manager.OwnerMessage(h.ctx, created.ID, "你好")

	if !errors.Is(sendErr, studioservice.ErrNotRunning) || len(h.messages(created.ID)) != 0 || h.backend.count() != 0 {
		t.Fatalf("send %v, messages %d, sessions %d", sendErr, len(h.messages(created.ID)), h.backend.count())
	}
}

// Feature: 編輯工作室
//
//	Scenario: 編輯換掉用途、Provider、PM 模型與專案，名稱不變；執行中的 PM 不受影響，重開後的新 PM 才用新的設定
//	  Given 一個沒有專案的工作室，PM 已開；專案 1 是可寫的
//	  When 加入專案 1、改 PM 模型為 sonnet，重開 PM 後再傳一句話
//	  Then 原本 PM 的閘門仍拒絕指令與專案裡的寫檔；新 PM 的模型是 sonnet、閘門允許指令、允許專案裡寫檔、拒絕專案外的；名稱不變
//
// spectra-scenario: studios / Adding a writable project allows commands
func Test_Manager_UpdateStudio_TakesEffectAtTheNextPM(t *testing.T) {
	h := newHarness(t)
	writable := filepath.Join(t.TempDir(), "writable")
	h.addProject(1)
	h.projects.projects = []project.Project{{ID: 1, Enabled: true, Writable: true, Path: writable}}
	created := h.newStudio("整理")
	h.say(created.ID, "你好")
	oldPM := h.waitRole(rolePM, 1)
	command := agent.PermissionAsk{Kind: "execute", Title: "ls", Command: "ls"}
	inProject := agent.PermissionAsk{Kind: "edit", Title: "Write", Paths: []string{filepath.Join(writable, "a.md")}}
	outside := agent.PermissionAsk{Kind: "edit", Title: "Write", Paths: []string{filepath.Join(t.TempDir(), "a.md")}}

	updated, updateErr := h.manager.UpdateStudio(h.ctx, created.ID, studiodomain.Edit{Purpose: "新用途", ProviderID: claudeProviderID, WindowModel: "sonnet", ProjectIDs: []int64{1}})
	restarted, restartErr := h.manager.RestartPM(h.ctx, created.ID)
	h.say(created.ID, "再一句")
	newPM := h.waitRole(rolePM, 2)

	ctx := context.Background()
	if updateErr != nil || updated.Name != "整理" || updated.Purpose != "新用途" || updated.WindowModel != "sonnet" || !slices.Equal(updated.ProjectIDs, []int64{1}) || !restarted || restartErr != nil {
		t.Fatalf("updated %+v %v, restarted %v %v", updated, updateErr, restarted, restartErr)
	}
	if oldPM.options.Gate.Allow(ctx, command) || oldPM.options.Gate.Allow(ctx, inProject) {
		t.Error("the running PM got the new project")
	}
	gate := newPM.options.Gate
	if !gate.Allow(ctx, command) || !gate.Allow(ctx, inProject) || gate.Allow(ctx, outside) {
		t.Errorf("the new PM: command %v, in the project %v, outside %v", gate.Allow(ctx, command), gate.Allow(ctx, inProject), gate.Allow(ctx, outside))
	}
	if newPM.options.Model == nil || *newPM.options.Model != "sonnet" {
		t.Errorf("new PM model %v", newPM.options.Model)
	}
}
