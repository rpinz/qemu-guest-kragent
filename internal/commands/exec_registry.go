package commands

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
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
	Path          string          `json:"path"`
	Arg           []string        `json:"arg,omitempty"`
	Env           []string        `json:"env,omitempty"`
	InputData     string          `json:"input-data,omitempty"`
	CaptureOutput execCaptureMode `json:"capture-output,omitempty"`
}

type execCaptureMode string

const (
	captureNone      execCaptureMode = "none"
	captureStdout    execCaptureMode = "stdout"
	captureStderr    execCaptureMode = "stderr"
	captureSeparated execCaptureMode = "separated"
	captureMerged    execCaptureMode = "merged"
)

func (m *execCaptureMode) UnmarshalJSON(raw []byte) error {
	switch string(raw) {
	case "true":
		*m = captureSeparated
	case "false":
		*m = captureNone
	default:
		var mode string
		if err := json.Unmarshal(raw, &mode); err != nil {
			return err
		}
		switch execCaptureMode(mode) {
		case captureNone, captureStdout, captureStderr, captureSeparated, captureMerged:
			*m = execCaptureMode(mode)
		default:
			return fmt.Errorf("unknown capture-output mode %q", mode)
		}
	}
	return nil
}

type execRegistry struct {
	mu         sync.Mutex
	results    map[int]*execResult
	maxRuntime time.Duration
}

type execResult struct {
	capture      execCaptureMode
	exited       bool
	exit         int
	signal       int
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

	path, err := guestExecPath(args.Path, args.Env)
	if err != nil {
		return nil, err
	}
	cmd := exec.Command(path, args.Arg...)
	cmd.Args[0] = args.Path
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Env = args.Env

	stdout := &cappedBuffer{limit: execOutputMaxBytes}
	stderr := &cappedBuffer{limit: execOutputMaxBytes}
	switch args.CaptureOutput {
	case captureStdout:
		cmd.Stdout = stdout
	case captureStderr:
		cmd.Stderr = stderr
	case captureSeparated:
		cmd.Stdout, cmd.Stderr = stdout, stderr
	case captureMerged:
		cmd.Stdout, cmd.Stderr = stdout, stdout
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
	var killTimer *time.Timer
	if r.maxRuntime > 0 {
		proc := cmd.Process
		killTimer = time.AfterFunc(r.maxRuntime, func() {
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
		res.doneAt = time.Now()
		res.out, res.err = stdout.Bytes(), stderr.Bytes()
		res.outTruncated, res.errTruncated = stdout.Truncated(), stderr.Truncated()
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

func guestExecPath(name string, env []string) (string, error) {
	if strings.ContainsRune(name, '/') {
		return name, nil
	}
	for i := len(env) - 1; i >= 0; i-- {
		if path, ok := strings.CutPrefix(env[i], "PATH="); ok {
			return searchGuestExecPath(name, path)
		}
	}
	return name, nil
}

func searchGuestExecPath(name, path string) (string, error) {
	var denied bool
	for dir := range strings.SplitSeq(path, string(os.PathListSeparator)) {
		candidate, err := filepath.Abs(filepath.Join(dir, name))
		if err != nil {
			return "", err
		}
		st, err := os.Stat(candidate)
		if err == nil && !st.IsDir() {
			err = unix.Faccessat(unix.AT_FDCWD, candidate, unix.X_OK, unix.AT_EACCESS)
			if err == nil {
				return candidate, nil
			}
		}
		denied = denied || errors.Is(err, os.ErrPermission)
	}
	err := exec.ErrNotFound
	if denied {
		err = os.ErrPermission
	}
	return "", &exec.Error{Name: name, Err: err}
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
	delete(r.results, pid)

	out := map[string]any{
		"exited": true,
	}
	if res.signal != 0 {
		out["signal"] = res.signal
	} else {
		out["exitcode"] = res.exit
	}
	if res.capture == captureStdout || res.capture == captureSeparated || res.capture == captureMerged {
		out["out-data"] = base64.StdEncoding.EncodeToString(res.out)
		out["out-truncated"] = res.outTruncated
	}
	if res.capture == captureStderr || res.capture == captureSeparated {
		out["err-data"] = base64.StdEncoding.EncodeToString(res.err)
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
