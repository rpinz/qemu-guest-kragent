package main

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

func callFile(t *testing.T, state *agentState, name, args string) (map[string]any, error) {
	t.Helper()
	result, err := dispatchMessage(message{Execute: name, Arguments: json.RawMessage(args)}, state)
	if err != nil {
		return nil, err
	}
	raw, err := json.Marshal(result.Response)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	if raw[0] == '{' {
		if err := json.Unmarshal(raw, &out); err != nil {
			t.Fatal(err)
		}
	} else {
		out = map[string]any{"value": json.RawMessage(raw)}
	}
	return out, nil
}

func mustCallFile(t *testing.T, state *agentState, name, args string) map[string]any {
	t.Helper()
	out, err := callFile(t, state, name, args)
	if err != nil {
		t.Fatalf("%s %s: %v", name, args, err)
	}
	return out
}

func openFile(t *testing.T, state *agentState, path, mode string) int64 {
	t.Helper()
	args := fmt.Sprintf(`{"path":%q}`, path)
	if mode != "" {
		args = fmt.Sprintf(`{"path":%q,"mode":%q}`, path, mode)
	}
	out := mustCallFile(t, state, "guest-file-open", args)
	var handle int64
	if err := json.Unmarshal(out["value"].(json.RawMessage), &handle); err != nil {
		t.Fatalf("open returned %s: %v", out["value"], err)
	}
	return handle
}

func TestGuestFileRoundTripEOFAndSeek(t *testing.T) {
	prevMask := unix.Umask(0o077)
	t.Cleanup(func() { unix.Umask(prevMask) })

	state := &agentState{}
	path := filepath.Join(t.TempDir(), "data.bin")
	h := openFile(t, state, path, "w+")

	st, err := os.Stat(path)
	if err != nil || st.Mode().Perm() != 0o666 {
		t.Fatalf("new file mode = %v, %v; want 0666 regardless of umask", st.Mode(), err)
	}

	payload := []byte{0, 1, 2, 0xff, 0xfe, '\n', 'x', 'y'}
	b64 := base64.StdEncoding.EncodeToString(payload)
	out := mustCallFile(t, state, "guest-file-write", fmt.Sprintf(`{"handle":%d,"buf-b64":%q,"count":6}`, h, b64))
	if out["count"] != 6.0 || out["eof"] != false {
		t.Fatalf("write = %v, want count 6", out)
	}
	out = mustCallFile(t, state, "guest-file-write", fmt.Sprintf(`{"handle":%d,"buf-b64":""}`, h))
	if out["count"] != 0.0 {
		t.Fatalf("empty write = %v", out)
	}
	if out := mustCallFile(t, state, "guest-file-flush", fmt.Sprintf(`{"handle":%d}`, h)); len(out) != 0 {
		t.Fatalf("flush = %v, want {}", out)
	}

	out = mustCallFile(t, state, "guest-file-seek", fmt.Sprintf(`{"handle":%d,"offset":0,"whence":0}`, h))
	if out["position"] != 0.0 || out["eof"] != false {
		t.Fatalf("seek = %v", out)
	}
	out = mustCallFile(t, state, "guest-file-read", fmt.Sprintf(`{"handle":%d,"count":6}`, h))
	if out["count"] != 6.0 || out["buf-b64"] != base64.StdEncoding.EncodeToString(payload[:6]) || out["eof"] != false {
		t.Fatalf("exact read = %v, want 6 bytes without eof", out)
	}
	out = mustCallFile(t, state, "guest-file-read", fmt.Sprintf(`{"handle":%d}`, h))
	if out["count"] != 0.0 || out["buf-b64"] != "" || out["eof"] != true {
		t.Fatalf("read at end = %v, want empty buffer with eof", out)
	}
	out = mustCallFile(t, state, "guest-file-write", fmt.Sprintf(`{"handle":%d,"buf-b64":"eA=="}`, h))
	if out["count"] != 1.0 || out["eof"] != false {
		t.Fatalf("write after eof = %v, want eof cleared as upstream does", out)
	}

	out = mustCallFile(t, state, "guest-file-seek", fmt.Sprintf(`{"handle":%d,"offset":-3,"whence":"end"}`, h))
	if out["position"] != 4.0 || out["eof"] != false {
		t.Fatalf("seek end = %v", out)
	}
	out = mustCallFile(t, state, "guest-file-read", fmt.Sprintf(`{"handle":%d,"count":100}`, h))
	if out["count"] != 3.0 || out["eof"] != true {
		t.Fatalf("short read = %v, want 3 bytes with eof", out)
	}
	out = mustCallFile(t, state, "guest-file-seek", fmt.Sprintf(`{"handle":%d,"offset":-2,"whence":"cur"}`, h))
	if out["position"] != 5.0 {
		t.Fatalf("seek cur = %v", out)
	}
	out = mustCallFile(t, state, "guest-file-read", fmt.Sprintf(`{"handle":%d,"count":0}`, h))
	if out["count"] != 0.0 || out["buf-b64"] != "" || out["eof"] != false {
		t.Fatalf("zero read = %v", out)
	}
	out = mustCallFile(t, state, "guest-file-seek", fmt.Sprintf(`{"handle":%d,"offset":1,"whence":"set"}`, h))
	if out["position"] != 1.0 {
		t.Fatalf("seek set = %v", out)
	}

	if out := mustCallFile(t, state, "guest-file-close", fmt.Sprintf(`{"handle":%d}`, h)); len(out) != 0 {
		t.Fatalf("close = %v, want {}", out)
	}
	for _, cmd := range []string{"guest-file-close", "guest-file-flush", "guest-file-read"} {
		if _, err := callFile(t, state, cmd, fmt.Sprintf(`{"handle":%d}`, h)); err == nil {
			t.Fatalf("%s accepted a closed handle", cmd)
		}
	}
	got, _ := os.ReadFile(path)
	if want := append(append([]byte{}, payload[:6]...), 'x'); string(got) != string(want) {
		t.Fatalf("file contents = %q, want %q", got, want)
	}
	if h2 := openFile(t, state, path, ""); h2 == h {
		t.Fatalf("handle %d was reused", h)
	}
}

