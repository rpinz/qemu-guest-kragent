package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"testing/iotest"
	"time"

	"golang.org/x/sys/unix"
)

func TestRunAgentSessionQGAWireProtocol(t *testing.T) {
	prevReader := guestReadAgentReader
	t.Cleanup(func() { guestReadAgentReader = prevReader })

	const input = `{"execute":"guest-sync","arguments":{"id":98,"ignored":"stale`
	const requests = "\xff" + `{
		"execute":"guest-sync-delimited",
		"arguments":{"id":9223372036854775807},"id":{"client":123}
	}` + `{"execute":"guest-sync","arguments":{"id":0},"id":null}` +
		`{"execute":"guest-get-devices","id":9}` +
		`{"execute":"guest-sync","arguments":{},"id":"missing"}` +
		`{"execute":"guest-sync","arguments":{"id":null},"id":"null"}` +
		`{"execute":"guest-sync","arguments":{"ID":1},"id":"case"}` +
		`{"execute":"guest-ping","arguments":{"unexpected":true},"id":"extra"}` +
		`{"execute":"guest-ping","arguments":null,"id":"not-object"}` +
		`{"execute":"guest-ping","id":9007199254740993}`

	for _, bytewise := range []bool{false, true} {
		name := "coalesced"
		if bytewise {
			name = "bytewise"
		}
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "device")
			if err := os.WriteFile(path, nil, 0o600); err != nil {
				t.Fatal(err)
			}
			guestReadAgentReader = func(int) io.Reader {
				r := strings.NewReader(input + requests)
				if bytewise {
					return iotest.OneByteReader(r)
				}
				return r
			}
			if err := runAgentSession(path, &agentState{}); !errors.Is(err, io.EOF) {
				t.Fatalf("session ended with %v, want EOF", err)
			}
			out, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			lines := strings.Split(string(out), "\r\n")
			if len(lines) != 10 || lines[9] != "" {
				t.Fatalf("wrong number of framed replies: %q", out)
			}
			for i, want := range map[int]string{
				0: "\xff" + `{"return":9223372036854775807,"id":{"client":123}}`,
				1: `{"return":0,"id":null}`,
				8: `{"return":{},"id":9007199254740993}`,
			} {
				if lines[i] != want {
					t.Errorf("reply %d = %q, want %q", i, lines[i], want)
				}
			}
			for i, id := range []string{`9`, `"missing"`, `"null"`, `"case"`, `"extra"`, `"not-object"`} {
				var reply errorEnvelope
				class := "GenericError"
				if i == 0 {
					class = "CommandNotFound"
				}
				if err := json.Unmarshal([]byte(lines[i+2]), &reply); err != nil ||
					string(reply.ID) != id || reply.Err.Class != class {
					t.Errorf("error reply %d = %q, want %s and id %s (decode: %v)", i, lines[i+2], class, id, err)
				}
			}
		})
	}
}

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
		return strings.NewReader("{\n\"execute\" bad\n{\"execute\":\"guest-ping\"}\n")
	}
	guestRetrySessionErrors = false

	if err := runAgent(); !errors.Is(err, io.EOF) {
		t.Fatalf("runAgent error = %v, want EOF", err)
	}
	reply, err := os.ReadFile(tmp)
	if err != nil {
		t.Fatalf("ReadFile(temp dev): %v", err)
	}
	if !strings.Contains(string(reply), `"return"`) || strings.Count(string(reply), "\r\n") != 2 {
		t.Fatalf("reply = %q, want one parse error followed by a guest-ping response", reply)
	}
}

