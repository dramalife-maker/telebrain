package routers

import (
	"io/fs"
	"strings"

	"telebrain/controllers/handler"
	"telebrain/controllers/middleware"
	miniappctrl "telebrain/controllers/miniapp"
	viewsctrl "telebrain/controllers/views"

	"github.com/gofiber/fiber/v3"
)

// MiniApp registers the routes of the Mini App listener: its static files and an allowlist of the console API under
// /mini/api, each served by the handler of its console route. A route that is not listed here does not exist on that
// listener (routers/miniapp_test.go lists them all).
type MiniApp struct {
	console *Console
	files   fs.FS
}

// NewMiniApp creates the route set over the console controllers; files is rooted at the views directory.
func NewMiniApp(console *Console, files fs.FS) *MiniApp {
	return &MiniApp{console: console, files: files}
}

// Register installs the guards of controller and every route of the Mini App on app.
func (miniApp *MiniApp) Register(app *fiber.App, controller *miniappctrl.Controller) {
	controller.Install(app)
	controller.API(app, miniApp.registerAPI)
	miniApp.registerStatic(app)
	controller.NotFound(app)
}

// registerAPI installs the allowlisted routes under /mini/api.
func (miniApp *MiniApp) registerAPI(router fiber.Router) {
	console := miniApp.console
	console.registerTodoRoutes(router)
	console.registerInboxRoutes(router)

	todoTypes := router.Group("/todo-types", middleware.RequireRunning(console.runtime, typesUnavailableMessage))
	todoTypes.Get("", handler.ResponseHandler(console.todoTypes.List))

	calendar := router.Group("/calendar", middleware.RequireRunning(console.runtime, todosUnavailableMessage))
	calendar.Get("", handler.QueryHandler(console.extras.Calendar.Get))

	memories := router.Group("/memories", middleware.RequireRunning(console.runtime, memoryUnavailableMessage))
	memories.Get("", handler.ResponseHandler(console.memories.List))
	memories.Get("/tags", handler.ResponseHandler(console.memories.Tags))
}

// registerStatic installs the page at /, the files of views/mini under /mini and the shared scripts under /shared.
func (miniApp *MiniApp) registerStatic(app *fiber.App) {
	mini := viewsctrl.NewController(subtree(miniApp.files, "mini"))
	shared := viewsctrl.NewController(subtree(miniApp.files, "js/shared"))
	app.Get("/", mini.Page)
	app.Get("/mini/*", func(ctx fiber.Ctx) error {
		if strings.HasPrefix(ctx.Params("*"), "api/") {
			return fiber.ErrNotFound
		}
		return mini.Asset(ctx)
	})
	app.Get("/shared/*", shared.Asset)
}

// subtree is the folder of files; a folder that does not exist reads as empty.
func subtree(files fs.FS, folder string) fs.FS {
	sub, err := fs.Sub(files, folder)
	if err != nil {
		return emptyFS{}
	}
	return sub
}

type emptyFS struct{}

func (emptyFS) Open(string) (fs.File, error) { return nil, fs.ErrNotExist }
