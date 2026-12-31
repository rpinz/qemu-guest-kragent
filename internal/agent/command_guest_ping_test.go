package agent

import "testing"

func TestHandleGuestPing(t *testing.T) {
	t.Parallel()

	result, err := handleGuestPing(nil, nil)
	if err != nil {
		t.Fatalf("handleGuestPing: %v", err)
	}
	if _, ok := result.Response.(struct{}); !ok {
		t.Fatalf("response type = %T, want struct{}", result.Response)
	}
}
