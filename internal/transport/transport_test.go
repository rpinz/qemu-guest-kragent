package transport

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func TestFindDevice(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	other := filepath.Join(root, "a", "virtio-ports", "vport0p1", "name")
	agent := filepath.Join(root, "b", "virtio-ports", "vport0p2", "name")
	for path, name := range map[string]string{other: "com.redhat.spice.0\n", agent: PortName + "\n"} {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(name), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	env := DefaultEnv()
	env.SysRoot = root
	dev, err := env.FindDevice()
	if err != nil || dev != "/dev/vport0p2" {
		t.Fatalf("FindDevice = (%q, %v), want /dev/vport0p2", dev, err)
	}

	if err := os.Remove(agent); err != nil {
		t.Fatal(err)
	}
	if _, err := env.FindDevice(); !errors.Is(err, ErrNoDevice) {
		t.Fatalf("FindDevice = %v, want ErrNoDevice", err)
	}

	env.SysRoot = filepath.Join(root, "missing")
	if _, err := env.FindDevice(); err == nil || errors.Is(err, ErrNoDevice) {
		t.Fatalf("FindDevice = %v, want the walk error", err)
	}

	env.Walk = func(_ string, fn filepath.WalkFunc) error {
		return fn("/x/virtio-ports/vport0/name", fakeFileInfo{}, nil)
	}
	env.ReadFile = func(string) ([]byte, error) { return nil, errors.New("read failed") }
	if _, err := env.FindDevice(); err == nil || err.Error() != "read failed" {
		t.Fatalf("FindDevice = %v, want the read error", err)
	}
}

type fakeFileInfo struct{}

func (fakeFileInfo) Name() string       { return "name" }
func (fakeFileInfo) Size() int64        { return 0 }
func (fakeFileInfo) Mode() os.FileMode  { return 0 }
func (fakeFileInfo) ModTime() time.Time { return time.Time{} }
func (fakeFileInfo) IsDir() bool        { return false }
func (fakeFileInfo) Sys() any           { return nil }

var _ fs.FileInfo = fakeFileInfo{}

// fakeEpoll is an Env whose epoll and read calls follow scripts. Calls past
// the end of a script fail with errStop.
func fakeEpoll(waits []func() (int, error), reads []func(p []byte) (int, error)) Env {
	env := DefaultEnv()
	env.SetNonblock = func(int, bool) error { return nil }
	env.EpollCreate1 = func(int) (int, error) { return 42, nil }
	env.EpollCtl = func(int, int, int, *unix.EpollEvent) error { return nil }
	env.EpollWait = func(int, []unix.EpollEvent, int) (int, error) {
		if len(waits) == 0 {
			return 0, errStop
		}
		next := waits[0]
		waits = waits[1:]
		return next()
	}
	env.Read = func(_ int, p []byte) (int, error) {
		if len(reads) == 0 {
			return 0, errStop
		}
		next := reads[0]
		reads = reads[1:]
		return next(p)
	}
	env.Close = func(int) error { return nil }
	return env
}

var errStop = errors.New("stop")

func ready() (int, error) { return 1, nil }

func data(s string) func([]byte) (int, error) {
	return func(p []byte) (int, error) { return copy(p, s), nil }
}

func fail(err error) func([]byte) (int, error) {
	return func([]byte) (int, error) { return 0, err }
}

func TestReaderStreamsEachEdge(t *testing.T) {
	t.Parallel()

	env := fakeEpoll(
		[]func() (int, error){
			ready,
			func() (int, error) { return 0, syscall.EINTR },
			func() (int, error) { return 0, nil },
			ready,
		},
		[]func([]byte) (int, error){
			data("he"), data("llo"), fail(syscall.EAGAIN), // first edge
			fail(syscall.EINTR), data(" hup"), fail(nil), // second edge ends with a HUP read
		},
	)
	got, err := io.ReadAll(env.reader(7))
	if string(got) != "hello hup" {
		t.Fatalf("read %q, want %q", got, "hello hup")
	}
	if err == nil || !strings.Contains(err.Error(), "EpollWait") || !errors.Is(err, errStop) {
		t.Fatalf("error = %v, want the EpollWait stop error", err)
	}
}

func TestReaderSetupErrors(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		edit func(*Env)
		fd   int
		want string
	}{
		"setnonblock": {func(e *Env) { e.SetNonblock = func(int, bool) error { return errors.New("setnonblock failed") } }, 1, "setnonblock failed"},
		"create":      {func(e *Env) { e.EpollCreate1 = func(int) (int, error) { return 0, errors.New("create failed") } }, 1, "EpollCreate1"},
		"ctl": {func(e *Env) {
			e.EpollCtl = func(int, int, int, *unix.EpollEvent) error { return errors.New("ctl failed") }
		}, 1, "EpollCtl"},
		"read": {func(*Env) {}, 1, "Read:"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			env := fakeEpoll([]func() (int, error){ready}, nil)
			tc.edit(&env)
			if _, err := io.ReadAll(env.reader(tc.fd)); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestReaderStopsWhenNobodyReads(t *testing.T) {
	t.Parallel()

	done := make(chan struct{})
	env := fakeEpoll([]func() (int, error){ready}, []func([]byte) (int, error){data("x")})
	env.Close = func(int) error { close(done); return nil }
	r := env.reader(1)
	r.(*io.PipeReader).Close()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("pump kept running after its reader closed")
	}
}

func TestOpen(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "port")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	env := fakeEpoll([]func() (int, error){ready}, []func([]byte) (int, error){data("request")})
	dev, err := env.Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	buf := make([]byte, 7)
	if _, err := io.ReadFull(dev, buf); err != nil || string(buf) != "request" {
		t.Fatalf("Read = (%q, %v), want request", buf, err)
	}
	if _, err := dev.Write([]byte("reply")); err != nil {
		t.Fatalf("Write: %v", err)
	}
	if err := dev.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if got, _ := os.ReadFile(path); string(got) != "reply" {
		t.Fatalf("device holds %q, want reply", got)
	}

	if _, err := env.Open(filepath.Join(path, "missing")); err == nil {
		t.Fatal("Open succeeded on a missing path")
	}
}
