package qga

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
	"testing/iotest"
)

func TestServeWireProtocol(t *testing.T) {
	t.Parallel()

	// A stale partial request, then a 0xFF reset and requests run together.
	const input = `{"execute":"sync","arguments":{"id":98,"ignored":"stale` +
		"\xff" + `{
		"execute":"sync-delimited",
		"arguments":{"id":9223372036854775807},"id":{"client":123}
	}` + `{"execute":"sync","arguments":{"id":0},"id":null}` +
		`{"execute":"guest-get-devices","id":9}` +
		`{"execute":"sync","arguments":{},"id":"missing"}` +
		`{"execute":"sync","arguments":{"id":null},"id":"null"}` +
		`{"execute":"sync","arguments":{"ID":1},"id":"case"}` +
		`{"execute":"ping","arguments":{"unexpected":true},"id":"extra"}` +
		`{"execute":"ping","arguments":null,"id":"not-object"}` +
		`{"execute":"ping","id":9007199254740993}`

	for name, wrap := range map[string]func(io.Reader) io.Reader{
		"coalesced": func(r io.Reader) io.Reader { return r },
		"bytewise":  iotest.OneByteReader,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			var out strings.Builder
			srv := &Server{Dispatcher: toyDispatcher(nil), Logf: t.Logf}
			if err := srv.Serve(wrap(strings.NewReader(input)), &out); !errors.Is(err, io.EOF) {
				t.Fatalf("Serve = %v, want EOF", err)
			}
			lines := strings.Split(out.String(), "\r\n")
			if len(lines) != 10 || lines[9] != "" {
				t.Fatalf("wrong number of framed replies: %q", out.String())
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
				class := ClassGenericError
				if i == 0 {
					class = ClassCommandNotFound
				}
				if err := json.Unmarshal([]byte(lines[i+2]), &reply); err != nil ||
					string(reply.ID) != id || reply.Err.Class != class {
					t.Errorf("error reply %d = %q, want %s and id %s (decode: %v)", i, lines[i+2], class, id, err)
				}
			}
		})
	}
}

func TestServeRejectsDuplicateKeysBeforeDispatch(t *testing.T) {
	t.Parallel()

	input := `{"execute":"ping","execute":"ping"}` +
		`{"execute":"sync","arguments":{"id":1,"i\u0064":2}}` +
		`{"execute":"ping","id":[{"x":1,"x":2}]}` +
		`{"execute":"ping","id":"after"}`
	lines, err := serve(t, &Server{}, input)
	if !errors.Is(err, io.EOF) || len(lines) != 4 {
		t.Fatalf("Serve = %q, %v; want three errors and a reply", lines, err)
	}
	for _, line := range lines[:3] {
		if !strings.Contains(line, `"class":"GenericError"`) || !strings.Contains(line, "duplicate") {
			t.Errorf("duplicate key reply = %s", line)
		}
	}
	if lines[3] != `{"return":{},"id":"after"}` {
		t.Fatalf("next reply = %s", lines[3])
	}
}

func TestServeRecoversFromMalformedJSON(t *testing.T) {
	t.Parallel()

	for name, input := range map[string]string{
		"syntax":        "{\n\"execute\" bad\n{\"execute\":\"ping\"}\n",
		"type-mismatch": `{"execute":{}}{"execute":"ping"}`,
		"not-object":    `[1]{"execute":"ping"}`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			lines, err := serve(t, &Server{}, input)
			if !errors.Is(err, io.EOF) {
				t.Fatalf("Serve = %v, want EOF", err)
			}
			if len(lines) != 2 || !strings.Contains(lines[0], ClassGenericError) || lines[1] != `{"return":{}}` {
				t.Fatalf("replies = %q, want one error, then the ping reply", lines)
			}
		})
	}
}

func TestServeSyntaxErrorWithoutNewlineWaitsForReset(t *testing.T) {
	t.Parallel()

	// A nested object inside a malformed request is not dispatched.
	lines, err := serve(t, &Server{}, `{"execute" {"execute":"halt"} bad`+"\xff"+`{"execute":"ping"}`)
	if !errors.Is(err, io.EOF) || len(lines) != 2 || lines[1] != `{"return":{}}` {
		t.Fatalf("replies = %q, %v; want an error, then the ping reply", lines, err)
	}
	if _, err := serve(t, &Server{}, `{"execute" bad`); !errors.Is(err, io.EOF) {
		t.Fatalf("Serve = %v, want EOF while skipping to the next line", err)
	}
}

