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
	"telebrain/domain/entityref"
	"telebrain/domain/studio"

	errorpkg "pkg/error"
	"pkg/taipei"

	"github.com/gofiber/fiber/v3"
)

// Controller handles /api/studios, /api/studio-tasks and /api/studio-decisions.
type Controller struct {
	list      *query.ListStudios
	get       *query.GetStudio
	messages  *query.ListMessages
	tasks     *query.ListTasks
	task      *query.GetTask
	log       *query.TaskLog
	manage    *command.ManageStudios
	decisions *query.Decisions
}

// NewController creates the controller.
func NewController(list *query.ListStudios, get *query.GetStudio, messages *query.ListMessages, tasks *query.ListTasks,
	task *query.GetTask, log *query.TaskLog, manage *command.ManageStudios, decisions *query.Decisions,
) *Controller {
	return &Controller{list: list, get: get, messages: messages, tasks: tasks, task: task, log: log, manage: manage, decisions: decisions}
}

// Studio is a studio of the list. State is idle, working or paused; PMStatus is the status of its running PM, ""
// for none; RunningTasks counts the tasks with a running worker and NeedsYou those that wait for the owner. ProviderID
// is null for a studio that was made before the provider was kept.
type Studio struct {
	ID           int64   `json:"id"`
	Name         string  `json:"name"`
	Purpose      string  `json:"purpose"`
	ProviderID   *int64  `json:"provider_id"`
	ProjectIDs   []int64 `json:"project_ids"`
	PMModel      string  `json:"pm_model"`
	PMEffort     string  `json:"pm_effort"`
	Status       string  `json:"status"`
	State        string  `json:"state"`
	PMStatus     string  `json:"pm_status"`
	PMWaiting    int     `json:"pm_waiting"`
	RunningTasks int     `json:"running_tasks"`
	NeedsYou     int     `json:"needs_you"`
	Unread       int     `json:"unread"`
	CreatedAt    string  `json:"created_at"`
}

// ListResponse is the body of GET /api/studios.
type ListResponse struct {
	Studios []Studio `json:"studios"`
}

// DetailResponse is the body of GET /api/studios/{id}.
type DetailResponse struct {
	Studio Studio `json:"studio"`
}

// Card is a task a message is about, shown as its task label; Deleted is true for a task that no longer exists and then only TaskID is
// set.
type Card struct {
	TaskID   int64           `json:"task_id"`
	Deleted  bool            `json:"deleted"`
	Title    string          `json:"title"`
	Status   string          `json:"status"`
	Summary  string          `json:"summary"`
	Question string          `json:"question"`
	Options  []studio.Option `json:"options"`
	// Unread is true while the report of the task has not been opened.
	Unread bool `json:"unread"`
}

// Message is a line of the PM conversation; Role is owner, pm, system or coordinator. HomeMessage is the id (H-<n>) of
// the main-conversation message an owner message was copied from, null for one written in the studio; SaidAt is when
// the owner said it. Passed is how many owner messages a coordinator handover passed on.
type Message struct {
	ID          int64   `json:"id"`
	Role        string  `json:"role"`
	Body        string  `json:"body"`
	Cards       []Card  `json:"cards"`
	HomeMessage *string `json:"home_message"`
	Passed      int     `json:"passed"`
	SaidAt      string  `json:"said_at"`
	CreatedAt   string  `json:"created_at"`
}

// MessagesResponse is the body of GET /api/studios/{id}/messages: up to 50 lines, oldest first.
type MessagesResponse struct {
	Messages []Message `json:"messages"`
}

// MessageRequest is the body of POST /api/studios/{id}/messages and /api/studio-tasks/{id}/messages.
type MessageRequest struct {
	Body string `json:"body"`
}

// MessageResponse answers POST /api/studios/{id}/messages with the stored line.
type MessageResponse struct {
	OK      bool    `json:"ok"`
	Message Message `json:"message"`
}

