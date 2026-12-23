package todosync

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Limits of the cached options of a parameter.
const (
	MaxOptions          = 200
	OptionValueMaxChars = 500
	OptionLabelMaxChars = 100
	// OptionsToolMaxChars and OptionsPathMaxChars bound the text of an options source.
	OptionsToolMaxChars = 100
	OptionsPathMaxChars = 200
	// ResultContentLimit is how many characters of a tool result are kept in ToolResult.Content.
	ResultContentLimit = 1 << 20
)

// OptionsSource says where the choices of a parameter come from: the tool of the connector to call, its arguments (no
// {{…}} placeholders), and the dot separated paths (object keys and array indexes) of the list in the result and of the
// value and label inside each item.
type OptionsSource struct {
	Tool      string         `json:"tool"`
	Args      map[string]any `json:"args"`
	ListPath  string         `json:"list_path"`
	ValuePath string         `json:"value_path"`
	LabelPath string         `json:"label_path"`
}

// Option is one choice of a parameter.
type Option struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// ParamOptions is the cached choices of one parameter with the state of the last fetch. FetchedAt is the last success
// and is nil before one; Error is the failure of the last attempt and is nil after a success.
type ParamOptions struct {
	Options   []Option
	FetchedAt *time.Time
	Error     *string
}

// Errors of storing fetched options.
var (
	// ErrOptionsStale is a fetch result whose options source is no longer the one stored on the connector.
	ErrOptionsStale = errors.New("選項來源已變更")
	// ErrOptionsGone is a fetch result for a connector or parameter that no longer exists.
	ErrOptionsGone = errors.New("連接器或參數已不存在")
)

// OptionStore keeps the fetched options of connector parameters.
type OptionStore interface {
	// ReplaceOptions stores options as the whole choice list of the parameter and records the fetch time; sourceHash
	// must still be the hash of the parameter's options source, else ErrOptionsStale, and a connector or parameter that
	// is gone is ErrOptionsGone. The same options as stored are not written again.
	ReplaceOptions(ctx context.Context, connectorID int64, param, sourceHash string, options []Option, at time.Time) error
	// RecordFetchError records the failed attempt and keeps the options and the last success; the same results as
	// ReplaceOptions for a stale hash or a missing connector.
	RecordFetchError(ctx context.Context, connectorID int64, param, sourceHash, message string, at time.Time) error
	// OptionsByConnectors returns the cached options by connector id and parameter name for the given connectors.
	OptionsByConnectors(ctx context.Context, connectorIDs []int64) (map[int64]map[string]ParamOptions, error)
}

// OptionsRefresher fetches the options of the parameters of a connector that have an options source. A failed fetch is
// recorded on the parameter and is not an error of the call; fetches of one connector never run concurrently.
type OptionsRefresher interface {
	// RefreshAsync returns at once; the fetch runs in the background.
	RefreshAsync(connectorID int64)
	// Refresh fetches now and returns when the fetch ended, or ErrNotFound for a connector that does not exist.
	Refresh(ctx context.Context, connectorID int64) error
}

// ErrParamNotFound is a parameter the connector does not define.
var ErrParamNotFound = errors.New("找不到該參數")

// HasOptionsSource reports whether any parameter has an options source.
func HasOptionsSource(params []Param) bool {
	for _, param := range params {
		if param.OptionsSource != nil {
			return true
		}
	}
	return false
}

// SourceHash identifies an options source: the same source gives the same hash in every process.
func SourceHash(source OptionsSource) string {
	args := source.Args
	if args == nil {
		args = map[string]any{}
	}
	return ArgsHash(map[string]any{
		"tool": source.Tool, "args": args, "list_path": source.ListPath, "value_path": source.ValuePath, "label_path": source.LabelPath,
	})
}

