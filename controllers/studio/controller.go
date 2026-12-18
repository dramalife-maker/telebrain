// Package studio serves the studios API of the console.
package studio

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"telebrain/application/studio/command"
	"telebrain/application/studio/query"
	"telebrain/controllers/handler"
	domainagent "telebrain/domain/agent"
	"telebrain/domain/studio"

	errorpkg "pkg/error"
	"pkg/taipei"

	"github.com/gofiber/fiber/v3"
)

// Controller handles /api/studios and /api/studio-sessions.
type Controller struct {
	list   *query.ListStudios
	get    *query.GetStudio
	manage *command.ManageStudios
}

// NewController creates the controller.
func NewController(list *query.ListStudios, get *query.GetStudio, manage *command.ManageStudios) *Controller {
	return &Controller{list: list, get: get, manage: manage}
}

// Studio is a studio of the list. State is idle, working or stuck; NeedsDecision counts the reports that ask for a
// decision and have not been opened. ProviderID is null for a studio that was made before the provider was kept.
type Studio struct {
	ID            int64   `json:"id"`
	Name          string  `json:"name"`
	Purpose       string  `json:"purpose"`
	ProviderID    *int64  `json:"provider_id"`
	ProjectIDs    []int64 `json:"project_ids"`
	WindowModel   string  `json:"window_model"`
	WindowEffort  string  `json:"window_effort"`
	State         string  `json:"state"`
	Running       int     `json:"running_sessions"`
	NeedsDecision int     `json:"needs_decision"`
	CreatedAt     string  `json:"created_at"`
}

// ListResponse is the body of GET /api/studios.
type ListResponse struct {
	Studios []Studio `json:"studios"`
}

// LastEvent is the newest event of a session.
type LastEvent struct {
	Kind    string `json:"kind"`
	Summary string `json:"summary"`
	At      string `json:"at"`
}

// Session is a session card. EndedAt and LastEvent are null while there is nothing to show.
type Session struct {
	ID        int64      `json:"id"`
	Role      string     `json:"role"`
	ParentID  *int64     `json:"parent_id"`
	Task      string     `json:"task"`
	Model     string     `json:"model"`
	Effort    string     `json:"effort"`
	Status    string     `json:"status"`
	Running   bool       `json:"running"`
	StartedAt string     `json:"started_at"`
	EndedAt   *string    `json:"ended_at"`
	LastEvent *LastEvent `json:"last_event"`
}

// ReportBody is what a window handed in; every field is the text it gave.
type ReportBody struct {
	Conclusion    string   `json:"conclusion"`
	Summary       string   `json:"summary"`
	Blocker       string   `json:"blocker"`
	NeedsDecision bool     `json:"needs_decision"`
	Evidence      []string `json:"evidence"`
}

// Report is a report event of the studio. Report is null when the stored text cannot be read; ReadAt is null until the
// owner opens it.
type Report struct {
	ID            int64       `json:"id"`
	SessionID     int64       `json:"session_id"`
	Conclusion    string      `json:"conclusion"`
	NeedsDecision bool        `json:"needs_decision"`
	ReadAt        *string     `json:"read_at"`
	CreatedAt     string      `json:"created_at"`
	Report        *ReportBody `json:"report"`
}

// DetailResponse is the body of GET /api/studios/{id}: the sessions of the latest assignment, window first, and the
// reports, newest first.
type DetailResponse struct {
	Studio   Studio    `json:"studio"`
	Sessions []Session `json:"sessions"`
	Reports  []Report  `json:"reports"`
}

// CreateRequest is the body of POST /api/studios.
type CreateRequest struct {
	Name         string  `json:"name"`
	Purpose      string  `json:"purpose"`
	ProviderID   int64   `json:"provider_id"`
	ProjectIDs   []int64 `json:"project_ids"`
	WindowModel  string  `json:"window_model"`
	WindowEffort string  `json:"window_effort"`
}

// UpdateRequest is the body of PATCH /api/studios/{id}; a field that is left out stays as it is.
type UpdateRequest struct {
	Purpose      *string  `json:"purpose"`
	ProviderID   *int64   `json:"provider_id"`
	ProjectIDs   *[]int64 `json:"project_ids"`
	WindowModel  *string  `json:"window_model"`
	WindowEffort *string  `json:"window_effort"`
}

// AssignRequest is the body of POST /api/studios/{id}/assign.
type AssignRequest struct {
	Task string `json:"task"`
}

// OKResponse answers a write that has nothing to return.
type OKResponse struct {
	OK bool `json:"ok"`
}

// CreateResponse answers POST /api/studios.
type CreateResponse struct {
	OK     bool   `json:"ok"`
	Studio Studio `json:"studio"`
}

// AssignResponse answers POST /api/studios/{id}/assign with the window that was opened.
type AssignResponse struct {
	OK        bool  `json:"ok"`
	SessionID int64 `json:"session_id"`
}

