// Package dto holds the data todo sync use cases return.
package dto

// MissingParam is a parameter label and the number of open or doing todos held back for it.
type MissingParam struct {
	Label string
	Todos int64
}

// ConnectorStatus is the last run of a connector and the links waiting to be retried.
type ConnectorStatus struct {
	ID   int64
	Name string
	// StartedAt and EndedAt are the times of the last run as YYYY-MM-DD HH:MM; nil when the connector never ran.
	StartedAt, EndedAt  *string
	Successes, Failures int64
	LastError           *string
	Pending             int64
	// MissingTodos counts the todos held for missing parameters; MissingParams counts them per parameter label in the
	// order the labels first appear, and a todo missing two parameters is in both.
	MissingTodos  int64
	MissingParams []MissingParam
}

// Status is the state of the sync.
type Status struct {
	Running    bool
	Connectors []ConnectorStatus
}
