// Package dto holds the data todo sync use cases return.
package dto

// ConnectorStatus is the last run of a connector and the links waiting to be retried.
type ConnectorStatus struct {
	ID   int64
	Name string
	// StartedAt and EndedAt are the times of the last run as YYYY-MM-DD HH:MM; nil when the connector never ran.
	StartedAt, EndedAt  *string
	Successes, Failures int64
	LastError           *string
	Pending             int64
}

// Status is the state of the sync.
type Status struct {
	Running    bool
	Connectors []ConnectorStatus
}
