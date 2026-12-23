package todosync

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

// Limits of a connector.
const (
	NameMinChars          = 1
	NameMaxChars          = 40
	MaxParams             = 10
	ParamLabelMaxChars    = 40
	ParamDescriptionChars = 200
	ParamDefaultMaxChars  = 500
)

// ErrNotFound is a connector that does not exist.
var ErrNotFound = errors.New("找不到該連接器")

// Param is an extra argument a connector's tool needs; {{param.<name>}} in a template stands for its value.
// OptionsSource, when set, says where the choices of the value come from.
type Param struct {
	Name          string         `json:"name"`
	Label         string         `json:"label"`
	Description   string         `json:"description"`
	Required      bool           `json:"required"`
	Default       *string        `json:"default"`
	OptionsSource *OptionsSource `json:"options_source,omitempty"`
}

// Connector says how todos are pushed to an external MCP server.
type Connector struct {
	ID         int64
	Name       string
	Enabled    bool
	URL        string
	Token      string
	CreateTool string
	CreateArgs map[string]any
	IDPath     string
	// UpdateTool and UpdateArgs are both set or both nil.
	UpdateTool *string
	UpdateArgs map[string]any
	Statuses   StatusMap
	Params     []Param
}

// Input is a connector as the console sends it; the fields are not checked yet.
type Input struct {
	Name       string
	Enabled    bool
	URL        string
	Token      string
	CreateTool string
	CreateArgs any
	IDPath     string
	UpdateTool *string
	// UpdateArgs is nil when the input has none.
	UpdateArgs any
	StatusMap  any
	Params     any
}

func invalid(message string) error { return &InvalidError{Message: message} }

// Normalize checks the input as the connector rules require and returns the connector to store: a trimmed name of
// 1 to 40 characters, an http or https URL, a create tool, valid parameters, templates that use known placeholders,
// an update template exactly when there is an update tool, and a complete status map.
func Normalize(input Input) (Connector, error) {
	name := strings.TrimSpace(input.Name)
	if length := utf8.RuneCountInString(name); length < NameMinChars || length > NameMaxChars {
		return Connector{}, invalid(fmt.Sprintf("名稱需為 1 到 %d 個字", NameMaxChars))
	}
	url := strings.TrimSpace(input.URL)
	if !ValidMCPURL(url) {
		return Connector{}, invalid("MCP 網址必須是 http 或 https")
	}
	createTool := strings.TrimSpace(input.CreateTool)
	if createTool == "" {
		return Connector{}, invalid("新增工具不可為空")
	}
	params, err := NormalizeParams(input.Params)
	if err != nil {
		return Connector{}, err
	}
	defined := make([]string, 0, len(params))
	for _, param := range params {
		defined = append(defined, param.Name)
	}
	if err := ValidateTemplate(input.CreateArgs, Create, defined); err != nil {
		return Connector{}, err
	}
	updateTool := ""
	if input.UpdateTool != nil {
		updateTool = strings.TrimSpace(*input.UpdateTool)
	}
	var updateTemplate *string
	var updateArgs map[string]any
	switch {
	case updateTool != "" && input.UpdateArgs != nil:
		if err := ValidateTemplate(input.UpdateArgs, Update, defined); err != nil {
			return Connector{}, err
		}
		updateArgs = input.UpdateArgs.(map[string]any)
		updateTemplate = &updateTool
	case updateTool != "":
		return Connector{}, invalid("有更新工具時必須提供更新參數範本")
	case input.UpdateArgs != nil:
		return Connector{}, invalid("未設定更新工具時不能有更新參數範本")
	}
	statuses, err := ParseStatusMap(input.StatusMap)
	if err != nil {
		return Connector{}, err
	}
	return Connector{
		Name: name, Enabled: input.Enabled, URL: url, Token: input.Token, CreateTool: createTool,
		CreateArgs: input.CreateArgs.(map[string]any), IDPath: strings.TrimSpace(input.IDPath),
		UpdateTool: updateTemplate, UpdateArgs: updateArgs, Statuses: statuses, Params: params,
	}, nil
}

