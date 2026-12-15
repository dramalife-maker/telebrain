package todo

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"
)

// CompletedMode says what a write does with completed_at.
type CompletedMode int

// Completed modes.
const (
	// CompletedKeep leaves completed_at as it is.
	CompletedKeep CompletedMode = iota
	// CompletedClear sets completed_at to nothing.
	CompletedClear
	// CompletedNow sets completed_at to the time of the write.
	CompletedNow
)

// Draft is a validated new todo.
type Draft struct {
	// Status is the status the todo starts with; "" is open.
	Status     string
	Title      string
	Content    string
	TypeID     *int64
	StartAt    *When
	DueAt      *When
	SourceType *string
	Source     *string
	Params     *string
	// AdviceID is the inbox advice the todo is made for; an open one without a todo is linked to it.
	AdviceID *int64
	// RecordAdviceContent records Content on the link to AdviceID as what was last written from the advice.
	RecordAdviceContent bool
	// At is the time of the write; it becomes created_at and updated_at.
	At time.Time
}

// OptionalWhen distinguishes an unchanged start or due (Set false) from clearing it (Set true, Value nil) and a value.
type OptionalWhen struct {
	Set   bool
	Value *When
}

// Patch is the columns an update writes, with the values it writes; a column left out is not part of the statement.
// updated_at is always written.
type Patch struct {
	Title   *string
	Content *string
	TypeID  OptionalInt64
	StartAt OptionalWhen
	DueAt   OptionalWhen
	Status  *string
	// Completed says what happens to completed_at; the zero value leaves it.
	Completed CompletedMode
	// Params replaces the stored parameters JSON when Set; a nil Value clears them.
	Params OptionalString
	// Advice links the todo to the inbox advice when Set with a value, and takes it from its advice when Set with nil.
	Advice OptionalInt64
	// At is the time of the write; it becomes updated_at, and completed_at for CompletedNow.
	At time.Time
}

// Repository stores todos.
type Repository interface {
	// Create inserts a todo, links the advice of the draft in the same write and returns the id.
	Create(ctx context.Context, draft Draft) (int64, error)
	// Get returns the todo, or ErrNotFound.
	Get(ctx context.Context, id int64) (Todo, error)
	// Update reads the todo and writes what change returns in one transaction that holds the write lock from its
	// start, so two updates never work from the same stored values. change is a pure function of the stored todo; a nil
	// Patch writes nothing. It reports whether a row was written, or returns ErrNotFound, ErrTypeNotFound for a type that
	// does not exist, or the error change returns.
	Update(ctx context.Context, id int64, change func(current Todo) (*Patch, error)) (bool, error)
	// ListByStatus lists todos with the status (any status when empty), ordered by due time then id.
	ListByStatus(ctx context.Context, status string, limit int) ([]Todo, error)
	// ListActive lists open and doing todos, ordered by due time then id.
	ListActive(ctx context.Context, limit int) ([]Todo, error)
	// ListDoneWithCompletedAt lists at most limit done todos that have a completion time, newest first.
	ListDoneWithCompletedAt(ctx context.Context, limit int) ([]Todo, error)
	// ListDoneDueBetween lists the done todos whose due day (YYYY-MM-DD) is from through to, by due time then id.
	ListDoneDueBetween(ctx context.Context, from, to string) ([]Todo, error)

	// Exists reports whether the todo exists.
	Exists(ctx context.Context, id int64) (bool, error)
	// TypeExists reports whether the todo type exists.
	TypeExists(ctx context.Context, typeID int64) (bool, error)
	// AdviceExists reports whether the inbox advice exists.
	AdviceExists(ctx context.Context, adviceID int64) (bool, error)
}

// Todo type limits.
const (
	TypeNameMaxChars        = 20
	TypeInstructionMaxChars = 1000
)

