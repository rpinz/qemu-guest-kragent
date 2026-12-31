package qga

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"sync"
)

// Dispatcher routes requests to a Registry's commands.
type Dispatcher struct {
	Registry *Registry
	// Frozen reports whether filesystems are frozen. Nil means never frozen.
	Frozen  func() bool
	mu      sync.Mutex
	stopped bool
}

// StopIfThawed prevents further commands, unless the agent must remain
// available to service a thaw. It serializes with any in-flight command.
func (d *Dispatcher) StopIfThawed() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.Frozen != nil && d.Frozen() {
		return false
	}
	d.stopped = true
	return true
}

// Dispatch validates and runs one request.
func (d *Dispatcher) Dispatch(msg Message) (Result, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.stopped {
		return Result{}, io.ErrClosedPipe
	}
	c, ok := d.Registry.Lookup(msg.Execute)
	if !ok {
		return Result{}, CommandNotFoundError{Name: msg.Execute}
	}
	if d.Frozen != nil && d.Frozen() && !c.SafeWhenFrozen {
		return Result{}, CommandNotFoundError{Name: msg.Execute, Disabled: true}
	}
	if !c.AcceptsArgs {
		if err := ParseArgs(msg.Arguments, &struct{}{}); err != nil {
			return Result{}, err
		}
	}
	return c.Handle(msg.Arguments)
}

// Handle dispatches msg and writes its reply, if any, to bw. The returned
// error is a write or encoding failure; command errors become error replies.
func (d *Dispatcher) Handle(msg Message, bw *bufio.Writer) error {
	result, err := d.Dispatch(msg)
	if err != nil {
		class := ClassGenericError
		if _, ok := errors.AsType[CommandNotFoundError](err); ok {
			class = ClassCommandNotFound
		}
		return writeReply(bw, errorEnvelope{Err: errorBody{Class: class, Desc: err.Error()}, ID: msg.ID}, false)
	}
	if c, _ := d.Registry.Lookup(msg.Execute); c.NoSuccessResponse {
		return bw.Flush()
	}
	return writeReply(bw, returnEnvelope{Val: result.Response, ID: msg.ID}, result.Delimit)
}

func writeError(bw *bufio.Writer, err error, id json.RawMessage) error {
	return writeReply(bw, errorEnvelope{Err: errorBody{Class: ClassGenericError, Desc: err.Error()}, ID: id}, false)
}

func writeReply(bw *bufio.Writer, reply any, delimited bool) error {
	raw, err := json.Marshal(reply)
	if err != nil {
		return err
	}
	if delimited {
		if err := bw.WriteByte(SyncDelimiter); err != nil {
			return err
		}
	}
	if _, err := bw.Write(raw); err != nil {
		return err
	}
	if _, err := bw.WriteString("\r\n"); err != nil {
		return err
	}
	return bw.Flush()
}
