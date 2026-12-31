package agent

import (
	"encoding/json"
	"testing"
)

func TestHandleGuestSync(t *testing.T) {
	t.Parallel()

	result, err := handleGuestSync(json.RawMessage(`{"id":12}`), nil)
	if err != nil {
		t.Fatalf("handleGuestSync: %v", err)
	}
	if result.WriteDelimiter {
		t.Fatal("WriteDelimiter = true, want false")
	}
	if got, want := result.Response, int64(12); got != want {
		t.Fatalf("response = %#v, want %d", got, want)
	}
}
