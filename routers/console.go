// Package routers registers the HTTP routes.
package routers

import (
	eventsctrl "telebrain/controllers/events"
	"telebrain/controllers/handler"
	mcpctrl "telebrain/controllers/mcp"
	"telebrain/controllers/middleware"
	settingsctrl "telebrain/controllers/settings"
	statusctrl "telebrain/controllers/status"
	todoctrl "telebrain/controllers/todo"
	todotypectrl "telebrain/controllers/todotype"
	runtimedomain "telebrain/domain/runtime"

	"github.com/gofiber/fiber/v3"
)

const (
	requestUnparsableMessage = "請求無法解析"
	todosUnavailableMessage  = "服務未就緒，無法管理待辦"
	typesUnavailableMessage  = "服務未就緒，無法管理待辦類型"
)

// Console registers the console, settings and MCP routes.
type Console struct {
	settings  *settingsctrl.Controller
	status    *statusctrl.Controller
	events    *eventsctrl.Controller
	todos     *todoctrl.Controller
	todoTypes *todotypectrl.Controller
	mcp       *mcpctrl.Controller
	runtime   runtimedomain.StatusProvider
}

// NewConsole creates the route set.
func NewConsole(
	settings *settingsctrl.Controller,
	status *statusctrl.Controller,
	events *eventsctrl.Controller,
	todos *todoctrl.Controller,
	todoTypes *todotypectrl.Controller,
	mcp *mcpctrl.Controller,
	runtime runtimedomain.StatusProvider,
) *Console {
	return &Console{settings: settings, status: status, events: events, todos: todos, todoTypes: todoTypes, mcp: mcp, runtime: runtime}
}

// Register installs every route on app; the same-origin guard covers /api and /settings/api, and /mcp
// carries its own token check.
func (console *Console) Register(app *fiber.App) {
	api := app.Group("/api", middleware.SameOrigin)
	{
		api.Get("/status", handler.ResponseHandler(console.status.Get))
		api.Get("/events", console.events.Get)

		todos := api.Group("/todos", middleware.RequireRunning(console.runtime, todosUnavailableMessage))
		todos.Get("", handler.ResponseHandler(console.todos.List))
		todos.Post("", handler.BodyHandler(console.todos.Create, handler.WithUnmarshalMessage(requestUnparsableMessage)))
		todos.Get("/completed", handler.ResponseHandler(console.todos.ListCompleted))
		todos.Patch("/:id", handler.BodyHandler(console.todos.Update, handler.WithUnmarshalMessage(requestUnparsableMessage)))

		todoTypes := api.Group("/todo-types", middleware.RequireRunning(console.runtime, typesUnavailableMessage))
		todoTypes.Get("", handler.ResponseHandler(console.todoTypes.List))
		todoTypes.Post("", handler.BodyHandler(console.todoTypes.Create, handler.WithUnmarshalMessage(requestUnparsableMessage)))
		todoTypes.Patch("/:id", handler.BodyHandler(console.todoTypes.Update, handler.WithUnmarshalMessage(requestUnparsableMessage)))
		todoTypes.Delete("/:id", handler.ResponseHandler(console.todoTypes.Delete))
	}

	settings := app.Group("/settings/api", middleware.SameOrigin)
	{
		settings.Get("/config", handler.ResponseHandler(console.settings.Get))
		settings.Put("/config", handler.BodyHandler(console.settings.Put, handler.WithUnmarshalMessage("設定內容無法解析")))
		settings.Post("/apply", handler.ResponseHandler(console.settings.Apply))
	}

	app.All("/mcp", console.mcp.Serve)
}