// Task is a task of a studio. Status is the stored status, or review for a done task that waits for the owner to mark
// it complete. Answer is the option chosen, counted from 1, null when none was; StartedAt and EndedAt are null until
// then.
type Task struct {
	ID       int64           `json:"id"`
	StudioID int64           `json:"studio_id"`
	Title    string          `json:"title"`
	Task     string          `json:"task"`
	Model    string          `json:"model"`
	Effort   string          `json:"effort"`
	Status   string          `json:"status"`
	Summary  string          `json:"summary"`
	Steps    []studio.Step   `json:"steps"`
	Question string          `json:"question"`
	Options  []studio.Option `json:"options"`
	Answer   *int            `json:"answer"`
	// Unread is true while the report of the task has not been opened.
	Unread bool `json:"unread"`
	// Source is the coordinator handover (#<n>) the task was opened for, null for a task of the studio's own conversation.
	Source    *int64  `json:"handover"`
	CreatedAt string  `json:"created_at"`
	StartedAt *string `json:"started_at"`
	EndedAt   *string `json:"ended_at"`
	// CompletedAt is when the owner marked the task complete, null until then.
	CompletedAt *string `json:"completed_at"`
}

// TasksResponse is the body of GET /api/studios/{id}/tasks, oldest first.
type TasksResponse struct {
	Tasks []Task `json:"tasks"`
}

// Event is an update of a task.
type Event struct {
	ID      int64  `json:"id"`
	Kind    string `json:"kind"`
	Summary string `json:"summary"`
	At      string `json:"at"`
}

// ReportBody is what the PM handed in; every field is the text it gave.
type ReportBody struct {
	Conclusion    string   `json:"conclusion"`
	Summary       string   `json:"summary"`
	Blocker       string   `json:"blocker"`
	NeedsDecision bool     `json:"needs_decision"`
	Evidence      []string `json:"evidence"`
}

// Result is the report of a task; Report is null when the stored text cannot be read.
type Result struct {
	EventID    int64       `json:"event_id"`
	Conclusion string      `json:"conclusion"`
	At         string      `json:"at"`
	Report     *ReportBody `json:"report"`
}

// TaskResponse is the body of GET /api/studio-tasks/{id}: the task with its updates, oldest first, its result (null
// until there is one) and whether its worker runs.
type TaskResponse struct {
	Task          Task    `json:"task"`
	Events        []Event `json:"events"`
	Result        *Result `json:"result"`
	WorkerRunning bool    `json:"worker_running"`
	Resumable     bool    `json:"resumable"`
}

// LogEntry is a line of a task's worker output; Kind is text, tool or owner and Sub marks a sub-worker's line.
type LogEntry struct {
	ID   int64  `json:"id"`
	Kind string `json:"kind"`
	Body string `json:"body"`
	Sub  bool   `json:"sub"`
	At   string `json:"at"`
}

// LogResponse is the body of GET /api/studio-tasks/{id}/log: up to 200 lines after the given id, oldest first.
type LogResponse struct {
	Entries []LogEntry `json:"entries"`
}

// CreateRequest is the body of POST /api/studios.
type CreateRequest struct {
	Name       string  `json:"name"`
	Purpose    string  `json:"purpose"`
	ProviderID int64   `json:"provider_id"`
	ProjectIDs []int64 `json:"project_ids"`
	PMModel    string  `json:"pm_model"`
	PMEffort   string  `json:"pm_effort"`
}

// UpdateRequest is the body of PATCH /api/studios/{id}; a field that is left out stays as it is.
type UpdateRequest struct {
	Purpose    *string  `json:"purpose"`
	ProviderID *int64   `json:"provider_id"`
	ProjectIDs *[]int64 `json:"project_ids"`
	PMModel    *string  `json:"pm_model"`
	PMEffort   *string  `json:"pm_effort"`
}

// RenameRequest is the body of PATCH /api/studio-tasks/{id}.
type RenameRequest struct {
	Title string `json:"title"`
}

// AnswerRequest is the body of POST /api/studio-tasks/{id}/answer; Option counts from 1.
type AnswerRequest struct {
	Option int `json:"option"`
}

