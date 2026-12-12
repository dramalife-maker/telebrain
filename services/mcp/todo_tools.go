package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strconv"
	"strings"

	todocommand "telebrain/application/todo/command"
	tododto "telebrain/application/todo/dto"
	todoquery "telebrain/application/todo/query"
	typequery "telebrain/application/todotype/query"
	"telebrain/domain/entityref"
	"telebrain/domain/todo"
	"telebrain/domain/todosync"
	"telebrain/domain/untrusted"

	"pkg/taipei"
)

const (
	statusActive = "active"
	statusAll    = "all"

	blankTitleMessage = "錯誤：標題不能空白。"
)

// LinkedAdvice finds the advice a todo is linked to, ids ascending.
type LinkedAdvice interface {
	OfTodo(ctx context.Context, todoID int64) ([]int64, error)
}

// TodoTools are the mytodo_* tools. Every method answers with the text the brain reads, errors included.
type TodoTools struct {
	createTodo  *todocommand.CreateTodo
	updateTodo  *todocommand.UpdateTodo
	setStatus   *todocommand.SetTodoStatus
	getTodo     *todoquery.GetTodo
	listTodos   *todoquery.ListTodosByStatus
	listDone    *todoquery.ListCompletedTodos
	typeCatalog *typequery.GetTypeCatalog
	// syncSwitch decides whether the answers carry connector information.
	syncSwitch todosync.FeatureSwitch
	advice     LinkedAdvice
	// clients names the outside clients that added todos; nil names them by id.
	clients ExternalClients
}

// NewTodoTools creates the tools.
func NewTodoTools(
	createTodo *todocommand.CreateTodo,
	updateTodo *todocommand.UpdateTodo,
	setStatus *todocommand.SetTodoStatus,
	getTodo *todoquery.GetTodo,
	listTodos *todoquery.ListTodosByStatus,
	listDone *todoquery.ListCompletedTodos,
	typeCatalog *typequery.GetTypeCatalog,
	syncSwitch todosync.FeatureSwitch,
	advice LinkedAdvice,
	clients ExternalClients,
) *TodoTools {
	return &TodoTools{
		createTodo: createTodo, updateTodo: updateTodo, setStatus: setStatus,
		getTodo: getTodo, listTodos: listTodos, listDone: listDone, typeCatalog: typeCatalog,
		syncSwitch: syncSwitch,
		advice:     advice,
		clients:    clients,
	}
}

// Add creates a todo and answers with its confirmation card.
func (tools *TodoTools) Add(ctx context.Context, arguments AddArguments) string {
	if strings.TrimSpace(arguments.Title) == "" {
		return blankTitleMessage
	}
	typeID, message := tools.optionalType(ctx, arguments.Type)
	if message != "" {
		return message
	}
	content := ""
	if arguments.Content != nil {
		content = *arguments.Content
	}
	id, err := tools.createTodo.Handle(ctx, tododto.CreateTodoInput{
		Title: arguments.Title, Content: content, TypeID: typeID, StartAt: arguments.StartAt, DueAt: arguments.DueAt,
		Params: arguments.Params,
		Source: tododto.Source{AdviceID: arguments.AdviceID, ChatID: string(arguments.ChatID), ThreadID: string(arguments.ThreadID)},
	})
	if err != nil {
		return writeMessage(err, arguments.AdviceID, 0)
	}
	return tools.card(ctx, actionAdd, id, fmt.Sprintf("已新增待辦 %s", entityref.Format(entityref.Todo, id)))
}

// List answers with one line per todo, or a notice when nothing matches.
func (tools *TodoTools) List(ctx context.Context, arguments ListArguments) string {
	status := statusActive
	if arguments.Status != nil {
		status = *arguments.Status
	}
	if status != statusAll && status != statusActive && !todo.IsValidStatus(status) {
		return fmt.Sprintf("錯誤：status 只能是 'active'、%s 或 'all'。", validStatusList())
	}
	rows, err := tools.listTodos.Handle(ctx, status)
	if err != nil {
		return "錯誤：" + err.Error()
	}
	lineOf := tools.lineWriter(ctx)
	lines := make([]string, 0, len(rows))
	for _, row := range rows {
		hidden, err := tools.hiddenOutside(ctx, row)
		if err != nil {
			return "錯誤：" + err.Error()
		}
		if !hidden {
			lines = append(lines, lineOf(row))
		}
	}
	if len(lines) == 0 {
		return "沒有符合的待辦。"
	}
	return strings.Join(lines, "\n")
}

