package todosync

import (
	"context"
	"errors"
	"strings"
	"time"

	"telebrain/domain/todo"
)

// ErrReferenceGone is a write that failed because its todo or connector was deleted in the meantime.
var ErrReferenceGone = errors.New("the todo or connector no longer exists")

// MissingParamsPrefix starts the message of a link held for missing parameters; the labels of the parameters follow,
// joined by MissingParamsSeparator.
const (
	MissingParamsPrefix    = "缺少參數："
	MissingParamsSeparator = "、"
)

// MissingRequiredLabels returns the labels of the required parameters whose value in values is blank, in definition order.
func MissingRequiredLabels(params []Param, values map[string]string) []string {
	var labels []string
	for _, param := range params {
		if param.Required && values[param.Name] == "" {
			labels = append(labels, param.Label)
		}
	}
	return labels
}

// MissingParamLabels returns the parameter labels a hold message names, or nil when the message is not a hold message.
func MissingParamLabels(message string) []string {
	labels, isHold := strings.CutPrefix(message, MissingParamsPrefix)
	if !isHold || labels == "" {
		return nil
	}
	return strings.Split(labels, MissingParamsSeparator)
}

// Errors of starting a sync run by hand.
var (
	// ErrBusy is a start while a run is in progress.
	ErrBusy = errors.New("正在同步")
	// ErrNotReady is a start while the sync service is not running.
	ErrNotReady = errors.New("同步服務未啟動")
)

// Trigger starts a sync run in the background.
type Trigger interface {
	// Trigger returns at once: ErrBusy while a run is in progress, ErrNotReady without a running service.
	Trigger() error
	// IsRunning reports whether a run is in progress.
	IsRunning() bool
}

// LinkKey identifies the link of a todo to a connector.
type LinkKey struct {
	TodoID, ConnectorID int64
}

// Link remembers what was pushed for a todo to a connector. A todo has at most one active link.
type Link struct {
	ExternalID *string
	// ArgsHash is the hash of the rendered arguments of the last successful push.
	ArgsHash  string
	Active    bool
	LastError *string
}

// Run is the result of the last sync run of a connector.
type Run struct {
	ConnectorID int64
	StartedAt   time.Time
	EndedAt     time.Time
	Successes   int64
	Failures    int64
	LastError   *string
}

// LinkStore stores the links and the runs.
type LinkStore interface {
	// Links returns every link.
	Links(ctx context.Context) (map[LinkKey]Link, error)
	// PendingTodos lists the todos a run has to look at: open and doing todos and todos with an active link, when they
	// have a target connector or an active link to leave; a done or cancelled todo without an active link is not one.
	PendingTodos(ctx context.Context) ([]todo.Todo, error)
	// Hold records that a push waits for missing parameters: an existing link only gets the message, a new one is
	// inactive without an external id.
	Hold(ctx context.Context, todoID, connectorID int64, message string) error
	// FailCreate records a failed create: the link becomes inactive and keeps the message.
	FailCreate(ctx context.Context, todoID, connectorID int64, message string) error
	// Activate stores a successful create in one short transaction: the other active links of the todo become
	// inactive, then the link is stored as active with the external id and hash. A deleted todo or connector is
	// ErrReferenceGone.
	Activate(ctx context.Context, todoID, connectorID int64, externalID, hash string, at time.Time) error
	// RecordUpdate stores a successful update when the link is still active with externalID; false means it is not.
	RecordUpdate(ctx context.Context, todoID, connectorID int64, externalID, hash string, at time.Time) (bool, error)
	// FailUpdate stores the error of a failed update under the same condition as RecordUpdate.
	FailUpdate(ctx context.Context, todoID, connectorID int64, externalID, message string) (bool, error)
	// Deactivate makes the active link of the todo to the connector inactive.
	Deactivate(ctx context.Context, todoID, connectorID int64) error
	// SaveRun stores the result of a run of a connector; a deleted connector is ErrReferenceGone.
	SaveRun(ctx context.Context, run Run) error
	// Runs returns the last run of every connector that has one.
	Runs(ctx context.Context) (map[int64]Run, error)
	// Pending counts, per connector, the links with an error that a later run will retry.
	Pending(ctx context.Context) (map[int64]int64, error)
	// HeldMessages returns, per connector, the hold message (MissingParamsPrefix…) of every link held for missing
	// parameters whose todo is still open or doing; one message per todo.
	HeldMessages(ctx context.Context) (map[int64][]string, error)
}