func TestRunAgentRecoversFromTypeMismatchWithoutSkippingNextMessage(t *testing.T) {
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
		return strings.NewReader(`{"execute":{}}{"execute":"guest-ping"}`)
	}
	guestRetrySessionErrors = false

	if err := runAgent(); !errors.Is(err, io.EOF) {
		t.Fatalf("runAgent error = %v, want EOF", err)
	}
	reply, err := os.ReadFile(tmp)
	if err != nil {
		t.Fatalf("ReadFile(temp dev): %v", err)
	}
	if !strings.Contains(string(reply), `"return"`) {
		t.Fatalf("reply = %q, want response to guest-ping after type mismatch", reply)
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

func runSessionWithInput(t *testing.T, state *agentState, input string) []string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "device")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	prevReader := guestReadAgentReader
	t.Cleanup(func() { guestReadAgentReader = prevReader })
	guestReadAgentReader = func(int) io.Reader { return strings.NewReader(input) }
	if err := runAgentSession(path, state); !errors.Is(err, io.EOF) {
		t.Fatalf("session ended with %v, want EOF", err)
	}
	out, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(string(out), "\r\n")
	return lines[:len(lines)-1]
}

func TestGuestFileHandlesSurviveReconnectAndReset(t *testing.T) {
	state := &agentState{files: newFileRegistry()}
	t.Cleanup(func() { state.files.closeAll() })
	path := filepath.Join(t.TempDir(), "log")

	lines := runSessionWithInput(t, state, fmt.Sprintf(
		`{"execute":"guest-file-open","arguments":{"path":%q,"mode":"w+"},"id":"open"}`+"\n"+
			`{"execute":"guest-file-write","arguments":{"handle":1,"buf-b64":"aGVsbG8="},"id":2}`+"\n", path))
	want := []string{`{"return":1,"id":"open"}`, `{"return":{"count":5,"eof":false},"id":2}`}
	if strings.Join(lines, "|") != strings.Join(want, "|") {
		t.Fatalf("first session replies = %q, want %q", lines, want)
	}

	lines = runSessionWithInput(t, state, `{"execute":"guest-file-seek","arguments":{"handle":1,"offset":0,"whence":"set"`+
		"\xff"+`{"execute":"guest-file-seek","arguments":{"handle":1,"offset":0,"whence":"set"},"id":3}`+
		`{"execute":"guest-file-read","arguments":{"handle":1,"count":16},"id":4}`+
		`{"execute":"guest-file-close","arguments":{"handle":1},"id":5}`+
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

func TestRunAgentSessionRejectsOversizedRequests(t *testing.T) {
	prevMax := maxRequestBytes
	t.Cleanup(func() { maxRequestBytes = prevMax })
	maxRequestBytes = 128

	ping := `{"execute":"guest-ping","id":%d}`
	var small strings.Builder
	for i := 0; i < 8; i++ {
		fmt.Fprintf(&small, ping, i)
	}
	if small.Len() <= int(maxRequestBytes) {
		t.Fatal("adjacent requests must exceed the per-request limit for this test")
	}
	oversized := `{"execute":"guest-file-write","arguments":{"handle":1,"buf-b64":"` +
		strings.Repeat("QUFB", 100) + `"},"id":"big"}`
	input := small.String() + "\n" + oversized + "\n" + fmt.Sprintf(ping, 99) + "\n" +
		`{"execute":"guest-file-write","arguments":{"buf-b64":"` + strings.Repeat("QUFB", 100) +
		"\xff" + fmt.Sprintf(ping, 100)

	lines := runSessionWithInput(t, &agentState{}, input)
	if len(lines) != 12 {
		t.Fatalf("replies = %q, want 8 pings, an error, a ping, an error, a ping", lines)
	}
	for i := 0; i < 8; i++ {
		if want := fmt.Sprintf(`{"return":{},"id":%d}`, i); lines[i] != want {
			t.Fatalf("reply %d = %q, want %q", i, lines[i], want)
		}
	}
	if !strings.Contains(lines[8], "size limit") || lines[9] != `{"return":{},"id":99}` ||
		!strings.Contains(lines[10], "size limit") || lines[11] != `{"return":{},"id":100}` {
		t.Fatalf("oversized recovery replies = %q", lines[8:])
	}
}
