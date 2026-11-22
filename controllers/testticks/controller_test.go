package testticks_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"telebrain/application/userclient/unit_test/fake"
	"telebrain/controllers/handler"
	"telebrain/controllers/middleware"
	"telebrain/controllers/testticks"
	runtimedomain "telebrain/domain/runtime"
	settingsdomain "telebrain/domain/settings"
	"telebrain/entity"

	"github.com/gofiber/fiber/v3"
)

type adviceFake struct {
	active    bool
	delivered int
	failure   error
	ticks     int
}

func (advice *adviceFake) InboxActive(settingsdomain.InboxConfig) bool { return advice.active }

func (advice *adviceFake) Tick(context.Context, settingsdomain.Config) (int, error) {
	advice.ticks++
	return advice.delivered, advice.failure
}

type modeFake struct{ mode entity.Mode }

func (provider *modeFake) Snapshot() runtimedomain.Snapshot {
	return runtimedomain.Snapshot{Mode: provider.mode}
}

func answer(t *testing.T, controller *testticks.Controller) map[string]any {
	t.Helper()
	app := fiber.New(fiber.Config{ErrorHandler: middleware.ErrorHandler})
	app.Post(testticks.AdvicePath, handler.ResponseHandler(controller.Advice))
	response, err := app.Test(httptest.NewRequest(http.MethodPost, testticks.AdvicePath, strings.NewReader("")), fiber.TestConfig{Timeout: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	raw, _ := io.ReadAll(response.Body)
	decoded := map[string]any{}
	if err := json.Unmarshal(raw, &decoded); err != nil || response.StatusCode != http.StatusOK {
		t.Fatalf("status %d body %q: %v", response.StatusCode, raw, err)
	}
	return decoded
}

func settingsOf(adviceEnabled bool) *fake.Settings {
	config := settingsdomain.NewFirstRunConfig()
	config.Inbox.AdviceEnabled = adviceEnabled
	return &fake.Settings{Result: settingsdomain.LoadResult{State: settingsdomain.LoadStateLoaded, Config: config}}
}

// Feature: 測試用 tick 觸發
//
//	Scenario: 一次請求跑一輪建議 tick：跑完回 ran 與送出的建議數；停用、收件匣未啟用、尚未執行與設定讀不到各回固定的狀態與原因；tick 失敗回 error 帶訊息，狀態碼一律 200（go-inbox-advice: Proactive advice parity）
//	  Given 可編排的建議 tick 與設定
//	  When 依序在執行中、建議停用、收件匣未啟用、設定讀不到、tick 失敗、setup 模式下觸發
//	  Then ran＋batches 2；skipped＋advice_disabled；skipped＋inbox_inactive；error＋config_unavailable；error＋advice_tick_failed＋message；skipped＋advice_runner_unavailable；只有第一次與失敗那次真的呼叫了 tick
func Test_Controller_Advice(t *testing.T) {
	advice := &adviceFake{active: true, delivered: 2}
	runtime := &modeFake{mode: entity.ModeRunning}
	controller := testticks.NewController(true, advice, settingsOf(true), runtime)

	ran := answer(t, controller)
	disabled := answer(t, testticks.NewController(true, advice, settingsOf(false), runtime))
	inactive := answer(t, testticks.NewController(true, &adviceFake{}, settingsOf(true), runtime))
	unreadable := answer(t, testticks.NewController(true, advice, &fake.Settings{LoadError: errors.New("database is locked")}, runtime))
	failing := &adviceFake{active: true, failure: errors.New("the database is locked")}
	failed := answer(t, testticks.NewController(true, failing, settingsOf(true), runtime))
	setup := answer(t, testticks.NewController(true, advice, settingsOf(true), &modeFake{mode: entity.ModeSetup}))

	if ran["status"] != "ran" || ran["batches"] != float64(2) {
		t.Fatalf("ran = %v", ran)
	}
	if disabled["status"] != "skipped" || disabled["reason"] != "advice_disabled" || inactive["status"] != "skipped" || inactive["reason"] != "inbox_inactive" {
		t.Fatalf("disabled %v, inactive %v", disabled, inactive)
	}
	if unreadable["status"] != "error" || unreadable["reason"] != "config_unavailable" || failed["status"] != "error" || failed["reason"] != "advice_tick_failed" || failed["message"] != "the database is locked" {
		t.Fatalf("unreadable %v, failed %v", unreadable, failed)
	}
	if setup["status"] != "skipped" || setup["reason"] != "advice_runner_unavailable" || advice.ticks != 1 || failing.ticks != 1 {
		t.Fatalf("setup %v, ticks %d %d", setup, advice.ticks, failing.ticks)
	}
}
