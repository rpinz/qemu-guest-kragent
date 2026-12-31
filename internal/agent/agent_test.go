package agent

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"testing/synctest"
	"time"

	"golang.org/x/sys/unix"
)

// sessionDevice returns a device that serves input once and records replies.
func sessionDevice(input string) (*fakeDevice, *bytes.Buffer) {
	var out bytes.Buffer
	return &fakeDevice{r: strings.NewReader(input), w: &out}, &out
}

func TestServeRetriesDeviceDiscovery(t *testing.T) {
	t.Parallel()

	env := testEnv(t)
	env.RetryDelay = 7 * time.Second
	env.exitOnSessionError = true
	finds := 0
	env.FindDevice = func() (string, error) {
		finds++
		if finds == 1 {
			return "", errors.New("not found")
		}
		return "/dev/vport0p1", nil
	}
	var sleeps []time.Duration
	env.Sleep = func(d time.Duration) { sleeps = append(sleeps, d) }
	dev, out := sessionDevice(`{"execute":"guest-ping"}`)
	env.OpenDevice = func(path string) (io.ReadWriteCloser, error) {
		if path != "/dev/vport0p1" {
			t.Errorf("opened %q", path)
		}
		return dev, nil
	}

	if err := serve(env, Config{Version: firmwareVersion}); !errors.Is(err, io.EOF) {
		t.Fatalf("serve = %v, want EOF", err)
	}
	if finds != 2 || len(sleeps) != 1 || sleeps[0] != 7*time.Second {
		t.Fatalf("finds = %d, sleeps = %v; want one retry after RetryDelay", finds, sleeps)
	}
	if out.String() != "{\"return\":{}}\r\n" || !dev.closed {
		t.Fatalf("device got %q (closed %v), want a ping reply and a close", out.String(), dev.closed)
	}
}

func TestServeIgnoresTerminationUntilThawed(t *testing.T) {
	t.Parallel()

	synctest.Test(t, testServeIgnoresTerminationUntilThawed)
}

func testServeIgnoresTerminationUntilThawed(t *testing.T) {
	env := testEnv(t)
	env.exitOnSessionError = true
	env.FindDevice = func() (string, error) { return "dev", nil }
	dir := t.TempDir()
	mount := filepath.Join(dir, "mount")
	if err := os.WriteFile(mount, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	env.Commands.Paths.Mounts = filepath.Join(dir, "mountinfo")
	if err := os.WriteFile(env.Commands.Paths.Mounts, fmt.Appendf(nil,
		"10 1 8:1 / %s rw - ext4 /dev/missing-alias rw\n", mount), 0o600); err != nil {
		t.Fatal(err)
	}
	frozen := false
	env.Commands.FreezeIoctl = func(_ uintptr, req uintptr) error {
		if req == ioctlFITHAW && !frozen {
			return unix.EINVAL
		}
		frozen = req != ioctlFITHAW
		return nil
	}
	signals := make(chan os.Signal)
	env.stopSignals = signals
	host, guest := net.Pipe()
	t.Cleanup(func() { _ = host.Close() })
	env.OpenDevice = func(string) (io.ReadWriteCloser, error) { return guest, nil }
	done := make(chan error, 1)
	go func() { done <- serve(env, Config{}) }()

	if err := host.SetDeadline(time.Now().Add(3 * time.Second)); err != nil {
		t.Fatal(err)
	}
	call := func(cmd, want string) {
		t.Helper()
		if _, err := fmt.Fprintf(host, `{"execute":%q}`, cmd); err != nil {
			t.Fatalf("send %s: %v", cmd, err)
		}
		got := make([]byte, len(want))
		if _, err := io.ReadFull(host, got); err != nil || string(got) != want {
			t.Fatalf("%s = %q, %v; want %q", cmd, got, err, want)
		}
	}
	sendSignal := func(sig os.Signal) {
		t.Helper()
		select {
		case signals <- sig:
		case err := <-done:
			t.Fatalf("service exited early: %v", err)
		case <-time.After(3 * time.Second):
			t.Fatal("service did not receive signal")
		}
	}
	call("guest-fsfreeze-freeze", "{\"return\":1}\r\n")
	sendSignal(os.Interrupt)
	synctest.Wait()
	call("guest-fsfreeze-status", "{\"return\":\"frozen\"}\r\n")
	call("guest-fsfreeze-thaw", "{\"return\":1}\r\n")
	sendSignal(syscall.SIGTERM)
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("serve did not exit cleanly: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("serve did not stop after thaw")
	}
}

func TestServeStopsDuringDeviceDiscovery(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		env := testEnv(t)
		env.Sleep = nil
		env.RetryDelay = time.Hour
		signals := make(chan os.Signal)
		env.stopSignals = signals
		finds := 0
		env.FindDevice = func() (string, error) {
			finds++
			return "", errors.New("not found")
		}
		done := make(chan error, 1)
		go func() { done <- serve(env, Config{}) }()

		synctest.Wait()
		signals <- syscall.SIGTERM
		select {
		case err := <-done:
			if err != nil || finds != 1 {
				t.Fatalf("serve = %v after %d lookups, want clean stop without another lookup", err, finds)
			}
		case <-time.After(time.Second):
			t.Fatal("serve did not interrupt the device discovery retry")
		}
	})
}

