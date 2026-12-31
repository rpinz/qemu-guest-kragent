package commands

import "testing"

func TestHandleGuestPing(t *testing.T) {
	t.Parallel()

	result, err := dispatch(newTestService(t, nil), "guest-ping", "")
	if err != nil {
		t.Fatalf("guest-ping: %v", err)
	}
	if _, ok := result.Response.(struct{}); !ok {
		t.Fatalf("response type = %T, want struct{}", result.Response)
	}
}
