// Package project serves the project API of the console.
package project

import (
	"log/slog"
	"strconv"

	"telebrain/application/project/command"
	"telebrain/application/project/query"
	"telebrain/controllers/handler"
	"telebrain/controllers/project/dto"
	"telebrain/domain/project"

	errorpkg "pkg/error"

	"github.com/gofiber/fiber/v3"
)

// Controller handles /api/projects and /api/projects/{id}.
type Controller struct {
	list          *query.ListProjects
	createProject *command.CreateProject
	updateProject *command.UpdateProject
	deleteProject *command.DeleteProject
}

// NewController creates the controller.
func NewController(
	list *query.ListProjects,
	createProject *command.CreateProject,
	updateProject *command.UpdateProject,
	deleteProject *command.DeleteProject,
) *Controller {
	return &Controller{list: list, createProject: createProject, updateProject: updateProject, deleteProject: deleteProject}
}

// List returns every project, enabled or not.
func (controller *Controller) List(req *handler.EmptyRequest) (dto.ListResponse, error) {
	projects, err := controller.list.Handle(req.Ctx.Context())
	if err != nil {
		return dto.ListResponse{}, describe(err, "列出專案失敗")
	}
	return dto.NewListResponse(projects), nil
}

// Create registers a project.
func (controller *Controller) Create(req *handler.BodyRequest[dto.WriteRequest]) error {
	id, err := controller.createProject.Handle(req.Ctx.Context(), req.Body.Draft())
	if err != nil {
		return describeWrite(err)
	}
	return req.Ctx.JSON(dto.CreateResponse{OK: true, ID: id})
}

// Update replaces the fields of the project of the id path parameter.
func (controller *Controller) Update(req *handler.BodyRequest[dto.WriteRequest]) error {
	id, err := idParameter(req.Ctx)
	if err != nil {
		return err
	}
	if err := controller.updateProject.Handle(req.Ctx.Context(), id, req.Body.Draft()); err != nil {
		return describeWrite(err)
	}
	return req.Ctx.JSON(dto.OKResponse{OK: true})
}

// Delete removes the project of the id path parameter.
func (controller *Controller) Delete(req *handler.EmptyRequest) (dto.OKResponse, error) {
	id, err := idParameter(req.Ctx)
	if err != nil {
		return dto.OKResponse{}, err
	}
	if err := controller.deleteProject.Handle(req.Ctx.Context(), id); err != nil {
		return dto.OKResponse{}, describeWrite(err)
	}
	return dto.OKResponse{OK: true}, nil
}

func idParameter(ctx fiber.Ctx) (int64, error) {
	id, err := strconv.ParseInt(ctx.Params("id"), 10, 64)
	if err != nil {
		return 0, errorpkg.ErrInvalidParameter.Err().WithMessage("id 須為整數")
	}
	return id, nil
}

// describe maps a list failure to the error the console shows: anything unexpected answers failedMessage.
func describe(err error, failedMessage string) error {
	slog.Error(failedMessage, "error", err)
	return errorpkg.ErrUnknown.Err().WithMessage("%s", failedMessage).WithCause(err)
}

// describeWrite maps a write failure to the error the console shows: 404 when the project does not exist, 400
// with the failure text otherwise, unexpected failures included.
func describeWrite(err error) error {
	if project.IsNotFound(err) {
		return errorpkg.ErrNotFound.Err().WithMessage("%s", err.Error())
	}
	return errorpkg.ErrInvalidParameter.Err().WithMessage("%s", err.Error())
}