type stopServe struct{}

func TestServeReconnectsAfterSessionError(t *testing.T) {
	t.Parallel()

	env := testEnv(t)
	env.RetryDelay = time.Second
	env.FindDevice = func() (string, error) { return "/dev/vport0p1", nil }
	opens := 0
	env.OpenDevice = func(string) (io.ReadWriteCloser, error) {
		opens++
		return nil, fmt.Errorf("open %d failed", opens)
	}
	sleeps := 0
	env.Sleep = func(time.Duration) {
		sleeps++
		if sleeps == 2 {
			panic(stopServe{})
		}
	}

	func() {
		defer func() {
			if r := recover(); r != (stopServe{}) {
				panic(r)
			}
		}()
		_ = serve(env, Config{})
	}()
	if opens != 2 {
		t.Fatalf("opens = %d, want a reconnect after the first session error", opens)
	}
}

// Not parallel: it redirects the standard logger.
func TestRunDebugFlagLogsRequests(t *testing.T) {
	var logs bytes.Buffer
	prev := log.Writer()
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(prev) })

	for _, debug := range []bool{false, true} {
		logs.Reset()
		env := testEnv(t)
		env.exitOnSessionError = true
		env.FindDevice = func() (string, error) { return "dev", nil }
		dev, _ := sessionDevice(`{"execute":"guest-ping"}`)
		env.OpenDevice = func(string) (io.ReadWriteCloser, error) { return dev, nil }
		var args []string
		if debug {
			args = []string{"-debug"}
		}
		if err := run("qemu-guest-kragent", args, env); !errors.Is(err, io.EOF) {
			t.Fatalf("run(%q) = %v, want EOF", args, err)
		}
		if got := strings.Contains(logs.String(), "request: guest-ping"); got != debug {
			t.Fatalf("run(%q) logged the request: %v, want %v\n%s", args, got, debug, logs.String())
		}
	}
}

func TestGuestFileHandlesSurviveReconnectAndReset(t *testing.T) {
	t.Parallel()

	env := testEnv(t)
	srv, svc := newServer(env, Config{Version: firmwareVersion})
	t.Cleanup(svc.Close)
	path := filepath.Join(t.TempDir(), "log")

	runSession := func(input string) []string {
		t.Helper()
		dev, out := sessionDevice(input)
		env.OpenDevice = func(string) (io.ReadWriteCloser, error) { return dev, nil }
		if err := session(context.Background(), env, srv, "dev"); !errors.Is(err, io.EOF) {
			t.Fatalf("session = %v, want EOF", err)
		}
		lines := strings.Split(out.String(), "\r\n")
		return lines[:len(lines)-1]
	}

	lines := runSession(fmt.Sprintf(
		`{"execute":"guest-file-open","arguments":{"path":%q,"mode":"w+"},"id":"open"}`+"\n"+
			`{"execute":"guest-file-write","arguments":{"handle":1,"buf-b64":"aGVsbG8="},"id":2}`+"\n", path))
	want := []string{`{"return":1,"id":"open"}`, `{"return":{"count":5,"eof":false},"id":2}`}
	if strings.Join(lines, "|") != strings.Join(want, "|") {
		t.Fatalf("first session replies = %q, want %q", lines, want)
	}

	lines = runSession(`{"execute":"guest-file-seek","arguments":{"handle":1,"offset":0,"whence":"set"` +
		"\xff" + `{"execute":"guest-file-seek","arguments":{"handle":1,"offset":0,"whence":"set"},"id":3}` +
		`{"execute":"guest-file-read","arguments":{"handle":1,"count":16},"id":4}` +
		`{"execute":"guest-file-close","arguments":{"handle":1},"id":5}` +
		`{"execute":"guest-file-flush","arguments":{"handle":1},"id":6}`)
	want = []string{
		`{"return":{"position":0,"eof":false},"id":3}`,
		`{"return":{"count":5,"buf-b64":"aGVsbG8=","eof":true},"id":4}`,
		`{"return":{},"id":5}`,
	}
	if len(lines) != 4 || strings.Join(lines[:3], "|") != strings.Join(want, "|") ||
		!strings.Contains(lines[3], `"GenericError"`) || !strings.HasSuffix(lines[3], `"id":6}`) {
		t.Fatalf("second session replies = %q, want %q followed by a stale-handle error", lines, want)
	}
}

func TestDefaultEnvOpensDevicesThroughTransport(t *testing.T) {
	t.Parallel()

	env := DefaultEnv()
	if _, err := env.OpenDevice(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Fatal("OpenDevice succeeded on a missing device")
	}
}
