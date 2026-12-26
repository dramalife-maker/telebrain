package studio

import (
	"errors"

	"telebrain/controllers/handler"
	"telebrain/domain/studio"

	errorpkg "pkg/error"
)

// Decision is a question that waits for the owner; ID is the id of the question, not of its task.
type Decision struct {
	ID         int64  `json:"id"`
	StudioID   int64  `json:"studio_id"`
	StudioName string `json:"studio_name"`
	TaskID     int64  `json:"task_id"`
	TaskTitle  string `json:"task_title"`
	Question   string `json:"question"`
	AskedAt    string `json:"asked_at"`
}

// DecisionsResponse is the body of GET /api/studio-decisions: the decision asked first at the top.
type DecisionsResponse struct {
	Decisions []Decision `json:"decisions"`
}

// DecisionResponse is the body of GET /api/studio-decisions/{id}. An option is answered by its place in Options,
// counted from 0; Task is what the task was given to do.
type DecisionResponse struct {
	Decision Decision        `json:"decision"`
	Options  []studio.Option `json:"options"`
	Task     string          `json:"task"`
	Steps    []studio.Step   `json:"steps"`
}

// DecisionAnswerRequest is the body of POST /api/studio-decisions/{id}/answer: an option counted from 0 or the owner's
// own words, one of them.
type DecisionAnswerRequest struct {
	Option *int    `json:"option"`
	Text   *string `json:"text"`
}

// DecisionAnswerResponse answers POST /api/studio-decisions/{id}/answer.
type DecisionAnswerResponse struct {
	OK bool `json:"ok"`
}

// Decisions returns the decisions that wait for the owner.
func (controller *Controller) Decisions(req *handler.EmptyRequest) (DecisionsResponse, error) {
	waiting, err := controller.decisions.List(req.Ctx.Context())
	if err != nil {
		return DecisionsResponse{}, describeDecision(err, "讀取工作室的決定失敗")
	}
	response := DecisionsResponse{Decisions: make([]Decision, 0, len(waiting))}
	for _, decision := range waiting {
		response.Decisions = append(response.Decisions, newDecision(decision))
	}
	return response, nil
}

// Decision returns one decision that waits with its options and its task.
func (controller *Controller) Decision(req *handler.EmptyRequest) (DecisionResponse, error) {
	id, err := idParameter(req.Ctx, "id")
	if err != nil {
		return DecisionResponse{}, err
	}
	decision, err := controller.decisions.Get(req.Ctx.Context(), id)
	if err != nil {
		return DecisionResponse{}, describeDecision(err, "讀取這項決定失敗")
	}
	return DecisionResponse{Decision: newDecision(decision), Options: decision.Task.Options, Task: decision.Task.TaskText, Steps: decision.Task.Steps}, nil
}

// AnswerDecision answers one decision and no other question of its task.
func (controller *Controller) AnswerDecision(req *handler.BodyRequest[DecisionAnswerRequest]) error {
	id, err := idParameter(req.Ctx, "id")
	if err != nil {
		return err
	}
	if (req.Body.Option == nil) == (req.Body.Text == nil) {
		return errorpkg.ErrInvalidParameter.Err().WithMessage("option 和 text 要給一個，而且只能給一個")
	}
	answer := studio.DecisionAnswer{Option: req.Body.Option}
	if req.Body.Text != nil {
		answer.Text = *req.Body.Text
	}
	if _, err := controller.manage.AnswerDecision(req.Ctx.Context(), id, answer); err != nil {
		return describeDecision(err, "回答失敗")
	}
	return req.Ctx.JSON(DecisionAnswerResponse{OK: true})
}

func newDecision(decision studio.Decision) Decision {
	return Decision{
		ID: decision.ID, StudioID: decision.Task.StudioID, StudioName: decision.StudioName, TaskID: decision.Task.ID, TaskTitle: decision.Task.Title,
		Question: decision.Task.Question, AskedAt: rfc3339(decision.AskedAt),
	}
}

// describeDecision is describe for a decision that may have been handled or never existed.
func describeDecision(err error, failedMessage string) error {
	switch {
	case errors.Is(err, studio.ErrDecisionHandled):
		return conflict("%s", err.Error())
	case errors.Is(err, studio.ErrNotFound):
		return errorpkg.ErrNotFound.Err().WithMessage("找不到這項決定")
	default:
		return describe(err, failedMessage)
	}
}
