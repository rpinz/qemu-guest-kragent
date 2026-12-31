package commands

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

type powerWrite struct{ path, value string }

// fakePower points the suspend code at temporary power files and records writes
// instead of touching the real /sys/power.
func fakePower(t *testing.T, s *Service, state, disk string, fail func(powerWrite) error) *[]powerWrite {
	t.Helper()
	dir := t.TempDir()
	s.env.Paths.PowerState = filepath.Join(dir, "state")
	s.env.Paths.PowerDisk = filepath.Join(dir, "disk")
	for path, contents := range map[string]string{s.env.Paths.PowerState: state, s.env.Paths.PowerDisk: disk} {
		if contents == "" {
			continue
		}
		if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	writes := &[]powerWrite{}
	s.env.WriteFile = func(path, value string) error {
		w := powerWrite{filepath.Base(path), value}
		*writes = append(*writes, w)
		if fail != nil {
			return fail(w)
		}
		return nil
	}
	return writes
}

func TestGuestSuspendModes(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name, state, disk string
		mode              suspendMode
		want              []powerWrite
	}{
		{"disk", "freeze mem disk\n", "", suspendModeDisk, []powerWrite{{"state", "disk"}}},
		{"ram", "freeze mem disk\n", "", suspendModeRAM, []powerWrite{{"state", "mem"}}},
		{"hybrid", "freeze mem disk\n", "[platform] shutdown reboot suspend test_resume\n", suspendModeHybrid,
			[]powerWrite{{"disk", "suspend"}, {"state", "disk"}, {"disk", "platform"}}},
		{"hybrid-already-suspend", "mem disk\n", "platform [suspend]\n", suspendModeHybrid,
			[]powerWrite{{"state", "disk"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			s := newTestService(t, nil)
			writes := fakePower(t, s, tc.state, tc.disk, nil)
			if err := s.guestSuspend(tc.mode); err != nil {
				t.Fatal(err)
			}
			if len(*writes) != len(tc.want) {
				t.Fatalf("writes = %v, want %v", *writes, tc.want)
			}
			for i := range tc.want {
				if (*writes)[i] != tc.want[i] {
					t.Fatalf("writes = %v, want %v", *writes, tc.want)
				}
			}
		})
	}
}

func TestGuestSuspendUnsupportedWritesNothing(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name, state, disk string
		mode              suspendMode
	}{
		{"ram-substring-only", "freeze mem_sleep disk", "", suspendModeRAM},
		{"disk-absent", "freeze mem", "", suspendModeDisk},
		{"no-state-file", "", "", suspendModeRAM},
		{"hybrid-no-disk-file", "mem disk", "", suspendModeHybrid},
		{"hybrid-no-suspend-mode", "mem disk", "[platform] shutdown reboot", suspendModeHybrid},
		{"hybrid-no-hibernation", "freeze mem", "[platform] suspend", suspendModeHybrid},
		{"hybrid-unknown-active", "mem disk", "platform suspend", suspendModeHybrid},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			s := newTestService(t, nil)
			writes := fakePower(t, s, tc.state, tc.disk, nil)
			if err := s.guestSuspend(tc.mode); !errors.Is(err, errSuspendUnsupported) {
				t.Fatalf("err = %v, want unsupported", err)
			}
			if len(*writes) != 0 {
				t.Fatalf("unsupported mode wrote %v", *writes)
			}
		})
	}
}

