package contracttests

import (
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"telebrain/contract-tests/harness"
)

// Feature: 專案目錄 API CRUD
//
//	Scenario: POST 預設 writable=false／enabled=true；缺目錄被拒；PUT／DELETE；404。
//
//	對應 openspec desktop-project-catalog: Desktop project catalog CRUD；
//	Project catalog API is loopback REST
//
// spectra-scenario: desktop-project-catalog / Add registers a read-only enabled project
// spectra-scenario: desktop-project-catalog / Add rejects a missing directory
// spectra-scenario: desktop-project-catalog / Edit changes catalog fields including writable and enabled
// spectra-scenario: desktop-project-catalog / Delete removes the catalog row
// spectra-scenario: go-project-system-prompt / Projects are listed
func Test_ProjectAPI_CRUD(t *testing.T) {
	verifies(t, "desktop-project-catalog", "Desktop project catalog CRUD")
	verifies(t, "desktop-project-catalog", "Project catalog API is loopback REST")
	ctx, inst := startInstance(t)

	demoPath := tempProjectDir(t, inst, "demo")
	id, _ := inst.CreateProjectAPI(ctx, t, http.StatusOK, harness.ProjectWrite{
		Name: "demo", Path: demoPath,
	})
	demo := inst.FindProject(ctx, t, "demo")
	if demo.ID != id || demo.Writable || !demo.Enabled {
		t.Fatalf("defaults: %+v (id=%d)", demo, id)
	}
	if demo.Path == "" || !samePath(demo.Path, demoPath) {
		t.Fatalf("path = %q want %q", demo.Path, demoPath)
	}

	if listed := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodGet, "/api/projects", nil); strings.Contains(string(listed.Body), "system_prompt") {
		t.Fatalf("the project list still has a system prompt: %s", listed.Body)
	}

	missing := filepath.Join(inst.Dir, "no-such-dir")
	_, bad := inst.CreateProjectAPI(ctx, t, http.StatusBadRequest, harness.ProjectWrite{
		Name: "ghost", Path: missing,
	})
	if !strings.Contains(string(bad.Body), "ok") && bad.Status != http.StatusBadRequest {
		t.Fatalf("missing dir response: %s", bad.Body)
	}
	for _, project := range inst.ListProjects(ctx, t) {
		if project.Name == "ghost" {
			t.Fatal("ghost project must not be written")
		}
	}

	writable := true
	enabled := false
	inst.UpdateProjectAPI(ctx, t, id, http.StatusOK, harness.ProjectWrite{
		Name: "demo-renamed", Path: demoPath, Writable: &writable, Enabled: &enabled,
	})
	updated := inst.FindProject(ctx, t, "demo-renamed")
	if !updated.Writable || updated.Enabled {
		t.Fatalf("after update: %+v", updated)
	}

	inst.DeleteProjectAPI(ctx, t, id, http.StatusOK)
	for _, project := range inst.ListProjects(ctx, t) {
		if project.ID == id || project.Name == "demo-renamed" {
			t.Fatalf("deleted project still listed: %+v", project)
		}
	}
	inst.DeleteProjectAPI(ctx, t, 99999, http.StatusNotFound)
}

// Feature: /project list／add／writable／remove
//
//	Scenario: 斜線指令回覆與資料效果對齊 Rust commands.rs
func Test_ProjectSlash_ListAddWritableRemove(t *testing.T) {
	verifies(t, "desktop-project-catalog", "Desktop project catalog CRUD")
	ctx, inst := startInstance(t)
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{pingRule()}})
	converse(t, inst, 0, "ping")

	empty := commandReply(t, inst, 0, "/project list")
	if empty != "還沒有註冊任何專案。" {
		t.Fatalf("empty list = %q", empty)
	}

	dir := tempProjectDir(t, inst, "slash-demo")
	added := commandReply(t, inst, 0, "/project add slash-demo "+dir)
	if !strings.Contains(added, "已註冊 slash-demo") || !strings.Contains(added, "唯讀") {
		t.Fatalf("add reply = %q", added)
	}
	listing := commandReply(t, inst, 0, "/project list")
	if !strings.Contains(listing, "slash-demo") || !strings.Contains(listing, "唯讀") {
		t.Fatalf("list = %q", listing)
	}
	project := inst.FindProject(ctx, t, "slash-demo")
	if project.Writable || !project.Enabled {
		t.Fatalf("slash-demo row: %+v", project)
	}

	on := commandReply(t, inst, 0, "/project writable slash-demo on")
	if !strings.Contains(on, "現在可寫") {
		t.Fatalf("writable on = %q", on)
	}
	if !inst.FindProject(ctx, t, "slash-demo").Writable {
		t.Fatal("writable flag not set")
	}
	off := commandReply(t, inst, 0, "/project writable slash-demo off")
	if !strings.Contains(off, "現在唯讀") {
		t.Fatalf("writable off = %q", off)
	}

	removed := commandReply(t, inst, 0, "/project remove slash-demo")
	if !strings.Contains(removed, "已移除 slash-demo") {
		t.Fatalf("remove reply = %q", removed)
	}
	after := commandReply(t, inst, 0, "/project list")
	if strings.Contains(after, "slash-demo") {
		t.Fatalf("list after remove = %q", after)
	}
}
