package inbox

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"telebrain/application/inbox/command"
	"telebrain/controllers/handler"
	domain "telebrain/domain/inbox"

	"github.com/gofiber/fiber/v3"
)

// Texts of the answers of the tracking routes.
const (
	textNotTracked    = "這則建議不在追蹤中"
	textTrackUnavail  = "服務未就緒，無法修改追蹤"
	textNudgeUnavail  = "服務未就緒，無法擬催促訊息"
	textNudgeNotDrawn = "擬催促訊息失敗，請稍後再試"
)

// trackingFieldNames names the fields of an AdviceTracking.Clean error as the owner sees them.
var trackingFieldNames = strings.NewReplacer("tracking.waiting_on", "等誰", "tracking.waiting_for", "等什麼", "tracking.due_date", "期限")

// NudgeDrafter drafts the nudge of an open tracked advice: the prefixed text, or a domain.AutoDraftRefusal holding a
// draft the automatic draft check refused.
type NudgeDrafter interface {
	DraftNudge(ctx context.Context, id int64) (string, error)
}

// WithTracking serves POST /api/inbox/advice/{id}/tracking with save and POST /api/inbox/advice/{id}/nudge with
// nudges, and returns the controller.
func (controller *Controller) WithTracking(save *command.SaveAdviceTracking, nudges NudgeDrafter) *Controller {
	controller.saveTracking = save
	controller.nudges = nudges
	return controller
}

// TrackingResponse is the tracking of a tracked advice as the owner edits it; DueDate is null without one.
type TrackingResponse struct {
	WaitingOn  string  `json:"waiting_on"`
	WaitingFor string  `json:"waiting_for"`
	DueDate    *string `json:"due_date"`
	Since      string  `json:"since"`
}

func trackingResponse(tracking *domain.AdviceTracking) *TrackingResponse {
	if tracking == nil {
		return nil
	}
	response := &TrackingResponse{WaitingOn: tracking.WaitingOn, WaitingFor: tracking.WaitingFor, Since: tracking.Since}
	if tracking.DueDate != "" {
		due := tracking.DueDate
		response.DueDate = &due
	}
	return response
}

// SaveTracking is POST /api/inbox/advice/{id}/tracking: whom and what an open tracked advice waits for, and its due
// date, which is YYYY-MM-DD, empty or null.
func (controller *Controller) SaveTracking(req *handler.EmptyRequest) error {
	ctx := req.Ctx
	if ok, err := controller.ready(ctx); !ok {
		return err
	}
	if controller.saveTracking == nil {
		return refuse(ctx, fiber.StatusServiceUnavailable, textTrackUnavail)
	}
	id, valid := candidateID(ctx)
	if !valid {
		return refuse(ctx, fiber.StatusNotFound, textAdviceNotFound)
	}
	var body struct {
		WaitingOn  string  `json:"waiting_on"`
		WaitingFor string  `json:"waiting_for"`
		DueDate    *string `json:"due_date"`
	}
	if err := json.Unmarshal(ctx.Req().Body(), &body); err != nil {
		return refuse(ctx, fiber.StatusBadRequest, textBadRequest)
	}
	input := command.AdviceTrackingInput{WaitingOn: body.WaitingOn, WaitingFor: body.WaitingFor}
	if body.DueDate != nil {
		input.DueDate = *body.DueDate
	}
	saved, err := controller.saveTracking.Handle(ctx.Context(), id, input)
	switch {
	case err == nil:
		return ctx.JSON(fiber.Map{"ok": true, "tracking": trackingResponse(&saved)})
	case errors.Is(err, domain.ErrAdviceTracking):
		return refuse(ctx, fiber.StatusBadRequest, trackingFieldNames.Replace(strings.TrimPrefix(err.Error(), domain.ErrAdviceTracking.Error()+": ")))
	case errors.Is(err, domain.ErrAdviceNotFound):
		return refuse(ctx, fiber.StatusNotFound, textAdviceNotFound)
	case errors.Is(err, domain.ErrAdviceInvalidState):
		return refuse(ctx, fiber.StatusBadRequest, textNotTracked)
	default:
		return refuse(ctx, fiber.StatusInternalServerError, err.Error())
	}
}

// Nudge is POST /api/inbox/advice/{id}/nudge: the nudge draft of an open tracked advice, for the owner to edit and send
// with the send action. A draft the automatic draft check refused comes with refusal, the reason in words.
func (controller *Controller) Nudge(req *handler.EmptyRequest) error {
	ctx := req.Ctx
	if ok, err := controller.ready(ctx); !ok {
		return err
	}
	if controller.nudges == nil {
		return refuse(ctx, fiber.StatusServiceUnavailable, textNudgeUnavail)
	}
	id, valid := candidateID(ctx)
	if !valid {
		return refuse(ctx, fiber.StatusNotFound, textAdviceNotFound)
	}
	draft, err := controller.nudges.DraftNudge(ctx.Context(), id)
	var refusal domain.AutoDraftRefusal
	switch {
	case err == nil:
		return ctx.JSON(fiber.Map{"ok": true, "draft": draft})
	case errors.As(err, &refusal):
		return ctx.JSON(fiber.Map{"ok": true, "draft": refusal.Draft, "refusal": refusal.Error()})
	case errors.Is(err, domain.ErrAdviceNotFound):
		return refuse(ctx, fiber.StatusNotFound, textAdviceNotFound)
	case errors.Is(err, domain.ErrAdviceInvalidState):
		return refuse(ctx, fiber.StatusBadRequest, textNotTracked)
	default:
		return refuse(ctx, fiber.StatusBadGateway, textNudgeNotDrawn)
	}
}