// NormalizeParams checks the parameter definitions: at most 10, unique legal names, a label of 1 to 40 characters, a
// description of at most 200, a boolean required, a default of at most 500 characters (blank is none) and an optional
// options source.
func NormalizeParams(value any) ([]Param, error) {
	items, isArray := value.([]any)
	if !isArray {
		return nil, invalid("參數定義必須是陣列")
	}
	if len(items) > MaxParams {
		return nil, invalid(fmt.Sprintf("參數最多 %d 個", MaxParams))
	}
	seen := map[string]bool{}
	params := make([]Param, 0, len(items))
	for _, item := range items {
		object, isObject := item.(map[string]any)
		if !isObject {
			return nil, invalid("參數定義必須是物件")
		}
		name, isName := object["name"].(string)
		if !isName {
			return nil, invalid("參數名稱不正確")
		}
		if !ValidParamName(name) {
			return nil, invalid("參數名稱格式不正確")
		}
		if seen[name] {
			return nil, invalid("參數名稱重複")
		}
		seen[name] = true
		label, isLabel := object["label"].(string)
		if !isLabel {
			return nil, invalid("參數顯示名稱不正確")
		}
		label = strings.TrimSpace(label)
		if length := utf8.RuneCountInString(label); length < 1 || length > ParamLabelMaxChars {
			return nil, invalid(fmt.Sprintf("參數顯示名稱需為 1 到 %d 個字", ParamLabelMaxChars))
		}
		description, isDescription := object["description"].(string)
		if !isDescription {
			return nil, invalid("參數說明不正確")
		}
		if utf8.RuneCountInString(description) > ParamDescriptionChars {
			return nil, invalid(fmt.Sprintf("參數說明最多 %d 個字", ParamDescriptionChars))
		}
		required, isBool := object["required"].(bool)
		if !isBool {
			return nil, invalid("參數是否必填必須是布林值")
		}
		defaultValue, err := normalizeDefault(object["default"])
		if err != nil {
			return nil, err
		}
		source, err := NormalizeOptionsSource(object["options_source"])
		if err != nil {
			return nil, err
		}
		params = append(params, Param{Name: name, Label: label, Description: description, Required: required, Default: defaultValue, OptionsSource: source})
	}
	return params, nil
}

func normalizeDefault(value any) (*string, error) {
	switch typed := value.(type) {
	case nil:
		return nil, nil
	case string:
		if utf8.RuneCountInString(typed) > ParamDefaultMaxChars {
			return nil, invalid(fmt.Sprintf("參數預設值最多 %d 個字", ParamDefaultMaxChars))
		}
		if trimmed := strings.TrimSpace(typed); trimmed != "" {
			return &trimmed, nil
		}
		return nil, nil
	default:
		return nil, invalid("參數預設值必須是字串或 null")
	}
}

// Settings route todos to connectors: the connector of a todo without a type and how often the sync runs.
type Settings struct {
	IntervalHours      int64
	DefaultConnectorID *int64
}

// Interval limits and default, in hours.
const (
	MinIntervalHours     = 1
	MaxIntervalHours     = 24
	DefaultIntervalHours = 3
)

// ValidateSettings checks the interval: 1 to 24 hours.
func ValidateSettings(settings Settings) error {
	if settings.IntervalHours < MinIntervalHours || settings.IntervalHours > MaxIntervalHours {
		return invalid("間隔必須是 1 到 24 小時")
	}
	return nil
}

// ConnectorStore stores connectors. Deleting one clears it from the types and the default connector and deletes its
// links and run.
type ConnectorStore interface {
	List(ctx context.Context) ([]Connector, error)
	// Get returns the connector, or ErrNotFound.
	Get(ctx context.Context, id int64) (Connector, error)
	// Add stores the connector and returns its id; a name in use is an *InvalidError.
	Add(ctx context.Context, connector Connector) (int64, error)
	// Replace overwrites the connector, or returns ErrNotFound; a name in use is an *InvalidError.
	Replace(ctx context.Context, id int64, connector Connector) error
	// Delete removes the connector, or returns ErrNotFound.
	Delete(ctx context.Context, id int64) error
}

// SettingsStore stores the sync settings; without a saved row the interval is DefaultIntervalHours.
type SettingsStore interface {
	Settings(ctx context.Context) (Settings, error)
	// SaveSettings overwrites the settings; a default connector that does not exist is an *InvalidError.
	SaveSettings(ctx context.Context, settings Settings) error
}

// RemoteTool is a tool an external MCP server lists.
type RemoteTool struct {
	Name        string
	Description *string
	InputSchema any
	// ReadOnlyHint and DestructiveHint are the MCP annotations of the tool; DestructiveHint is nil when unset.
	ReadOnlyHint    bool
	DestructiveHint *bool
}

// ToolResult is what a tool call returned.
type ToolResult struct {
	// Text is the text content, at most ResultTextLimit characters.
	Text string
	// Content is the same text content, at most ResultContentLimit characters.
	Content    string
	Structured any
	IsError    bool
}

// Remote calls external MCP servers; errors never contain the token.
type Remote interface {
	ListTools(ctx context.Context, url, token string) ([]RemoteTool, error)
	CallTool(ctx context.Context, url, token, name string, arguments map[string]any) (ToolResult, error)
}
