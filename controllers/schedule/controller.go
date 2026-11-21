// Package schedule serves the schedule API of the console.
package schedule

import (
	"errors"
	"log/slog"
	"strconv"

	scheduling "telebrain/application/schedule"
	"telebrain/application/schedule/command"
	"telebrain/application/schedule/query"
	"telebrain/controllers/handler"
	"telebrain/controllers/schedule/dto"
	"telebrain/domain/schedule"

	errorpkg "pkg/error"

	"github.com/gofiber/fiber/v3"
)

// Controller handles /api/schedules and its sub routes.
type Controller struct {
	list           *query.ListSchedules
	get            *query.GetSchedule
	preview        *query.PreviewRule
	createSchedule *command.CreateSchedule
	replace        *command.ReplaceSchedule
	deleteSchedule *command.DeleteSchedule
	pause          *command.PauseSchedule
	resume         *command.ResumeSchedule
}

// NewController creates the controller.
func NewController(
	list *query.ListSchedules,
	get *query.GetSchedule,
	preview *query.PreviewRule,
	createSchedule *command.CreateSchedule,
	replace *command.ReplaceSchedule,
	deleteSchedule *command.DeleteSchedule,
	pause *command.PauseSchedule,
	resume *command.ResumeSchedule,
) *Controller {
	return &Controller{
		list: list, get: get, preview: preview, createSchedule: createSchedule, replace: replace,
		deleteSchedule: deleteSchedule, pause: pause, resume: resume,
	}
}

// List returns the schedules, optionally filtered by status.
func (controller *Controller) List(req *handler.QueryRequest[dto.ListQuery]) (dto.ListResponse, error) {
	rows, err := controller.list.Handle(req.Ctx.Context(), req.Query.Status)
	if err != nil {
		return dto.ListResponse{}, failure(err, "列出排程失敗")
	}
	summaries := make([]dto.Summary, 0, len(rows))
	for _, row := range rows {
		summaries = append(summaries, dto.NewSummary(row))
	}
	return dto.ListResponse{OK: true, Schedules: summaries}, nil
}

// Get returns one schedule.
func (controller *Controller) Get(req *handler.EmptyRequest) (dto.GetResponse, error) {
	id, err := idParameter(req.Ctx)
	if err != nil {
		return dto.GetResponse{}, err
	}
	row, err := controller.get.Handle(req.Ctx.Context(), id)
	if err != nil {
		return dto.GetResponse{}, failure(err, "讀取排程失敗")
	}
	return dto.GetResponse{OK: true, Schedule: dto.NewSchedule(row)}, nil
}

// Create validates and stores a schedule; the chat must be one the settings allow.
func (controller *Controller) Create(req *handler.BodyRequest[dto.CreateRequest]) error {
	id, err := controller.createSchedule.Handle(req.Ctx.Context(), req.Body.NewInput(), true)
	if err != nil {
		return failure(err, "建立排程失敗")
	}
	row, err := controller.get.Handle(req.Ctx.Context(), id)
	if err != nil {
		return failure(err, "讀取新排程失敗")
	}
	return req.Ctx.Status(fiber.StatusCreated).JSON(dto.GetResponse{OK: true, Schedule: dto.NewSchedule(row)})
}

// Preview answers when a rule would first run.
func (controller *Controller) Preview(req *handler.BodyRequest[dto.PreviewRequest]) (err error) {
	if req.Body.Cron == nil || req.Body.IsRecurring == nil {
		return errorpkg.ErrInvalidParameter.Err().WithMessage("請提供 cron 與 is_recurring")
	}
	next, err := controller.preview.Handle(req.Ctx.Context(), *req.Body.Cron, *req.Body.IsRecurring)
	if err != nil {
		return failure(err, "預覽排程失敗")
	}
	return req.Ctx.JSON(dto.PreviewResponse{OK: true, NextRun: schedule.UTCText(next)})
}

// Update rewrites an active schedule.
func (controller *Controller) Update(req *handler.BodyRequest[dto.UpdateRequest]) error {
	id, err := idParameter(req.Ctx)
	if err != nil {
		return err
	}
	body := req.Body
	input := command.ReplaceInput{
		ID: id, Title: body.Title, Prompt: body.Prompt, Sphere: body.Sphere, ChatID: body.ChatID, ThreadID: body.ThreadID,
		Cron: body.Cron, IsRecurring: body.IsRecurring,
	}
	if body.Agent != nil {
		input.Agent = &command.ReplaceAgent{AgentType: body.Agent.AgentType, AgentModel: body.Agent.AgentModel, ProjectID: body.Agent.ProjectID}
	}
	if err := controller.replace.Handle(req.Ctx.Context(), input); err != nil {
		return failure(err, "更新排程失敗", "排程已結束，無法編輯")
	}
	return req.Ctx.JSON(dto.OKResponse{OK: true})
}

