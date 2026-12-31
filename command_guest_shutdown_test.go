package main

import (
	"encoding/json"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func TestHandleShutdownRejectsInvalidMode(t *testing.T) {
	t.Parallel()

	err := handleShutdown(json.RawMessage(`{"mode":"nope"}`))
	if err == nil {
		t.Fatal("expected invalid shutdown mode error")
	}
}

func TestHandleShutdownCallsReboot(t *testing.T) {
	prevDelay := guestShutdownDelay
	prevReboot := guestShutdownReboot
	t.Cleanup(func() {
		guestShutdownDelay = prevDelay
		guestShutdownReboot = prevReboot
	})

	guestShutdownDelay = 0
	call := make(chan int, 1)
	guestShutdownReboot = func(cmd int) error {
		call <- cmd
		return nil
	}

	if err := handleShutdown(json.RawMessage(`{"mode":"powerdown"}`)); err != nil {
		t.Fatalf("handleShutdown: %v", err)
	}
	cmd := <-call
	if cmd != unix.LINUX_REBOOT_CMD_POWER_OFF {
		t.Fatalf("reboot cmd = %d, want power off", cmd)
	}
}

func TestHandleShutdownDoesNotWaitForReboot(t *testing.T) {
	prevDelay := guestShutdownDelay
	prevReboot := guestShutdownReboot
	t.Cleanup(func() {
		guestShutdownDelay = prevDelay
		guestShutdownReboot = prevReboot
	})

	guestShutdownDelay = 0
	release := make(chan struct{})
	defer close(release)
	guestShutdownReboot = func(int) error {
		<-release
		return nil
	}
	result := make(chan error, 1)
	go func() { result <- handleShutdown(json.RawMessage(`{"mode":"reboot"}`)) }()
	select {
	case err := <-result:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("shutdown request blocked waiting for reboot")
	}
}

func TestHandleGuestShutdownSuccessResponseIsEmptyCommandResult(t *testing.T) {
	prevDelay := guestShutdownDelay
	prevReboot := guestShutdownReboot
	t.Cleanup(func() {
		guestShutdownDelay = prevDelay
		guestShutdownReboot = prevReboot
	})

	guestShutdownDelay = 0
	guestShutdownReboot = func(int) error { return nil }

	result, err := handleGuestShutdown(json.RawMessage(`{}`), nil)
	if err != nil {
		t.Fatalf("handleGuestShutdown: %v", err)
	}
	if result.Response != nil {
		t.Fatalf("response = %#v, want nil", result.Response)
	}
}

func TestHandleShutdownModeMappings(t *testing.T) {
	prevDelay := guestShutdownDelay
	prevReboot := guestShutdownReboot
	t.Cleanup(func() {
		guestShutdownDelay = prevDelay
		guestShutdownReboot = prevReboot
	})

	guestShutdownDelay = 0
	call := make(chan int, 2)
	guestShutdownReboot = func(cmd int) error {
		call <- cmd
		return nil
	}
	if err := handleShutdown(json.RawMessage(`{"mode":"reboot"}`)); err != nil {
		t.Fatalf("handleShutdown reboot: %v", err)
	}
	if err := handleShutdown(json.RawMessage(`{"mode":"halt"}`)); err != nil {
		t.Fatalf("handleShutdown halt: %v", err)
	}
	got := map[int]bool{<-call: true, <-call: true}
	if !got[unix.LINUX_REBOOT_CMD_RESTART] {
		t.Fatalf("missing restart cmd in %#v", got)
	}
	if !got[unix.LINUX_REBOOT_CMD_HALT] {
		t.Fatalf("missing halt cmd in %#v", got)
	}
}