// Get answers with the line of a todo followed by its content, params and linked advice; empty fields are left out.
// Params that are not a JSON object of strings stay as they are on the line.
func (tools *TodoTools) Get(ctx context.Context, arguments IDArguments) string {
	row, err := tools.getTodo.Handle(ctx, arguments.TodoID)
	if errors.Is(err, todo.ErrNotFound) {
		return notFoundMessage(arguments.TodoID)
	}
	if err != nil {
		return "錯誤：" + err.Error()
	}
	hidden, err := tools.hiddenOutside(ctx, row)
	if err != nil {
		return "錯誤：" + err.Error()
	}
	if hidden {
		return notFoundMessage(arguments.TodoID)
	}
	advice, err := tools.advice.OfTodo(ctx, row.ID)
	if err != nil {
		return "錯誤：" + err.Error()
	}
	var params map[string]string
	if row.Params != nil && json.Unmarshal([]byte(*row.Params), &params) == nil {
		row.Params = nil
	}
	lines := []string{tools.lineWriter(ctx)(row)}
	if strings.TrimSpace(row.Content) != "" {
		content := row.Content
		if isUntrusted(ctx, row) {
			content = untrusted.Block("external_todo", content)
		}
		lines = append(lines, "內容：", content)
	}
	if len(params) > 0 {
		lines = append(lines, "參數：")
		for _, key := range slices.Sorted(maps.Keys(params)) {
			lines = append(lines, key+"="+params[key])
		}
	}
	if len(advice) > 0 {
		lines = append(lines, "連到的建議："+entityList(entityref.Advice, advice))
	}
	return strings.Join(lines, "\n")
}

// entityList names the entities of one kind, joined with 、.
func entityList(kind entityref.Kind, ids []int64) string {
	names := make([]string, len(ids))
	for index, id := range ids {
		names[index] = entityref.Format(kind, id)
	}
	return strings.Join(names, "、")
}

// Completed answers with one line per todo completed within the Taiwan date range (To is From when empty), newest first.
func (tools *TodoTools) Completed(ctx context.Context, arguments CompletedArguments) string {
	to := arguments.To
	if to == "" {
		to = arguments.From
	}
	rows, err := tools.listDone.Handle(ctx, tododto.ListCompletedInput{From: arguments.From, To: to})
	var invalidRange *tododto.InvalidRangeError
	switch {
	case errors.As(err, &invalidRange):
		return "錯誤：" + invalidRange.Message
	case err != nil:
		return "錯誤：" + err.Error()
	}
	lineOf := tools.lineWriter(ctx)
	lines := make([]string, 0, len(rows))
	for _, row := range rows {
		hidden, err := tools.hiddenOutside(ctx, row.Todo)
		if err != nil {
			return "錯誤：" + err.Error()
		}
		if !hidden {
			lines = append(lines, lineOf(row.Todo))
		}
	}
	if len(lines) == 0 {
		return "這段期間沒有完成的待辦。"
	}
	return strings.Join(lines, "\n")
}

// Update patches a todo and answers with its confirmation card.
func (tools *TodoTools) Update(ctx context.Context, arguments UpdateArguments) string {
	if arguments.Title != nil && strings.TrimSpace(*arguments.Title) == "" {
		return blankTitleMessage
	}
	input := tododto.UpdateTodoInput{
		ID: arguments.TodoID, Title: arguments.Title, Params: arguments.Params,
		Content: optionalText(arguments.Content), StartAt: optionalText(arguments.StartAt), DueAt: optionalText(arguments.DueAt),
	}
	if arguments.Type != nil {
		typeID, message := tools.optionalType(ctx, arguments.Type)
		if message != "" {
			return message
		}
		input.TypeID = todo.OptionalInt64{Set: true, Value: typeID}
	}
	var adviceID *int64
	if arguments.AdviceID != nil {
		input.Advice.Set = true
		if text := strings.TrimSpace(string(*arguments.AdviceID)); text != "" {
			number, err := strconv.ParseInt(text, 10, 64)
			if err != nil || number < 1 {
				return "錯誤：advice_id 必須是建議編號（整數），或用空字串解除連結。"
			}
			adviceID, input.Advice.Value = &number, &number
		}
	}
	if err := tools.updateTodo.Handle(ctx, input); err != nil {
		return writeMessage(err, adviceID, arguments.TodoID)
	}
	return tools.card(ctx, actionUpdate, arguments.TodoID, fmt.Sprintf("待辦 %s 已更新。", entityref.Format(entityref.Todo, arguments.TodoID)))
}

