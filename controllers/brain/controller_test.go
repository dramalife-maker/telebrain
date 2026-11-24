package brain_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	brainquery "telebrain/application/brain/query"
	userclientfake "telebrain/application/userclient/unit_test/fake"
	brainctrl "telebrain/controllers/brain"
	"telebrain/controllers/handler"
	"telebrain/controllers/middleware"
	runtimedomain "telebrain/domain/runtime"
	"telebrain/domain/session"
	settingsdomain "telebrain/domain/settings"
	"telebrain/entity"

	"github.com/gofiber/fiber/v3"
)

type mode struct{ value entity.Mode }

func (provider mode) Snapshot() runtimedomain.Snapshot {
	return runtimedomain.Snapshot{Mode: provider.value}
}

type sessions struct{ record *session.Record }

func (reader sessions) Handle(context.Context, string, *string) (*session.Record, error) {
	return reader.record, nil
}

func get(t *testing.T, running entity.Mode, loaded settingsdomain.LoadResult, record *session.Record) (int, map[string]any) {
	t.Helper()
	controller := brainctrl.NewController(brainquery.NewGetBrainInfo(&userclientfake.Settings{Result: loaded}, sessions{record}), mode{running})
	app := fiber.New(fiber.Config{ErrorHandler: middleware.ErrorHandler})
	app.Get("/api/brain", handler.ResponseHandler(controller.Get))
	response, err := app.Test(httptest.NewRequest(http.MethodGet, "/api/brain", nil), fiber.TestConfig{Timeout: 5 * time.Second})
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

// Feature: 大腦資訊 API
//
//	Scenario: GET /api/brain 執行中回 agent、model、source（沒有 session 為 config、有 session 為 session）；沒在執行回三個 null；設定尚未建立回 500 與原因（go-console-apis: Console API parity）
//	  Given 大腦 agent fake、模型 m1；執行中、設定模式、未存設定
//	  When 無 session、有 session、設定模式、未存設定時讀取
//	  Then 200 ok、agent fake、model m1、source config；有 session 時 source 為 session；設定模式為 ok 加三個 null；未存設定為 500、ok 為 false、error「尚未建立設定」
func Test_Controller_Get(t *testing.T) {
	config := settingsdomain.NewFirstRunConfig()
	config.Brain.Agent, config.Brain.Model = "fake", func() *string { model := "m1"; return &model }()
	loaded := settingsdomain.LoadResult{State: settingsdomain.LoadStateLoaded, Config: config}
	agent := "fake"

	status, fresh := get(t, entity.ModeRunning, loaded, nil)
	_, withSession := get(t, entity.ModeRunning, loaded, &session.Record{Agent: &agent})
	setupStatus, setup := get(t, entity.ModeSetup, loaded, nil)
	missingStatus, missing := get(t, entity.ModeRunning, settingsdomain.LoadResult{State: settingsdomain.LoadStateEmpty}, nil)

	if status != http.StatusOK || fresh["ok"] != true || fresh["agent"] != "fake" || fresh["model"] != "m1" || fresh["source"] != "config" || withSession["source"] != "session" {
		t.Fatalf("running: %d %v, with session %v", status, fresh, withSession)
	}
	if v, hasModel := setup["model"]; setupStatus != http.StatusOK || setup["ok"] != true || setup["agent"] != nil || v != nil || !hasModel || setup["source"] != nil {
		t.Fatalf("setup: %d %v", setupStatus, setup)
	}
	if missingStatus != http.StatusInternalServerError || missing["ok"] == true || missing["error"] != "尚未建立設定" {
		t.Fatalf("missing: %d %v", missingStatus, missing)
	}
}
