package qga

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestDispatch(t *testing.T) {
	t.Parallel()

	frozen := false
	d := toyDispatcher(&frozen)

	if _, err := d.Dispatch(Message{Execute: "missing"}); !errors.As(err, new(CommandNotFoundError)) {
		t.Fatalf("unknown command error = %v, want CommandNotFoundError", err)
	}
	if _, err := d.Dispatch(Message{Execute: "ping", Arguments: json.RawMessage(`{"x":1}`)}); err == nil {
		t.Fatal("ping accepted arguments")
	}
	if _, err := d.Dispatch(Message{Execute: "ping", Arguments: json.RawMessage(`{}`)}); err != nil {
		t.Fatalf("ping with empty arguments: %v", err)
	}
	if r, err := d.Dispatch(Message{Execute: "sync", Arguments: json.RawMessage(`{"id":3}`)}); err != nil || r.Response != int64(3) {
		t.Fatalf("sync = (%#v, %v), want 3", r.Response, err)
	}

	frozen = true
	if _, err := d.Dispatch(Message{Execute: "fail"}); !errors.As(err, new(CommandNotFoundError)) || !strings.Contains(err.Error(), "frozen") {
		t.Fatalf("unsafe command while frozen = %v, want a frozen error", err)
	}
	if _, err := d.Dispatch(Message{Execute: "ping"}); err != nil {
		t.Fatalf("safe command while frozen: %v", err)
	}
}

func handle(t *testing.T, d *Dispatcher, msg Message) string {
	t.Helper()
	var out bytes.Buffer
	if err := d.Handle(msg, bufio.NewWriter(&out)); err != nil {
		t.Fatalf("Handle(%s): %v", msg.Execute, err)
	}
	return out.String()
}

func TestHandleReplies(t *testing.T) {
	t.Parallel()

	d := toyDispatcher(nil)
	for _, tc := range []struct {
		msg  Message
		want string
	}{
		{Message{Execute: "ping", ID: json.RawMessage(`7`)}, `{"return":{},"id":7}` + "\r\n"},
		{Message{Execute: "sync-delimited", Arguments: json.RawMessage(`{"id":42}`)}, "\xff" + `{"return":42}` + "\r\n"},
		{Message{Execute: "missing", ID: json.RawMessage(`"x"`)},
			`{"error":{"class":"CommandNotFound","desc":"unsupported command: missing"},"id":"x"}` + "\r\n"},
		{Message{Execute: "fail"}, `{"error":{"class":"GenericError","desc":"boom"}}` + "\r\n"},
		{Message{Execute: "halt", ID: json.RawMessage(`1`)}, ""},
	} {
		if got := handle(t, d, tc.msg); got != tc.want {
			t.Errorf("Handle(%s) wrote %q, want %q", tc.msg.Execute, got, tc.want)
		}
	}
}

type failingWriter struct{ err error }

func (w failingWriter) Write([]byte) (int, error) { return 0, w.err }

func TestHandleWriteFailureBubblesUp(t *testing.T) {
	t.Parallel()

	d := toyDispatcher(nil)
	bw := bufio.NewWriterSize(failingWriter{err: errors.New("write-fail")}, 16)
	for _, msg := range []Message{
		{Execute: "ping"},
		{Execute: "sync-delimited", Arguments: json.RawMessage(`{"id":1}`)},
		{Execute: "fail"},
	} {
		if err := d.Handle(msg, bw); err == nil || !strings.Contains(err.Error(), "write-fail") {
			t.Errorf("Handle(%s) error = %v, want write-fail", msg.Execute, err)
		}
	}
	unmarshalable := &Dispatcher{Registry: NewRegistry([]Command{{Name: "chan", Handle: func(json.RawMessage) (Result, error) {
		return Result{Response: make(chan int)}, nil
	}}})}
	if err := unmarshalable.Handle(Message{Execute: "chan"}, bufio.NewWriter(&bytes.Buffer{})); err == nil {
		t.Error("Handle encoded an unmarshalable response")
	}
}
