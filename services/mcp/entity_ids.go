package mcp

import (
	"bytes"
	"encoding/json"
	"sync"

	"telebrain/domain/entityref"

	"github.com/google/jsonschema-go/jsonschema"
)

// entityKinds remembers the kind of the entity of every schema entityIDSchema made, so register can read it back.
var entityKinds sync.Map

// entityIDSchema is an id argument of an entity kind: a prefixed id such as T-42, a digit string or an integer.
func entityIDSchema(kind entityref.Kind, description string) *jsonschema.Schema {
	schema := &jsonschema.Schema{Types: []string{"string", "integer"}, Description: description}
	entityKinds.Store(schema, kind)
	return schema
}

// entityIDsSchema is an array of ids of an entity kind.
func entityIDsSchema(kind entityref.Kind, description string) *jsonschema.Schema {
	return &jsonschema.Schema{Type: "array", Items: entityIDSchema(kind, ""), Description: description}
}

// idField is an argument that holds the id, or an array of the ids, of an entity kind.
type idField struct {
	kind    entityref.Kind
	isArray bool
}

// idFieldsOf is the id arguments of an input schema, by name.
func idFieldsOf(schema *jsonschema.Schema) map[string]idField {
	fields := map[string]idField{}
	for name, property := range schema.Properties {
		if kind, isID := entityKinds.Load(property); isID {
			fields[name] = idField{kind: kind.(entityref.Kind)}
		} else if property.Items != nil {
			if kind, isID := entityKinds.Load(property.Items); isID {
				fields[name] = idField{kind: kind.(entityref.Kind), isArray: true}
			}
		}
	}
	return fields
}

// normalizeIDs rewrites the prefixed and digit-string ids of the arguments to integers, so the arguments decode into
// the integer fields of the tools. An empty string is left as it is: an argument may use it for none. The message is
// the "錯誤：…" answer for an id of another kind or one that is no id; raw that is not a JSON object is returned as it is
// for the caller to refuse.
func normalizeIDs(raw []byte, fields map[string]idField) ([]byte, string) {
	if len(fields) == 0 {
		return raw, ""
	}
	var values map[string]json.RawMessage
	if err := json.Unmarshal(raw, &values); err != nil {
		return raw, ""
	}
	for name, field := range fields {
		value, isPresent := values[name]
		if !isPresent {
			continue
		}
		converted, message := normalizeID(value, field)
		if message != "" {
			return nil, message
		}
		values[name] = converted
	}
	normalized, err := json.Marshal(values)
	if err != nil {
		return raw, ""
	}
	return normalized, ""
}

func normalizeID(value json.RawMessage, field idField) (json.RawMessage, string) {
	trimmed := bytes.TrimSpace(value)
	if field.isArray {
		var elements []json.RawMessage
		if err := json.Unmarshal(trimmed, &elements); err != nil {
			return value, ""
		}
		for index, element := range elements {
			converted, message := normalizeScalarID(element, field.kind)
			if message != "" {
				return nil, message
			}
			elements[index] = converted
		}
		joined, err := json.Marshal(elements)
		if err != nil {
			return value, ""
		}
		return joined, ""
	}
	return normalizeScalarID(trimmed, field.kind)
}

func normalizeScalarID(value json.RawMessage, kind entityref.Kind) (json.RawMessage, string) {
	var text string
	if len(value) == 0 || value[0] != '"' || json.Unmarshal(value, &text) != nil || text == "" {
		return value, ""
	}
	id, err := entityref.Parse(kind, text)
	if err != nil {
		return nil, "錯誤：" + err.Error()
	}
	encoded, _ := json.Marshal(id)
	return encoded, ""
}
