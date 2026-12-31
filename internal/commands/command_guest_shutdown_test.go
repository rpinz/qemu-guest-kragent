package commands

import (
	"encoding/json"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

func TestHandleShutdownRejectsInvalidMode(t *testing.T) {
	t.Parallel()

	s := newTestService(t, nil)
	err := s.handleShutdown(json.RawMessage(`{"mode":"nope"}`))
	if err == nil {
		t.Fatal("expected invalid shutdown mode error")
	}
}

func TestHandleShutdownCallsReboot(t *testing.T) {
	t.Parallel()

	s := newTestService(t, nil)
	call := make(chan int, 1)
	s.env.Reboot = func(cmd int) error {
		call <- cmd
		return nil
	}

	if err := s.handleShutdown(json.RawMessage(`{"mode":"powerdown"}`)); err != nil {
		t.Fatalf("handleShutdown: %v", err)
	}
	cmd := <-call
	if cmd != unix.LINUX_REBOOT_CMD_POWER_OFF {
		t.Fatalf("reboot cmd = %d, want power off", cmd)
	}
}

func TestHandleShutdownReturnsRebootFailureOnWire(t *testing.T) {
	t.Parallel()

	s := newTestService(t, nil)
	s.env.Reboot = func(int) error { return unix.EPERM }
	lines := serveLines(t, s, `{"execute":"guest-shutdown","id":42}{"execute":"guest-ping"}`)
	if len(lines) != 2 || !strings.Contains(lines[0], `"class":"GenericError"`) ||
		!strings.Contains(lines[0], "operation not permitted") || !strings.Contains(lines[0], `"id":42`) ||
		lines[1] != `{"return":{}}` {
		t.Fatalf("shutdown failure replies = %q, want reboot error and ping reply", lines)
	}
}

func TestHandleGuestShutdownSuccessResponseIsEmptyCommandResult(t *testing.T) {
	t.Parallel()

	s := newTestService(t, nil)
	s.env.Reboot = func(int) error { return nil }

	result, err := s.handleGuestShutdown(json.RawMessage(`{}`))
	if err != nil {
		t.Fatalf("handleGuestShutdown: %v", err)
	}
	if result.Response != nil {
		t.Fatalf("response = %#v, want nil", result.Response)
	}
}

func TestHandleShutdownModeMappings(t *testing.T) {
	t.Parallel()

	s := newTestService(t, nil)
	call := make(chan int, 2)
	s.env.Reboot = func(cmd int) error {
		call <- cmd
		return nil
	}
	if err := s.handleShutdown(json.RawMessage(`{"mode":"reboot"}`)); err != nil {
		t.Fatalf("handleShutdown reboot: %v", err)
	}
	if err := s.handleShutdown(json.RawMessage(`{"mode":"halt"}`)); err != nil {
		t.Fatalf("handleShutdown halt: %v", err)
	}
	got := map[int]bool{<-call: true, <-call: true}
	if !got[unix.LINUX_REBOOT_CMD_RESTART] {
		t.Fatalf("missing restart cmd in %#v", got)
	}
	if !got[rebootCmdHalt] {
		t.Fatalf("missing halt cmd in %#v", got)
	}
}
