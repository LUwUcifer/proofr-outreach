package db

import (
	"encoding/json"
	"fmt"
	"reflect"
)

// MarshalJSONCol encodes v for storage in a JSON TEXT column. Nil slices and
// maps are stored as [] and {} so the column never holds JSON null.
func MarshalJSONCol[T any](v T) (string, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return "", fmt.Errorf("db: marshal json column: %w", err)
	}
	if string(b) == "null" {
		switch reflect.TypeFor[T]().Kind() {
		case reflect.Slice, reflect.Array:
			return "[]", nil
		}
		return "{}", nil
	}
	return string(b), nil
}

// ScanJSONCol decodes a value read from a JSON TEXT column (string or []byte
// as returned by database/sql) into dst. A NULL or empty column leaves dst as
// its zero value.
func ScanJSONCol[T any](src any, dst *T) error {
	var b []byte
	switch s := src.(type) {
	case nil:
		return nil
	case string:
		b = []byte(s)
	case []byte:
		b = s
	default:
		return fmt.Errorf("db: cannot scan %T into json column", src)
	}
	if len(b) == 0 {
		return nil
	}
	if err := json.Unmarshal(b, dst); err != nil {
		return fmt.Errorf("db: unmarshal json column: %w", err)
	}
	return nil
}
