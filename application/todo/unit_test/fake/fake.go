// Package fake holds in-memory test doubles for the todo application layer.
package fake

import (
	"context"
	"sort"
	"sync"
	"time"

	"telebrain/domain/event"
	"telebrain/domain/todo"
)

// Todos is an in-memory todo.Repository.
type Todos struct {
	mutex   sync.Mutex
	rows    map[int64]todo.Todo
	lastID  int64
	Types   map[int64]string
	Advices map[int64]bool
	// FailWith makes every write fail with this error when set.
	FailWith error
	// Patches are the patches Update wrote, in order.
	Patches []todo.Patch
}

var _ todo.Repository = (*Todos)(nil)

// NewTodos creates an empty repository.
func NewTodos() *Todos {
	return &Todos{rows: map[int64]todo.Todo{}, Types: map[int64]string{}, Advices: map[int64]bool{}}
}

// Seed stores a todo as is and returns its id.
func (repository *Todos) Seed(row todo.Todo) int64 {
	repository.mutex.Lock()
	defer repository.mutex.Unlock()
	repository.lastID++
	row.ID = repository.lastID
	repository.rows[row.ID] = row
	return row.ID
}

// Create inserts a todo.
func (repository *Todos) Create(_ context.Context, draft todo.Draft) (int64, error) {
	if repository.FailWith != nil {
		return 0, repository.FailWith
	}
	status := draft.Status
	if status == "" {
		status = todo.StatusOpen
	}
	return repository.Seed(todo.Todo{
		Title: draft.Title, Content: draft.Content, Status: status, DueAt: draft.DueAt, StartAt: draft.StartAt,
		TypeID: draft.TypeID, SourceType: draft.SourceType, Source: draft.Source, Params: draft.Params,
	}), nil
}

// Get returns a todo.
func (repository *Todos) Get(_ context.Context, id int64) (todo.Todo, error) {
	repository.mutex.Lock()
	defer repository.mutex.Unlock()
	row, isStored := repository.rows[id]
	if !isStored {
		return todo.Todo{}, todo.ErrNotFound
	}
	if row.TypeID != nil {
		name := repository.Types[*row.TypeID]
		row.TypeName = &name
	}
	return row, nil
}

// Update applies the patch the way the real repository does, with the lock held across change.
func (repository *Todos) Update(_ context.Context, id int64, change func(current todo.Todo) (*todo.Patch, error)) (bool, error) {
	if repository.FailWith != nil {
		return false, repository.FailWith
	}
	repository.mutex.Lock()
	defer repository.mutex.Unlock()
	row, isStored := repository.rows[id]
	if !isStored {
		return false, todo.ErrNotFound
	}
	current := row
	if current.TypeID != nil {
		name := repository.Types[*current.TypeID]
		current.TypeName = &name
	}
	patch, err := change(current)
	if err != nil || patch == nil {
		return false, err
	}
	if patch.TypeID.Set && patch.TypeID.Value != nil {
		if _, isKnown := repository.Types[*patch.TypeID.Value]; !isKnown {
			return false, todo.ErrTypeNotFound
		}
	}
	if patch.Advice.Set && patch.Advice.Value != nil && !repository.Advices[*patch.Advice.Value] {
		return false, todo.ErrUnknownAdvice
	}
	if patch.Title != nil {
		row.Title = *patch.Title
	}
	if patch.Content != nil {
		row.Content = *patch.Content
	}
	if patch.TypeID.Set {
		row.TypeID = patch.TypeID.Value
	}
	if patch.StartAt.Set {
		row.StartAt = patch.StartAt.Value
	}
	if patch.DueAt.Set {
		row.DueAt = patch.DueAt.Value
	}
	if patch.Status != nil {
		row.Status = *patch.Status
	}
	switch patch.Completed {
	case todo.CompletedNow:
		completedAt := patch.At
		row.CompletedAt = &completedAt
	case todo.CompletedClear:
		row.CompletedAt = nil
	}
	if patch.Params.Set {
		row.Params = patch.Params.Value
	}
	repository.rows[id] = row
	repository.Patches = append(repository.Patches, *patch)
	return true, nil
}

func (repository *Todos) sorted(keep func(todo.Todo) bool) []todo.Todo {
	repository.mutex.Lock()
	defer repository.mutex.Unlock()
	var out []todo.Todo
	for _, row := range repository.rows {
		if keep(row) {
			out = append(out, row)
		}
	}
	sort.Slice(out, func(left, right int) bool { return out[left].ID < out[right].ID })
	return out
}

// ListByStatus lists todos by id.
func (repository *Todos) ListByStatus(_ context.Context, status string, _ int) ([]todo.Todo, error) {
	return repository.sorted(func(row todo.Todo) bool { return status == "" || row.Status == status }), nil
}

// ListActive lists open and doing todos by id.
func (repository *Todos) ListActive(_ context.Context, _ int) ([]todo.Todo, error) {
	return repository.sorted(func(row todo.Todo) bool { return row.Status == todo.StatusOpen || row.Status == todo.StatusDoing }), nil
}

// ListDoneWithCompletedAt lists done todos with a completion time, newest first, then by id descending.
func (repository *Todos) ListDoneWithCompletedAt(_ context.Context, limit int) ([]todo.Todo, error) {
	rows := repository.sorted(func(row todo.Todo) bool { return row.Status == todo.StatusDone && row.CompletedAt != nil })
	sort.SliceStable(rows, func(left, right int) bool {
		if !rows[left].CompletedAt.Equal(*rows[right].CompletedAt) {
			return rows[left].CompletedAt.After(*rows[right].CompletedAt)
		}
		return rows[left].ID > rows[right].ID
	})
	if len(rows) > limit {
		rows = rows[:limit]
	}
	return rows, nil
}