func TestGuestFileOpenModes(t *testing.T) {
	state := &agentState{}
	dir := t.TempDir()
	path := filepath.Join(dir, "existing")
	if err := os.WriteFile(path, []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}

	h := openFile(t, state, path, "a")
	mustCallFile(t, state, "guest-file-write", fmt.Sprintf(`{"handle":%d,"buf-b64":"IQ=="}`, h))
	if got, _ := os.ReadFile(path); string(got) != "hello!" {
		t.Fatalf("append = %q", got)
	}

	h = openFile(t, state, path, "")
	if _, err := callFile(t, state, "guest-file-write", fmt.Sprintf(`{"handle":%d,"buf-b64":"IQ=="}`, h)); err == nil {
		t.Fatal("default read-only handle accepted a write")
	}
	if out := mustCallFile(t, state, "guest-file-read", fmt.Sprintf(`{"handle":%d}`, h)); out["count"] != 6.0 {
		t.Fatalf("read = %v", out)
	}

	h = openFile(t, state, path, "r+b")
	mustCallFile(t, state, "guest-file-write", fmt.Sprintf(`{"handle":%d,"buf-b64":"Sg=="}`, h))
	if got, _ := os.ReadFile(path); string(got) != "Jello!" {
		t.Fatalf("r+b write = %q", got)
	}

	openFile(t, state, path, "wb")
	st, _ := os.Stat(path)
	if st.Size() != 0 || st.Mode().Perm() != 0o600 {
		t.Fatalf("truncated file = size %d mode %v; want empty and unchanged 0600", st.Size(), st.Mode())
	}

	for _, args := range []string{
		fmt.Sprintf(`{"path":%q,"mode":"rw"}`, path),
		fmt.Sprintf(`{"path":%q,"mode":""}`, path),
		`{"path":"relative/file"}`,
		fmt.Sprintf(`{"path":%q}`, filepath.Join(dir, "missing")),
		`{"mode":"r"}`,
		fmt.Sprintf(`{"path":%q,"mode":null}`, path),
	} {
		if _, err := callFile(t, state, "guest-file-open", args); err == nil {
			t.Fatalf("guest-file-open accepted %s", args)
		}
	}
	state.files.closeAll()
}

func TestGuestFileArgumentValidation(t *testing.T) {
	state := &agentState{}
	path := filepath.Join(t.TempDir(), "f")
	h := openFile(t, state, path, "w+")
	for cmd, args := range map[string][]string{
		"guest-file-read": {
			`{"handle":%d,"count":-1}`,
			`{"handle":%d,"count":50331649}`,
			`{"handle":%d,"count":"1"}`,
			`{"count":1}`,
		},
		"guest-file-write": {
			`{"handle":%d,"buf-b64":"%%%%"}`,
			`{"handle":%d,"buf-b64":"YWJj","count":4}`,
			`{"handle":%d,"buf-b64":"YWJj","count":-1}`,
			`{"handle":%d}`,
		},
		"guest-file-seek": {
			`{"handle":%d,"offset":0,"whence":3}`,
			`{"handle":%d,"offset":0,"whence":"begin"}`,
			`{"handle":%d,"offset":0,"whence":1.5}`,
			`{"handle":%d,"offset":0}`,
			`{"handle":%d,"offset":-1,"whence":"set"}`,
		},
		"guest-file-flush": {`{"handle":%d,"extra":1}`},
	} {
		for _, format := range args {
			raw := format
			if strings.Contains(format, "%d") {
				raw = fmt.Sprintf(format, h)
			}
			if _, err := callFile(t, state, cmd, raw); err == nil {
				t.Errorf("%s accepted %s", cmd, raw)
			}
		}
	}
	if st, _ := os.Stat(path); st.Size() != 0 {
		t.Fatalf("invalid writes changed the file: size %d", st.Size())
	}
	for _, cmd := range []string{"guest-file-read", "guest-file-flush", "guest-file-close"} {
		if _, err := callFile(t, state, cmd, `{"handle":999}`); err == nil {
			t.Errorf("%s accepted an unknown handle", cmd)
		}
	}
	if _, err := callFile(t, state, "guest-file-write", `{"handle":999,"buf-b64":""}`); err == nil {
		t.Error("write accepted an unknown handle")
	}
	if _, err := callFile(t, state, "guest-file-seek", `{"handle":999,"offset":0,"whence":0}`); err == nil {
		t.Error("seek accepted an unknown handle")
	}
	if _, err := handleGuestFileOpen(json.RawMessage(fmt.Sprintf(`{"path":%q}`, path)), nil); err == nil {
		t.Error("open without agent state succeeded")
	}
	state.files.closeAll()
}