// OKResponse answers a write that has nothing to return.
type OKResponse struct {
	OK bool `json:"ok"`
}

// CreateResponse answers POST and PATCH /api/studios.
type CreateResponse struct {
	OK     bool   `json:"ok"`
	Studio Studio `json:"studio"`
}

// TaskWriteResponse answers a write on a task with the task as it is after it.
type TaskWriteResponse struct {
	OK   bool `json:"ok"`
	Task Task `json:"task"`
}

// StopResponse answers POST /api/studio-tasks/{id}/stop and /api/studios/{id}/restart-pm; Stopped is false when there
// was nothing running to stop.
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

// Get returns one studio.
func (controller *Controller) Get(req *handler.EmptyRequest) (DetailResponse, error) {
	id, err := idParameter(req.Ctx, "id")
	if err != nil {
		return DetailResponse{}, err
	}
	summary, err := controller.get.Handle(req.Ctx.Context(), id)
	if err != nil {
		return DetailResponse{}, describe(err, "讀取工作室失敗")
	}
	return DetailResponse{Studio: newStudio(summary)}, nil
}

// Create adds a studio.
func (controller *Controller) Create(req *handler.BodyRequest[CreateRequest]) error {
	created, err := controller.manage.Create(req.Ctx.Context(), studio.Draft{
		Name: req.Body.Name, Purpose: req.Body.Purpose, ProviderID: req.Body.ProviderID, ProjectIDs: req.Body.ProjectIDs,
		WindowModel: req.Body.PMModel, WindowEffort: req.Body.PMEffort,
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
		Purpose: req.Body.Purpose, ProviderID: req.Body.ProviderID, PMModel: req.Body.PMModel, PMEffort: req.Body.PMEffort, ProjectIDs: req.Body.ProjectIDs,
	})
	if err != nil {
		return describe(err, "修改工作室失敗")
	}
	return req.Ctx.JSON(CreateResponse{OK: true, Studio: newStudio(query.Summary{Studio: updated})})
}

// Messages returns the PM conversation before the line given by ?before= (newest when left out).
func (controller *Controller) Messages(req *handler.EmptyRequest) (MessagesResponse, error) {
	id, err := idParameter(req.Ctx, "id")
	if err != nil {
		return MessagesResponse{}, err
	}
	before, err := cursorQuery(req.Ctx, "before")
	if err != nil {
		return MessagesResponse{}, err
	}
	views, err := controller.messages.Handle(req.Ctx.Context(), id, before)
	if err != nil {
		return MessagesResponse{}, describe(err, "讀取工作室對話失敗")
	}
	response := MessagesResponse{Messages: make([]Message, 0, len(views))}
	for _, view := range views {
		response.Messages = append(response.Messages, newMessage(view))
	}
	return response, nil
}

// Say sends the owner's message to the studio's PM.
func (controller *Controller) Say(req *handler.BodyRequest[MessageRequest]) error {
	id, err := idParameter(req.Ctx, "id")
	if err != nil {
		return err
	}
	stored, err := controller.manage.Say(req.Ctx.Context(), id, req.Body.Body)
	if err != nil {
		return describe(err, "送出訊息失敗")
	}
	return req.Ctx.JSON(MessageResponse{OK: true, Message: newMessage(query.MessageView{Message: stored})})
}

// Pause pauses a studio: no new task starts and the PM is not woken; what arrives waits.
func (controller *Controller) Pause(req *handler.EmptyRequest) (CreateResponse, error) {
	return controller.setPaused(req, true)
}

// Resume resumes a paused studio from what waits.
func (controller *Controller) Resume(req *handler.EmptyRequest) (CreateResponse, error) {
	return controller.setPaused(req, false)
}

func (controller *Controller) setPaused(req *handler.EmptyRequest, paused bool) (CreateResponse, error) {
	id, err := idParameter(req.Ctx, "id")
	if err != nil {
		return CreateResponse{}, err
	}
	updated, err := controller.manage.SetPaused(req.Ctx.Context(), id, paused)
	if err != nil {
		return CreateResponse{}, describe(err, "暫停或繼續工作室失敗")
	}
	return CreateResponse{OK: true, Studio: newStudio(query.Summary{Studio: updated})}, nil
}

