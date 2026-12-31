package main

import (
	"encoding/base64"
	"strings"
	"testing"
	"time"
)

func TestExecStartInputAndStartErrors(t *testing.T) {
	t.Parallel()

	reg := newExecRegistry()
	if _, err := reg.start(execArgs{Path: "/bin/cat", InputData: "%%%"}); err == nil {
		t.Fatal("expected invalid base64 input-data error")
	}
	tooLargeInput := base64.StdEncoding.EncodeToString(make([]byte, execInputMaxBytes+1))
	if _, err := reg.start(execArgs{Path: "/bin/cat", InputData: tooLargeInput}); err == nil || !strings.Contains(err.Error(), "exceeds") {
		t.Fatalf("expected input-data size error, got %v", err)
	}
	if _, err := reg.start(execArgs{Path: "/definitely/not/found"}); err == nil {
		t.Fatal("expected start error for missing binary")
	}
}

func TestExecStartEnforcesRuntimeTimeout(t *testing.T) {
	reg := newExecRegistry()
	reg.maxRuntime = 50 * time.Millisecond
	ret, err := reg.start(execArgs{Path: "/bin/sh", Arg: []string{"-c", "sleep 10"}})
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	pid := ret["pid"].(int)

	deadline := time.Now().Add(3 * time.Second)
	for {
		status, err := reg.status(pid)
		if err != nil {
			t.Fatalf("status: %v", err)
		}
		if exited, _ := status["exited"].(bool); exited {
			if status["signal"] != 9 {
				t.Fatalf("timeout status = %v, want SIGKILL", status)
			}
			if _, ok := status["timed-out"]; ok {
				t.Fatalf("non-QAPI timeout member in %v", status)
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("timeout waiting for runtime timeout")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestExecStartCaptureAndStderrOutput(t *testing.T) {
	t.Parallel()

	reg := newExecRegistry()
	ret, err := reg.start(execArgs{
		Path:          "/bin/sh",
		Arg:           []string{"-c", "printf out && printf err >&2"},
		CaptureOutput: captureSeparated,
	})
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	pid := ret["pid"].(int)

	deadline := time.Now().Add(3 * time.Second)
	for {
		status, err := reg.status(pid)
		if err != nil {
			t.Fatalf("status: %v", err)
		}
		if exited, _ := status["exited"].(bool); exited {
			outB64 := status["out-data"].(string)
			errB64 := status["err-data"].(string)
			out, _ := base64.StdEncoding.DecodeString(outB64)
			errOut, _ := base64.StdEncoding.DecodeString(errB64)
			if string(out) != "out" || string(errOut) != "err" {
				t.Fatalf("stdout/stderr = %q/%q", out, errOut)
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("timeout waiting for process exit")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestExecStatusSignalAndTruncationFields(t *testing.T) {
	t.Parallel()

	reg := newExecRegistry()
	reg.results[9] = &execResult{
		capture:      captureSeparated,
		exited:       true,
		signal:       9,
		out:          []byte("a"),
		err:          []byte("b"),
		outTruncated: true,
		errTruncated: true,
	}

	status, err := reg.status(9)
	if err != nil {
		t.Fatalf("status: %v", err)
	}
	if _, ok := status["signal"]; !ok {
		t.Fatal("expected signal field")
	}
	if _, ok := status["exitcode"]; ok {
		t.Fatal("exitcode must be absent when signal present")
	}
	if got, _ := status["out-truncated"].(bool); !got {
		t.Fatal("expected out-truncated true")
	}
	if got, _ := status["err-truncated"].(bool); !got {
		t.Fatal("expected err-truncated true")
	}
}

func TestExecRegistryPruneAndCapacity(t *testing.T) {
	t.Parallel()

	reg := newExecRegistry()
	now := time.Now()
	for i := 0; i < execRegistrySoftSize; i++ {
		reg.results[i] = &execResult{exited: true, doneAt: now.Add(-execRegistryMaxAge - time.Minute)}
	}
	reg.pruneLocked(now)
	if len(reg.results) != 0 {
		t.Fatalf("results len after prune = %d, want 0", len(reg.results))
	}

	for i := 0; i < execRegistryHardSize; i++ {
		reg.results[i] = &execResult{exited: false}
	}
	if err := reg.ensureCapacityLocked(); err == nil || !strings.Contains(err.Error(), "too many active") {
		t.Fatalf("ensureCapacityLocked err = %v, want active-process error", err)
	}

	reg = newExecRegistry()
	for i := 0; i < execRegistryMaxActive; i++ {
		reg.results[i] = &execResult{exited: false}
	}
	if err := reg.ensureCapacityLocked(); err == nil || !strings.Contains(err.Error(), "too many active") {
		t.Fatalf("ensureCapacityLocked active cap err = %v, want active-process error", err)
	}
}
