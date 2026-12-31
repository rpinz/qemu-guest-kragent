package commands

import (
	"encoding/base64"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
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
	for i := range execRegistrySoftSize {
		reg.results[i] = &execResult{exited: true, doneAt: now.Add(-execRegistryMaxAge - time.Minute)}
	}
	reg.pruneLocked(now)
	if len(reg.results) != 0 {
		t.Fatalf("results len after prune = %d, want 0", len(reg.results))
	}

	for i := range execRegistryHardSize {
		reg.results[i] = &execResult{exited: false}
	}
	if err := reg.ensureCapacityLocked(); err == nil || !strings.Contains(err.Error(), "too many active") {
		t.Fatalf("ensureCapacityLocked err = %v, want active-process error", err)
	}

	reg = newExecRegistry()
	for i := range execRegistryMaxActive {
		reg.results[i] = &execResult{exited: false}
	}
	if err := reg.ensureCapacityLocked(); err == nil || !strings.Contains(err.Error(), "too many active") {
		t.Fatalf("ensureCapacityLocked active cap err = %v, want active-process error", err)
	}
}

func TestExecLifecycleWithCaptureOutput(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	const name = "qga-test-executable"
	if err := os.Symlink("/bin/sh", filepath.Join(dir, name)); err != nil {
		t.Fatal(err)
	}
	unusable := t.TempDir()
	writeTestFile(t, filepath.Join(unusable, name), "not executable")
	reg := newExecRegistry()
	if _, err := reg.start(execArgs{Path: "sh", Env: []string{"PATH=" + unusable}}); !errors.Is(err, exec.ErrNotFound) {
		t.Fatalf("start with search path missing sh: %v, want not found", err)
	}
	ret, err := reg.start(execArgs{
		Path:          name,
		Arg:           []string{"-c", `printf "%s" "$0"`},
		Env:           []string{"PATH=" + unusable + ":" + dir},
		CaptureOutput: captureSeparated,
	})
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	pid, ok := ret["pid"].(int)
	if !ok {
		t.Fatalf("pid type = %T, want int", ret["pid"])
	}

	deadline := time.Now().Add(5 * time.Second)
	for {
		status, err := reg.status(pid)
		if err != nil {
			t.Fatalf("status: %v", err)
		}
		exited, _ := status["exited"].(bool)
		if exited {
			encoded, _ := status["out-data"].(string)
			got, err := base64.StdEncoding.DecodeString(encoded)
			if err != nil {
				t.Fatalf("decode out-data: %v", err)
			}
			if string(got) != name {
				t.Fatalf("output = %q, want original argv[0] %q", got, name)
			}
			if exitCode, _ := status["exitcode"].(int); exitCode != 0 {
				t.Fatalf("exitcode = %d, want 0", exitCode)
			}
			if truncated, _ := status["out-truncated"].(bool); truncated {
				t.Fatalf("out-truncated = %v, want false", truncated)
			}
			if truncated, _ := status["err-truncated"].(bool); truncated {
				t.Fatalf("err-truncated = %v, want false", truncated)
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("timeout waiting for exec to exit")
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestExecStatusReportsTruncationFlags(t *testing.T) {
	t.Parallel()

	reg := newExecRegistry()
	reg.results[123] = &execResult{
		capture:      captureSeparated,
		exited:       true,
		out:          []byte("x"),
		err:          []byte("y"),
		outTruncated: true,
		errTruncated: false,
	}

	status, err := reg.status(123)
	if err != nil {
		t.Fatalf("status: %v", err)
	}
	if got, _ := status["out-truncated"].(bool); !got {
		t.Fatalf("out-truncated = %v, want true", got)
	}
	if got, _ := status["err-truncated"].(bool); got {
		t.Fatalf("err-truncated = %v, want false", got)
	}
}

func TestExecStartRejectsWhenRegistryAtHardLimit(t *testing.T) {
	t.Parallel()

	reg := newExecRegistry()
	for i := 1; i <= execRegistryHardSize; i++ {
		reg.results[i] = &execResult{}
	}

	_, err := reg.start(execArgs{Path: "/bin/true"})
	if err == nil {
		t.Fatal("expected hard limit error")
	}
	if !strings.Contains(err.Error(), "too many active guest-exec processes") {
		t.Fatalf("error = %q, want hard limit message", err)
	}
}

func TestCappedBufferWriteBranches(t *testing.T) {
	t.Parallel()

	var zero cappedBuffer
	if n, err := zero.Write([]byte("abc")); err != nil || n != 3 {
		t.Fatalf("zero.Write = (%d, %v), want (3, nil)", n, err)
	}
	if !zero.Truncated() {
		t.Fatal("zero buffer should be truncated")
	}

	buf := cappedBuffer{limit: 4}
	if n, err := buf.Write([]byte("abcdef")); err != nil || n != 6 {
		t.Fatalf("buf.Write = (%d, %v), want (6, nil)", n, err)
	}
	if got := string(buf.Bytes()); got != "abcd" {
		t.Fatalf("buffer bytes = %q, want abcd", got)
	}
	if !buf.Truncated() {
		t.Fatal("expected truncated true")
	}
}

func TestExecRegistryDropOldestExitedLockedBranches(t *testing.T) {
	t.Parallel()

	reg := newExecRegistry()
	if reg.dropOldestExitedLocked() {
		t.Fatal("expected false with no exited entries")
	}
	reg.results[1] = &execResult{exited: false}
	if reg.dropOldestExitedLocked() {
		t.Fatal("expected false with only running entries")
	}
	now := time.Now()
	reg.results[2] = &execResult{exited: true, doneAt: now}
	reg.results[3] = &execResult{exited: true, doneAt: now.Add(-time.Minute)}
	if !reg.dropOldestExitedLocked() {
		t.Fatal("expected true when exited entries exist")
	}
	if _, ok := reg.results[3]; ok {
		t.Fatal("oldest exited entry should be removed")
	}
}