func TestGuestSuspendWriteFailures(t *testing.T) {
	t.Parallel()

	s := newTestService(t, nil)
	writes := fakePower(t, s, "mem disk", "", func(powerWrite) error { return syscall.ENODEV })
	err := s.guestSuspend(suspendModeDisk)
	if !errors.Is(err, syscall.ENODEV) || !strings.Contains(err.Error(), "'disk'") || len(*writes) != 1 {
		t.Fatalf("err = %v writes = %v, want ENODEV writing disk", err, *writes)
	}

	writes = fakePower(t, s, "mem disk", "[platform] suspend", func(w powerWrite) error {
		if w.path == "state" {
			return syscall.EBUSY
		}
		return nil
	})
	if err := s.guestSuspend(suspendModeHybrid); !errors.Is(err, syscall.EBUSY) {
		t.Fatalf("err = %v, want EBUSY", err)
	}
	if got := (*writes)[len(*writes)-1]; len(*writes) != 3 || got != (powerWrite{"disk", "platform"}) {
		t.Fatalf("writes = %v, want hibernation mode restored after failure", *writes)
	}

	writes = fakePower(t, s, "mem disk", "[platform] suspend", func(w powerWrite) error {
		if w.path == "disk" && w.value == "suspend" {
			return syscall.EPERM
		}
		return nil
	})
	if err := s.guestSuspend(suspendModeHybrid); !errors.Is(err, syscall.EPERM) || len(*writes) != 1 {
		t.Fatalf("err = %v writes = %v, want failure before writing state", err, *writes)
	}

	fakePower(t, s, "mem disk", "[platform] suspend", func(w powerWrite) error {
		if w.path == "disk" && w.value == "platform" {
			return syscall.EIO
		}
		if w.path == "state" {
			return syscall.EBUSY
		}
		return nil
	})
	if err := s.guestSuspend(suspendModeHybrid); !errors.Is(err, syscall.EBUSY) || !errors.Is(err, syscall.EIO) {
		t.Fatalf("err = %v, want both suspend and restore errors", err)
	}

	fakePower(t, s, "mem disk", "[platform] suspend", func(w powerWrite) error {
		if w.value == "platform" {
			return syscall.EIO
		}
		return nil
	})
	if err := s.guestSuspend(suspendModeHybrid); err != nil {
		t.Fatalf("restore failure after a successful suspend should be logged, got %v", err)
	}
}

func TestWriteSysfsWritesExactValue(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "state")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := writeSysfs(path, "mem"); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(path); string(got) != "mem" {
		t.Fatalf("wrote %q, want mem without newline", got)
	}
	if err := writeSysfs(filepath.Join(t.TempDir(), "missing"), "mem"); err == nil {
		t.Fatal("write to a missing file succeeded")
	}
}

func TestGuestSuspendCommandsOnTheWire(t *testing.T) {
	t.Parallel()

	s := newTestService(t, nil)
	writes := fakePower(t, s, "freeze mem disk", "[platform] suspend", nil)
	lines := serveLines(t, s,
		`{"execute":"guest-suspend-ram","id":1}`+
			`{"execute":"guest-suspend-disk","id":2}`+
			`{"execute":"guest-suspend-hybrid","id":3}`+
			`{"execute":"guest-suspend-ram","arguments":{"mode":"deep"},"id":4}`+
			`{"execute":"guest-ping","id":5}`)
	if len(lines) != 2 || !strings.Contains(lines[0], `"GenericError"`) ||
		!strings.HasSuffix(lines[0], `"id":4}`) || lines[1] != `{"return":{},"id":5}` {
		t.Fatalf("replies = %q, want no success replies, an argument error, then ping", lines)
	}
	if len(*writes) != 5 {
		t.Fatalf("writes = %v, want ram, disk, and hybrid suspends", *writes)
	}

	fakePower(t, s, "freeze", "", nil)
	lines = serveLines(t, s, `{"execute":"guest-suspend-disk","id":"x"}`)
	if len(lines) != 1 || !strings.Contains(lines[0], errSuspendUnsupported.Error()) ||
		!strings.HasSuffix(lines[0], `"id":"x"}`) {
		t.Fatalf("replies = %q, want unsupported error with request id", lines)
	}

	writes = fakePower(t, s, "freeze mem disk", "[platform] suspend", nil)
	s.freezeStatus = guestFsfreezeStatusFrozen
	result, err := dispatch(s, "guest-info", "")
	if err != nil {
		t.Fatal(err)
	}
	seen := 0
	for _, cmd := range result.Response.(guestInfo).SupportedCommands {
		if strings.HasPrefix(cmd.Name, "guest-suspend-") {
			seen++
			if cmd.Enabled || cmd.SuccessResponse {
				t.Errorf("%s metadata while frozen = %+v", cmd.Name, cmd)
			}
		}
	}
	if seen != 3 {
		t.Fatalf("advertised %d suspend commands, want 3", seen)
	}
	if _, err := dispatch(s, "guest-suspend-ram", ""); err == nil || len(*writes) != 0 {
		t.Fatalf("suspend while frozen: err = %v writes = %v", err, *writes)
	}
}