func TestServeStopsAfterTooManyMalformedPayloads(t *testing.T) {
	t.Parallel()

	srv := &Server{MaxInvalidRequests: 3}
	lines, err := serve(t, srv, strings.Repeat("{bad\n", 4)+`{"execute":"ping"}`)
	if err == nil || !strings.Contains(err.Error(), "too many invalid guest command payloads") {
		t.Fatalf("Serve = %v, want the malformed-payload limit", err)
	}
	if len(lines) != 3 {
		t.Fatalf("replies = %q, want three errors before giving up", lines)
	}

	// A valid request resets the count.
	_, err = serve(t, srv, strings.Repeat("{bad\n", 3)+`{"execute":"ping"}`+"\n"+strings.Repeat("{bad\n", 3))
	if !errors.Is(err, io.EOF) {
		t.Fatalf("Serve = %v, want EOF", err)
	}
}

func TestServeRejectsOversizedRequests(t *testing.T) {
	t.Parallel()

	const limit = 128
	ping := `{"execute":"ping","id":%d}`
	var small strings.Builder
	for i := range 8 {
		fmt.Fprintf(&small, ping, i)
	}
	if small.Len() <= limit {
		t.Fatal("adjacent requests must exceed the per-request limit for this test")
	}
	oversized := `{"execute":"sync","arguments":{"pad":"` + strings.Repeat("QUFB", 100) + `"},"id":"big"}`
	input := small.String() + "\n" + oversized + "\n" + fmt.Sprintf(ping, 99) + "\n" +
		`{"execute":"sync","arguments":{"pad":"` + strings.Repeat("QUFB", 100) +
		"\xff" + fmt.Sprintf(ping, 100)

	lines, err := serve(t, &Server{MaxRequestBytes: limit}, input)
	if !errors.Is(err, io.EOF) {
		t.Fatalf("Serve = %v, want EOF", err)
	}
	if len(lines) != 12 {
		t.Fatalf("replies = %q, want 8 pings, an error, a ping, an error, a ping", lines)
	}
	for i := range 8 {
		if want := fmt.Sprintf(`{"return":{},"id":%d}`, i); lines[i] != want {
			t.Fatalf("reply %d = %q, want %q", i, lines[i], want)
		}
	}
	if !strings.Contains(lines[8], "size limit") || lines[9] != `{"return":{},"id":99}` ||
		!strings.Contains(lines[10], "size limit") || lines[11] != `{"return":{},"id":100}` {
		t.Fatalf("oversized recovery replies = %q", lines[8:])
	}
}

func TestServeResyncsAfterReplyWriteFailure(t *testing.T) {
	t.Parallel()

	out := &failFirstReply{}
	srv := &Server{Dispatcher: toyDispatcher(nil), Logf: t.Logf}
	err := srv.Serve(strings.NewReader(`{"execute":"ping"}`+"\xff"+
		`{"execute":"sync-delimited","arguments":{"id":17}}{"execute":"ping"}`), out)
	if !errors.Is(err, io.EOF) {
		t.Fatalf("Serve = %v, want EOF", err)
	}
	if got, want := out.String(), "{\xff{\"return\":17}\r\n{\"return\":{}}\r\n"; got != want {
		t.Fatalf("replies = %q, want %q", got, want)
	}
}

type failFirstReply struct{ strings.Builder }

func (w *failFirstReply) Write(p []byte) (int, error) {
	if w.Len() == 0 {
		n, _ := w.Builder.Write(p[:1])
		return n, io.ErrClosedPipe
	}
	return w.Builder.Write(p)
}

func TestServeErrorReplyWriteFailures(t *testing.T) {
	t.Parallel()

	srv := &Server{Dispatcher: toyDispatcher(nil), Logf: t.Logf}
	for _, input := range []string{"{bad\n", `{"execute":1}`} {
		if err := srv.Serve(strings.NewReader(input), failingWriter{errors.New("gone")}); err == nil || err.Error() != "gone" {
			t.Errorf("Serve(%q) = %v, want the write error", input, err)
		}
	}
}

func TestServeReturnsReadErrors(t *testing.T) {
	t.Parallel()

	srv := &Server{Dispatcher: toyDispatcher(nil), Logf: t.Logf}
	boom := errors.New("boom")
	if err := srv.Serve(iotest.ErrReader(boom), io.Discard); !errors.Is(err, boom) {
		t.Fatalf("Serve = %v, want the read error", err)
	}
	// A read error while skipping a malformed request also ends the session.
	r := io.MultiReader(strings.NewReader(`{"execute" bad`), iotest.ErrReader(boom))
	if err := srv.Serve(r, io.Discard); !errors.Is(err, boom) {
		t.Fatalf("Serve = %v, want the read error during recovery", err)
	}
}

func TestServeUsesDefaultLogger(t *testing.T) {
	srv := &Server{Dispatcher: toyDispatcher(nil)}
	if err := srv.Serve(strings.NewReader("{bad\n"), io.Discard); !errors.Is(err, io.EOF) {
		t.Fatalf("Serve = %v, want EOF", err)
	}
}
