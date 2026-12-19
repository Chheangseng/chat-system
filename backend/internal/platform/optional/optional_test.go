package optional

import (
	"encoding/json"
	"testing"
)

type samplePatch struct {
	Name Field[string] `json:"name"`
	Age  Field[int]    `json:"age"`
}

func TestThreeStateJSON(t *testing.T) {
	t.Run("omitted", func(t *testing.T) {
		var p samplePatch
		if err := json.Unmarshal([]byte(`{}`), &p); err != nil {
			t.Fatal(err)
		}
		if p.Name.Set || p.Name.Valid {
			t.Fatalf("expected omitted Name, got %+v", p.Name)
		}
	})

	t.Run("explicit null", func(t *testing.T) {
		var p samplePatch
		if err := json.Unmarshal([]byte(`{"name": null}`), &p); err != nil {
			t.Fatal(err)
		}
		if !p.Name.Set || p.Name.Valid {
			t.Fatalf("expected explicit null Name, got %+v", p.Name)
		}
		if p.Age.Set {
			t.Fatalf("expected omitted Age, got %+v", p.Age)
		}
	})

	t.Run("explicit value", func(t *testing.T) {
		var p samplePatch
		if err := json.Unmarshal([]byte(`{"name":"Alice","age":30}`), &p); err != nil {
			t.Fatal(err)
		}
		if !p.Name.Set || !p.Name.Valid || p.Name.Value != "Alice" {
			t.Fatalf("unexpected Name: %+v", p.Name)
		}
		if !p.Age.Set || !p.Age.Valid || p.Age.Value != 30 {
			t.Fatalf("unexpected Age: %+v", p.Age)
		}
	})
}