// NormalizeOptionsSource reads the options_source of a parameter definition: nil for none, else a tool, an args object
// without placeholders and three valid paths.
func NormalizeOptionsSource(value any) (*OptionsSource, error) {
	if value == nil {
		return nil, nil
	}
	object, isObject := value.(map[string]any)
	if !isObject {
		return nil, invalid("選項來源必須是物件")
	}
	tool, _ := object["tool"].(string)
	tool = strings.TrimSpace(tool)
	if length := utf8.RuneCountInString(tool); length < 1 || length > OptionsToolMaxChars {
		return nil, invalid(fmt.Sprintf("選項來源的工具名稱需為 1 到 %d 個字", OptionsToolMaxChars))
	}
	args := map[string]any{}
	if raw, found := object["args"]; found && raw != nil {
		typed, isArgs := raw.(map[string]any)
		if !isArgs {
			return nil, invalid("選項來源的 args 必須是物件")
		}
		if containsPlaceholder(typed) {
			return nil, invalid("選項來源的 args 不能含 {{…}} 佔位符")
		}
		args = typed
	}
	source := OptionsSource{Tool: tool, Args: args}
	for _, field := range []struct {
		key    string
		target *string
		label  string
	}{{"list_path", &source.ListPath, "清單路徑"}, {"value_path", &source.ValuePath, "值路徑"}, {"label_path", &source.LabelPath, "顯示文字路徑"}} {
		text, _ := object[field.key].(string)
		text = strings.TrimSpace(text)
		if !validPath(text) {
			return nil, invalid("選項來源的" + field.label + "不正確")
		}
		*field.target = text
	}
	return &source, nil
}

// validPath reports whether path is a non-empty dot separated list of non-empty segments.
func validPath(path string) bool {
	if path == "" || utf8.RuneCountInString(path) > OptionsPathMaxChars {
		return false
	}
	return !slices.Contains(strings.Split(path, "."), "")
}

// containsPlaceholder reports whether any string or key inside value holds "{{".
func containsPlaceholder(value any) bool {
	switch typed := value.(type) {
	case string:
		return strings.Contains(typed, "{{")
	case []any:
		return slices.ContainsFunc(typed, containsPlaceholder)
	case map[string]any:
		for key, item := range typed {
			if strings.Contains(key, "{{") || containsPlaceholder(item) {
				return true
			}
		}
	}
	return false
}

// OptionsErrorTextMaxChars is how many characters of a failed options fetch are kept.
const OptionsErrorTextMaxChars = 500

// ToolError is a tool call that the external service answered with an error result.
type ToolError struct{ Text string }

// Error implements error.
func (err *ToolError) Error() string { return "外部工具回傳錯誤：" + err.Text }

// FetchOptions calls the tool of source on the server and reads its result by ParseOptions. A tool that reports an
// error is a *ToolError.
func FetchOptions(ctx context.Context, remote Remote, url, token string, source OptionsSource) ([]Option, error) {
	result, err := remote.CallTool(ctx, url, token, source.Tool, source.Args)
	if err != nil {
		return nil, err
	}
	if result.IsError {
		return nil, &ToolError{Text: result.Text}
	}
	return ParseOptions(source, result)
}

// OptionsErrorText is the text kept for a failed options fetch: without the token and at most OptionsErrorTextMaxChars
// characters.
func OptionsErrorText(err error, token string) string {
	return TruncateChars(ScrubSecret(err.Error(), token), OptionsErrorTextMaxChars)
}

// OptionsLogText is OptionsErrorText without the text the external service returned in an error result.
func OptionsLogText(err error, token string) string {
	if _, reported := errors.AsType[*ToolError](err); reported {
		return "外部工具回傳錯誤"
	}
	return OptionsErrorText(err, token)
}

// Limits of the list paths an options error names.
const (
	optionsListPathLimit = 5
	optionsListPathDepth = 3
)