// Start marks a todo as doing.
func (tools *TodoTools) Start(ctx context.Context, arguments IDArguments) string {
	return tools.changeStatus(ctx, arguments.TodoID, todo.StatusDoing, actionStart)
}

// Complete marks a todo as done.
func (tools *TodoTools) Complete(ctx context.Context, arguments IDArguments) string {
	return tools.changeStatus(ctx, arguments.TodoID, todo.StatusDone, actionComplete)
}

// Cancel marks a todo as cancelled.
func (tools *TodoTools) Cancel(ctx context.Context, arguments IDArguments) string {
	return tools.changeStatus(ctx, arguments.TodoID, todo.StatusCancelled, actionCancel)
}

// typeListEntry is one type of the mytodo_type_list answer; a nil Name is the entry for todos without a type.
type typeListEntry struct {
	Connector   *string               `json:"connector"`
	Instruction string                `json:"instruction"`
	Name        *string               `json:"name"`
	Params      []todo.ConnectorParam `json:"params"`
}

// TypeList answers with the todo types, their instructions and connector parameter definitions as JSON; the
// connector fields stay empty while the todo sync is off.
func (tools *TodoTools) TypeList(ctx context.Context) string {
	catalog, err := tools.typeCatalog.Handle(ctx)
	if err != nil {
		return "錯誤：" + err.Error()
	}
	if !tools.syncEnabled(ctx) {
		catalog.Connectors = todo.ConnectorCatalog{}
	}
	entries := make([]typeListEntry, 0, len(catalog.Types)+1)
	for _, stored := range catalog.Types {
		name := stored.Name
		entry := typeListEntry{Name: &name, Instruction: stored.AIInstruction, Params: []todo.ConnectorParam{}}
		fillConnector(&entry, catalog.Connectors, stored.ConnectorID)
		entries = append(entries, entry)
	}
	fallback := typeListEntry{Params: []todo.ConnectorParam{}}
	fillConnector(&fallback, catalog.Connectors, catalog.Connectors.DefaultConnectorID)
	entries = append(entries, fallback)

	encoded, err := json.Marshal(struct {
		Types []typeListEntry `json:"types"`
	}{entries})
	if err != nil {
		return "錯誤：" + err.Error()
	}
	return string(encoded)
}

func fillConnector(entry *typeListEntry, catalog todo.ConnectorCatalog, connectorID *int64) {
	if connectorID == nil {
		return
	}
	connector, isFound := catalog.Find(*connectorID)
	if !isFound {
		return
	}
	name := connector.Name
	entry.Connector = &name
	if connector.Params != nil {
		entry.Params = connector.Params
	}
}

func (tools *TodoTools) changeStatus(ctx context.Context, id int64, status string, action cardAction) string {
	result, err := tools.setStatus.Handle(ctx, id, status)
	if err != nil {
		return writeMessage(err, nil, id)
	}
	switch {
	case result.Changed:
		return tools.card(ctx, action, id, fmt.Sprintf("待辦 %s 已%s。", entityref.Format(entityref.Todo, id), action.label))
	case result.Exists:
		return fmt.Sprintf("待辦 %s 本來就是這個狀態，沒有改動。", entityref.Format(entityref.Todo, id))
	default:
		return notFoundMessage(id)
	}
}

// card reads the todo back and renders its confirmation card; fallback is answered when it cannot be read.
func (tools *TodoTools) card(ctx context.Context, action cardAction, id int64, fallback string) string {
	row, err := tools.getTodo.Handle(ctx, id)
	if err != nil {
		return fallback
	}
	if hidden, err := tools.hiddenOutside(ctx, row); hidden || err != nil {
		return fallback
	}
	var connector *todo.Connector
	if tools.syncEnabled(ctx) {
		if catalog, err := tools.typeCatalog.Handle(ctx); err == nil {
			connector = connectorOf(catalog, row.TypeID)
		}
	}
	mark := ""
	if isUntrusted(ctx, row) {
		mark = outsideMark(escapeRichMarkdown(tools.outsideNamer(ctx)(row)))
		row = sanitized(row)
	}
	return buildCard(action, mark, row, connector)
}

// syncEnabled reads the todo sync switch; a switch that cannot be read is off.
func (tools *TodoTools) syncEnabled(ctx context.Context) bool {
	enabled, err := tools.syncSwitch.Enabled(ctx)
	if err != nil {
		slog.WarnContext(ctx, "could not read the todo sync switch", "error", err)
		return false
	}
	return enabled
}

