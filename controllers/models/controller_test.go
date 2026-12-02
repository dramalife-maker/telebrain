package models_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"telebrain/application/modelcatalog"
	"telebrain/controllers/handler"
	"telebrain/controllers/middleware"
	"telebrain/controllers/models"
	domain "telebrain/domain/modelcatalog"

	"github.com/gofiber/fiber/v3"
)

type catalog struct{ models map[string][]domain.Model }

func (store *catalog) List(_ context.Context, profile string) ([]domain.Model, error) {
	return store.models[profile], nil
}

func (store *catalog) SetEnabled(_ context.Context, profile, modelID string, enabled bool) (bool, error) {
	for index, model := range store.models[profile] {
		if model.ID == modelID {
			store.models[profile][index].Enabled = enabled
			return true, nil
		}
	}
	return false, nil
}

func (store *catalog) ReplaceCLIModels(_ context.Context, _ string, _ []domain.CLIModel) error {
	return nil
}

// noCLI is a reader of a CLI that cannot run.
type noCLI struct{}

func (noCLI) ReadModels(context.Context, string) ([]domain.CLIModel, error) {
	return nil, &domain.RefreshFailure{Reason: "找不到指令"}
}

func call(t *testing.T, method, path, body string) (int, map[string]any) {
	t.Helper()
	store := &catalog{models: map[string][]domain.Model{"claude-code": {{ID: "haiku", Label: "Haiku", Source: "seed", Enabled: true}}}}
	controller := models.NewController(modelcatalog.NewListModels(store, noCLI{}), modelcatalog.NewToggleModel(store))
	app := fiber.New(fiber.Config{ErrorHandler: middleware.ErrorHandler})
	app.Get("/api/models", handler.QueryHandler(controller.List))
	app.Put("/api/models/toggle", handler.BodyHandler(controller.Toggle, handler.WithUnmarshalMessage("請求無法解析")))
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	response, err := app.Test(request, fiber.TestConfig{Timeout: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	raw, _ := io.ReadAll(response.Body)
	decoded := map[string]any{}
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("body %q: %v", raw, err)
	}
	return response.StatusCode, decoded
}

// Feature: 模型清單 API
//
//	Scenario: GET /api/models 回 profile、模型（id、label、source、enabled）與 notice；缺少或未知 profile 回 400 與固定訊息（go-console-apis: Console API parity）
//	  Given claude-code 有內建模型 haiku
//	  When 讀 claude-code、不帶 profile、帶未知 profile
//	  Then 200、ok、profile、一筆 haiku（seed、啟用）、notice 為 null；缺少回 400「缺少 profile 參數」；未知回 400「未知的 profile：nope」
func Test_Controller_List(t *testing.T) {
	status, body := call(t, http.MethodGet, "/api/models?profile=claude-code", "")
	missingStatus, missing := call(t, http.MethodGet, "/api/models", "")
	unknownStatus, unknown := call(t, http.MethodGet, "/api/models?profile=nope", "")

	list, _ := body["models"].([]any)
	if status != http.StatusOK || body["ok"] != true || body["profile"] != "claude-code" || body["notice"] != nil || len(list) != 1 {
		t.Fatalf("list: %d %v", status, body)
	}
	if haiku := list[0].(map[string]any); haiku["id"] != "haiku" || haiku["label"] != "Haiku" || haiku["source"] != "seed" || haiku["enabled"] != true {
		t.Fatalf("haiku = %v", haiku)
	}
	if missingStatus != http.StatusBadRequest || missing["error"] != "缺少 profile 參數" || missing["ok"] == true || unknownStatus != http.StatusBadRequest || unknown["error"] != "未知的 profile：nope" {
		t.Fatalf("missing %d %v, unknown %d %v", missingStatus, missing, unknownStatus, unknown)
	}
}

// Feature: 模型清單 API
//
//	Scenario: PUT /api/models/toggle 成功回 ok；未知 profile 與空 model_id 回 400，不存在的模型回 404，缺欄位或壞 JSON 回 400（go-console-apis: Console API parity）
//	  Given claude-code 有 haiku
//	  When 關掉 haiku、關不存在的模型、未知 profile、空 model_id、缺 enabled、壞 JSON
//	  Then 依序 200 ok；404「找不到該模型」；400「未知的 profile：nope」；400「model_id 不可為空」；400；400
func Test_Controller_Toggle(t *testing.T) {
	cases := []struct {
		name    string
		body    string
		status  int
		message string
	}{
		{"switch", `{"profile":"claude-code","model_id":"haiku","enabled":false}`, http.StatusOK, ""},
		{"missing model", `{"profile":"claude-code","model_id":"nope","enabled":true}`, http.StatusNotFound, "找不到該模型"},
		{"unknown profile", `{"profile":"nope","model_id":"haiku","enabled":true}`, http.StatusBadRequest, "未知的 profile：nope"},
		{"empty model", `{"profile":"claude-code","model_id":"","enabled":true}`, http.StatusBadRequest, "model_id 不可為空"},
		{"no enabled", `{"profile":"claude-code","model_id":"haiku"}`, http.StatusBadRequest, "請求無法解析"},
		{"broken json", `{"profile":`, http.StatusBadRequest, ""},
	}
	for _, testCase := range cases {
		status, body := call(t, http.MethodPut, "/api/models/toggle", testCase.body)
		if status != testCase.status {
			t.Errorf("%s: status %d, body %v", testCase.name, status, body)
			continue
		}
		if testCase.status == http.StatusOK && body["ok"] != true {
			t.Errorf("%s: %v", testCase.name, body)
		}
		if testCase.message != "" && body["error"] != testCase.message {
			t.Errorf("%s: error %v, want %q", testCase.name, body["error"], testCase.message)
		}
	}
}
