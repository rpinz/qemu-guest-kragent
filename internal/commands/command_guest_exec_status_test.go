package commands

import "testing"

func TestHandleGuestExecStatusUnknownPID(t *testing.T) {
	t.Parallel()

	if _, err := dispatch(newTestService(t, nil), "guest-exec-status", `{"pid":123456}`); err == nil {
		t.Fatal("expected unknown pid error")
	}
}

func TestHandleGuestExecStatusKnownPID(t *testing.T) {
	t.Parallel()

	s := newTestService(t, nil)
	s.execs.results[7] = &execResult{exited: false}
	result, err := dispatch(s, "guest-exec-status", `{"pid":7}`)
	if err != nil {
		t.Fatalf("guest-exec-status: %v", err)
	}
	resp, ok := result.Response.(map[string]any)
	if !ok {
		t.Fatalf("response type = %T, want map[string]any", result.Response)
	}
	if exited, _ := resp["exited"].(bool); exited {
		t.Fatal("expected exited=false")
	}
}