// ParseOptions reads the choices of a tool result: the list at source.ListPath of the structured content, or else of
// the content text parsed as JSON. The options are text of an external service: every control character and line
// separator of a value or label becomes a space and runs of whitespace collapse to one space. Each item gives its value at
// ValuePath (1 to 500 characters after that cleaning) and its label at LabelPath (the value when blank, cut to 100
// characters); a repeated value keeps the first item. More than 200 items
// or an item without a usable value is an error and yields no options. A result without the list names the paths where
// it holds lists.
func ParseOptions(source OptionsSource, result ToolResult) ([]Option, error) {
	roots := resultRoots(result)
	if len(roots) == 0 {
		return nil, errors.New("選項來源的回傳不是 JSON")
	}
	for _, root := range roots {
		if found, isFound := valueAt(root, source.ListPath); isFound {
			if items, isList := found.([]any); isList {
				return optionsOfItems(source, items)
			}
		}
	}
	var paths []string
	for _, root := range roots {
		if paths = listPaths(root); len(paths) > 0 {
			break
		}
	}
	if len(paths) == 0 {
		return nil, fmt.Errorf("選項來源的回傳在 %s 找不到清單；回傳裡沒有清單", source.ListPath)
	}
	return nil, fmt.Errorf("選項來源的回傳在 %s 找不到清單；回傳裡的清單在：%s", source.ListPath, strings.Join(paths, "、"))
}

// listPaths names up to optionsListPathLimit lists inside objects at most optionsListPathDepth levels deep, shallowest
// first and by key within a level; only paths, never values.
func listPaths(root any) []string {
	type node struct {
		path   string
		object map[string]any
		depth  int
	}
	top, isObject := root.(map[string]any)
	if !isObject {
		return nil
	}
	var found []string
	queue := []node{{object: top}}
	for len(queue) > 0 && len(found) < optionsListPathLimit {
		current := queue[0]
		queue = queue[1:]
		keys := make([]string, 0, len(current.object))
		for key := range current.object {
			if key != "" && !strings.Contains(key, ".") {
				keys = append(keys, key)
			}
		}
		slices.Sort(keys)
		for _, key := range keys {
			path := key
			if current.path != "" {
				path = current.path + "." + key
			}
			switch child := current.object[key].(type) {
			case []any:
				if len(found) < optionsListPathLimit {
					found = append(found, path)
				}
			case map[string]any:
				if current.depth+1 < optionsListPathDepth {
					queue = append(queue, node{path: path, object: child, depth: current.depth + 1})
				}
			}
		}
	}
	return found
}

func optionsOfItems(source OptionsSource, items []any) ([]Option, error) {
	if len(items) > MaxOptions {
		return nil, fmt.Errorf("選項超過 %d 筆上限", MaxOptions)
	}
	options := make([]Option, 0, len(items))
	seen := make(map[string]bool, len(items))
	for index, item := range items {
		raw, _ := scalarAt(item, source.ValuePath)
		value := cleanOptionText(raw)
		if value == "" {
			return nil, fmt.Errorf("第 %d 筆選項的值是空的或找不到", index+1)
		}
		if utf8.RuneCountInString(value) > OptionValueMaxChars {
			return nil, fmt.Errorf("第 %d 筆選項的值超過 %d 個字", index+1, OptionValueMaxChars)
		}
		if seen[value] {
			continue
		}
		seen[value] = true
		label, _ := scalarAt(item, source.LabelPath)
		if label = cleanOptionText(label); label == "" {
			label = value
		}
		options = append(options, Option{Value: value, Label: TruncateChars(label, OptionLabelMaxChars)})
	}
	return options, nil
}

// cleanOptionText turns every control character and line separator of text into a space and collapses runs of
// whitespace, so an option cannot carry a line of its own into a prompt or a console.
func cleanOptionText(text string) string {
	spaced := strings.Map(func(char rune) rune {
		if unicode.IsControl(char) {
			return ' '
		}
		return char
	}, text)
	return strings.Join(strings.Fields(spaced), " ")
}
