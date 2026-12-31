package qga

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

type syncArgs struct {
	ID int64 `json:"id"`
}

func syncHandler(delimit bool) Handler {
	return func(raw json.RawMessage) (Result, error) {
		var args syncArgs
		if err := ParseArgs(raw, &args); err != nil {
			return Result{}, err
		}
		return Result{Response: args.ID, Delimit: delimit}, nil
	}
}

// toyCommands mimics the shapes of real QGA commands without their side effects.
func toyCommands(halts chan<- struct{}) []Command {
	return []Command{
		{Name: "ping", SafeWhenFrozen: true, Handle: func(json.RawMessage) (Result, error) {
			return Result{Response: struct{}{}}, nil
		}},
		{Name: "sync", AcceptsArgs: true, SafeWhenFrozen: true, Handle: syncHandler(false)},
		{Name: "sync-delimited", AcceptsArgs: true, SafeWhenFrozen: true, Handle: syncHandler(true)},
		{Name: "fail", Handle: func(json.RawMessage) (Result, error) {
			return Result{}, errors.New("boom")
		}},
		{Name: "halt", NoSuccessResponse: true, Handle: func(json.RawMessage) (Result, error) {
			if halts != nil {
				halts <- struct{}{}
			}
			return Result{}, nil
		}},
	}
}

func toyDispatcher(frozen *bool) *Dispatcher {
	d := &Dispatcher{Registry: NewRegistry(toyCommands(nil))}
	if frozen != nil {
		d.Frozen = func() bool { return *frozen }
	}
	return d
}

// serve runs one session over input and returns the CRLF-framed replies and
// the error that ended it.
func serve(t *testing.T, srv *Server, input string) ([]string, error) {
	t.Helper()
	if srv.Dispatcher == nil {
		srv.Dispatcher = toyDispatcher(nil)
	}
	if srv.Logf == nil {
		srv.Logf = t.Logf
	}
	var out strings.Builder
	err := srv.Serve(strings.NewReader(input), &out)
	lines := strings.Split(out.String(), "\r\n")
	if lines[len(lines)-1] != "" {
		t.Fatalf("unterminated reply in %q", out.String())
	}
	return lines[:len(lines)-1], err
}
