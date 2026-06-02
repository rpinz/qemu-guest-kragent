package main

import (
	"encoding/base64"
	"strings"
	"testing"
	"time"
)

func TestSupportedCommandsIncludesRequestedCommands(t *testing.T) {
	t.Parallel()

	required := map[string]bool{
		"guest-sync":                   false,
		"guest-sync-delimited":         false,
		"guest-info":                   false,
		"guest-get-time":               false,
		"guest-set-time":               false,
		"guest-get-host-name":          false,
		"guest-get-timezone":           false,
		"guest-get-users":              false,
		"guest-get-osinfo":             false,
		"guest-get-fsinfo":             false,
		"guest-get-load":               false,
		"guest-get-cpustats":           false,
		"guest-get-diskstats":          false,
		"guest-get-disks":              false,
		"guest-get-devices":            false,
		"guest-network-get-interfaces": false,
		"guest-network-get-route":      false,
		"guest-shutdown":               false,
		"guest-fsfreeze-freeze":        false,
		"guest-fsfreeze-freeze-list":   false,
		"guest-fsfreeze-thaw":          false,
		"guest-fsfreeze-status":        false,
		"guest-fstrim":                 false,
		"guest-exec":                   false,
		"guest-exec-status":            false,
	}
	for _, cmd := range supportedCommands() {
		if _, ok := required[cmd.Name]; ok {
			required[cmd.Name] = true
		}
	}
	for name, ok := range required {
		if !ok {
			t.Fatalf("missing supported command %q", name)
		}
	}
}

func TestExecLifecycleWithCaptureOutput(t *testing.T) {
	t.Parallel()

	reg := newExecRegistry()
	ret, err := reg.start(execArgs{
		Path:          "/bin/sh",
		Arg:           []string{"-c", "printf beanops"},
		CaptureOutput: true,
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
			if string(got) != "beanops" {
				t.Fatalf("output = %q, want %q", got, "beanops")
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
		capture:      true,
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
		reg.results[i] = &execResult{capture: true}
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