// ListDoneDueBetween lists the done todos due from through to by id.
func (repository *Todos) ListDoneDueBetween(_ context.Context, from, to string) ([]todo.Todo, error) {
	return repository.sorted(func(row todo.Todo) bool {
		return row.Status == todo.StatusDone && row.DueAt != nil && row.DueAt.Date() >= from && row.DueAt.Date() <= to
	}), nil
}

// Exists reports whether the todo exists.
func (repository *Todos) Exists(_ context.Context, id int64) (bool, error) {
	repository.mutex.Lock()
	defer repository.mutex.Unlock()
	_, isStored := repository.rows[id]
	return isStored, nil
}

// TypeExists reports whether the todo type exists.
func (repository *Todos) TypeExists(_ context.Context, typeID int64) (bool, error) {
	_, isStored := repository.Types[typeID]
	return isStored, nil
}

// AdviceExists reports whether the advice exists.
func (repository *Todos) AdviceExists(_ context.Context, adviceID int64) (bool, error) {
	return repository.Advices[adviceID], nil
}

// Publisher records published topics.
type Publisher struct {
	mutex  sync.Mutex
	topics []event.Topic
}

var _ event.Publisher = (*Publisher)(nil)

// Publish records the topic.
func (publisher *Publisher) Publish(topic event.Topic) {
	publisher.mutex.Lock()
	defer publisher.mutex.Unlock()
	publisher.topics = append(publisher.topics, topic)
}

// Topics returns the recorded topics in order.
func (publisher *Publisher) Topics() []event.Topic {
	publisher.mutex.Lock()
	defer publisher.mutex.Unlock()
	return append([]event.Topic(nil), publisher.topics...)
}

// TypeStore is an in-memory todo.TypeRepository.
type TypeStore struct {
	mutex      sync.Mutex
	rows       []todo.Type
	lastID     int64
	Connectors map[int64]bool
	// FailWith makes every write fail with this error when set.
	FailWith error
}

var _ todo.TypeRepository = (*TypeStore)(nil)

// NewTypeStore creates an empty store.
func NewTypeStore() *TypeStore { return &TypeStore{Connectors: map[int64]bool{}} }

// List returns the types ordered by sort order then id.
func (store *TypeStore) List(context.Context) ([]todo.Type, error) {
	store.mutex.Lock()
	defer store.mutex.Unlock()
	out := append([]todo.Type(nil), store.rows...)
	sort.SliceStable(out, func(left, right int) bool {
		if out[left].SortOrder != out[right].SortOrder {
			return out[left].SortOrder < out[right].SortOrder
		}
		return out[left].ID < out[right].ID
	})
	return out, nil
}

func (store *TypeStore) index(id int64) int {
	for position, row := range store.rows {
		if row.ID == id {
			return position
		}
	}
	return -1
}

// Add appends a type.
func (store *TypeStore) Add(_ context.Context, name string) (int64, error) {
	if store.FailWith != nil {
		return 0, store.FailWith
	}
	store.mutex.Lock()
	defer store.mutex.Unlock()
	for _, row := range store.rows {
		if row.Name == name {
			return 0, todo.ErrTypeDuplicate
		}
	}
	store.lastID++
	store.rows = append(store.rows, todo.Type{ID: store.lastID, Name: name, SortOrder: int64(len(store.rows))})
	return store.lastID, nil
}

// SetInstruction stores the instruction.
func (store *TypeStore) SetInstruction(_ context.Context, id int64, instruction string) error {
	store.mutex.Lock()
	defer store.mutex.Unlock()
	position := store.index(id)
	if position < 0 {
		return todo.ErrTypeNotFound
	}
	store.rows[position].AIInstruction = instruction
	return nil
}

// Update applies a partial update.
func (store *TypeStore) Update(_ context.Context, id int64, update todo.TypeUpdate) error {
	if store.FailWith != nil {
		return store.FailWith
	}
	store.mutex.Lock()
	defer store.mutex.Unlock()
	position := store.index(id)
	if position < 0 {
		return todo.ErrTypeNotFound
	}
	if update.ConnectorID.Set && update.ConnectorID.Value != nil && !store.Connectors[*update.ConnectorID.Value] {
		return todo.ErrUnknownConnector
	}
	if update.Name != nil {
		store.rows[position].Name = *update.Name
	}
	if update.SortOrder != nil {
		store.rows[position].SortOrder = *update.SortOrder
	}
	if update.ConnectorID.Set {
		store.rows[position].ConnectorID = update.ConnectorID.Value
	}
	return nil
}

// Delete removes a type.
func (store *TypeStore) Delete(_ context.Context, id int64, _ time.Time) (int64, error) {
	if store.FailWith != nil {
		return 0, store.FailWith
	}
	store.mutex.Lock()
	defer store.mutex.Unlock()
	position := store.index(id)
	if position < 0 {
		return 0, todo.ErrTypeNotFound
	}
	store.rows = append(store.rows[:position], store.rows[position+1:]...)
	return 0, nil
}

// Connectors is a fixed connector catalog.
type Connectors todo.ConnectorCatalog

var _ todo.ConnectorReader = Connectors{}

// Catalog returns the catalog.
func (connectors Connectors) Catalog(context.Context) (todo.ConnectorCatalog, error) {
	return todo.ConnectorCatalog(connectors), nil
}
