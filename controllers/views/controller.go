// Package views serves the embedded console front end.
package views

import (
	"io/fs"
	"mime"
	"path"
	"strings"

	"github.com/gofiber/fiber/v3"
)

const noCache = "no-cache"

// Controller serves index.html at / and /settings and the other files under /static/.
type Controller struct {
	files fs.FS
}

// NewController creates the controller over files rooted at the front end directory.
func NewController(files fs.FS) *Controller {
	return &Controller{files: files}
}

// Page answers with index.html.
func (controller *Controller) Page(ctx fiber.Ctx) error {
	return controller.send(ctx, "index.html")
}

// Asset answers with the file named by the wildcard of /static/*; a missing file, a directory and a path
// that leaves the directory are 404.
func (controller *Controller) Asset(ctx fiber.Ctx) error {
	name := ctx.Params("*")
	if strings.Contains(name, "..") || strings.Contains(name, `\`) || !fs.ValidPath(name) {
		return controller.notFound(ctx)
	}
	return controller.send(ctx, name)
}

func (controller *Controller) send(ctx fiber.Ctx, name string) error {
	content, err := fs.ReadFile(controller.files, name)
	if err != nil {
		return controller.notFound(ctx)
	}
	ctx.Set(fiber.HeaderCacheControl, noCache)
	ctx.Set(fiber.HeaderContentType, contentType(name))
	return ctx.Send(content)
}

func (controller *Controller) notFound(ctx fiber.Ctx) error {
	ctx.Set(fiber.HeaderCacheControl, noCache)
	return ctx.Status(fiber.StatusNotFound).SendString("not found")
}

// contentType is the type of a file by extension; the common front end types do not depend on the system registry.
func contentType(name string) string {
	switch path.Ext(name) {
	case ".html":
		return "text/html; charset=utf-8"
	case ".js":
		return "text/javascript; charset=utf-8"
	case ".css":
		return "text/css"
	case ".json":
		return "application/json"
	case ".svg":
		return "image/svg+xml"
	}
	if kind := mime.TypeByExtension(path.Ext(name)); kind != "" {
		return kind
	}
	return "application/octet-stream"
}