// RestartPM stops the studio's PM; the next need opens a new one.
func (controller *Controller) RestartPM(req *handler.EmptyRequest) (StopResponse, error) {
	id, err := idParameter(req.Ctx, "id")
	if err != nil {
		return StopResponse{}, err
	}
	stopped, err := controller.manage.RestartPM(req.Ctx.Context(), id)
	if err != nil {
		return StopResponse{}, describe(err, "重開 PM 失敗")
	}
	return StopResponse{OK: true, Stopped: stopped}, nil
}

// Tasks returns the tasks of a studio.
func (controller *Controller) Tasks(req *handler.EmptyRequest) (TasksResponse, error) {
	id, err := idParameter(req.Ctx, "id")
	if err != nil {
		return TasksResponse{}, err
	}
	views, err := controller.tasks.Handle(req.Ctx.Context(), id)
	if err != nil {
		return TasksResponse{}, describe(err, "讀取任務清單失敗")
	}
	response := TasksResponse{Tasks: make([]Task, 0, len(views))}
	for _, view := range views {
		response.Tasks = append(response.Tasks, newTask(view))
	}
	return response, nil
}

// Task returns one task with its updates and result.
func (controller *Controller) Task(req *handler.EmptyRequest) (TaskResponse, error) {
	id, err := idParameter(req.Ctx, "id")
	if err != nil {
		return TaskResponse{}, err
	}
	detail, err := controller.task.Handle(req.Ctx.Context(), id)
	if err != nil {
		return TaskResponse{}, describe(err, "讀取任務失敗")
	}
	response := TaskResponse{Task: newTask(detail.TaskView), Events: make([]Event, 0, len(detail.Events)), WorkerRunning: detail.WorkerRunning, Resumable: detail.Resumable}
	for _, event := range detail.Events {
		response.Events = append(response.Events, Event{ID: event.ID, Kind: string(event.Kind), Summary: event.Summary, At: rfc3339(event.CreatedAt)})
	}
	if detail.Result != nil {
		response.Result = newResult(*detail.Result)
	}
	return response, nil
}

// Log returns the worker output of a task after the line given by ?after= (from the start when left out).
func (controller *Controller) Log(req *handler.EmptyRequest) (LogResponse, error) {
	id, err := idParameter(req.Ctx, "id")
	if err != nil {
		return LogResponse{}, err
	}
	after, err := cursorQuery(req.Ctx, "after")
	if err != nil {
		return LogResponse{}, err
	}
	entries, err := controller.log.Handle(req.Ctx.Context(), id, after)
	if err != nil {
		return LogResponse{}, describe(err, "讀取 worker 紀錄失敗")
	}
	response := LogResponse{Entries: make([]LogEntry, 0, len(entries))}
	for _, entry := range entries {
		response.Entries = append(response.Entries, LogEntry{ID: entry.ID, Kind: string(entry.Kind), Body: entry.Body, Sub: entry.Sub, At: rfc3339(entry.CreatedAt)})
	}
	return response, nil
}

// Rename changes the title of a task.
func (controller *Controller) Rename(req *handler.BodyRequest[RenameRequest]) error {
	id, err := idParameter(req.Ctx, "id")
	if err != nil {
		return err
	}
	task, err := controller.manage.Rename(req.Ctx.Context(), id, req.Body.Title)
	if err != nil {
		return describe(err, "改任務名稱失敗")
	}
	return req.Ctx.JSON(TaskWriteResponse{OK: true, Task: newTask(query.TaskView{Task: task})})
}

// Answer answers the open question of a task.
func (controller *Controller) Answer(req *handler.BodyRequest[AnswerRequest]) error {
	id, err := idParameter(req.Ctx, "id")
	if err != nil {
		return err
	}
	task, err := controller.manage.Answer(req.Ctx.Context(), id, req.Body.Option)
	if err != nil {
		return describe(err, "回答失敗")
	}
	return req.Ctx.JSON(TaskWriteResponse{OK: true, Task: newTask(query.TaskView{Task: task})})
}

