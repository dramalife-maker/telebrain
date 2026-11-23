// Package calendar serves the calendar API of the console.
package calendar

import (
	"errors"
	"log/slog"

	calendarquery "telebrain/application/calendar/query"
	scheduling "telebrain/application/schedule"
	"telebrain/controllers/handler"
	tododto "telebrain/controllers/todo/dto"
	"telebrain/domain/schedule"

	errorpkg "pkg/error"
)

// Controller handles /api/calendar.
type Controller struct {
	calendar *calendarquery.GetCalendar
}

// NewController creates the controller.
func NewController(calendar *calendarquery.GetCalendar) *Controller {
	return &Controller{calendar: calendar}
}

// Query is the query string of GET /api/calendar.
type Query struct {
	From string `query:"from"`
	To   string `query:"to"`
}

// TodoItem is a todo on its due day: the fields of the todo list plus where it falls.
type TodoItem struct {
	tododto.Todo
	Kind  string  `json:"kind"`
	Title string  `json:"title"`
	Date  string  `json:"date"`
	Time  *string `json:"time"`
}

// ScheduleItem is a run of a schedule on a day.
type ScheduleItem struct {
	Kind  string  `json:"kind"`
	ID    int64   `json:"id"`
	Title string  `json:"title"`
	Date  string  `json:"date"`
	Time  *string `json:"time"`
}

// Response is the body of GET /api/calendar.
type Response struct {
	OK               bool   `json:"ok"`
	Today            string `json:"today"`
	SkippedSchedules int    `json:"skipped_schedules"`
	Items            []any  `json:"items"`
}

// Get returns the todos and the schedule runs of a range of at most 42 days.
func (controller *Controller) Get(req *handler.QueryRequest[Query]) (Response, error) {
	calendar, err := controller.calendar.Handle(req.Ctx.Context(), req.Query.From, req.Query.To)
	if err != nil {
		return Response{}, failure(err)
	}
	response := Response{OK: true, Today: calendar.Today, SkippedSchedules: calendar.SkippedSchedules, Items: make([]any, 0, len(calendar.Items))}
	for _, item := range calendar.Items {
		if item.Todo != nil {
			response.Items = append(response.Items, TodoItem{Todo: tododto.NewTodo(*item.Todo), Kind: item.Kind, Title: item.Title, Date: item.Date, Time: item.Time})
			continue
		}
		response.Items = append(response.Items, ScheduleItem{Kind: item.Kind, ID: item.ScheduleID, Title: item.Title, Date: item.Date, Time: item.Time})
	}
	return response, nil
}

// failure maps a calendar failure to the error the console shows: a refused range, setting or time zone keeps its own
// text, and a failed read answers its message with the cause only in the log.
func failure(err error) error {
	var (
		rangeErr *calendarquery.RangeError
		readErr  *calendarquery.ReadError
		invalid  *scheduling.InvalidSettingsError
		badRule  schedule.BadSchedule
	)
	switch {
	case errors.As(err, &rangeErr), errors.As(err, &invalid), errors.As(err, &badRule):
		return errorpkg.ErrInvalidParameter.Err().WithMessage("%s", err.Error())
	case errors.As(err, &readErr):
		slog.Error(readErr.Message, "error", readErr.Cause)
		return errorpkg.ErrUnknown.Err().WithMessage("%s", readErr.Message).WithCause(readErr.Cause)
	default:
		slog.Error("could not read the calendar", "error", err)
		return errorpkg.ErrUnknown.Err().WithMessage("讀取月曆失敗").WithCause(err)
	}
}
