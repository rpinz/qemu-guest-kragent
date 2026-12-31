package agent

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/rpinz/qemu-guest-kragent/internal/commands"
)

const (
	linuxRebootCmdRestart = unix.LINUX_REBOOT_CMD_RESTART
	ioctlFITHAW           = 0xC0045878
)

// runGoldenTranscript feeds input to one agent session and returns everything
// the agent wrote. It is the only part of the golden test that depends on how
// the agent is wired internally.
func runGoldenTranscript(t *testing.T, input string, f goldenFakes) string {
	t.Helper()
	if f.freezeCount != f.thawCount {
		t.Fatal("freezeCount and thawCount share one fake mount table")
	}
	env := testEnv(t)
	dir := t.TempDir()
	var mounts strings.Builder
	for i := range f.freezeCount {
		path := filepath.Join(dir, fmt.Sprint("mnt", i))
		if err := os.WriteFile(path, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(&mounts, "%d 1 8:%d / %s rw - ext4 %s rw\n", i+2, i, path, path)
	}
	env.Commands.Paths.Mounts = filepath.Join(dir, "mounts")
	if err := os.WriteFile(env.Commands.Paths.Mounts, []byte(mounts.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	// Behave like the kernel: a frozen filesystem thaws once, then EINVAL.
	frozen := map[string]bool{}
	env.Commands.FreezeIoctl = func(fd, req uintptr) error {
		path, err := os.Readlink(fmt.Sprintf("/proc/self/fd/%d", fd))
		if err != nil {
			return err
		}
		thaw := req == ioctlFITHAW
		if frozen[path] == thaw {
			frozen[path] = !thaw
			return nil
		}
		if thaw {
			return unix.EINVAL
		}
		return unix.EBUSY
	}
	env.Commands.Reboot = func(cmd int) error { f.reboots <- cmd; return nil }

	var out bytes.Buffer
	dev := &fakeDevice{r: strings.NewReader(input), w: &out}
	env.OpenDevice = func(string) (io.ReadWriteCloser, error) { return dev, nil }

	srv, svc := newServer(env, Config{Version: firmwareVersion, MaxRequestBytes: f.maxRequestBytes})
	t.Cleanup(svc.Close)
	if err := session(context.Background(), env, srv, "golden"); !errors.Is(err, io.EOF) {
		t.Fatalf("session ended with %v, want EOF", err)
	}
	return out.String()
}

// testEnv returns an Env whose side-effecting operations fail the test unless
// a test replaces them. Reads of real system files are left alone.
func testEnv(t *testing.T) Env {
	t.Helper()
	ce := commands.DefaultEnv()
	ce.Reboot = func(int) error { t.Error("unexpected reboot"); return nil }
	ce.Settimeofday = func(*unix.Timeval) error { t.Error("unexpected settimeofday"); return nil }
	ce.WriteFile = func(path, _ string) error { t.Errorf("unexpected sysfs write to %s", path); return nil }
	ce.FreezeIoctl = func(uintptr, uintptr) error { t.Error("unexpected freeze ioctl"); return nil }
	ce.FstrimIoctl = nil
	return Env{
		FindDevice: func() (string, error) { return "", fmt.Errorf("FindDevice not faked") },
		OpenDevice: func(string) (io.ReadWriteCloser, error) { return nil, fmt.Errorf("OpenDevice not faked") },
		Commands:   ce,
		Sleep:      func(d time.Duration) { t.Errorf("unexpected sleep %s", d) },
	}
}

type fakeDevice struct {
	r      io.Reader
	w      io.Writer
	closed bool
}

func (d *fakeDevice) Read(p []byte) (int, error)  { return d.r.Read(p) }
func (d *fakeDevice) Write(p []byte) (int, error) { return d.w.Write(p) }
func (d *fakeDevice) Close() error                { d.closed = true; return nil }
