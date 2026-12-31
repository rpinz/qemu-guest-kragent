package agent

import (
	"encoding/json"
	"testing"
)

func TestHandleGuestExecStatusUnknownPID(t *testing.T) {
	t.Parallel()

	state := &agentState{execs: newExecRegistry()}
	_, err := handleGuestExecStatus(json.RawMessage(`{"pid":123456}`), state)
	if err == nil {
		t.Fatal("expected unknown pid error")
	}
}

func TestHandleGuestExecStatusKnownPID(t *testing.T) {
	t.Parallel()

	state := &agentState{execs: newExecRegistry()}
	state.execs.results[7] = &execResult{exited: false}
	result, err := handleGuestExecStatus(json.RawMessage(`{"pid":7}`), state)
	if err != nil {
		t.Fatalf("handleGuestExecStatus: %v", err)
	}
	resp, ok := result.Response.(map[string]any)
	if !ok {
		t.Fatalf("response type = %T, want map[string]any", result.Response)
	}
	if exited, _ := resp["exited"].(bool); exited {
		t.Fatal("expected exited=false")
	}
}