// Tell sends the owner's words to the worker of a task.
func (controller *Controller) Tell(req *handler.BodyRequest[MessageRequest]) error {
	id, err := idParameter(req.Ctx, "id")
	if err != nil {
		return err
	}
	task, err := controller.manage.TellTask(req.Ctx.Context(), id, req.Body.Body)
	if err != nil {
		return describe(err, "送給 worker 失敗")
	}
	return req.Ctx.JSON(TaskWriteResponse{OK: true, Task: newTask(query.TaskView{Task: task})})
}

// ResumeTask resumes a stopped task or one a restart interrupted.
func (controller *Controller) ResumeTask(req *handler.EmptyRequest) (TaskWriteResponse, error) {
	id, err := idParameter(req.Ctx, "id")
	if err != nil {
		return TaskWriteResponse{}, err
	}
	task, err := controller.manage.ResumeTask(req.Ctx.Context(), id)
	if err != nil {
		return TaskWriteResponse{}, describe(err, "接續任務失敗")
	}
	return TaskWriteResponse{OK: true, Task: newTask(query.TaskView{Task: task})}, nil
}

// Complete marks a task that waits for the owner complete.
func (controller *Controller) Complete(req *handler.EmptyRequest) (TaskWriteResponse, error) {
	id, err := idParameter(req.Ctx, "id")
	if err != nil {
		return TaskWriteResponse{}, err
	}
	task, err := controller.manage.Complete(req.Ctx.Context(), id)
	if err != nil {
		return TaskWriteResponse{}, describe(err, "標為完成失敗")
	}
	return TaskWriteResponse{OK: true, Task: newTask(query.TaskView{Task: task})}, nil
}

// ReadResponse answers POST /api/studio-tasks/{id}/read and /api/studios/{id}/read; Changed is false when the report was read already.
type ReadResponse struct {
	OK      bool `json:"ok"`
	Changed bool `json:"changed"`
}

// MarkAllRead marks every unread report of a studio as opened.
func (controller *Controller) MarkAllRead(req *handler.EmptyRequest) (ReadResponse, error) {
	id, err := idParameter(req.Ctx, "id")
	if err != nil {
		return ReadResponse{}, err
	}
	changed, err := controller.manage.MarkAllRead(req.Ctx.Context(), id)
	if err != nil {
		return ReadResponse{}, describe(err, "全部標為已讀失敗")
	}
	return ReadResponse{OK: true, Changed: changed}, nil
}

// MarkRead marks the report of a task as opened.
func (controller *Controller) MarkRead(req *handler.EmptyRequest) (ReadResponse, error) {
	id, err := idParameter(req.Ctx, "id")
	if err != nil {
		return ReadResponse{}, err
	}
	changed, err := controller.manage.MarkRead(req.Ctx.Context(), id)
	if err != nil {
		return ReadResponse{}, describe(err, "標為已讀失敗")
	}
	return ReadResponse{OK: true, Changed: changed}, nil
}

// Stop stops a task with its worker and sub-workers.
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

// Delete deletes a task, stopping it first.
func (controller *Controller) Delete(req *handler.EmptyRequest) (OKResponse, error) {
	id, err := idParameter(req.Ctx, "id")
	if err != nil {
		return OKResponse{}, err
	}
	if err := controller.manage.Delete(req.Ctx.Context(), id); err != nil {
		return OKResponse{}, describe(err, "刪除任務失敗")
	}
	return OKResponse{OK: true}, nil
}

