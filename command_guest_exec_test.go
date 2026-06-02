package main

import (
	"encoding/json"
	"testing"
)

func TestHandleGuestExecRequiresPath(t *testing.T) {
	t.Parallel()

	state := &agentState{execs: newExecRegistry()}
	_, err := handleGuestExec(json.RawMessage(`{"path":" "}`), state)
	if err == nil {
		t.Fatal("expected missing path error")
	}
}

func TestHandleGuestExecStartsProcess(t *testing.T) {
	t.Parallel()

	state := &agentState{execs: newExecRegistry()}
	result, err := handleGuestExec(json.RawMessage(`{"path":"/bin/true"}`), state)
	if err != nil {
		t.Fatalf("handleGuestExec: %v", err)
	}
	ret, ok := result.Response.(map[string]any)
	if !ok {
		t.Fatalf("response type = %T, want map[string]any", result.Response)
	}
	if _, ok := ret["pid"].(int); !ok {
		t.Fatalf("pid type = %T, want int", ret["pid"])
	}
}
