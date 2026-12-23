package studio

import (
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

// Limits of a task, in characters or items.
const (
	MaxTaskTitleChars = 60
	MaxSteps          = 20
	MaxStepChars      = 80
	MaxQuestionChars  = 120
	MinOptions        = 2
	MaxOptions        = 4
	MaxOptionChars    = 30
	MaxOptionDesc     = 80
)

var (
	// ErrTitle is a task title that is blank or longer than MaxTaskTitleChars.
	ErrTitle = fmt.Errorf("任務名稱必須是 1 到 %d 字", MaxTaskTitleChars)
	// ErrSteps is a step list that breaks a limit.
	ErrSteps = fmt.Errorf("步驟最多 %d 步，每步 1 到 %d 字，標記只能是 done、doing 或 todo", MaxSteps, MaxStepChars)
	// ErrQuestion is a question or options that break a limit.
	ErrQuestion = fmt.Errorf("問題必須是 1 到 %d 字，選項 %d 到 %d 個，標籤 1 到 %d 字，說明最多 %d 字", MaxQuestionChars, MinOptions, MaxOptions, MaxOptionChars, MaxOptionDesc)
	// ErrQuestionPending is a question asked while another one waits for the owner.
	ErrQuestionPending = errors.New("這件任務已有問題在等擁有者回答")
	// ErrNoQuestion is an answer to a task that has no question waiting.
	ErrNoQuestion = errors.New("這件任務沒有等你回答的問題")
	// ErrChoice is an answer that is not the number of an option.
	ErrChoice = errors.New("選項不存在")
	// ErrTaskNotOpen is a write that needs a running task, or one that waits for the owner, on a task that is queued
	// or has ended.
	ErrTaskNotOpen = errors.New("這件任務沒有在進行")
)

// TaskStatus is where a task stands.
type TaskStatus string

// Statuses of a task. Running and needs-you tasks hold a slot of their studio. TaskReview is never stored: it is how a
// done task that the owner has not marked complete is shown (Task.Shown).
const (
	TaskQueued   TaskStatus = "queued"
	TaskRunning  TaskStatus = "running"
	TaskNeedsYou TaskStatus = "needs_you"
	TaskDone     TaskStatus = "done"
	TaskFailed   TaskStatus = "failed"
	TaskStopped  TaskStatus = "stopped"
	TaskReview   TaskStatus = "review"
)

// Valid reports whether the status is one of the six that are stored.
func (status TaskStatus) Valid() bool {
	switch status {
	case TaskQueued, TaskRunning, TaskNeedsYou, TaskDone, TaskFailed, TaskStopped:
		return true
	}
	return false
}

// Ended reports whether the status is done, failed or stopped.
func (status TaskStatus) Ended() bool {
	return status == TaskDone || status == TaskFailed || status == TaskStopped
}

// Open reports whether the task holds a slot: running or waiting for the owner.
func (status TaskStatus) Open() bool { return status == TaskRunning || status == TaskNeedsYou }

// StepMark is how far a step is.
type StepMark string

// Marks of a step.
const (
	StepDone  StepMark = "done"
	StepDoing StepMark = "doing"
	StepTodo  StepMark = "todo"
)

// Step is one line of the plan a worker lists.
type Step struct {
	Text string   `json:"text"`
	Mark StepMark `json:"mark"`
}

// Option is one answer a worker offers the owner; the first is the one it suggests.
type Option struct {
	Label string `json:"label"`
	Desc  string `json:"desc"`
}

// Task is one row of studio_tasks. Model and Effort are those of its worker, empty for the global setting. Question,
// Options and AskedAt are set while the task waits for the owner; Answer is the number, from 0, of the option chosen
// last, nil when none was. WaitedSeconds is the time spent waiting for the owner, which the worker clock leaves out.
type Task struct {
	ID            int64
	StudioID      int64
	Title         string
	TaskText      string
	Model         string
	Effort        string
	Status        TaskStatus
	Steps         []Step
	Question      string
	Options       []Option
	AskedAt       *time.Time
	Answer        *int
	WaitedSeconds int64
	ResultEventID *int64
	// SourceMessageID is the message whose PM turn opened the task, nil for none; SourceRole is that message's role,
	// empty when it is gone or there is none.
	SourceMessageID *int64
	SourceRole      MessageRole
	CreatedAt       time.Time
	StartedAt       *time.Time
	EndedAt         *time.Time
	// CompletedAt is when the owner marked a done task complete, nil while it waits for that and for any other status.
	CompletedAt *time.Time
}

// Reviewing reports whether the task is done and waits for the owner to mark it complete.
func (task Task) Reviewing() bool { return task.Status == TaskDone && task.CompletedAt == nil }

// Shown is the status the console and the coordinator show: TaskReview for a reviewing task, else Status.
func (task Task) Shown() TaskStatus {
	if task.Reviewing() {
		return TaskReview
	}
	return task.Status
}

// FromCoordinator reports whether the task was opened for a handover of the coordinator.
func (task Task) FromCoordinator() bool { return task.SourceRole == MessageCoordinator }

// NewTask is a task the PM opens; an empty Title is made from the text. SourceMessageID is the message whose PM turn
// opened it, 0 for none.
type NewTask struct {
	StudioID        int64
	Title           string
	TaskText        string
	Model           string
	Effort          string
	SourceMessageID int64
}

// CleanTitle returns the title on one line without the spaces around it, or ErrTitle.
func CleanTitle(title string) (string, error) {
	title = strings.Join(strings.Fields(title), " ")
	if length := utf8.RuneCountInString(title); length < 1 || length > MaxTaskTitleChars {
		return "", ErrTitle
	}
	return title, nil
}

// TitleOf is the first non-blank line of the text, cut to MaxTaskTitleChars characters.
func TitleOf(text string) string {
	for line := range strings.SplitSeq(text, "\n") {
		if line = strings.Join(strings.Fields(line), " "); line != "" {
			return string([]rune(line)[:min(MaxTaskTitleChars, utf8.RuneCountInString(line))])
		}
	}
	return ""
}

// Clean returns the new task with its text trimmed and its title cleaned or made from the text, or ErrTask or
// ErrTitle.
func (task NewTask) Clean() (NewTask, error) {
	text, err := CleanTask(task.TaskText)
	if err != nil {
		return NewTask{}, err
	}
	task.TaskText = text
	if strings.TrimSpace(task.Title) == "" {
		task.Title = TitleOf(text)
	}
	if task.Title, err = CleanTitle(task.Title); err != nil {
		return NewTask{}, err
	}
	task.Model, task.Effort = strings.TrimSpace(task.Model), strings.TrimSpace(task.Effort)
	return task, nil
}

// CleanSteps returns the steps with their texts on one line, or ErrSteps.
func CleanSteps(steps []Step) ([]Step, error) {
	if len(steps) > MaxSteps {
		return nil, ErrSteps
	}
	cleaned := make([]Step, 0, len(steps))
	for _, step := range steps {
		text := strings.Join(strings.Fields(step.Text), " ")
		if length := utf8.RuneCountInString(text); length < 1 || length > MaxStepChars {
			return nil, ErrSteps
		}
		mark := StepMark(strings.TrimSpace(string(step.Mark)))
		if mark != StepDone && mark != StepDoing && mark != StepTodo {
			return nil, ErrSteps
		}
		cleaned = append(cleaned, Step{Text: text, Mark: mark})
	}
	return cleaned, nil
}

// CleanQuestion returns the question and its options on one line each, or ErrQuestion.
func CleanQuestion(question string, options []Option) (string, []Option, error) {
	question = strings.Join(strings.Fields(question), " ")
	if length := utf8.RuneCountInString(question); length < 1 || length > MaxQuestionChars {
		return "", nil, ErrQuestion
	}
	if len(options) < MinOptions || len(options) > MaxOptions {
		return "", nil, ErrQuestion
	}
	cleaned := make([]Option, 0, len(options))
	for _, option := range options {
		label := strings.Join(strings.Fields(option.Label), " ")
		desc := strings.Join(strings.Fields(option.Desc), " ")
		if length := utf8.RuneCountInString(label); length < 1 || length > MaxOptionChars || utf8.RuneCountInString(desc) > MaxOptionDesc {
			return "", nil, ErrQuestion
		}
		cleaned = append(cleaned, Option{Label: label, Desc: desc})
	}
	return question, cleaned, nil
}

// WorkerClock is how long the worker of a started task has run toward WorkerTimeout at now: the time since it started
// without the time it waited for the owner, the wait that is still going included.
func (task Task) WorkerClock(now time.Time) time.Duration {
	if task.StartedAt == nil {
		return 0
	}
	waited := time.Duration(task.WaitedSeconds) * time.Second
	if task.AskedAt != nil && now.After(*task.AskedAt) {
		waited += now.Sub(*task.AskedAt)
	}
	return now.Sub(*task.StartedAt) - waited
}

// ErrWorkerEnded is a message for a task whose worker has ended and which waits for the PM's report.
var ErrWorkerEnded = errors.New("這件任務的 worker 已結束，正在等 PM 回報")

// TaskStatusError is a request a task in its status cannot take; the message names the status.
type TaskStatusError struct {
	Status TaskStatus
}

func (err *TaskStatusError) Error() string {
	return "任務的狀態是 " + string(err.Status) + "，不能這樣做"
}
