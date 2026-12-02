// Package todosync holds the rules of todo sync: connectors that describe how a todo is pushed to an external MCP
// server, the argument templates they render and the links that remember what was pushed.
package todosync

import (
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// ResultTextLimit is how many characters of a tool result are kept.
const ResultTextLimit = 500

// Fields are the todo values a template is rendered with; an empty string is a field without a value.
type Fields struct {
	Title, Content, Status, Type  string
	DueAt, DueDate, DueTime       string
	StartAt, StartDate, StartTime string
	TodoID                        *int64
	ExternalID                    string
	// Params are the parameter values already resolved from the todo, the connector default or blank.
	Params map[string]string
}

// SampleFields are the values of a preview without a todo.
func SampleFields() Fields { return Fields{Title: "範例待辦", Status: "open"} }

// ConnectionTestFields are the values of the test push.
func ConnectionTestFields() Fields { return Fields{Title: "telebrain 連線測試", Status: "open"} }

// StatusMap maps the four todo statuses to the status text of the external system; a nil entry is not synced.
type StatusMap struct {
	Open, Doing, Done, Cancelled *string
}

// Statuses are the keys of a status map.
var Statuses = []string{"open", "doing", "done", "cancelled"}

// ParseStatusMap reads the status_map JSON object: exactly the four statuses, each a string or null.
func ParseStatusMap(value any) (StatusMap, error) {
	object, isObject := value.(map[string]any)
	if !isObject {
		return StatusMap{}, &InvalidError{Message: "狀態對應必須是 JSON 物件"}
	}
	for _, key := range Statuses {
		if _, found := object[key]; !found {
			return StatusMap{}, &InvalidError{Message: "狀態對應缺少 " + key}
		}
	}
	if len(object) != len(Statuses) {
		return StatusMap{}, &InvalidError{Message: "狀態對應只能包含 open、doing、done、cancelled"}
	}
	var parsed StatusMap
	for _, key := range Statuses {
		entry, err := statusEntry(object[key])
		if err != nil {
			return StatusMap{}, err
		}
		*parsed.slot(key) = entry
	}
	return parsed, nil
}

func statusEntry(value any) (*string, error) {
	switch typed := value.(type) {
	case nil:
		return nil, nil
	case string:
		return &typed, nil
	default:
		return nil, &InvalidError{Message: "狀態對應的值必須是字串或 null"}
	}
}

func (statuses *StatusMap) slot(status string) **string {
	switch status {
	case "open":
		return &statuses.Open
	case "doing":
		return &statuses.Doing
	case "done":
		return &statuses.Done
	case "cancelled":
		return &statuses.Cancelled
	default:
		return nil
	}
}

// JSON is the status map as the object stored and shown in the API.
func (statuses StatusMap) JSON() map[string]any {
	object := make(map[string]any, len(Statuses))
	for _, key := range Statuses {
		entry := *statuses.slot(key)
		if entry == nil {
			object[key] = nil
		} else {
			object[key] = *entry
		}
	}
	return object
}

// Unsynced reports whether the status maps to nothing; no tool is called for such a todo.
func (statuses StatusMap) Unsynced(status string) bool {
	slot := statuses.slot(status)
	return slot != nil && *slot == nil
}

// Kind says which template is meant: external_id is a placeholder of the update template only.
type Kind int

// Template kinds.
const (
	Create Kind = iota
	Update
)

// InvalidError is input that is refused; its message is shown as it is.
type InvalidError struct{ Message string }

// Error implements error.
func (err *InvalidError) Error() string { return err.Message }

var createPlaceholders = map[string]bool{
	"title": true, "content": true, "status": true, "type": true, "due_at": true, "due_date": true, "due_time": true,
	"start_at": true, "start_date": true, "start_time": true, "todo_id": true,
}

// paramName is the name of a connector parameter: a lower-case letter, then lower-case letters, digits or "_", at
// most 32 characters.
var paramName = regexp.MustCompile(`^[a-z][a-z0-9_]{0,31}$`)

// ValidParamName reports whether name is a legal parameter name.
func ValidParamName(name string) bool { return paramName.MatchString(name) }

// parameterOf is the parameter a "param.<name>" token names.
func parameterOf(token string) (string, bool) {
	name, found := strings.CutPrefix(token, "param.")
	if !found || !ValidParamName(name) {
		return "", false
	}
	return name, true
}

func isIdent(name string) bool {
	for index := 0; index < len(name); index++ {
		character := name[index]
		isLetter := character >= 'a' && character <= 'z' || character >= 'A' && character <= 'Z' || character == '_'
		isDigit := character >= '0' && character <= '9'
		if index == 0 && !isLetter || !isLetter && !isDigit {
			return false
		}
	}
	return name != ""
}

func isPlaceholderToken(name string) bool {
	_, isParam := parameterOf(name)
	return isIdent(name) || isParam
}

// allowed says whether the placeholder may appear in a template of kind; defined are the parameters of the
// connector, and nil defined allows any parameter.
func allowed(kind Kind, name string, defined []string, anyParam bool) bool {
	if param, isParam := parameterOf(name); isParam {
		if anyParam {
			return true
		}
		for _, candidate := range defined {
			if candidate == param {
				return true
			}
		}
		return false
	}
	if createPlaceholders[name] {
		return true
	}
	return kind == Update && name == "external_id"
}

// placeholders lists the {{name}} tokens of text in order.
func placeholders(text string) []string {
	var names []string
	rest := text
	for {
		start := strings.Index(rest, "{{")
		if start < 0 {
			return names
		}
		after := rest[start+2:]
		end := strings.Index(after, "}}")
		if end < 0 {
			return names
		}
		if name := after[:end]; isPlaceholderToken(name) {
			names = append(names, name)
		}
		rest = after[end+2:]
	}
}

// ValidateTemplate checks that template is a JSON object whose placeholders are known: the common ones, external_id
// for an update template and param.<name> for each name in defined.
func ValidateTemplate(template any, kind Kind, defined []string) error {
	if _, isObject := template.(map[string]any); !isObject {
		return &InvalidError{Message: "參數範本必須是 JSON 物件"}
	}
	return validateNode(template, kind, defined, false)
}

func validateNode(value any, kind Kind, defined []string, anyParam bool) error {
	switch typed := value.(type) {
	case string:
		for _, name := range placeholders(typed) {
			if !allowed(kind, name, defined, anyParam) {
				return &InvalidError{Message: "未知的佔位符 " + name}
			}
		}
	case []any:
		for _, item := range typed {
			if err := validateNode(item, kind, defined, anyParam); err != nil {
				return err
			}
		}
	case map[string]any:
		for _, key := range sortedKeys(typed) {
			if err := validateNode(typed[key], kind, defined, anyParam); err != nil {
				return err
			}
		}
	}
	return nil
}

func sortedKeys(object map[string]any) []string {
	keys := make([]string, 0, len(object))
	for key := range object {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

// Render walks the template: a string that is exactly one placeholder becomes the field's value (null when empty),
// a placeholder inside longer text becomes its text (empty when empty), a status that maps to nothing removes the
// key of a string that is exactly {{status}}, and anything else is kept as written.
func Render(template any, fields Fields, statuses StatusMap, kind Kind) (map[string]any, error) {
	if _, isObject := template.(map[string]any); !isObject {
		return nil, &InvalidError{Message: "參數範本必須是 JSON 物件"}
	}
	// every param.<name> is allowed when rendering: the parameters were checked when the connector was saved
	if err := validateNode(template, kind, nil, true); err != nil {
		return nil, err
	}
	rendered, _, err := renderNode(template, fields, statuses, kind)
	if err != nil {
		return nil, err
	}
	object, isObject := rendered.(map[string]any)
	if !isObject {
		return map[string]any{}, nil
	}
	return object, nil
}

// renderNode returns the rendered value; removed is true when the value is dropped from its object.
func renderNode(value any, fields Fields, statuses StatusMap, kind Kind) (rendered any, removed bool, err error) {
	switch typed := value.(type) {
	case string:
		return renderString(typed, fields, statuses, kind)
	case []any:
		items := make([]any, 0, len(typed))
		for _, item := range typed {
			child, isRemoved, childErr := renderNode(item, fields, statuses, kind)
			if childErr != nil {
				return nil, false, childErr
			}
			if isRemoved {
				child = nil
			}
			items = append(items, child)
		}
		return items, false, nil
	case map[string]any:
		object := make(map[string]any, len(typed))
		for _, key := range sortedKeys(typed) {
			child, isRemoved, childErr := renderNode(typed[key], fields, statuses, kind)
			if childErr != nil {
				return nil, false, childErr
			}
			if !isRemoved {
				object[key] = child
			}
		}
		return object, false, nil
	default:
		return value, false, nil
	}
}

func exactPlaceholder(text string) (string, bool) {
	inner, found := strings.CutPrefix(text, "{{")
	if !found {
		return "", false
	}
	name, found := strings.CutSuffix(inner, "}}")
	if !found || !isPlaceholderToken(name) {
		return "", false
	}
	return name, true
}

func renderString(text string, fields Fields, statuses StatusMap, kind Kind) (any, bool, error) {
	if name, isExact := exactPlaceholder(text); isExact {
		if !allowed(kind, name, nil, true) {
			return nil, false, &InvalidError{Message: "未知的佔位符 " + name}
		}
		value := fieldValue(name, fields, statuses)
		switch {
		case value.remove:
			return nil, true, nil
		case value.number != nil:
			return *value.number, false, nil
		case value.text == "":
			return nil, false, nil
		default:
			return value.text, false, nil
		}
	}
	var out strings.Builder
	rest := text
	for {
		start := strings.Index(rest, "{{")
		if start < 0 {
			out.WriteString(rest)
			return out.String(), false, nil
		}
		out.WriteString(rest[:start])
		after := rest[start+2:]
		if end := strings.Index(after, "}}"); end >= 0 {
			if name := after[:end]; isPlaceholderToken(name) {
				if !allowed(kind, name, nil, true) {
					return nil, false, &InvalidError{Message: "未知的佔位符 " + name}
				}
				value := fieldValue(name, fields, statuses)
				if value.number != nil {
					out.WriteString(strconv.FormatInt(*value.number, 10))
				} else if !value.remove {
					out.WriteString(value.text)
				}
				rest = after[end+2:]
				continue
			}
		}
		out.WriteString("{{")
		rest = after
	}
}

type fieldResult struct {
	text   string
	number *int64
	remove bool
}

func fieldValue(name string, fields Fields, statuses StatusMap) fieldResult {
	if param, isParam := parameterOf(name); isParam {
		return fieldResult{text: fields.Params[param]}
	}
	switch name {
	case "title":
		return fieldResult{text: fields.Title}
	case "content":
		return fieldResult{text: fields.Content}
	case "type":
		return fieldResult{text: fields.Type}
	case "due_at":
		return fieldResult{text: fields.DueAt}
	case "due_date":
		return fieldResult{text: fields.DueDate}
	case "due_time":
		return fieldResult{text: fields.DueTime}
	case "start_at":
		return fieldResult{text: fields.StartAt}
	case "start_date":
		return fieldResult{text: fields.StartDate}
	case "start_time":
		return fieldResult{text: fields.StartTime}
	case "external_id":
		return fieldResult{text: fields.ExternalID}
	case "todo_id":
		return fieldResult{number: fields.TodoID}
	case "status":
		slot := statuses.slot(fields.Status)
		switch {
		case slot == nil:
			return fieldResult{}
		case *slot == nil:
			return fieldResult{remove: true}
		default:
			return fieldResult{text: **slot}
		}
	default:
		return fieldResult{}
	}
}

// ResolveParam is the non-blank value of the todo, else the non-blank default of the connector, else blank.
func ResolveParam(todoValue, defaultValue *string) string {
	for _, candidate := range []*string{todoValue, defaultValue} {
		if candidate != nil {
			if trimmed := strings.TrimSpace(*candidate); trimmed != "" {
				return trimmed
			}
		}
	}
	return ""
}

// TruncateChars keeps the first limit characters of text.
func TruncateChars(text string, limit int) string {
	if utf8.RuneCountInString(text) <= limit {
		return text
	}
	return string([]rune(text)[:limit])
}

// ExtractError is a result the external id cannot be read from; Raw is the result text kept for display.
type ExtractError struct {
	Message string
	Raw     string
}

// Error implements error.
func (err *ExtractError) Error() string { return err.Message }

// ExtractExternalID reads the external id at path (dot separated object keys and array indexes) from the structured
// content of a tool result, or else from its text parsed as JSON.
func ExtractExternalID(structured any, text, path string) (string, error) {
	fail := &ExtractError{Message: "無法讀取外部編號", Raw: TruncateChars(text, ResultTextLimit)}
	switch structured.(type) {
	case map[string]any, []any:
		if id, found := idAt(structured, path); found {
			return id, nil
		}
		return "", fail
	}
	decoder := json.NewDecoder(strings.NewReader(text))
	decoder.UseNumber()
	var parsed any
	if err := decoder.Decode(&parsed); err != nil {
		return "", fail
	}
	if id, found := idAt(parsed, path); found {
		return id, nil
	}
	return "", fail
}

func idAt(value any, path string) (string, bool) { return scalarAt(value, path) }

// scalarAt is the text of the non-empty string or the number at path.
func scalarAt(value any, path string) (string, bool) {
	current, found := valueAt(value, path)
	if !found {
		return "", false
	}
	switch typed := current.(type) {
	case string:
		return typed, typed != ""
	case json.Number:
		return typed.String(), true
	case float64:
		if typed == math.Trunc(typed) && math.Abs(typed) < 1e15 {
			return strconv.FormatInt(int64(typed), 10), true
		}
		return strconv.FormatFloat(typed, 'f', -1, 64), true
	default:
		return "", false
	}
}

// valueAt is the value at path: dot separated object keys and array indexes, no empty segment.
func valueAt(value any, path string) (any, bool) {
	if path == "" {
		return nil, false
	}
	current := value
	for _, part := range strings.Split(path, ".") {
		if part == "" {
			return nil, false
		}
		switch typed := current.(type) {
		case map[string]any:
			next, found := typed[part]
			if !found {
				return nil, false
			}
			current = next
		case []any:
			index, err := strconv.Atoi(part)
			if err != nil || index < 0 || index >= len(typed) {
				return nil, false
			}
			current = typed[index]
		default:
			return nil, false
		}
	}
	return current, true
}

// SplitWhen splits YYYY-MM-DD or YYYY-MM-DD HH:MM into the date and the time; the time is empty without one.
func SplitWhen(value string) (date, clock string) {
	trimmed := strings.TrimSpace(value)
	date, clock, _ = strings.Cut(trimmed, " ")
	return date, clock
}

// secretMask replaces a secret in a message.
const secretMask = "••••"

// ScrubSecret removes every occurrence of the token from message.
func ScrubSecret(message, token string) string {
	if token == "" {
		return message
	}
	return strings.ReplaceAll(message, token, secretMask)
}

// TokenHint is the last four characters of a token, or empty without one.
func TokenHint(token string) string {
	runes := []rune(token)
	return string(runes[max(len(runes)-4, 0):])
}

// ValidMCPURL reports whether url is an http or https address with a host and no whitespace.
func ValidMCPURL(url string) bool {
	trimmed := strings.TrimSpace(url)
	rest, found := strings.CutPrefix(trimmed, "https://")
	if !found {
		rest, found = strings.CutPrefix(trimmed, "http://")
	}
	if !found || rest == "" || strings.HasPrefix(rest, "/") || strings.HasPrefix(rest, ".") {
		return false
	}
	return !strings.ContainsFunc(trimmed, unicode.IsSpace)
}

// ArgsHash is the FNV-1a hash of the compact JSON of the rendered arguments with sorted keys; the same arguments give
// the same hash in every process.
func ArgsHash(rendered any) string {
	hash := uint64(0xcbf29ce484222325)
	for _, value := range []byte(canonicalJSON(rendered)) {
		hash ^= uint64(value)
		hash *= 0x100000001b3
	}
	return fmt.Sprintf("%016x", hash)
}

func canonicalJSON(value any) string {
	var out strings.Builder
	writeCanonical(&out, value)
	return out.String()
}

func writeCanonical(out *strings.Builder, value any) {
	switch typed := value.(type) {
	case nil:
		out.WriteString("null")
	case bool:
		out.WriteString(strconv.FormatBool(typed))
	case string:
		writeCanonicalString(out, typed)
	case json.Number:
		out.WriteString(typed.String())
	case int64:
		out.WriteString(strconv.FormatInt(typed, 10))
	case int:
		out.WriteString(strconv.Itoa(typed))
	case float64:
		out.WriteString(strconv.FormatFloat(typed, 'f', -1, 64))
	case []any:
		out.WriteByte('[')
		for index, item := range typed {
			if index > 0 {
				out.WriteByte(',')
			}
			writeCanonical(out, item)
		}
		out.WriteByte(']')
	case map[string]any:
		out.WriteByte('{')
		for index, key := range sortedKeys(typed) {
			if index > 0 {
				out.WriteByte(',')
			}
			writeCanonicalString(out, key)
			out.WriteByte(':')
			writeCanonical(out, typed[key])
		}
		out.WriteByte('}')
	default:
		out.WriteString("null")
	}
}

// writeCanonicalString writes a JSON string the way serde_json does: only quotes, backslashes and control characters
// are escaped.
func writeCanonicalString(out *strings.Builder, text string) {
	out.WriteByte('"')
	for _, character := range text {
		switch character {
		case '"':
			out.WriteString(`\"`)
		case '\\':
			out.WriteString(`\\`)
		case '\n':
			out.WriteString(`\n`)
		case '\r':
			out.WriteString(`\r`)
		case '\t':
			out.WriteString(`\t`)
		case '\b':
			out.WriteString(`\b`)
		case '\f':
			out.WriteString(`\f`)
		default:
			if character < 0x20 {
				fmt.Fprintf(out, `\u%04x`, character)
			} else {
				out.WriteRune(character)
			}
		}
	}
	out.WriteByte('"')
}