// Delete removes a schedule of any status.
func (controller *Controller) Delete(req *handler.EmptyRequest) (dto.OKResponse, error) {
	id, err := idParameter(req.Ctx)
	if err != nil {
		return dto.OKResponse{}, err
	}
	deleted, err := controller.deleteSchedule.Handle(req.Ctx.Context(), id)
	if err != nil {
		return dto.OKResponse{}, failure(err, "刪除排程失敗")
	}
	if !deleted {
		return dto.OKResponse{}, notFound()
	}
	return dto.OKResponse{OK: true}, nil
}

// Pause holds an active schedule; pausing a paused one is not an error.
func (controller *Controller) Pause(req *handler.EmptyRequest) (dto.OKResponse, error) {
	id, err := idParameter(req.Ctx)
	if err != nil {
		return dto.OKResponse{}, err
	}
	result, err := controller.pause.Handle(req.Ctx.Context(), id)
	switch {
	case err != nil:
		return dto.OKResponse{}, failure(err, "暫停排程失敗")
	case result == schedule.PauseOfMissing:
		return dto.OKResponse{}, notFound()
	case result == schedule.PauseOfFinished:
		return dto.OKResponse{}, errorpkg.ErrInvalidParameter.Err().WithMessage("排程已結束，無法暫停")
	}
	return dto.OKResponse{OK: true}, nil
}

// Resume releases a paused schedule and answers with its next run.
func (controller *Controller) Resume(req *handler.EmptyRequest) (dto.ResumeResponse, error) {
	id, err := idParameter(req.Ctx)
	if err != nil {
		return dto.ResumeResponse{}, err
	}
	result, err := controller.resume.Handle(req.Ctx.Context(), id)
	if err != nil {
		return dto.ResumeResponse{}, failure(err, "恢復排程失敗")
	}
	switch result.Kind {
	case schedule.ResumeOfMissing:
		return dto.ResumeResponse{}, notFound()
	case schedule.ResumeOfFinished:
		return dto.ResumeResponse{}, errorpkg.ErrInvalidParameter.Err().WithMessage("排程已結束，無法恢復")
	case schedule.ResumeExpired:
		return dto.ResumeResponse{}, errorpkg.ErrInvalidParameter.Err().WithMessage("%s", schedule.ExpiredMessage)
	case schedule.ResumeBadRule:
		return dto.ResumeResponse{}, errorpkg.ErrInvalidParameter.Err().WithMessage("%s", result.Message)
	}
	response := dto.ResumeResponse{OK: true}
	if result.Next != nil {
		text := schedule.UTCText(*result.Next)
		response.NextRun = &text
	}
	return response, nil
}

func idParameter(ctx fiber.Ctx) (int64, error) {
	id, err := strconv.ParseInt(ctx.Params("id"), 10, 64)
	if err != nil {
		return 0, errorpkg.ErrInvalidParameter.Err().WithMessage("id 須為整數")
	}
	return id, nil
}

func notFound() error { return errorpkg.ErrNotFound.Err().WithMessage("排程不存在") }

// failure maps an application failure to the error the console shows: a rejected input keeps its own text, a
// missing schedule is 404, and anything unexpected answers failedMessage with the cause only in the log.
// finishedMessage, when given, is what an action on a finished schedule answers.
func failure(err error, failedMessage string, finishedMessage ...string) error {
	var (
		ruleErr     *schedule.RuleError
		notFoundErr *schedule.NotFoundError
		finishedErr *schedule.FinishedError
		invalid     *scheduling.InvalidSettingsError
	)
	switch {
	case errors.As(err, &ruleErr), errors.As(err, &invalid), errors.Is(err, scheduling.ErrSetupIncomplete):
		return errorpkg.ErrInvalidParameter.Err().WithMessage("%s", err.Error())
	case errors.As(err, &notFoundErr):
		return notFound()
	case errors.As(err, &finishedErr):
		message := "排程已結束"
		if len(finishedMessage) > 0 {
			message = finishedMessage[0]
		}
		return errorpkg.ErrInvalidParameter.Err().WithMessage("%s", message)
	case errors.Is(err, schedule.ErrNothingToChange):
		return errorpkg.ErrInvalidParameter.Err().WithMessage("沒有帶任何要改的欄位")
	default:
		slog.Error(failedMessage, "error", err)
		return errorpkg.ErrUnknown.Err().WithMessage("%s", failedMessage).WithCause(err)
	}
}