// connectorOf is the connector a todo of the given type routes to, or nil.
func connectorOf(catalog typequery.TypeCatalog, typeID *int64) *todo.Connector {
	connectorID := catalog.Connectors.DefaultConnectorID
	if typeID != nil {
		connectorID = nil
		for _, stored := range catalog.Types {
			if stored.ID == *typeID {
				connectorID = stored.ConnectorID
			}
		}
	}
	if connectorID == nil {
		return nil
	}
	connector, isFound := catalog.Connectors.Find(*connectorID)
	if !isFound {
		return nil
	}
	return &connector
}

// optionalType resolves a type name; a blank or omitted name is no type. A non-empty message is the error answer.
func (tools *TodoTools) optionalType(ctx context.Context, name *string) (*int64, string) {
	if name == nil || strings.TrimSpace(*name) == "" {
		return nil, ""
	}
	wanted := strings.TrimSpace(*name)
	catalog, err := tools.typeCatalog.Handle(ctx)
	if err != nil {
		return nil, "錯誤：" + err.Error()
	}
	names := make([]string, 0, len(catalog.Types))
	for _, stored := range catalog.Types {
		if stored.Name == wanted {
			id := stored.ID
			return &id, ""
		}
		names = append(names, stored.Name)
	}
	if len(names) == 0 {
		return nil, fmt.Sprintf("錯誤：沒有類型「%s」。目前沒有設定任何類型。", wanted)
	}
	return nil, fmt.Sprintf("錯誤：沒有類型「%s」。目前有：%s。", wanted, strings.Join(names, "、"))
}

// optionalText turns an omitted argument into an unchanged field and a given one (blank clears) into a patch.
func optionalText(value *string) todo.OptionalString {
	if value == nil {
		return todo.OptionalString{}
	}
	return todo.OptionalString{Set: true, Value: value}
}

func notFoundMessage(id int64) string {
	return fmt.Sprintf("錯誤：找不到待辦 %s。", entityref.Format(entityref.Todo, id))
}

// writeMessage is the error answer of a failed write; adviceID and todoID name what a failure refers to.
func writeMessage(err error, adviceID *int64, todoID int64) string {
	switch {
	case errors.Is(err, todo.ErrNotFound):
		if todoID == 0 {
			return "錯誤：找不到待辦。"
		}
		return notFoundMessage(todoID)
	case errors.Is(err, todo.ErrBlankTitle):
		return blankTitleMessage
	case errors.Is(err, todo.ErrTitleTooLong):
		return "錯誤：標題不可超過 200 字。"
	case errors.Is(err, todo.ErrBadDate):
		return "錯誤：日期格式須為 YYYY-MM-DD 或 YYYY-MM-DD HH:MM。"
	case errors.Is(err, todo.ErrStartAfterDue):
		return "錯誤：開始時間不可晚於期限。"
	case errors.Is(err, todo.ErrUnknownType):
		return "錯誤：找不到這個類型。"
	case errors.Is(err, todo.ErrInvalidStatus):
		return "錯誤：狀態不正確。"
	case errors.Is(err, todo.ErrUnknownAdvice) && adviceID != nil:
		return fmt.Sprintf("錯誤：找不到建議 %s。", entityref.Format(entityref.Advice, *adviceID))
	default:
		return "錯誤：" + err.Error()
	}
}

// validStatusList is the status names quoted and joined with 、.
func validStatusList() string {
	return "'open'、'doing'、'done'、'cancelled'"
}

// completedLayout is the completion time of a todo line, in Taiwan time.
const completedLayout = "2006-01-02 15:04"

// formatTodoLine is one line of mytodo_list and mytodo_completed.
func formatTodoLine(row todo.Todo) string {
	line := fmt.Sprintf("%s [%s] %s", entityref.Format(entityref.Todo, row.ID), row.Status, row.DisplayTitle())
	if row.TypeName != nil && *row.TypeName != "" {
		line += fmt.Sprintf(" [類型 %s]", *row.TypeName)
	}
	if row.StartAt != nil {
		line += fmt.Sprintf(" (開始 %s)", row.StartAt.String())
	}
	if row.DueAt != nil {
		line += fmt.Sprintf(" (期限 %s)", row.DueAt.String())
	}
	if row.CompletedAt != nil {
		line += " （完成 " + taipei.In(*row.CompletedAt).Format(completedLayout) + "）"
	}
	if row.Params != nil && *row.Params != "" {
		line += " params=" + *row.Params
	}
	return line
}
