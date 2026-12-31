package qga

import (
	"encoding/json"
	"testing"
)

func TestParseArgs(t *testing.T) {
	t.Parallel()

	type args struct {
		Path  string   `json:"path"`
		Mode  string   `json:"mode,omitempty"`
		Names []string `json:"names,omitempty"`
	}
	var got args
	if err := ParseArgs(json.RawMessage(`{"path":"/x","names":["a","b"]}`), &got); err != nil ||
		got.Path != "/x" || got.Mode != "" || len(got.Names) != 2 {
		t.Fatalf("ParseArgs = (%+v, %v)", got, err)
	}
	if err := ParseArgs(nil, &struct{}{}); err != nil {
		t.Fatalf("ParseArgs(nil) into an empty struct: %v", err)
	}
	for _, raw := range []string{
		``, `[]`, `null`, `{}`, `{"path":null}`, `{"path":1}`, `{"path":"/x","Path":"/y"}`,
		`{"path":"/x","p\u0061th":"/y"}`,
		`{"path":"/x","names":[null]}`, `{"path":"/x","names":"a"}`, `{"path":"/x","names":[1]}`,
	} {
		if err := ParseArgs(json.RawMessage(raw), &args{}); err == nil {
			t.Errorf("ParseArgs accepted %q", raw)
		}
	}
}
