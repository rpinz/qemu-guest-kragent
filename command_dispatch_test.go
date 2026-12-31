package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func TestHandleMessageGuestSyncDelimitedWritesDelimiter(t *testing.T) {
	t.Parallel()

	var out bytes.Buffer
	bw := bufio.NewWriter(&out)
	state := &agentState{freezeStatus: guestFsfreezeStatusThawed, execs: newExecRegistry()}

	err := handleMessage(message{
		Execute:   "guest-sync-delimited",
		Arguments: json.RawMessage(`{"id":42}`),
	}, state, bw)
	if err != nil {
		t.Fatalf("handleMessage: %v", err)
	}

	raw := out.Bytes()
	if len(raw) == 0 || raw[0] != 0xff {
		t.Fatalf("missing sync delimiter prefix in %q", raw)
	}

	var env struct {
		Return int64 `json:"return"`
	}
	if err := json.Unmarshal(raw[1:], &env); err != nil {
		t.Fatalf("Unmarshal return envelope: %v", err)
	}
	if got, want := env.Return, int64(42); got != want {
		t.Fatalf("return = %d, want %d", got, want)
	}
}

func TestHandleMessageUnsupportedCommandEncodesError(t *testing.T) {
	t.Parallel()

	var out bytes.Buffer
	bw := bufio.NewWriter(&out)
	state := &agentState{freezeStatus: guestFsfreezeStatusThawed, execs: newExecRegistry()}

	err := handleMessage(message{Execute: "does-not-exist"}, state, bw)
	if err != nil {
		t.Fatalf("handleMessage: %v", err)
	}

	var env errorEnvelope
	if err := json.Unmarshal(out.Bytes(), &env); err != nil {
		t.Fatalf("Unmarshal error envelope: %v", err)
	}
	if got, want := env.Err.Class, "CommandNotFound"; got != want {
		t.Fatalf("error class = %q, want %q", got, want)
	}
	if !strings.Contains(env.Err.Desc, "unsupported command") {
		t.Fatalf("error description = %q, want unsupported command", env.Err.Desc)
	}
}

func TestHandleMessageGuestShutdownWritesNoSuccessResponse(t *testing.T) {
	prevDelay := guestShutdownDelay
	prevReboot := guestShutdownReboot
	t.Cleanup(func() {
		guestShutdownDelay = prevDelay
		guestShutdownReboot = prevReboot
	})

	guestShutdownDelay = 0
	rebootCalls := make(chan int, 1)
	guestShutdownReboot = func(cmd int) error {
		rebootCalls <- cmd
		return nil
	}

	var out bytes.Buffer
	bw := bufio.NewWriter(&out)
	state := &agentState{freezeStatus: guestFsfreezeStatusThawed, execs: newExecRegistry()}

	err := handleMessage(message{
		Execute:   "guest-shutdown",
		Arguments: json.RawMessage(`{"mode":"reboot"}`),
	}, state, bw)
	if err != nil {
		t.Fatalf("handleMessage: %v", err)
	}
	if got := out.Len(); got != 0 {
		t.Fatalf("shutdown response length = %d, want 0", got)
	}

	select {
	case cmd := <-rebootCalls:
		if got, want := cmd, unix.LINUX_REBOOT_CMD_RESTART; got != want {
			t.Fatalf("reboot cmd = %d, want %d", got, want)
		}
	case <-time.After(time.Second):
		t.Fatal("timeout waiting for reboot call")
	}
}

func TestSupportedCommandsGuestShutdownNoSuccessResponse(t *testing.T) {
	t.Parallel()

	seenShutdown := false
	seenSync := false
	for _, cmd := range supportedCommands() {
		if cmd.Name == "guest-shutdown" {
			seenShutdown = true
			if cmd.SuccessResponse {
				t.Fatal("guest-shutdown success-response = true, want false")
			}
		}
		if cmd.Name == "guest-sync" {
			seenSync = true
			if !cmd.SuccessResponse {
				t.Fatal("guest-sync success-response = false, want true")
			}
		}
	}
	if !seenShutdown {
		t.Fatal("guest-shutdown missing from supported commands")
	}
	if !seenSync {
		t.Fatal("guest-sync missing from supported commands")
	}
}

