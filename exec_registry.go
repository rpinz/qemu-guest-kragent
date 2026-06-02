package main

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

const (
	execOutputMaxBytes    = 1 << 20
	execInputMaxBytes     = 1 << 20
	execRegistrySoftSize  = 128
	execRegistryMaxActive = 128
	execRegistryHardSize  = 512
	execRegistryMaxAge    = 5 * time.Minute
	execDefaultMaxRuntime = 5 * time.Minute
)

type execArgs struct {
	Path          string   `json:"path"`
	Arg           []string `json:"arg,omitempty"`
	Env           []string `json:"env,omitempty"`
	InputData     string   `json:"input-data,omitempty"`
	CaptureOutput bool     `json:"capture-output,omitempty"`
}

type execRegistry struct {
	mu         sync.Mutex
	results    map[int]*execResult
	maxRuntime time.Duration
}

type execResult struct {
	capture      bool
	exited       bool
	exit         int
	signal       int
	timedOut     bool
	out          []byte
	err          []byte
	outTruncated bool
	errTruncated bool
	doneAt       time.Time
}

func newExecRegistry() *execRegistry {
	return &execRegistry{
		results:    map[int]*execResult{},
		maxRuntime: execDefaultMaxRuntime,
	}
}

type cappedBuffer struct {
	limit     int
	buf       []byte
	truncated bool
}

func (b *cappedBuffer) Write(p []byte) (int, error) {
	if b.limit <= 0 {
		b.truncated = len(p) > 0
		return len(p), nil
	}
	remaining := b.limit - len(b.buf)
	if remaining > 0 {
		toWrite := p
		if len(toWrite) > remaining {
			toWrite = toWrite[:remaining]
		}
		b.buf = append(b.buf, toWrite...)
	}
	if len(p) > remaining {
		b.truncated = true
	}
	return len(p), nil
}

func (b *cappedBuffer) Bytes() []byte {
	return b.buf
}

func (b *cappedBuffer) Truncated() bool {
	return b.truncated
}

func (r *execRegistry) start(args execArgs) (map[string]any, error) {
	if strings.TrimSpace(args.Path) == "" {
		return nil, errors.New("path is required")
	}

	r.mu.Lock()
	r.pruneLocked(time.Now())
	if err := r.ensureCapacityLocked(); err != nil {
		r.mu.Unlock()
		return nil, err
	}
	r.mu.Unlock()

	cmd := exec.Command(args.Path, args.Arg...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if len(args.Env) > 0 {
		cmd.Env = append(os.Environ(), args.Env...)
	}

	stdout := &cappedBuffer{limit: execOutputMaxBytes}
	stderr := &cappedBuffer{limit: execOutputMaxBytes}
	if args.CaptureOutput {
		cmd.Stdout = stdout
		cmd.Stderr = stderr
	} else {
		cmd.Stdout = io.Discard
		cmd.Stderr = io.Discard
	}

	if args.InputData != "" {
		in, err := decodeExecInput(args.InputData)
		if err != nil {
			return nil, fmt.Errorf("invalid input-data base64: %w", err)
		}
		cmd.Stdin = bytes.NewReader(in)
	}

	if err := cmd.Start(); err != nil {
		return nil, err
	}
	var timedOut atomic.Bool
	var killTimer *time.Timer
	if r.maxRuntime > 0 {
		proc := cmd.Process
		killTimer = time.AfterFunc(r.maxRuntime, func() {
			timedOut.Store(true)
			_ = syscall.Kill(-proc.Pid, syscall.SIGKILL)
			_ = proc.Kill()
		})
	}

	pid := cmd.Process.Pid
	res := &execResult{
		capture: args.CaptureOutput,
	}

	r.mu.Lock()
	r.pruneLocked(time.Now())
	if err := r.ensureCapacityLocked(); err != nil {
		r.mu.Unlock()
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return nil, err
	}
	r.results[pid] = res
	r.mu.Unlock()

	go func() {
		waitErr := cmd.Wait()
		if killTimer != nil {
			killTimer.Stop()
		}

		r.mu.Lock()
		defer r.mu.Unlock()

		res.exited = true
		res.timedOut = timedOut.Load()
		res.doneAt = time.Now()
		if res.capture {
			res.out = append([]byte(nil), stdout.Bytes()...)
			res.err = append([]byte(nil), stderr.Bytes()...)
			res.outTruncated = stdout.Truncated()
			res.errTruncated = stderr.Truncated()
		}
		if ps := cmd.ProcessState; ps != nil {
			if ws, ok := ps.Sys().(syscall.WaitStatus); ok {
				if ws.Signaled() {
					res.signal = int(ws.Signal())
				} else {
					res.exit = ws.ExitStatus()
				}
			}
		}
		if waitErr != nil && res.signal == 0 && res.exit == 0 {
			res.exit = 1
		}
	}()

	return map[string]any{"pid": pid}, nil
}

func (r *execRegistry) status(pid int) (map[string]any, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	res, ok := r.results[pid]
	if !ok {
		return nil, fmt.Errorf("unknown pid %d", pid)
	}
	if !res.exited {
		return map[string]any{"exited": false}, nil
	}

	out := map[string]any{
		"exited": true,
	}
	if res.signal != 0 {
		out["signal"] = res.signal
	} else {
		out["exitcode"] = res.exit
	}
	if res.timedOut {
		out["timed-out"] = true
	}
	if res.capture {
		out["out-data"] = base64.StdEncoding.EncodeToString(res.out)
		out["err-data"] = base64.StdEncoding.EncodeToString(res.err)
		out["out-truncated"] = res.outTruncated
		out["err-truncated"] = res.errTruncated
	}
	return out, nil
}

func (r *execRegistry) pruneLocked(now time.Time) {
	if len(r.results) < execRegistrySoftSize {
		return
	}
	cutoff := now.Add(-execRegistryMaxAge)
	for pid, res := range r.results {
		if res.exited && res.doneAt.Before(cutoff) {
			delete(r.results, pid)
		}
	}
}

func (r *execRegistry) ensureCapacityLocked() error {
	if r.activeCountLocked() >= execRegistryMaxActive {
		return errors.New("too many active guest-exec processes")
	}
	for len(r.results) >= execRegistryHardSize {
		if !r.dropOldestExitedLocked() {
			return errors.New("too many active guest-exec processes")
		}
	}
	return nil
}

func (r *execRegistry) activeCountLocked() int {
	active := 0
	for _, res := range r.results {
		if !res.exited {
			active++
		}
	}
	return active
}

func decodeExecInput(inputData string) ([]byte, error) {
	if len(inputData) > base64.StdEncoding.EncodedLen(execInputMaxBytes) {
		return nil, fmt.Errorf("input-data exceeds %d bytes", execInputMaxBytes)
	}
	decoder := base64.NewDecoder(base64.StdEncoding, strings.NewReader(inputData))
	in, err := io.ReadAll(io.LimitReader(decoder, int64(execInputMaxBytes+1)))
	if err != nil {
		return nil, err
	}
	if len(in) > execInputMaxBytes {
		return nil, fmt.Errorf("input-data exceeds %d bytes", execInputMaxBytes)
	}
	return in, nil
}

func (r *execRegistry) dropOldestExitedLocked() bool {
	oldestPID := 0
	var oldest time.Time
	found := false
	for pid, res := range r.results {
		if !res.exited {
			continue
		}
		if !found || res.doneAt.Before(oldest) {
			oldestPID = pid
			oldest = res.doneAt
			found = true
		}
	}
	if !found {
		return false
	}
	delete(r.results, oldestPID)
	return true
}
