package contracttests

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"telebrain/contract-tests/harness"
)

// codexModelsJSON is the output of codex debug models for the given slugs, with one model codex does not offer.
func codexModelsJSON(slugs ...string) string {
	items := []string{`{"slug":"gpt-hidden","display_name":"Hidden","visibility":"hide"}`}
	for _, slug := range slugs {
		items = append(items, `{"slug":"`+slug+`","display_name":"Model `+slug+`","visibility":"list"}`)
	}
	return `{"models":[` + strings.Join(items, ",") + `]}`
}

// startWithFakeCodexModels starts an instance whose default codex provider runs the fake codex; the models it lists are
// the content of the returned file, and it counts its listing runs in the second file.
func startWithFakeCodexModels(t *testing.T) (ctx context.Context, inst *harness.Instance, modelsFile, runsFile string) {
	t.Helper()
	directory := t.TempDir()
	modelsFile, runsFile = filepath.Join(directory, "models.json"), filepath.Join(directory, "runs.txt")
	fake := harness.BuildFakeCodex(t)
	ctx = harness.NewContext(t, testTimeout)
	inst = harness.Start(ctx, t, harness.Options{MutateConfig: func(config map[string]any) {
		providers, _ := config["providers"].([]any)
		var codex map[string]any
		for _, entry := range providers {
			provider, _ := entry.(map[string]any)
			if provider["kind"] == "codex" && (codex == nil || provider["id"].(float64) < codex["id"].(float64)) {
				codex = provider
			}
		}
		if codex == nil {
			codex = map[string]any{"id": float64(5), "kind": "codex", "name": "Codex"}
			providers = append(providers, codex)
			config["providers"] = providers
		}
		codex["command"], codex["args"] = fake, []string{}
		codex["env"] = map[string]any{"FAKECODEX_MODELS_FILE": modelsFile, "FAKECODEX_MODELS_RUNS": runsFile}
	}})
	return ctx, inst, modelsFile, runsFile
}

func countRuns(t *testing.T, runsFile string) int {
	t.Helper()
	content, err := os.ReadFile(runsFile)
	if os.IsNotExist(err) {
		return 0
	}
	if err != nil {
		t.Fatal(err)
	}
	return strings.Count(string(content), "run\n")
}

// listCodexModels GETs the codex model list and returns the body.
func listCodexModels(ctx context.Context, t *testing.T, inst *harness.Instance, query string) map[string]any {
	t.Helper()
	return inst.Console.Expect(ctx, t, http.StatusOK, http.MethodGet, "/api/models?profile=codex"+query, nil).DecodeObject(t)
}

// modelStates maps the id of each listed model to its enabled value.
func modelStates(t *testing.T, body map[string]any) map[string]bool {
	t.Helper()
	states := map[string]bool{}
	for _, element := range readList(t, body, "models") {
		row := element.(map[string]any)
		states[readString(t, row, "id")] = row["enabled"] == true
		if row["source"] != "cli" {
			t.Fatalf("model %v has source %v, want cli", row["id"], row["source"])
		}
	}
	return states
}

// Feature: 模型清單從 CLI 刷新
//
//	Scenario: 快取是空的就讀一次 CLI、refresh=1 再讀並以新清單取代；失敗時清單與啟用狀態不變，notice 說明失敗（profile-model-catalog: CLI-backed profiles refresh their model lists from the CLI）
//	  Given 預設 codex Provider 指向假 codex，它列出 gpt-a 與 gpt-b（另有一個 visibility 為 hide 的模型）
//	  When GET /api/models?profile=codex（快取空）；關掉 gpt-a；假 codex 改列 gpt-a 與 gpt-c，GET 加 refresh=1；再讓假 codex 失敗，GET 加 refresh=1
//	  Then 第一次回 gpt-a、gpt-b（cli、啟用）且 notice 為 null，假 codex 跑一次、hide 的模型不在清單；refresh 後 gpt-a 仍停用、gpt-c 啟用、gpt-b 消失；失敗那次清單與停用狀態同上、notice 非空且不含檔案路徑
//
// spectra-scenario: profile-model-catalog / Codex refresh succeeds
// spectra-scenario: profile-model-catalog / Refresh failure keeps the cache
// spectra-scenario: profile-model-catalog / Empty cache triggers one refresh
func Test_Models_API_RefreshesFromTheCodexCLI(t *testing.T) {
	verifies(t, "profile-model-catalog", "CLI-backed profiles refresh their model lists from the CLI")
	ctx, inst, modelsFile, runsFile := startWithFakeCodexModels(t)
	if err := os.WriteFile(modelsFile, []byte(codexModelsJSON("gpt-a", "gpt-b")), 0o600); err != nil {
		t.Fatal(err)
	}

	first := listCodexModels(ctx, t, inst, "")
	cached := listCodexModels(ctx, t, inst, "")

	states := modelStates(t, first)
	if len(states) != 2 || !states["gpt-a"] || !states["gpt-b"] || first["notice"] != nil || countRuns(t, runsFile) != 1 || len(modelStates(t, cached)) != 2 {
		t.Fatalf("first %v, cached %v, runs %d", first, cached, countRuns(t, runsFile))
	}

	inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPut, "/api/models/toggle", map[string]any{"profile": "codex", "model_id": "gpt-a", "enabled": false})
	if err := os.WriteFile(modelsFile, []byte(codexModelsJSON("gpt-a", "gpt-c")), 0o600); err != nil {
		t.Fatal(err)
	}
	refreshed := listCodexModels(ctx, t, inst, "&refresh=1")
	states = modelStates(t, refreshed)
	if len(states) != 2 || states["gpt-a"] || !states["gpt-c"] || refreshed["notice"] != nil {
		t.Fatalf("refreshed %v", refreshed)
	}

	if err := os.Remove(modelsFile); err != nil {
		t.Fatal(err)
	}
	failed := listCodexModels(ctx, t, inst, "&refresh=1")
	states = modelStates(t, failed)
	notice, _ := failed["notice"].(string)
	if len(states) != 2 || states["gpt-a"] || !states["gpt-c"] || !strings.HasPrefix(notice, "CLI 刷新失敗：") || strings.Contains(notice, modelsFile) {
		t.Fatalf("failed %v", failed)
	}
}
