// Package project serves the project API of the console.
package project

import (
	"errors"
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
		return describe(err, "新增專案失敗")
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
		return describe(err, "更新專案失敗")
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
		return dto.OKResponse{}, describe(err, "刪除專案失敗")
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

// describe maps an application failure to the error the console shows: a project failure keeps its own text
// (404 when the project does not exist, 400 otherwise); anything else answers failedMessage.
func describe(err error, failedMessage string) error {
	var projectErr *project.Error
	switch {
	case project.IsNotFound(err):
		return errorpkg.ErrNotFound.Err().WithMessage("%s", err.Error())
	case errors.As(err, &projectErr):
		return errorpkg.ErrInvalidParameter.Err().WithMessage("%s", err.Error())
	default:
		return errorpkg.ErrUnknown.Err().WithMessage("%s", failedMessage).WithError(err)
	}
}
