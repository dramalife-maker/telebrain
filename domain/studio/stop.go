package studio

import (
	"errors"
	"fmt"
	"time"

	"telebrain/domain/untrusted"
)

// MaxStopsPerTurn is how many tasks one turn of the main conversation that an owner message started may stop.
const MaxStopsPerTurn = 5

// Refusals of a stop.
var (
	// ErrAwaitingReport is a stop of a task whose worker has ended done and whose PM has not reported it.
	ErrAwaitingReport = errors.New("worker 已經做完，在等 PM 交回報，停不了")

	ErrStopNoOwnerTurn = errors.New("系統通知的回合不能停止任務，先在主對話問擁有者")
	ErrStopNotThisTurn = errors.New("停止要附上這個回合擁有者這則訊息的編號（前綴的 msg=H-編號）")
	ErrStopTurnLimit   = fmt.Errorf("這個回合已經停止 %d 件任務了，要再停請擁有者再說一次", MaxStopsPerTurn)
	ErrStopOwner       = fmt.Errorf("停止要附 %d 到 %d 則擁有者在主場說的話", MinHandoverOwner, MaxHandoverOwner)
)

// StopDraft is a stop of a task; Owner are the owner messages of the main conversation the coordinator stops it for,
// none when the owner stopped it on its page.
type StopDraft struct {
	TaskID int64
	Owner  []HomeWords
}

// Stopped is a stored stop: the task as it was before, and the owner messages copied into its studio (or found there
// from an earlier copy).
type Stopped struct {
	Task   Task
	Copies []Message
}

// StopLine is the coordinator message kept in the conversation of a studio for a task the coordinator stopped.
func StopLine(task Task) string {
	return fmt.Sprintf("停止任務 #%d「%s」", task.ID, untrusted.Sanitize(task.Title))
}

// StoppedSummary is the summary of the stopped event of a task and of its sessions.
const StoppedSummary = "被擁有者停止"

// Progress is how far a task was: the number of the step it was at counted from 1, how many steps its worker listed and
// the text of that step, which the worker wrote. Number is 0 when every step was done or none was listed.
type Progress struct {
	Begun  bool
	Number int
	Total  int
	Step   string
}

// ProgressOf is how far a task is; begun is false for one no worker has started.
func ProgressOf(task Task, begun bool) Progress {
	progress := Progress{Begun: begun, Total: len(task.Steps)}
	if !begun {
		return progress
	}
	for index, step := range task.Steps {
		if step.Mark != StepDone {
			progress.Number, progress.Step = index+1, step.Text
			break
		}
	}
	return progress
}

// Line is the progress in words, without the text of the step.
func (progress Progress) Line() string {
	switch {
	case !progress.Begun:
		return "還沒開始就停止"
	case progress.Total == 0:
		return "還沒列步驟"
	case progress.Number == 0:
		return fmt.Sprintf("列出的 %d 步都做完了", progress.Total)
	}
	return fmt.Sprintf("做到第 %d 步（共 %d 步）", progress.Number, progress.Total)
}

// Event is the stopped event of the task.
func (draft StopDraft) Event(studioID int64, now time.Time) Event {
	return Event{StudioID: studioID, TaskID: &draft.TaskID, Kind: EventStopped, Summary: StoppedSummary, CreatedAt: now}
}