// Errors a todo type write can fail with.
var (
	ErrTypeEmpty          = errors.New("type name is empty")
	ErrTypeTooLong        = errors.New("type name too long")
	ErrInstructionTooLong = errors.New("type instruction too long")
	ErrTypeDuplicate      = errors.New("type name already exists")
	ErrTypeNotFound       = errors.New("todo type not found")
	ErrUnknownConnector   = errors.New("unknown connector")
)

// Type is a todo type with the number of todos that use it.
type Type struct {
	ID          int64
	Name        string
	SortOrder   int64
	TodoCount   int64
	ConnectorID *int64
	// AIInstruction is the text shown to the brain; empty when none.
	AIInstruction string
}

// CleanTypeName trims a type name and checks it is present and at most TypeNameMaxChars characters.
func CleanTypeName(name string) (string, error) {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return "", ErrTypeEmpty
	}
	if utf8.RuneCountInString(trimmed) > TypeNameMaxChars {
		return "", ErrTypeTooLong
	}
	return trimmed, nil
}

// CheckInstruction rejects an instruction longer than TypeInstructionMaxChars characters.
func CheckInstruction(instruction string) error {
	if utf8.RuneCountInString(instruction) > TypeInstructionMaxChars {
		return ErrInstructionTooLong
	}
	return nil
}

// OptionalInt64 distinguishes an omitted value (Set false) from null (Set true, Value nil) and a number.
type OptionalInt64 struct {
	Set   bool
	Value *int64
}

// TypeUpdate is a partial update of a todo type; nil fields are left alone.
type TypeUpdate struct {
	Name        *string
	SortOrder   *int64
	ConnectorID OptionalInt64
}

// TypeRepository stores todo types.
type TypeRepository interface {
	// List returns the types ordered by sort order then id.
	List(ctx context.Context) ([]Type, error)
	// Add appends a type after the last one and returns its id; a name already in use is ErrTypeDuplicate.
	Add(ctx context.Context, name string) (int64, error)
	// SetInstruction stores the instruction, or returns ErrTypeNotFound.
	SetInstruction(ctx context.Context, id int64, instruction string) error
	// Update applies the changes in one transaction, or returns ErrTypeNotFound, ErrTypeDuplicate or ErrUnknownConnector.
	Update(ctx context.Context, id int64, update TypeUpdate) error
	// Delete removes the type, clears it from todos that use it and returns how many todos were cleared.
	Delete(ctx context.Context, id int64, at time.Time) (int64, error)
}

// ConnectorOption is one choice of a connector parameter: the value to store and the text that names it.
type ConnectorOption struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// ConnectorParam is a parameter an external connector asks of its todos. Options are the cached choices of a parameter
// that has an options source, empty for a parameter that has none or whose choices were never fetched; a parameter with
// options takes one of their values.
type ConnectorParam struct {
	Name        string            `json:"name"`
	Label       string            `json:"label"`
	Description string            `json:"description"`
	Required    bool              `json:"required"`
	Default     *string           `json:"default"`
	Options     []ConnectorOption `json:"options,omitempty"`
}

// Connector is the part of an external todo connector the todo tools show.
type Connector struct {
	ID     int64
	Name   string
	Params []ConnectorParam
}

// ConnectorCatalog is every connector and which one todos without a type use.
type ConnectorCatalog struct {
	Connectors         []Connector
	DefaultConnectorID *int64
}

// Find returns the connector with id.
func (catalog ConnectorCatalog) Find(id int64) (Connector, bool) {
	for _, connector := range catalog.Connectors {
		if connector.ID == id {
			return connector, true
		}
	}
	return Connector{}, false
}

// ConnectorReader reads the connectors.
type ConnectorReader interface {
	Catalog(ctx context.Context) (ConnectorCatalog, error)
}

// ResolveParamValue is the stored value, else the default, else empty.
func ResolveParamValue(stored, fallback *string) string {
	for _, candidate := range []*string{stored, fallback} {
		if candidate != nil {
			if trimmed := strings.TrimSpace(*candidate); trimmed != "" {
				return trimmed
			}
		}
	}
	return ""
}
