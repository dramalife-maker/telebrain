// Package query holds the calendar read use case.
package query

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"telebrain/domain/schedule"
	"telebrain/domain/todo"

	"pkg/taipei"
)

const (
	// MaxDays is the longest range the calendar answers.
	MaxDays = 42
	// ActiveTodoLimit is how many open and doing todos the calendar reads.
	ActiveTodoLimit = 500

	hoursPerDay = 24
)

// Item kinds.
const (
	KindTodo     = "todo"
	KindSchedule = "schedule"
)

// Item is a todo or a run of a schedule on a day of the calendar.
type Item struct {
	Kind string
	// Todo is set for a todo item.
	Todo *todo.Todo
	// ScheduleID is set for a schedule item.
	ScheduleID int64
	Title      string
	// Date is the local day: a todo's due date, or the start of its span without one. Time is the local time of
	// day (HH:MM), nil for a todo without a due time.
	Date string
	Time *string
	// Span is set for a todo item: the dates it covers.
	Span *todo.Span
}

// id is what items of one day and time are ordered by.
func (item Item) id() int64 {
	if item.Todo != nil {
		return item.Todo.ID
	}
	return item.ScheduleID
}

// Calendar is the answer: today in Taiwan time, how many schedules could not be expanded, and the items by
// date, time and id.
type Calendar struct {
	Today            string
	SkippedSchedules int
	Items            []Item
}

// RangeError is a date range the calendar refuses; its text is shown as it is.
type RangeError struct{ Message string }

// Error implements error.
func (err *RangeError) Error() string { return err.Message }

// ReadError is a failed read; Message is what the console shows and Cause only goes to the log.
type ReadError struct {
	Message string
	Cause   error
}

// Error implements error.
func (err *ReadError) Error() string { return fmt.Sprintf("%s: %v", err.Message, err.Cause) }

// Unwrap returns the cause.
func (err *ReadError) Unwrap() error { return err.Cause }

// GetCalendar lists the todos and the schedule runs of a range of days.
type GetCalendar struct {
	todos     todo.Repository
	schedules schedule.Repository
	now       func() time.Time
}

// NewGetCalendar creates the query; now is time.Now in production.
func NewGetCalendar(todos todo.Repository, schedules schedule.Repository, now func() time.Time) *GetCalendar {
	return &GetCalendar{todos: todos, schedules: schedules, now: now}
}

// Handle answers for the days from through to (YYYY-MM-DD, at most 42 days). An open or doing todo is listed once
// when its span has a date in the range, and a done one when its due day is in the range; a cancelled one never. An active, unpaused schedule is
// listed once for each day it still runs; one whose rule cannot be read is counted in SkippedSchedules. A range that
// is not valid is a *RangeError and a failed read a *ReadError.
func (query *GetCalendar) Handle(ctx context.Context, fromText, toText string) (Calendar, error) {
	from, err := parseDay(fromText, "from")
	if err != nil {
		return Calendar{}, err
	}
	to, err := parseDay(toText, "to")
	if err != nil {
		return Calendar{}, err
	}
	if from.After(to) {
		return Calendar{}, &RangeError{Message: "from 不可晚於 to"}
	}
	if int(to.Sub(from).Hours()/hoursPerDay)+1 > MaxDays {
		return Calendar{}, &RangeError{Message: fmt.Sprintf("日期範圍不可超過 %d 天", MaxDays)}
	}
	now := query.now()
	calendar := Calendar{Today: taipei.In(now).Format(schedule.DateLayout)}
	fromDay, toDay := from.Format(schedule.DateLayout), to.Format(schedule.DateLayout)

	todos, err := query.todoItems(ctx, fromDay, toDay, now)
	if err != nil {
		return Calendar{}, err
	}
	calendar.Items = todos
	schedules, skipped, err := query.scheduleItems(ctx, fromDay, toDay, now)
	if err != nil {
		return Calendar{}, err
	}
	calendar.Items = append(calendar.Items, schedules...)
	calendar.SkippedSchedules = skipped

	slices.SortStableFunc(calendar.Items, func(left, right Item) int {
		return cmp.Or(strings.Compare(left.Date, right.Date), strings.Compare(timeOf(left), timeOf(right)), cmp.Compare(left.id(), right.id()))
	})
	return calendar, nil
}

func timeOf(item Item) string {
	if item.Time == nil {
		return ""
	}
	return *item.Time
}

func parseDay(text, name string) (time.Time, error) {
	day, err := time.Parse(schedule.DateLayout, strings.TrimSpace(text))
	if err != nil {
		return time.Time{}, &RangeError{Message: name + " 須為 YYYY-MM-DD"}
	}
	return day, nil
}

func (query *GetCalendar) todoItems(ctx context.Context, from, to string, now time.Time) ([]Item, error) {
	active, err := query.todos.ListActive(ctx, ActiveTodoLimit)
	if err != nil {
		return nil, &ReadError{Message: "列出待辦失敗", Cause: err}
	}
	done, err := query.todos.ListDoneDueBetween(ctx, from, to)
	if err != nil {
		return nil, &ReadError{Message: "列出待辦失敗", Cause: err}
	}
	var items []Item
	for _, row := range append(active, done...) {
		span, ok := row.SpanAt(now)
		if !ok || !span.Covers(from, to) {
			continue
		}
		item := Item{Kind: KindTodo, Todo: &row, Title: row.DisplayTitle(), Date: span.Start, Span: &span}
		if row.DueAt != nil {
			item.Date, item.Time = row.DueAt.Date(), row.DueAt.Clock()
		}
		items = append(items, item)
	}
	return items, nil
}

func (query *GetCalendar) scheduleItems(ctx context.Context, from, to string, now time.Time) ([]Item, int, error) {
	rows, err := query.schedules.List(ctx)
	if err != nil {
		return nil, 0, &ReadError{Message: "列出排程失敗", Cause: err}
	}
	var items []Item
	skipped := 0
	for _, row := range rows {
		if row.Status != schedule.StatusActive || row.IsPaused() {
			continue
		}
		occurrences, err := schedule.ExpandOccurrences(row.IsRecurring, row.Cron, from, to, now)
		var bad schedule.BadSchedule
		if errors.As(err, &bad) {
			skipped++
			continue
		}
		if err != nil {
			return nil, 0, err
		}
		for _, occurrence := range occurrences {
			clock := occurrence.Time
			items = append(items, Item{Kind: KindSchedule, ScheduleID: row.ID, Title: row.Title, Date: occurrence.Date, Time: &clock})
		}
	}
	return items, skipped, nil
}
