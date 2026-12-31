package commands

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/rpinz/qemu-guest-kragent/internal/qga"
)

const testVersion = "test-version"

var errNotFaked = errors.New("not faked")

// testEnv returns an Env for unit tests. Its paths name missing files in a
// fresh temp dir, reads use the real file system, and every function that
// changes the system fails the test unless a test replaces it.
func testEnv(t *testing.T) Env {
	t.Helper()
	dir := t.TempDir()
	path := func(name string) string { return filepath.Join(dir, name) }
	env := DefaultEnv()
	env.Paths = Paths{
		Mounts:           path("mounts"),
		ProcStat:         path("stat"),
		ProcDiskstats:    path("diskstats"),
		ProcLoadavg:      path("loadavg"),
		ProcNetRoute:     path("route"),
		ProcNetIPv6Route: path("ipv6_route"),
		SysBlock:         path("block"),
		SysDevBlock:      path("dev-block"),
		OSRelease:        path("os-release"),
		PowerState:       path("power-state"),
		PowerDisk:        path("power-disk"),
		Utmp:             []string{path("utmp")},
	}
	env.WriteFile = func(name, value string) error {
		t.Errorf("unexpected write of %q to %s", value, name)
		return errNotFaked
	}
	env.FreezeIoctl = func(_, req uintptr) error {
		t.Errorf("unexpected freeze ioctl %#x", req)
		return errNotFaked
	}
	env.FstrimIoctl = func(uintptr, *fstrimRange) unix.Errno {
		t.Error("unexpected FITRIM ioctl")
		return unix.ENOSYS
	}
	env.Settimeofday = func(*unix.Timeval) error {
		t.Error("unexpected settimeofday")
		return errNotFaked
	}
	env.ReadRTC = func() (int64, error) { return 0, errNotFaked }
	env.WriteRTC = func(time.Time) error {
		t.Error("unexpected RTC write")
		return errNotFaked
	}
	env.Reboot = func(cmd int) error {
		t.Errorf("unexpected reboot %#x", cmd)
		return errNotFaked
	}
	return env
}

// newTestService returns a Service on testEnv after edit adjusts the Env.
func newTestService(t *testing.T, edit func(*Env)) *Service {
	t.Helper()
	env := testEnv(t)
	if edit != nil {
		edit(&env)
	}
	s := New(env, Config{Version: testVersion})
	t.Cleanup(s.Close)
	return s
}

// testDispatcher wires s the way the agent does.
func testDispatcher(s *Service) *qga.Dispatcher {
	return &qga.Dispatcher{Registry: qga.NewRegistry(s.Commands()), Frozen: s.Frozen}
}

// dispatch runs one command through a dispatcher for s, as a session would.
func dispatch(s *Service, execute, args string) (qga.Result, error) {
	msg := qga.Message{Execute: execute}
	if args != "" {
		msg.Arguments = json.RawMessage(args)
	}
	return testDispatcher(s).Dispatch(msg)
}

// writeTestFile writes content to path, creating parent directories.
func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// fakeMounts makes n temp files, lists them as ext4 mounts in env's mount
// table, and returns their paths.
func fakeMounts(t *testing.T, env *Env, n int) []string {
	t.Helper()
	dir := t.TempDir()
	paths := make([]string, n)
	for i := range paths {
		paths[i] = filepath.Join(dir, fmt.Sprint("mnt", i))
		writeTestFile(t, paths[i], "")
	}
	writeMountTable(t, env.Paths.Mounts, paths...)
	return paths
}

// writeMountTable lists each path as a distinct ext4 filesystem.
func writeMountTable(t *testing.T, table string, paths ...string) {
	t.Helper()
	var content string
	for i, path := range paths {
		content += fmt.Sprintf("%d 1 8:%d / %s rw - ext4 %s rw\n", i+2, i, path, path)
	}
	writeTestFile(t, table, content)
}

// fakeFreezer behaves like the kernel's FIFREEZE and FITHAW: freezing a frozen
// filesystem fails with EBUSY and thawing a thawed one fails with EINVAL.
type fakeFreezer struct {
	t      *testing.T
	frozen map[string]bool
	// fail, when set, overrides the result for a mount path and request.
	fail func(path string, req uintptr) error
}

func newFakeFreezer(t *testing.T, env *Env) *fakeFreezer {
	f := &fakeFreezer{t: t, frozen: map[string]bool{}}
	env.FreezeIoctl = f.ioctl
	return f
}

func (f *fakeFreezer) ioctl(fd, req uintptr) error {
	path := fdPath(f.t, fd)
	if f.fail != nil {
		if err := f.fail(path, req); err != nil {
			return err
		}
	}
	thaw := req == ioctlFITHAW
	if f.frozen[path] == thaw {
		f.frozen[path] = !thaw
		return nil
	}
	if thaw {
		return unix.EINVAL
	}
	return unix.EBUSY
}

func (f *fakeFreezer) frozenCount() int {
	n := 0
	for _, frozen := range f.frozen {
		if frozen {
			n++
		}
	}
	return n
}

// fdPath returns the file an open descriptor refers to.
func fdPath(t *testing.T, fd uintptr) string {
	t.Helper()
	path, err := os.Readlink(fmt.Sprintf("/proc/self/fd/%d", fd))
	if err != nil {
		t.Errorf("readlink fd %d: %v", fd, err)
	}
	return path
}

// serveLines runs a QGA session over input and returns the reply lines.
func serveLines(t *testing.T, s *Service, input string) []string {
	t.Helper()
	var out strings.Builder
	srv := &qga.Server{Dispatcher: testDispatcher(s), Logf: t.Logf}
	if err := srv.Serve(strings.NewReader(input), &out); !errors.Is(err, io.EOF) {
		t.Fatalf("Serve = %v, want EOF", err)
	}
	lines := strings.Split(out.String(), "\r\n")
	return lines[:len(lines)-1]
}