// StopResponse answers POST /api/studio-sessions/{id}/stop; Stopped is false when the session had ended already.
type StopResponse struct {
	OK      bool `json:"ok"`
	Stopped bool `json:"stopped"`
}

// List returns the studios.
func (controller *Controller) List(req *handler.EmptyRequest) (ListResponse, error) {
	summaries, err := controller.list.Handle(req.Ctx.Context())
	if err != nil {
		return ListResponse{}, describe(err, "讀取工作室清單失敗")
	}
	response := ListResponse{Studios: make([]Studio, 0, len(summaries))}
	for _, summary := range summaries {
		response.Studios = append(response.Studios, newStudio(summary))
	}
	return response, nil
}

// Get returns one studio with its sessions and reports.
func (controller *Controller) Get(req *handler.EmptyRequest) (DetailResponse, error) {
	id, err := idParameter(req.Ctx, "id")
	if err != nil {
		return DetailResponse{}, err
	}
	detail, err := controller.get.Handle(req.Ctx.Context(), id)
	if err != nil {
		return DetailResponse{}, describe(err, "讀取工作室失敗")
	}
	response := DetailResponse{Studio: newStudio(detail.Summary), Sessions: make([]Session, 0, len(detail.Sessions)), Reports: make([]Report, 0, len(detail.Reports))}
	for _, view := range detail.Sessions {
		response.Sessions = append(response.Sessions, newSession(view))
	}
	for _, view := range detail.Reports {
		response.Reports = append(response.Reports, newReport(view))
	}
	return response, nil
}

// Create adds a studio.
func (controller *Controller) Create(req *handler.BodyRequest[CreateRequest]) error {
	created, err := controller.manage.Create(req.Ctx.Context(), studio.Draft{
		Name: req.Body.Name, Purpose: req.Body.Purpose, ProviderID: req.Body.ProviderID, ProjectIDs: req.Body.ProjectIDs,
		WindowModel: req.Body.WindowModel, WindowEffort: req.Body.WindowEffort,
	})
	if err != nil {
		if created.ID != 0 {
			return errorpkg.ErrUnknown.Err().WithMessage("工作室已建立，但資料夾沒能建立：%v", err).WithCause(err)
		}
		return describe(err, "新增工作室失敗")
	}
	return req.Ctx.JSON(CreateResponse{OK: true, Studio: newStudio(query.Summary{Studio: created, State: studio.StateIdle})})
}

// Update changes a studio; the name stays.
func (controller *Controller) Update(req *handler.BodyRequest[UpdateRequest]) error {
	id, err := idParameter(req.Ctx, "id")
	if err != nil {
		return err
	}
	updated, err := controller.manage.Update(req.Ctx.Context(), id, command.Patch{
		Purpose: req.Body.Purpose, ProviderID: req.Body.ProviderID, WindowModel: req.Body.WindowModel, WindowEffort: req.Body.WindowEffort, ProjectIDs: req.Body.ProjectIDs,
	})
	if err != nil {
		return describe(err, "修改工作室失敗")
	}
	return req.Ctx.JSON(CreateResponse{OK: true, Studio: newStudio(query.Summary{Studio: updated})})
}

// Assign gives the studio a task.
func (controller *Controller) Assign(req *handler.BodyRequest[AssignRequest]) error {
	id, err := idParameter(req.Ctx, "id")
	if err != nil {
		return err
	}
	session, err := controller.manage.Assign(req.Ctx.Context(), id, req.Body.Task)
	if err != nil {
		return describe(err, "指派任務失敗")
	}
	return req.Ctx.JSON(AssignResponse{OK: true, SessionID: session.ID})
}

// MarkRead records that the owner opened a report.
func (controller *Controller) MarkRead(req *handler.EmptyRequest) (OKResponse, error) {
	id, err := idParameter(req.Ctx, "id")
	if err != nil {
		return OKResponse{}, err
	}
	eventID, err := idParameter(req.Ctx, "event")
	if err != nil {
		return OKResponse{}, err
	}
	if err := controller.manage.MarkRead(req.Ctx.Context(), id, eventID); err != nil {
		return OKResponse{}, describe(err, "標記回報已讀失敗")
	}
	return OKResponse{OK: true}, nil
}

// Stop stops a session.
func (controller *Controller) Stop(req *handler.EmptyRequest) (StopResponse, error) {
	id, err := idParameter(req.Ctx, "id")
	if err != nil {
		return StopResponse{}, err
	}
	stopped, err := controller.manage.Stop(req.Ctx.Context(), id)
	if err != nil {
		return StopResponse{}, describe(err, "停止失敗")
	}
	return StopResponse{OK: true, Stopped: stopped}, nil
}

func idParameter(ctx fiber.Ctx, name string) (int64, error) {
	id, err := strconv.ParseInt(ctx.Params(name), 10, 64)
	if err != nil || id < 1 {
		return 0, errorpkg.ErrInvalidParameter.Err().WithMessage("%s 須為正整數", name)
	}
	return id, nil
}

