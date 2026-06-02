package main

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

func TestMainUsesInjectedRunnerAndFatal(t *testing.T) {
	prevRun := guestRunAgent
	prevFatal := guestFatal
	t.Cleanup(func() {
		guestRunAgent = prevRun
		guestFatal = prevFatal
	})

	called := 0
	guestRunAgent = func() error {
		called++
		return nil
	}
	guestFatal = func(...any) {
		t.Fatal("guestFatal should not be called on nil error")
	}
	main()
	if called != 1 {
		t.Fatalf("guestRunAgent calls = %d, want 1", called)
	}

	guestRunAgent = func() error { return errors.New("boom") }
	fatalCalled := false
	guestFatal = func(...any) { fatalCalled = true }
	main()
	if !fatalCalled {
		t.Fatal("guestFatal should be called on runner error")
	}
}

func TestRunAgentProcessesOneMessageThenReturnsDecodeError(t *testing.T) {
	prevFind := guestFindAgentDevice
	prevOpen := guestOpenFile
	prevReader := guestReadAgentReader
	prevRetrySessionErrors := guestRetrySessionErrors
	t.Cleanup(func() {
		guestFindAgentDevice = prevFind
		guestOpenFile = prevOpen
		guestReadAgentReader = prevReader
		guestRetrySessionErrors = prevRetrySessionErrors
	})

	tmp := filepath.Join(t.TempDir(), "dev")
	f, err := os.Create(tmp)
	if err != nil {
		t.Fatalf("Create temp dev: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("Close temp dev: %v", err)
	}

	guestFindAgentDevice = func() (string, error) { return tmp, nil }
	guestOpenFile = os.OpenFile
	guestReadAgentReader = func(int) io.Reader {
		return strings.NewReader("{\"execute\":\"guest-ping\"}\n")
	}
	guestRetrySessionErrors = false

	err = runAgent()
	if !errors.Is(err, io.EOF) {
		t.Fatalf("runAgent error = %v, want EOF", err)
	}
}

func TestRunAgentRecoversFromMalformedJSON(t *testing.T) {
	prevFind := guestFindAgentDevice
	prevOpen := guestOpenFile
	prevReader := guestReadAgentReader
	prevRetrySessionErrors := guestRetrySessionErrors
	t.Cleanup(func() {
		guestFindAgentDevice = prevFind
		guestOpenFile = prevOpen
		guestReadAgentReader = prevReader
		guestRetrySessionErrors = prevRetrySessionErrors
	})

	tmp := filepath.Join(t.TempDir(), "dev")
	f, err := os.Create(tmp)
	if err != nil {
		t.Fatalf("Create temp dev: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("Close temp dev: %v", err)
	}

	guestFindAgentDevice = func() (string, error) { return tmp, nil }
	guestOpenFile = os.OpenFile
	guestReadAgentReader = func(int) io.Reader {
		return strings.NewReader("{bad\n{\"execute\":\"guest-ping\"}\n")
	}
	guestRetrySessionErrors = false

	if err := runAgent(); !errors.Is(err, io.EOF) {
		t.Fatalf("runAgent error = %v, want EOF", err)
	}
	reply, err := os.ReadFile(tmp)
	if err != nil {
		t.Fatalf("ReadFile(temp dev): %v", err)
	}
	if !strings.Contains(string(reply), "\"return\"") {
		t.Fatalf("reply = %q, want guest-ping response", reply)
	}
}

func TestRunAgentStopsAfterTooManyMalformedPayloads(t *testing.T) {
	prevFind := guestFindAgentDevice
	prevOpen := guestOpenFile
	prevReader := guestReadAgentReader
	prevRetrySessionErrors := guestRetrySessionErrors
	t.Cleanup(func() {
		guestFindAgentDevice = prevFind
		guestOpenFile = prevOpen
		guestReadAgentReader = prevReader
		guestRetrySessionErrors = prevRetrySessionErrors
	})

	tmp := filepath.Join(t.TempDir(), "dev")
	f, err := os.Create(tmp)
	if err != nil {
		t.Fatalf("Create temp dev: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("Close temp dev: %v", err)
	}

	guestFindAgentDevice = func() (string, error) { return tmp, nil }
	guestOpenFile = os.OpenFile
	guestReadAgentReader = func(int) io.Reader {
		return strings.NewReader(strings.Repeat("{bad\n", maxRecoverableDecodeErrorsPerSession+1))
	}
	guestRetrySessionErrors = false

	err = runAgent()
	if err == nil || !strings.Contains(err.Error(), "too many invalid guest command payloads") {
		t.Fatalf("runAgent error = %v, want malformed-payload limit error", err)
	}
}

func TestRunAgentContinuesOnHandleMessageError(t *testing.T) {
	prevFind := guestFindAgentDevice
	prevOpen := guestOpenFile
	prevReader := guestReadAgentReader
	prevDebug := *debug
	prevRetrySessionErrors := guestRetrySessionErrors
	t.Cleanup(func() {
		guestFindAgentDevice = prevFind
		guestOpenFile = prevOpen
		guestReadAgentReader = prevReader
		*debug = prevDebug
		guestRetrySessionErrors = prevRetrySessionErrors
	})

	tmp := filepath.Join(t.TempDir(), "dev")
	if err := os.WriteFile(tmp, []byte("x"), 0o644); err != nil {
		t.Fatalf("WriteFile temp dev: %v", err)
	}
	guestFindAgentDevice = func() (string, error) { return tmp, nil }
	guestOpenFile = func(path string, _ int, _ os.FileMode) (*os.File, error) {
		// force write failures to exercise the command-failed log branch
		return os.Open(path)
	}
	*debug = true
	guestReadAgentReader = func(int) io.Reader {
		return strings.NewReader("{\"execute\":\"guest-ping\"}\n")
	}
	guestRetrySessionErrors = false
	if err := runAgent(); !errors.Is(err, io.EOF) {
		t.Fatalf("runAgent error = %v, want EOF", err)
	}
}

func TestRunAgentFindDeviceErrorPath(t *testing.T) {
	prevFind := guestFindAgentDevice
	prevOpen := guestOpenFile
	prevSleep := guestSleep
	prevReader := guestReadAgentReader
	prevRetryDelay := guestFindDeviceRetryDelay
	prevRetrySessionErrors := guestRetrySessionErrors
	t.Cleanup(func() {
		guestFindAgentDevice = prevFind
		guestOpenFile = prevOpen
		guestSleep = prevSleep
		guestReadAgentReader = prevReader
		guestFindDeviceRetryDelay = prevRetryDelay
		guestRetrySessionErrors = prevRetrySessionErrors
	})

	tmp := filepath.Join(t.TempDir(), "dev")
	f, err := os.Create(tmp)
	if err != nil {
		t.Fatalf("Create temp dev: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("Close temp dev: %v", err)
	}

	attempts := 0
	guestFindAgentDevice = func() (string, error) {
		attempts++
		if attempts == 1 {
			return "", errors.New("not found")
		}
		return tmp, nil
	}
	sleepCalls := 0
	guestSleep = func(time.Duration) { sleepCalls++ }
	guestFindDeviceRetryDelay = 0
	guestOpenFile = os.OpenFile
	guestReadAgentReader = func(int) io.Reader {
		return strings.NewReader("{\"execute\":\"guest-ping\"}\n")
	}
	guestRetrySessionErrors = false
	if err := runAgent(); !errors.Is(err, io.EOF) {
		t.Fatalf("runAgent error = %v, want EOF", err)
	}
	if sleepCalls != 1 {
		t.Fatalf("sleep calls = %d, want 1 retry sleep", sleepCalls)
	}
}

func TestFindGuestAgentDeviceWithCustomSysRoot(t *testing.T) {
	prevRoot := guestDeviceSysRoot
	prevWalk := guestDeviceWalk
	prevRead := guestDeviceReadFile
	t.Cleanup(func() {
		guestDeviceSysRoot = prevRoot
		guestDeviceWalk = prevWalk
		guestDeviceReadFile = prevRead
	})

	root := t.TempDir()
	nameFile := filepath.Join(root, "a", "virtio-ports", "vport0p1", "name")
	if err := os.MkdirAll(filepath.Dir(nameFile), 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.WriteFile(nameFile, []byte("org.qemu.guest_agent.0\n"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	guestDeviceSysRoot = root
	guestDeviceWalk = filepath.Walk
	guestDeviceReadFile = os.ReadFile

	dev, err := findGuestAgentDevice()
	if err != nil {
		t.Fatalf("findGuestAgentDevice: %v", err)
	}
	if got, want := dev, "/dev/vport0p1"; got != want {
		t.Fatalf("device = %q, want %q", got, want)
	}

	if err := os.Remove(nameFile); err != nil {
		t.Fatalf("Remove(nameFile): %v", err)
	}
	if _, err := findGuestAgentDevice(); err == nil {
		t.Fatal("expected not-found error")
	}

	guestDeviceWalk = func(string, filepath.WalkFunc) error { return errors.New("walk failed") }
	if _, err := findGuestAgentDevice(); err == nil {
		t.Fatal("expected walk failure")
	}

	guestDeviceWalk = func(_ string, fn filepath.WalkFunc) error {
		return fn("/x/virtio-ports/vport0/name", fakeFileInfo{mode: 0}, nil)
	}
	if _, err := findGuestAgentDevice(); err == nil {
		t.Fatal("expected read-file failure")
	}
}

func TestReadAgentCharDeviceWithInjectedSyscalls(t *testing.T) {
	prevSetNonblock := guestSetNonblock
	prevCreate := guestEpollCreate1
	prevCtl := guestEpollCtl
	prevWait := guestEpollWait
	prevRead := guestUnixRead
	prevClose := guestUnixClose
	t.Cleanup(func() {
		guestSetNonblock = prevSetNonblock
		guestEpollCreate1 = prevCreate
		guestEpollCtl = prevCtl
		guestEpollWait = prevWait
		guestUnixRead = prevRead
		guestUnixClose = prevClose
	})

	guestSetNonblock = func(int, bool) error { return nil }
	guestEpollCreate1 = func(int) (int, error) { return 42, nil }
	guestEpollCtl = func(int, int, int, *unix.EpollEvent) error { return nil }
	waitCalls := 0
	guestEpollWait = func(int, []unix.EpollEvent, int) (int, error) {
		waitCalls++
		if waitCalls == 1 {
			return 1, nil
		}
		return 0, errors.New("stop")
	}
	readCalls := 0
	guestUnixRead = func(_ int, p []byte) (int, error) {
		readCalls++
		if readCalls == 1 {
			copy(p, []byte("ok"))
			return 2, nil
		}
		return 0, nil
	}
	guestUnixClose = func(int) error { return nil }

	reader := readAgentCharDevice(7)
	data := make([]byte, 2)
	_, err := io.ReadFull(reader, data)
	if err != nil {
		t.Fatalf("ReadFull: %v", err)
	}
	if got, want := string(data), "ok"; got != want {
		t.Fatalf("data = %q, want %q", got, want)
	}
	if _, err := io.ReadAll(reader); err == nil || !strings.Contains(err.Error(), "EpollWait") {
		t.Fatalf("expected epoll wait stop error, got %v", err)
	}
}

func TestReadAgentCharDeviceSetNonblockError(t *testing.T) {
	prevSetNonblock := guestSetNonblock
	t.Cleanup(func() { guestSetNonblock = prevSetNonblock })

	guestSetNonblock = func(int, bool) error { return errors.New("setnonblock failed") }
	reader := readAgentCharDevice(1)
	_, err := io.ReadAll(reader)
	if err == nil || !strings.Contains(err.Error(), "setnonblock failed") {
		t.Fatalf("error = %v, want setnonblock failure", err)
	}
}

func TestReadAgentCharDeviceEpollAndReadErrors(t *testing.T) {
	prevSetNonblock := guestSetNonblock
	prevCreate := guestEpollCreate1
	prevCtl := guestEpollCtl
	prevWait := guestEpollWait
	prevRead := guestUnixRead
	prevClose := guestUnixClose
	t.Cleanup(func() {
		guestSetNonblock = prevSetNonblock
		guestEpollCreate1 = prevCreate
		guestEpollCtl = prevCtl
		guestEpollWait = prevWait
		guestUnixRead = prevRead
		guestUnixClose = prevClose
	})

	guestSetNonblock = func(int, bool) error { return nil }
	guestEpollCreate1 = func(int) (int, error) { return 12, nil }
	guestEpollCtl = func(int, int, int, *unix.EpollEvent) error { return nil }
	waitCalls := 0
	guestEpollWait = func(int, []unix.EpollEvent, int) (int, error) {
		waitCalls++
		if waitCalls == 1 {
			return 0, nil
		}
		return 1, nil
	}
	readCalls := 0
	guestUnixRead = func(_ int, _ []byte) (int, error) {
		readCalls++
		if readCalls == 1 {
			return 0, syscall.EINTR
		}
		if readCalls == 2 {
			return 0, syscall.EAGAIN
		}
		return 0, errors.New("read failed")
	}
	guestUnixClose = func(int) error { return nil }

	reader := readAgentCharDevice(7)
	_, err := io.ReadAll(reader)
	if err == nil || !strings.Contains(err.Error(), "Read:") {
		t.Fatalf("error = %v, want read failure", err)
	}
}

func TestReadAgentCharDeviceEpollCreateAndCtlAndWaitErrors(t *testing.T) {
	prevSetNonblock := guestSetNonblock
	prevCreate := guestEpollCreate1
	prevCtl := guestEpollCtl
	prevWait := guestEpollWait
	prevRead := guestUnixRead
	prevClose := guestUnixClose
	t.Cleanup(func() {
		guestSetNonblock = prevSetNonblock
		guestEpollCreate1 = prevCreate
		guestEpollCtl = prevCtl
		guestEpollWait = prevWait
		guestUnixRead = prevRead
		guestUnixClose = prevClose
	})

	guestSetNonblock = func(int, bool) error { return nil }
	guestEpollCreate1 = func(int) (int, error) { return 0, errors.New("create failed") }
	if _, err := io.ReadAll(readAgentCharDevice(1)); err == nil || !strings.Contains(err.Error(), "EpollCreate1") {
		t.Fatal("expected epoll create error")
	}

	guestEpollCreate1 = func(int) (int, error) { return 9, nil }
	guestUnixClose = func(int) error { return nil }
	guestEpollCtl = func(int, int, int, *unix.EpollEvent) error { return errors.New("ctl failed") }
	if _, err := io.ReadAll(readAgentCharDevice(1)); err == nil || !strings.Contains(err.Error(), "EpollCtl") {
		t.Fatal("expected epoll ctl error")
	}

	guestEpollCtl = func(int, int, int, *unix.EpollEvent) error { return nil }
	waitCalls := 0
	guestEpollWait = func(int, []unix.EpollEvent, int) (int, error) {
		waitCalls++
		if waitCalls == 1 {
			return 0, syscall.EINTR
		}
		return 0, errors.New("wait failed")
	}
	guestUnixRead = func(int, []byte) (int, error) { return 0, nil }
	if _, err := io.ReadAll(readAgentCharDevice(1)); err == nil || !strings.Contains(err.Error(), "EpollWait") {
		t.Fatal("expected epoll wait error")
	}
}

type fakeFileInfo struct {
	mode os.FileMode
}

func (f fakeFileInfo) Name() string       { return "name" }
func (f fakeFileInfo) Size() int64        { return 0 }
func (f fakeFileInfo) Mode() os.FileMode  { return f.mode }
func (f fakeFileInfo) ModTime() time.Time { return time.Time{} }
func (f fakeFileInfo) IsDir() bool        { return false }
func (f fakeFileInfo) Sys() any           { return nil }

var _ fs.FileInfo = fakeFileInfo{}
