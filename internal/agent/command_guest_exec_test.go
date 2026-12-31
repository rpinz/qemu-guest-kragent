package agent

import (
	"encoding/base64"
	"encoding/json"
	"testing"
	"time"
)

func TestGuestExecOutputCaptureModesAndReaping(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		mode, stdout, stderr string
	}{
		{`false`, "", ""},
		{`"none"`, "", ""},
		{`"stdout"`, "out", ""},
		{`"stderr"`, "", "err"},
		{`true`, "out", "err"},
		{`"separated"`, "out", "err"},
		{`"merged"`, "outerr", ""},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			state := &agentState{execs: newExecRegistry()}
			raw := `{"path":"/bin/sh","arg":["-c","printf out; printf err >&2"],"capture-output":` + tc.mode + `}`
			result, err := handleGuestExec(json.RawMessage(raw), state)
			if err != nil {
				t.Fatal(err)
			}
			pid := result.Response.(map[string]any)["pid"].(int)
			deadline := time.Now().Add(3 * time.Second)
			for {
				status, err := state.execs.status(pid)
				if err != nil {
					t.Fatal(err)
				}
				if status["exited"] == true {
					for key, want := range map[string]string{"out-data": tc.stdout, "err-data": tc.stderr} {
						got, present := status[key]
						if present != (want != "") || present && got != base64.StdEncoding.EncodeToString([]byte(want)) {
							t.Errorf("%s = %v, want base64 of %q (empty means omitted)", key, got, want)
						}
					}
					if _, err := state.execs.status(pid); err == nil {
						t.Error("exited process was not reaped")
					}
					break
				}
				if time.Now().After(deadline) {
					t.Fatal("timeout waiting for process exit")
				}
				time.Sleep(5 * time.Millisecond)
			}
		})
	}
	if _, err := handleGuestExec(json.RawMessage(`{"path":"/bin/true","capture-output":"invalid"}`), nil); err == nil {
		t.Fatal("accepted invalid capture mode")
	}
}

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
