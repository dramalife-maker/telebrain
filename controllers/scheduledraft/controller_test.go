package scheduledraft_test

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

	schedulefake "telebrain/application/schedule/unit_test/fake"
	appdraft "telebrain/application/scheduledraft"
	userclientfake "telebrain/application/userclient/unit_test/fake"
	"telebrain/controllers/handler"
	"telebrain/controllers/middleware"
	draftctrl "telebrain/controllers/scheduledraft"
	"telebrain/domain/schedule"
	settingsdomain "telebrain/domain/settings"

	"github.com/gofiber/fiber/v3"
)

type drafter struct {
	answer  string
	failure error
}

func (fake drafter) Draft(context.Context, string, string, *string) (string, error) {
	return fake.answer, fake.failure
}

const weekly = `{"title":"寫週報","kind":"static","prompt":"記得寫週報","is_recurring":true,"cron":"0 9 * * 1","sphere":"personal","chat_id":"1001","agent_type":null,"project":null}`

func post(t *testing.T, fake drafter, body string) (int, map[string]any) {
	t.Helper()
	config := settingsdomain.NewFirstRunConfig()
	config.Scheduler.Timezone = "Asia/Taipei"
	config.Chat.GroupID = 1001
	config.Chat.Allowed = map[int64]settingsdomain.ChatAccess{1001: {}}
	settings := &userclientfake.Settings{Result: settingsdomain.LoadResult{State: settingsdomain.LoadStateLoaded, Config: config}}
	source := schedulefake.Settings{Value: schedule.Settings{Timezone: "Asia/Taipei", Agents: []string{"fake"}, AllowedChats: []int64{1001}}}
	command := appdraft.NewDraftSchedule(settings, source, schedulefake.Projects{}, fake, func() time.Time { return time.Date(2026, 11, 23, 1, 0, 0, 0, time.UTC) })
	controller := draftctrl.NewController(command)
	app := fiber.New(fiber.Config{ErrorHandler: middleware.ErrorHandler})
	app.Post("/api/schedules/draft", handler.BodyHandler(controller.Post, handler.WithUnmarshalMessage("請提供 sentence")))
	request := httptest.NewRequest(http.MethodPost, "/api/schedules/draft", strings.NewReader(body))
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

// Feature: 排程草稿 API
//
//	Scenario: POST /api/schedules/draft 回草稿的欄位（chat_id 為字串、next_run 為 UTC 文字、agent_model 為 null），沒有寫入任何東西（go-draft-suggest-kiro: Schedule draft and connector suggestion parity）
//	  Given 現在 2026-11-23 09:00（Asia/Taipei）；agent 回答每週一 09:00 的 static 排程
//	  When 草稿
//	  Then 200、ok、draft 的 title、kind、cron、is_recurring、sphere、chat_id「1001」、message_thread_id 為 null、agent_model 為 null、next_run「2026-11-30 01:00:00」
func Test_Controller_Post_ReturnsTheDraft(t *testing.T) {
	status, body := post(t, drafter{answer: weekly}, `{"sentence":"每週一早上 9 點提醒我寫週報"}`)

	draft, _ := body["draft"].(map[string]any)
	if status != http.StatusOK || body["ok"] != true || draft["title"] != "寫週報" || draft["kind"] != "static" || draft["cron"] != "0 9 * * 1" || draft["is_recurring"] != true ||
		draft["sphere"] != "personal" || draft["chat_id"] != "1001" || draft["message_thread_id"] != nil || draft["agent_model"] != nil || draft["next_run"] != "2026-11-30 01:00:00" {
		t.Fatalf("status %d, body %v", status, body)
	}
}

// Feature: 排程草稿 API
//
//	Scenario: 失敗各回自己的狀態碼與固定訊息，ok 為 false（go-draft-suggest-kiro: Schedule draft and connector suggestion parity）
//	  Given 各種請求與 agent 回答
//	  When 草稿
//	  Then 缺 sentence 400「請提供 sentence」；空白 400「sentence 不能是空的」；agent 說無法整理 422 帶原因；agent 失敗（含自己回報逾時的錯誤）502「大腦執行失敗」
func Test_Controller_Post_FailureStatuses(t *testing.T) {
	tests := []struct {
		name    string
		fake    drafter
		body    string
		status  int
		message string
	}{
		{"no sentence", drafter{answer: weekly}, `{}`, http.StatusBadRequest, "請提供 sentence"},
		{"blank sentence", drafter{answer: weekly}, `{"sentence":"  "}`, http.StatusBadRequest, "sentence 不能是空的"},
		{"agent declines", drafter{answer: `{"error":"看不出時間"}`}, `{"sentence":"隨便"}`, http.StatusUnprocessableEntity, "大腦沒有整理出可用的排程：看不出時間"},
		{"agent fails", drafter{failure: errors.New("boom")}, `{"sentence":"x"}`, http.StatusBadGateway, "大腦執行失敗"},
		{"agent too slow", drafter{failure: context.DeadlineExceeded}, `{"sentence":"x"}`, http.StatusBadGateway, "大腦執行失敗"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			status, body := post(t, testCase.fake, testCase.body)

			if status != testCase.status || body["ok"] == true || body["error"] != testCase.message {
				t.Fatalf("status %d, body %v", status, body)
			}
		})
	}
}