func TestGuestFileHandleLimitPreventsSideEffects(t *testing.T) {
	state := &agentState{}
	dir := t.TempDir()
	src := filepath.Join(dir, "src")
	if err := os.WriteFile(src, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { state.files.closeAll() })
	for i := 0; i < fileHandleMax; i++ {
		openFile(t, state, src, "r")
	}
	if _, err := callFile(t, state, "guest-file-open", fmt.Sprintf(`{"path":%q,"mode":"w"}`, src)); err == nil {
		t.Fatal("open beyond the handle limit succeeded")
	}
	created := filepath.Join(dir, "new")
	if _, err := callFile(t, state, "guest-file-open", fmt.Sprintf(`{"path":%q,"mode":"w"}`, created)); err == nil {
		t.Fatal("open beyond the handle limit succeeded")
	}
	if got, _ := os.ReadFile(src); string(got) != "keep" {
		t.Fatalf("rejected open truncated the file: %q", got)
	}
	if _, err := os.Stat(created); !os.IsNotExist(err) {
		t.Fatalf("rejected open created a file: %v", err)
	}
	mustCallFile(t, state, "guest-file-close", `{"handle":1}`)
	openFile(t, state, src, "r")
}

func TestGuestFileFIFODoesNotBlock(t *testing.T) {
	state := &agentState{}
	t.Cleanup(func() { state.files.closeAll() })
	dir := t.TempDir()
	fifo := filepath.Join(dir, "fifo")
	if err := unix.Mkfifo(fifo, 0o600); err != nil {
		t.Skipf("mkfifo: %v", err)
	}
	if _, err := callFile(t, state, "guest-file-open", fmt.Sprintf(`{"path":%q,"mode":"w"}`, fifo)); err == nil {
		t.Fatal("opening a FIFO for writing without a reader should fail instead of blocking")
	}

	h := openFile(t, state, fifo, "r")
	writer, err := unix.Open(fifo, unix.O_WRONLY|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = unix.Close(writer) }()

	if _, err := callFile(t, state, "guest-file-read", fmt.Sprintf(`{"handle":%d}`, h)); err == nil {
		t.Fatal("read from an empty FIFO should report EAGAIN instead of blocking")
	}
	if _, err := unix.Write(writer, []byte("ping")); err != nil {
		t.Fatal(err)
	}
	out := mustCallFile(t, state, "guest-file-read", fmt.Sprintf(`{"handle":%d,"count":64}`, h))
	if out["count"] != 4.0 || out["buf-b64"] != base64.StdEncoding.EncodeToString([]byte("ping")) || out["eof"] != false {
		t.Fatalf("FIFO read = %v", out)
	}
	if _, err := callFile(t, state, "guest-file-seek", fmt.Sprintf(`{"handle":%d,"offset":0,"whence":"cur"}`, h)); err == nil {
		t.Fatal("seek on a FIFO succeeded")
	}
}

func TestGuestFileCommandsDisabledWhileFrozen(t *testing.T) {
	state := &agentState{freezeStatus: guestFsfreezeStatusFrozen}
	result, err := dispatchMessage(message{Execute: "guest-info"}, state)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, cmd := range result.Response.(guestInfo).SupportedCommands {
		if strings.HasPrefix(cmd.Name, "guest-file-") {
			seen[cmd.Name] = true
			if cmd.Enabled || !cmd.SuccessResponse {
				t.Errorf("%s metadata while frozen = %+v", cmd.Name, cmd)
			}
		}
	}
	if len(seen) != 6 || seen["guest-file-remove"] {
		t.Fatalf("advertised file commands = %v, want the six standard commands", seen)
	}
	path := filepath.Join(t.TempDir(), "frozen")
	if _, err := callFile(t, state, "guest-file-open", fmt.Sprintf(`{"path":%q,"mode":"w"}`, path)); err == nil {
		t.Fatal("guest-file-open ran while frozen")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("frozen open created a file: %v", err)
	}
}
