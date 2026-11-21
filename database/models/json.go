package models

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
)

// JSON is a column that holds a value of type T as JSON text.
type JSON[T any] struct {
	Data T
}

// Scan implements sql.Scanner; NULL and blank text leave the zero value.
func (column *JSON[T]) Scan(source any) error {
	var raw []byte
	switch value := source.(type) {
	case nil:
		return nil
	case string:
		raw = []byte(value)
	case []byte:
		raw = value
	default:
		return fmt.Errorf("cannot read JSON from %T", source)
	}
	if len(raw) == 0 {
		return nil
	}
	if err := json.Unmarshal(raw, &column.Data); err != nil {
		return fmt.Errorf("decode JSON column: %w", err)
	}
	return nil
}

// Value implements driver.Valuer.
func (column JSON[T]) Value() (driver.Value, error) {
	encoded, err := json.Marshal(column.Data)
	if err != nil {
		return nil, fmt.Errorf("encode JSON column: %w", err)
	}
	return string(encoded), nil
}
