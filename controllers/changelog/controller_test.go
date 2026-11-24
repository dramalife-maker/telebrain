package changelog_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	changelogctrl "telebrain/controllers/changelog"
	"telebrain/controllers/handler"
	"telebrain/controllers/middleware"

	"github.com/gofiber/fiber/v3"
)

// Feature: 主控台更新紀錄
//
//	Scenario: GET /api/changelog 回目前版本與解析後的版本紀錄，沒有 Unreleased，分類名為中文，日期缺少時為 null（go-console-apis: Console API parity）
//	  Given 版本 0.9.0-go 與帶 Unreleased、一個有日期的版本、一個沒有日期的版本的 CHANGELOG
//	  When 讀取
//	  Then 200；current_version 為 0.9.0-go；releases 依序為 0.9.0（日期 2026-11-19，分類「新增」）與 0.8.0（date 為 null）
func Test_Controller_Get(t *testing.T) {
	markdown := "# Changelog\n\n## [Unreleased]\n\n### Added\n\n- skip\n\n## [0.9.0] - 2026-11-19\n\n### Added\n\n- feature\n\n## [0.8.0]\n\n### Fixed\n\n- bug\n"
	controller := changelogctrl.NewController(func() string { return "0.9.0-go" }, func() string { return markdown })
	app := fiber.New(fiber.Config{ErrorHandler: middleware.ErrorHandler})
	app.Get("/api/changelog", handler.ResponseHandler(controller.Get))

	response, err := app.Test(httptest.NewRequest(http.MethodGet, "/api/changelog", nil), fiber.TestConfig{Timeout: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	raw, _ := io.ReadAll(response.Body)
	var body struct {
		CurrentVersion string `json:"current_version"`
		Releases       []struct {
			Version  string  `json:"version"`
			Date     *string `json:"date"`
			Sections []struct {
				Title string   `json:"title"`
				Items []string `json:"items"`
			} `json:"sections"`
		} `json:"releases"`
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatalf("body %q: %v", raw, err)
	}

	if response.StatusCode != http.StatusOK || body.CurrentVersion != "0.9.0-go" || len(body.Releases) != 2 {
		t.Fatalf("status %d, body %s", response.StatusCode, raw)
	}
	first, second := body.Releases[0], body.Releases[1]
	if first.Version != "0.9.0" || first.Date == nil || *first.Date != "2026-11-19" || first.Sections[0].Title != "新增" || first.Sections[0].Items[0] != "feature" || second.Version != "0.8.0" || second.Date != nil {
		t.Fatalf("releases = %+v", body.Releases)
	}
}
