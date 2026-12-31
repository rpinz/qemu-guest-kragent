package commands

import (
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/rpinz/qemu-guest-kragent/internal/qga"
)

func TestCommandsIncludeRequestedCommands(t *testing.T) {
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
	for _, cmd := range qga.Describe(newTestService(t, nil).Commands(), false) {
		if _, ok := required[cmd.Name]; ok {
			required[cmd.Name] = true
		}
	}
	for name, ok := range required {
		if !ok {
			t.Errorf("missing supported command %q", name)
		}
	}
}

func TestCommandsSuccessResponseMetadata(t *testing.T) {
	t.Parallel()

	noReply := map[string]bool{
		"guest-shutdown":       true,
		"guest-suspend-disk":   true,
		"guest-suspend-ram":    true,
		"guest-suspend-hybrid": true,
	}
	for _, cmd := range qga.Describe(newTestService(t, nil).Commands(), false) {
		if cmd.SuccessResponse == noReply[cmd.Name] {
			t.Errorf("%s success-response = %v, want %v", cmd.Name, cmd.SuccessResponse, !noReply[cmd.Name])
		}
	}
}

func TestFrozenCommandAvailability(t *testing.T) {
	t.Parallel()

	s := newTestService(t, nil)
	s.freezeStatus = guestFsfreezeStatusFrozen
	result, err := dispatch(s, "guest-info", "")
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
	if _, err := dispatch(s, "guest-get-time", ""); err == nil {
		t.Fatal("guest-get-time ran while frozen")
	}
	s.freezeStatus = guestFsfreezeStatusThawed
	if _, err := dispatch(s, "guest-get-time", ""); err != nil {
		t.Fatal(err)
	}
}

func TestCommandsRejectMalformedArguments(t *testing.T) {
	t.Parallel()

	s := newTestService(t, nil)
	for _, name := range []string{"guest-sync", "guest-shutdown", "guest-ping", "guest-get-time"} {
		if _, err := dispatch(s, name, `{`); err == nil {
			t.Errorf("%s accepted malformed arguments", name)
		}
	}
}

// Commands that read the system report its errors instead of empty results.
func TestReadCommandsReportSystemErrors(t *testing.T) {
	t.Parallel()

	// testEnv points every path at a missing file.
	s := newTestService(t, nil)
	for _, name := range []string{
		"guest-get-cpustats", "guest-get-disks", "guest-get-diskstats", "guest-get-fsinfo",
		"guest-get-load", "guest-fsfreeze-freeze", "guest-fstrim", "guest-network-get-route",
	} {
		if _, err := dispatch(s, name, ""); err == nil {
			t.Errorf("%s hid a missing system file", name)
		}
	}
}

func TestDispatcherShutdownReboots(t *testing.T) {
	t.Parallel()

	reboots := make(chan int, 1)
	s := newTestService(t, func(env *Env) {
		env.Reboot = func(cmd int) error { reboots <- cmd; return nil }
	})
	if _, err := dispatch(s, "guest-shutdown", `{"mode":"reboot"}`); err != nil {
		t.Fatalf("guest-shutdown: %v", err)
	}
	select {
	case cmd := <-reboots:
		if cmd != unix.LINUX_REBOOT_CMD_RESTART {
			t.Fatalf("reboot cmd = %#x, want restart", cmd)
		}
	case <-time.After(time.Second):
		t.Fatal("timeout waiting for reboot call")
	}
}
