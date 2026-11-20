// Package routers registers the HTTP routes.
package routers

import (
	"telebrain/controllers/middleware"
	settingsctrl "telebrain/controllers/settings"
	statusctrl "telebrain/controllers/status"

	"github.com/gofiber/fiber/v2"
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
	app.Get("/api/status", console.status.Get)
	app.Get("/settings/api/config", console.settings.Get)
	app.Put("/settings/api/config", console.settings.Put)
	app.Post("/settings/api/apply", console.settings.Apply)
}
