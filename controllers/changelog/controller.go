// Package changelog serves the release notes of the console.
package changelog

import (
	"telebrain/controllers/handler"
	domain "telebrain/domain/changelog"
)

// Controller handles GET /api/changelog.
type Controller struct {
	version  func() string
	markdown func() string
}

// NewController creates the controller; version is the running build and markdown the text of the CHANGELOG file.
func NewController(version, markdown func() string) *Controller {
	return &Controller{version: version, markdown: markdown}
}

// Response is the body of GET /api/changelog.
type Response struct {
	CurrentVersion string           `json:"current_version"`
	Releases       []domain.Release `json:"releases"`
}

// Get returns the running version and the released versions, newest first.
func (controller *Controller) Get(*handler.EmptyRequest) (Response, error) {
	return Response{CurrentVersion: controller.version(), Releases: domain.Parse(controller.markdown())}, nil
}
