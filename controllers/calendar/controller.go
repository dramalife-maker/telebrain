// Package calendar serves the calendar API of the console.
package calendar

import (
	"errors"
	"log/slog"

	calendarquery "telebrain/application/calendar/query"
	"telebrain/controllers/handler"
	tododto "telebrain/controllers/todo/dto"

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

// TodoItem is a todo on the calendar: the fields of the todo list plus where it falls and the dates it covers.
type TodoItem struct {
	tododto.Todo
	Kind  string  `json:"kind"`
	Title string  `json:"title"`
	Date  string  `json:"date"`
	Time  *string `json:"time"`
	// SpanStart and SpanEnd are the first and last date the todo covers, not cut to the requested range.
	SpanStart string `json:"span_start"`
	SpanEnd   string `json:"span_end"`
	// OpenEnd is a span without a due date that runs to today.
	OpenEnd bool `json:"open_end"`
	// OverdueFrom is the first overdue date, null when the todo is not overdue.
	OverdueFrom *string `json:"overdue_from"`
	// Phase is in_progress, planned, should_start or due_only.
	Phase string `json:"phase"`
}

func newTodoItem(item calendarquery.Item) TodoItem {
	result := TodoItem{Todo: tododto.NewTodo(*item.Todo), Kind: item.Kind, Title: item.Title, Date: item.Date, Time: item.Time}
	if item.Span != nil {
		result.SpanStart, result.SpanEnd, result.OpenEnd, result.Phase = item.Span.Start, item.Span.End, item.Span.OpenEnd, item.Span.Phase
		if item.Span.OverdueFrom != "" {
			overdue := item.Span.OverdueFrom
			result.OverdueFrom = &overdue
		}
	}
	return result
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
			response.Items = append(response.Items, newTodoItem(item))
			continue
		}
		response.Items = append(response.Items, ScheduleItem{Kind: item.Kind, ID: item.ScheduleID, Title: item.Title, Date: item.Date, Time: item.Time})
	}
	return response, nil
}

// failure maps a calendar failure to the error the console shows: a refused range keeps its own text, and a failed
// read answers its message with the cause only in the log.
func failure(err error) error {
	var (
		rangeErr *calendarquery.RangeError
		readErr  *calendarquery.ReadError
	)
	switch {
	case errors.As(err, &rangeErr):
		return errorpkg.ErrInvalidParameter.Err().WithMessage("%s", err.Error())
	case errors.As(err, &readErr):
		slog.Error(readErr.Message, "error", readErr.Cause)
		return errorpkg.ErrUnknown.Err().WithMessage("%s", readErr.Message).WithCause(readErr.Cause)
	default:
		slog.Error("could not read the calendar", "error", err)
		return errorpkg.ErrUnknown.Err().WithMessage("讀取月曆失敗").WithCause(err)
	}
}