// cursorQuery is the id in the query parameter; 0, or a parameter left out, means no cursor.
func cursorQuery(ctx fiber.Ctx, name string) (int64, error) {
	raw := ctx.Query(name)
	if raw == "" {
		return 0, nil
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id < 0 {
		return 0, errorpkg.ErrInvalidParameter.Err().WithMessage("%s 須為 0 或正整數", name)
	}
	return id, nil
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
	var statusError *studio.TaskStatusError
	var notResumable *studio.NotResumableError
	switch {
	case errors.Is(err, studio.ErrName), errors.Is(err, studio.ErrPurpose), errors.Is(err, studio.ErrTask),
		errors.Is(err, studio.ErrTitle), errors.Is(err, studio.ErrMessage), errors.Is(err, studio.ErrOwnerToTask),
		errors.Is(err, studio.ErrChoice):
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
	case errors.As(err, &statusError):
		return conflict("%s", statusError.Error())
	case errors.As(err, &notResumable):
		return conflict("%s", notResumable.Error())
	case errors.Is(err, studio.ErrNoQuestion), errors.Is(err, studio.ErrWorkerEnded), errors.Is(err, studio.ErrAwaitingReport):
		return conflict("%s", err.Error())
	case errors.Is(err, studio.ErrNotFound):
		return errorpkg.ErrNotFound.Err().WithMessage("找不到這個工作室或任務")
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
		PMModel: summary.WindowModel, PMEffort: summary.WindowEffort, Status: string(summary.Status), State: string(summary.State), PMStatus: string(summary.PMStatus), PMWaiting: summary.PMWaiting,
		RunningTasks: summary.RunningTasks, NeedsYou: summary.NeedsYou, Unread: summary.Unread, CreatedAt: rfc3339(summary.CreatedAt),
	}
}

func newMessage(view query.MessageView) Message {
	message := Message{
		ID: view.ID, Role: string(view.Role), Body: view.Body, Cards: make([]Card, 0, len(view.Cards)), Passed: len(view.Quoted),
		SaidAt: rfc3339(view.Said()), CreatedAt: rfc3339(view.CreatedAt),
	}
	if view.HomeMessageID != nil {
		home := entityref.Format(entityref.HomeMessage, *view.HomeMessageID)
		message.HomeMessage = &home
	}
	for _, card := range view.Cards {
		message.Cards = append(message.Cards, Card{
			TaskID: card.TaskID, Deleted: card.Deleted, Title: card.Title, Status: string(card.Status), Summary: card.Summary,
			Question: card.Question, Options: nonNil(card.Options), Unread: card.Unread,
		})
	}
	return message
}

func newTask(view query.TaskView) Task {
	task := Task{
		ID: view.ID, StudioID: view.StudioID, Title: view.Title, Task: view.TaskText, Model: view.Model, Effort: view.Effort,
		Status: string(view.Shown()), Summary: view.Summary, Steps: nonNil(view.Steps), Question: view.Question,
		Options: nonNil(view.Options), CreatedAt: rfc3339(view.CreatedAt), StartedAt: optionalTime(view.StartedAt),
		EndedAt: optionalTime(view.EndedAt), CompletedAt: optionalTime(view.CompletedAt), Unread: view.Unread,
	}
	if view.FromCoordinator() {
		task.Source = view.SourceMessageID
	}
	if view.Answer != nil {
		option := *view.Answer + 1
		task.Answer = &option
	}
	return task
}

func newResult(result query.Result) *Result {
	response := &Result{EventID: result.Event.ID, Conclusion: result.Event.Summary, At: rfc3339(result.Event.CreatedAt)}
	if result.Report != nil {
		response.Report = &ReportBody{
			Conclusion: result.Report.Conclusion, Summary: result.Report.Summary, Blocker: result.Report.Blocker,
			NeedsDecision: result.Report.NeedsDecision, Evidence: nonNil(result.Report.Evidence),
		}
	}
	return response
}

func optionalTime(at *time.Time) *string {
	if at == nil {
		return nil
	}
	formatted := rfc3339(*at)
	return &formatted
}

// nonNil is items, or an empty list for none, so the body never carries null.
func nonNil[T any](items []T) []T {
	if items == nil {
		return []T{}
	}
	return items
}

// nonNilIDs is ids, or an empty list for none, so the body never carries null.
func nonNilIDs(ids []int64) []int64 { return nonNil(ids) }

func rfc3339(at time.Time) string { return taipei.In(at).Format(time.RFC3339) }
