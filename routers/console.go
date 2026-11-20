// Package routers registers the HTTP routes.
package routers

import (
	"telebrain/controllers/handler"
	"telebrain/controllers/middleware"
	settingsctrl "telebrain/controllers/settings"
	statusctrl "telebrain/controllers/status"

	"github.com/gofiber/fiber/v3"
)

// Console registers the console and settings routes.
type Console struct {
	settings *settingsctrl.Controller
	status   *statusctrl.Controller
}

// NewConsole creates the route set.
func NewConsole(settings *settingsctrl.Controller, status *statusctrl.Controller) *Console {
	return &Console{settings: settings, status: status}
}

// Register installs the same-origin guard and every route on app.
func (console *Console) Register(app *fiber.App) {
	app.Use(middleware.SameOrigin)
	app.Get("/api/status", handler.ResponseHandler(console.status.Get))

	settings := app.Group("/settings/api")
	{
		settings.Get("/config", handler.ResponseHandler(console.settings.Get))
		settings.Put("/config", handler.BodyHandler(console.settings.Put, handler.WithUnmarshalMessage("設定內容無法解析")))
		settings.Post("/apply", handler.ResponseHandler(console.settings.Apply))
	}
}