func conflict(format string, arguments ...any) error {
	return errorpkg.ErrInvalidParameter.Err().WithStatus(http.StatusConflict).WithMessage(format, arguments...)
}

// describe maps a failure to the error the console shows; unexpected failures answer failedMessage.
func describe(err error, failedMessage string) error {
	var modelRefused *studio.ModelRefused
	var providerRefused *studio.ProviderRefused
	var reportError *studio.ReportError
	limits := studio.DefaultLimits
	switch {
	case errors.Is(err, studio.ErrName), errors.Is(err, studio.ErrPurpose), errors.Is(err, studio.ErrTask):
		return errorpkg.ErrInvalidParameter.Err().WithMessage("%s", err.Error())
	case errors.Is(err, studio.ErrProviderRequired), errors.Is(err, studio.ErrProjectNotFound):
		return errorpkg.ErrInvalidParameter.Err().WithMessage("%s", err.Error())
	case errors.As(err, &providerRefused):
		return errorpkg.ErrInvalidParameter.Err().WithMessage("%s", providerRefused.Error())
	case errors.Is(err, domainagent.ErrProviderUnusable):
		return conflict("%s", err.Error())
	case errors.As(err, &modelRefused):
		return errorpkg.ErrInvalidParameter.Err().WithMessage("%s", modelRefused.Error())
	case errors.As(err, &reportError):
		return errorpkg.ErrInvalidParameter.Err().WithMessage("%s", reportError.Error())
	case errors.Is(err, studio.ErrNameTaken):
		return conflict("已經有同名的工作室")
	case errors.Is(err, studio.ErrWindowRunning):
		return conflict("這個工作室已有任務在跑，等它結束或先停止它再指派")
	case errors.Is(err, studio.ErrSessionLimit):
		return conflict("已達 session 上限：全部工作室同時最多 %d 個（窗口也算），等一個結束再指派", limits.Sessions)
	case errors.Is(err, studio.ErrWorkerLimit):
		return conflict("已達 worker 上限：每個工作室同時最多 %d 個", limits.WorkersPerStudio)
	case errors.Is(err, studio.ErrNotFound):
		return errorpkg.ErrNotFound.Err().WithMessage("找不到這個工作室或 session")
	case errors.Is(err, studio.ErrNotRunning):
		return errorpkg.ErrServiceUnavailable.Err().WithMessage("%s", studio.ErrNotRunning.Error())
	default:
		slog.Error("studio request failed", "error", err)
		return errorpkg.ErrUnknown.Err().WithMessage("%s", failedMessage).WithCause(err)
	}
}

func newStudio(summary query.Summary) Studio {
	return Studio{
		ID: summary.ID, Name: summary.Name, Purpose: summary.Purpose, ProviderID: summary.ProviderID, ProjectIDs: nonNilIDs(summary.ProjectIDs),
		WindowModel: summary.WindowModel, WindowEffort: summary.WindowEffort,
		State: string(summary.State), Running: summary.Running, NeedsDecision: summary.UnreadDecision, CreatedAt: rfc3339(summary.CreatedAt),
	}
}

// nonNilIDs is ids, or an empty list for none, so the body never carries null.
func nonNilIDs(ids []int64) []int64 {
	if ids == nil {
		return []int64{}
	}
	return ids
}

func newSession(view query.SessionView) Session {
	session := Session{
		ID: view.ID, Role: string(view.Role), ParentID: view.ParentID, Task: view.Task, Model: view.Model, Effort: view.Effort,
		Status: string(view.Status), Running: view.Running(), StartedAt: rfc3339(view.StartedAt),
	}
	if view.EndedAt != nil {
		ended := rfc3339(*view.EndedAt)
		session.EndedAt = &ended
	}
	if view.LastEvent != nil {
		session.LastEvent = &LastEvent{Kind: string(view.LastEvent.Kind), Summary: view.LastEvent.Summary, At: rfc3339(view.LastEvent.CreatedAt)}
	}
	return session
}

func newReport(view query.ReportView) Report {
	report := Report{
		ID: view.Event.ID, SessionID: view.Event.SessionID, Conclusion: view.Event.Summary, NeedsDecision: view.Event.NeedsDecision,
		CreatedAt: rfc3339(view.Event.CreatedAt),
	}
	if view.Event.ReadAt != nil {
		read := rfc3339(*view.Event.ReadAt)
		report.ReadAt = &read
	}
	if view.Report != nil {
		evidence := view.Report.Evidence
		if evidence == nil {
			evidence = []string{}
		}
		report.Report = &ReportBody{
			Conclusion: view.Report.Conclusion, Summary: view.Report.Summary, Blocker: view.Report.Blocker,
			NeedsDecision: view.Report.NeedsDecision, Evidence: evidence,
		}
	}
	return report
}

func rfc3339(at time.Time) string { return taipei.In(at).Format(time.RFC3339) }
