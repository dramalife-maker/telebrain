package routers_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	studiocommand "telebrain/application/studio/command"
	studioquery "telebrain/application/studio/query"
	logsctrl "telebrain/controllers/logs"
	"telebrain/controllers/middleware"
	statusctrl "telebrain/controllers/status"
	studioctrl "telebrain/controllers/studio"
	viewsctrl "telebrain/controllers/views"
	"telebrain/domain/studio"
	"telebrain/routers"

	"github.com/gofiber/fiber/v3"
)

// callCounter counts what reaches the studios and refuses it as not running.
type callCounter struct{ calls int }

func (counter *callCounter) CreateStudio(context.Context, studio.Draft) (studio.Studio, error) {
	counter.calls++
	return studio.Studio{}, studio.ErrNotRunning
}

func (counter *callCounter) UpdateStudio(context.Context, int64, studio.Edit) (studio.Studio, error) {
	counter.calls++
	return studio.Studio{}, studio.ErrNotRunning
}

func (counter *callCounter) OwnerMessage(context.Context, int64, string) (studio.Message, error) {
	counter.calls++
	return studio.Message{}, studio.ErrNotRunning
}

func (counter *callCounter) RestartPM(context.Context, int64) (bool, error) {
	counter.calls++
	return false, studio.ErrNotRunning
}

func (counter *callCounter) SetPaused(context.Context, int64, bool) (studio.Studio, error) {
	counter.calls++
	return studio.Studio{}, studio.ErrNotRunning
}

func (counter *callCounter) Answer(context.Context, int64, int) (studio.Task, error) {
	counter.calls++
	return studio.Task{}, studio.ErrNotRunning
}

func (counter *callCounter) OwnerToTask(context.Context, int64, string) (studio.Task, error) {
	counter.calls++
	return studio.Task{}, studio.ErrNotRunning
}

func (counter *callCounter) AnswerDecision(context.Context, int64, studio.DecisionAnswer) (studio.Task, error) {
	counter.calls++
	return studio.Task{}, studio.ErrNotRunning
}

func (counter *callCounter) RenameTask(context.Context, int64, string) (studio.Task, error) {
	counter.calls++
	return studio.Task{}, studio.ErrNotRunning
}

func (counter *callCounter) ResumeTask(context.Context, int64) (studio.Task, error) {
	counter.calls++
	return studio.Task{}, studio.ErrNotRunning
}

func (counter *callCounter) CompleteTask(context.Context, int64) (studio.Task, error) {
	counter.calls++
	return studio.Task{}, studio.ErrNotRunning
}

func (counter *callCounter) StopTask(context.Context, int64) (bool, error) {
	counter.calls++
	return false, studio.ErrNotRunning
}

func (counter *callCounter) DeleteTask(context.Context, int64) error {
	counter.calls++
	return studio.ErrNotRunning
}

// emptyStudios is a studio store with no studios.
type emptyStudios struct{ studio.Repository }

func (emptyStudios) Studios(context.Context) ([]studio.Studio, error) { return nil, nil }

func (emptyStudios) Studio(context.Context, int64) (studio.Studio, error) {
	return studio.Studio{ID: 1, Name: "整理"}, nil
}

func (emptyStudios) RunningSessions(context.Context) ([]studio.Session, error) { return nil, nil }

func (emptyStudios) OpenTasks(context.Context) ([]studio.Task, error) { return nil, nil }

func (emptyStudios) PMWaiting(context.Context) (map[int64]int, error) { return nil, nil }

func (emptyStudios) Unread(context.Context) ([]studio.Unread, error) { return nil, nil }

