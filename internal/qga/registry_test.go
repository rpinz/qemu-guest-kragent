package qga

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestNewRegistryPanicsOnInvalidDefinitions(t *testing.T) {
	t.Parallel()

	ok := func(json.RawMessage) (Result, error) { return Result{}, nil }
	for name, commands := range map[string][]Command{
		"empty-name":  {{Name: "", Handle: ok}},
		"nil-handler": {{Name: "ping"}},
		"duplicate":   {{Name: "ping", Handle: ok}, {Name: "ping", Handle: ok}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			defer func() {
				if recover() == nil {
					t.Fatal("expected panic")
				}
			}()
			NewRegistry(commands)
		})
	}
}

func TestRegistryMetadata(t *testing.T) {
	t.Parallel()

	r := NewRegistry(toyCommands(nil))
	if _, ok := r.Lookup("missing"); ok {
		t.Fatal("Lookup found an unregistered command")
	}
	for _, frozen := range []bool{false, true} {
		got := r.Metadata(frozen)
		if len(got) != 5 || got[0].Name != "ping" || got[4].Name != "halt" {
			t.Fatalf("Metadata(%v) = %+v, want registration order", frozen, got)
		}
		for _, m := range got {
			c, _ := r.Lookup(m.Name)
			if m.Enabled != (!frozen || c.SafeWhenFrozen) || m.SuccessResponse != !c.NoSuccessResponse {
				t.Errorf("Metadata(%v) for %s = %+v", frozen, m.Name, m)
			}
		}
		if d := Describe(toyCommands(nil), frozen); !reflect.DeepEqual(d, got) {
			t.Errorf("Describe(%v) = %+v, want %+v like the registry", frozen, d, got)
		}
	}
}
