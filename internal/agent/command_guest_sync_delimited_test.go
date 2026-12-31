package agent

import (
	"encoding/json"
	"testing"
)

func TestHandleGuestSyncDelimited(t *testing.T) {
	t.Parallel()

	result, err := handleGuestSyncDelimited(json.RawMessage(`{"id":7}`), nil)
	if err != nil {
		t.Fatalf("handleGuestSyncDelimited: %v", err)
	}
	if !result.WriteDelimiter {
		t.Fatalf("WriteDelimiter = false, want true")
	}
	if got, want := result.Response, int64(7); got != want {
		t.Fatalf("response = %#v, want %d", got, want)
	}
}

func TestHandleGuestSyncDelimitedRejectsInvalidArgs(t *testing.T) {
	t.Parallel()

	_, err := handleGuestSyncDelimited(json.RawMessage(`{`), nil)
	if err == nil {
		t.Fatal("expected parse error")
	}
}
