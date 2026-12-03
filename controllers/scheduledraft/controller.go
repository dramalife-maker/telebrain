// Package scheduledraft serves the schedule draft of the console.
package scheduledraft

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	appdraft "telebrain/application/scheduledraft"
	"telebrain/controllers/handler"
	"telebrain/domain/schedule"

	errorpkg "pkg/error"
)

// Controller handles POST /api/schedules/draft.
type Controller struct {
	draft *appdraft.DraftSchedule
}

// NewController creates the controller.
func NewController(draft *appdraft.DraftSchedule) *Controller { return &Controller{draft: draft} }

// Request is the body of POST /api/schedules/draft.
type Request struct {
	Sentence *string `json:"sentence"`
}

// Draft is the schedule as it would be stored.
type Draft struct {
	Title           string  `json:"title"`
	Kind            string  `json:"kind"`
	Prompt          string  `json:"prompt"`
	IsRecurring     bool    `json:"is_recurring"`
	Cron            string  `json:"cron"`
	Sphere          string  `json:"sphere"`
	ChatID          string  `json:"chat_id"`
	MessageThreadID *string `json:"message_thread_id"`
	AgentType       *string `json:"agent_type"`
	Project         *string `json:"project"`
	AgentModel      *string `json:"agent_model"`
	NextRun         string  `json:"next_run"`
}

// Response is the body of a successful draft.
type Response struct {
	OK    bool  `json:"ok"`
	Draft Draft `json:"draft"`
}

// Post drafts a schedule from the sentence; nothing is stored.
func (controller *Controller) Post(req *handler.BodyRequest[Request]) error {
	if req.Body.Sentence == nil {
		return errorpkg.ErrInvalidParameter.Err().WithMessage("請提供 sentence")
	}
	result, err := controller.draft.Handle(req.Ctx.Context(), *req.Body.Sentence)
	if err != nil {
		return failure(err, controller.draft.AssistantName(req.Ctx.Context()))
	}
	stored := result.Draft
	draft := Draft{
		Title: stored.Title, Kind: stored.Kind, Prompt: stored.Prompt, IsRecurring: stored.IsRecurring, Cron: stored.Cron,
		Sphere: stored.Sphere, ChatID: strconv.FormatInt(stored.ChatID, 10), AgentType: stored.AgentType, Project: result.Project,
		NextRun: schedule.UTCText(stored.NextRun),
	}
	if stored.ThreadID != nil {
		thread := strconv.FormatInt(*stored.ThreadID, 10)
		draft.MessageThreadID = &thread
	}
	return req.Ctx.JSON(Response{OK: true, Draft: draft})
}

// statuses is the HTTP status of each way a draft can fail.
var statuses = map[appdraft.FailureKind]int{
	appdraft.BadInput:   http.StatusBadRequest,
	appdraft.NotReady:   http.StatusServiceUnavailable,
	appdraft.Busy:       http.StatusConflict,
	appdraft.Declined:   http.StatusUnprocessableEntity,
	appdraft.Failed:     http.StatusBadGateway,
	appdraft.TimedOut:   http.StatusGatewayTimeout,
	appdraft.Unreadable: http.StatusInternalServerError,
}

// failure answers a failed draft with its own status and text; the cause goes to the log only.
func failure(err error, assistantName string) error {
	var failed *appdraft.Failure
	if !errors.As(err, &failed) {
		slog.Error("could not draft the schedule", "error", err)
		return errorpkg.ErrUnknown.Err().WithMessage("%s執行失敗", assistantName).WithCause(err)
	}
	if failed.Cause != nil {
		slog.Error(failed.Message, "error", failed.Cause)
	}
	answer := errorpkg.ErrUnknown.Err().WithMessage("%s", failed.Message)
	answer.StatusCode = statuses[failed.Kind]
	return answer
}
