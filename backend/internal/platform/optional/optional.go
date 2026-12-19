package optional

import (
	"bytes"
	"encoding/json"
)

// Field represents a three-state PATCH field:
//   - omitted in JSON: Set=false, Valid=false
//   - explicit JSON null: Set=true, Valid=false
//   - explicit JSON value: Set=true, Valid=true, Value=<decoded>
type Field[T any] struct {
	Set   bool
	Valid bool
	Value T
}

var jsonNull = []byte("null")

func (f *Field[T]) UnmarshalJSON(data []byte) error {
	f.Set = true
	trimmed := bytes.TrimSpace(data)
	if bytes.Equal(trimmed, jsonNull) {
		f.Valid = false
		var zero T
		f.Value = zero
		return nil
	}
	var v T
	if err := json.Unmarshal(trimmed, &v); err != nil {
		return err
	}
	f.Valid = true
	f.Value = v
	return nil
}

func (f Field[T]) MarshalJSON() ([]byte, error) {
	if !f.Set || !f.Valid {
		return jsonNull, nil
	}
	return json.Marshal(f.Value)
}

func Some[T any](v T) Field[T] {
	return Field[T]{Set: true, Valid: true, Value: v}
}

func Null[T any]() Field[T] {
	return Field[T]{Set: true, Valid: false}
}