// Feature: 工作室的路由
//
//	Scenario: 工作室與任務的寫入都在 /api 下且只收同源請求；舊的指派、回報已讀、session 停止路由已拿掉
//	  Given 執行模式的控制台與一個數得出被叫次數的工作室服務
//	  When 以 loopback Host 讀清單，再分別帶外部 Origin 與不帶 Origin 對新增、編輯、對 PM 說話、重開 PM、改名、回答、對 worker 說話、停止、刪除發請求，最後打舊路由
//	  Then 清單 200 且是空陣列；外部 Origin 的寫入都是 403 且沒有碰到工作室服務；同源的寫入走到工作室服務並回它的 503；舊路由 404 或 405 且沒有碰到工作室服務
//
// spectra-scenario: studios / Owner and PM messages
// spectra-scenario: studios / Owner answers by a button
// spectra-scenario: studios / Restart the PM
func Test_Console_Studios_WritesAreSameOriginOnly(t *testing.T) {
	counter := &callCounter{}
	repo := emptyStudios{}
	controller := studioctrl.NewController(studioquery.NewListStudios(repo), studioquery.NewGetStudio(repo), studioquery.NewListMessages(repo),
		studioquery.NewListTasks(repo), studioquery.NewGetTask(repo), studioquery.NewTaskLog(repo), studiocommand.NewManageStudios(counter, repo), studioquery.NewDecisions(repo))
	app := fiber.New(fiber.Config{ErrorHandler: middleware.ErrorHandler})
	files := fstest.MapFS{"index.html": {Data: []byte("<html></html>")}}
	logs := logsctrl.NewController(filepath.Join(os.TempDir(), "telebrain-no-such-logs"), time.Now)
	routers.NewConsole(nil, statusctrl.NewController(runningProvider{}), nil, nil, nil, nil, nil, nil, nil, nil, nil, viewsctrl.NewController(files), logs, nil, nil, nil, routers.Extras{Studios: controller}, runningProvider{}).Register(app)
	send := func(method, path, body, origin string) (int, string) {
		request := httptest.NewRequest(method, path, strings.NewReader(body))
		request.Host = "127.0.0.1:8765"
		request.Header.Set("Content-Type", "application/json")
		if origin != "" {
			request.Header.Set("Origin", origin)
		}
		response, err := app.Test(request, fiber.TestConfig{Timeout: 5 * time.Second, FailOnTimeout: true})
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		raw, _ := io.ReadAll(response.Body)
		return response.StatusCode, string(raw)
	}
	writes := []struct{ method, path, body string }{
		{http.MethodPost, "/api/studios", `{"name":"整理"}`},
		{http.MethodPatch, "/api/studios/1", `{"purpose":"新用途"}`},
		{http.MethodPost, "/api/studios/1/messages", `{"body":"整理 TODO"}`},
		{http.MethodPost, "/api/studios/1/restart-pm", ``},
		{http.MethodPost, "/api/studios/1/pause", ``},
		{http.MethodPost, "/api/studios/1/resume", ``},
		{http.MethodPatch, "/api/studio-tasks/1", `{"title":"新標題"}`},
		{http.MethodPost, "/api/studio-tasks/1/answer", `{"option":1}`},
		{http.MethodPost, "/api/studio-tasks/1/messages", `{"body":"補一句"}`},
		{http.MethodPost, "/api/studio-decisions/1/answer", `{"option":0}`},
		{http.MethodPost, "/api/studio-tasks/1/stop", ``},
		{http.MethodPost, "/api/studio-tasks/1/resume", ``},
		{http.MethodPost, "/api/studio-tasks/1/complete", ``},
		{http.MethodDelete, "/api/studio-tasks/1", ``},
	}
	removed := []struct{ method, path, body string }{
		{http.MethodPost, "/api/studios/1/assign", `{"task":"整理"}`},
		{http.MethodPost, "/api/studios/1/reports/2/read", ``},
		{http.MethodPost, "/api/studio-sessions/1/stop", ``},
	}

	listStatus, listBody := send(http.MethodGet, "/api/studios", "", "")
	var foreign, same []int
	for _, write := range writes {
		status, _ := send(write.method, write.path, write.body, "http://evil.com")
		foreign = append(foreign, status)
	}
	callsAfterForeign := counter.calls
	for _, write := range writes {
		status, _ := send(write.method, write.path, write.body, "")
		same = append(same, status)
	}

	if listStatus != http.StatusOK || !strings.Contains(listBody, `"studios":[]`) {
		t.Errorf("list %d %s", listStatus, listBody)
	}
	for index := range writes {
		if foreign[index] != http.StatusForbidden || same[index] != http.StatusServiceUnavailable {
			t.Errorf("%s: cross origin %d, same origin %d", writes[index].path, foreign[index], same[index])
		}
	}
	if callsAfterForeign != 0 || counter.calls != len(writes) {
		t.Errorf("calls after the cross-origin writes %d, after all %d", callsAfterForeign, counter.calls)
	}
	for _, route := range removed {
		status, _ := send(route.method, route.path, route.body, "")
		if status != http.StatusNotFound && status != http.StatusMethodNotAllowed {
			t.Errorf("%s %s answered %d", route.method, route.path, status)
		}
	}
	if counter.calls != len(writes) {
		t.Errorf("the removed routes reached the studios: %d calls", counter.calls)
	}
}