func TestFrozenCommandAvailability(t *testing.T) {
	state := &agentState{freezeStatus: guestFsfreezeStatusFrozen}
	result, err := dispatchMessage(message{Execute: "guest-info"}, state)
	if err != nil {
		t.Fatal(err)
	}
	enabled := map[string]bool{}
	for _, cmd := range result.Response.(guestInfo).SupportedCommands {
		enabled[cmd.Name] = cmd.Enabled
	}
	if !enabled["guest-ping"] || !enabled["guest-fsfreeze-thaw"] ||
		enabled["guest-get-time"] || enabled["guest-fsfreeze-freeze-list"] {
		t.Fatalf("command availability while frozen: %v", enabled)
	}
	if _, err := dispatchMessage(message{Execute: "guest-get-time"}, state); err == nil {
		t.Fatal("guest-get-time ran while frozen")
	}
	state.freezeStatus = guestFsfreezeStatusThawed
	if _, err := dispatchMessage(message{Execute: "guest-get-time"}, state); err != nil {
		t.Fatal(err)
	}
}

func TestBuildCommandLookupPanicsOnInvalidDefinitions(t *testing.T) {
	tests := []struct {
		name string
		defs []commandDefinition
	}{
		{
			name: "empty-name",
			defs: []commandDefinition{{Name: "", Handle: handleGuestPing}},
		},
		{
			name: "nil-handler",
			defs: []commandDefinition{{Name: "guest-ping", Handle: nil}},
		},
		{
			name: "duplicate",
			defs: []commandDefinition{
				{Name: "guest-ping", Handle: handleGuestPing},
				{Name: "guest-ping", Handle: handleGuestPing},
			},
		},
	}
	for _, tc := range tests {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Fatal("expected panic")
				}
			}()
			_ = buildCommandLookup(tc.defs)
		})
	}
}

type failingWriter struct {
	err error
}

func (w failingWriter) Write([]byte) (int, error) { return 0, w.err }

func TestHandleMessageEncodeFailureBubblesUp(t *testing.T) {
	state := &agentState{freezeStatus: guestFsfreezeStatusThawed, execs: newExecRegistry()}
	bw := bufio.NewWriterSize(failingWriter{err: errors.New("write-fail")}, 1)
	err := handleMessage(message{Execute: "guest-ping"}, state, bw)
	if err == nil || !strings.Contains(err.Error(), "write-fail") {
		t.Fatalf("error = %v, want write-fail", err)
	}
}

func TestHandleMessageNoSuccessResponseStillFlushes(t *testing.T) {
	prevDelay := guestShutdownDelay
	prevReboot := guestShutdownReboot
	t.Cleanup(func() {
		guestShutdownDelay = prevDelay
		guestShutdownReboot = prevReboot
	})
	guestShutdownDelay = 0
	guestShutdownReboot = func(int) error { return nil }

	var out bytes.Buffer
	bw := bufio.NewWriter(&out)
	state := &agentState{freezeStatus: guestFsfreezeStatusThawed, execs: newExecRegistry()}

	err := handleMessage(message{Execute: "guest-shutdown", Arguments: json.RawMessage(`{}`)}, state, bw)
	if err != nil {
		t.Fatalf("handleMessage: %v", err)
	}
	if out.Len() != 0 {
		t.Fatalf("shutdown wrote %d bytes, want 0", out.Len())
	}

	reader := bytes.NewReader(out.Bytes())
	if _, err := io.ReadAll(reader); err != nil {
		t.Fatalf("ReadAll: %v", err)
	}
}
