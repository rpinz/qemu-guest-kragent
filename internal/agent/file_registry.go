package agent

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"

	"golang.org/x/sys/unix"
)

const (
	fileHandleMax    = 128
	fileReadDefault  = 4096
	fileReadMax      = 48 << 20
	fileNewFileMode  = 0o666
	fileDefaultMode  = "r"
	fileOpenBaseFlag = unix.O_NOCTTY | unix.O_NONBLOCK | unix.O_CLOEXEC
)

// Open modes accepted by upstream qemu-ga on POSIX guests (fopen(3) forms).
var guestFileOpenModes = map[string]int{
	"r":   unix.O_RDONLY,
	"rb":  unix.O_RDONLY,
	"w":   unix.O_WRONLY | unix.O_CREAT | unix.O_TRUNC,
	"wb":  unix.O_WRONLY | unix.O_CREAT | unix.O_TRUNC,
	"a":   unix.O_WRONLY | unix.O_CREAT | unix.O_APPEND,
	"ab":  unix.O_WRONLY | unix.O_CREAT | unix.O_APPEND,
	"r+":  unix.O_RDWR,
	"rb+": unix.O_RDWR,
	"r+b": unix.O_RDWR,
	"w+":  unix.O_RDWR | unix.O_CREAT | unix.O_TRUNC,
	"wb+": unix.O_RDWR | unix.O_CREAT | unix.O_TRUNC,
	"w+b": unix.O_RDWR | unix.O_CREAT | unix.O_TRUNC,
	"a+":  unix.O_RDWR | unix.O_CREAT | unix.O_APPEND,
	"ab+": unix.O_RDWR | unix.O_CREAT | unix.O_APPEND,
	"a+b": unix.O_RDWR | unix.O_CREAT | unix.O_APPEND,
}

type guestFileHandle struct {
	fd  int
	eof bool
}

// fileRegistry is only used from the single command dispatch goroutine.
type fileRegistry struct {
	next    int64
	handles map[int64]*guestFileHandle
}

type guestFileRead struct {
	Count  int    `json:"count"`
	BufB64 string `json:"buf-b64"`
	EOF    bool   `json:"eof"`
}

type guestFileWrite struct {
	Count int  `json:"count"`
	EOF   bool `json:"eof"`
}

type guestFileSeek struct {
	Position int64 `json:"position"`
	EOF      bool  `json:"eof"`
}

type guestFileWhence int

func (w *guestFileWhence) UnmarshalJSON(raw []byte) error {
	var code int64
	if err := json.Unmarshal(raw, &code); err == nil {
		if code < 0 || code > 2 {
			return fmt.Errorf("invalid whence code %d", code)
		}
		*w = guestFileWhence(code)
		return nil
	}
	var name string
	if err := json.Unmarshal(raw, &name); err != nil {
		return errors.New("whence must be 0, 1, 2, \"set\", \"cur\" or \"end\"")
	}
	switch name {
	case "set":
		*w = io.SeekStart
	case "cur":
		*w = io.SeekCurrent
	case "end":
		*w = io.SeekEnd
	default:
		return fmt.Errorf("invalid whence name %q", name)
	}
	return nil
}

func newFileRegistry() *fileRegistry {
	return &fileRegistry{handles: map[int64]*guestFileHandle{}}
}

func (s *agentState) fileHandles() (*fileRegistry, error) {
	if s == nil {
		return nil, errors.New("guest file handles are unavailable")
	}
	if s.files == nil {
		s.files = newFileRegistry()
	}
	return s.files, nil
}

func (r *fileRegistry) get(id int64) (*guestFileHandle, error) {
	h, ok := r.handles[id]
	if !ok {
		return nil, fmt.Errorf("handle '%d' has not been found", id)
	}
	return h, nil
}

func (r *fileRegistry) open(path, mode string) (int64, error) {
	if !filepath.IsAbs(path) {
		return 0, fmt.Errorf("path '%s' must be absolute", path)
	}
	oflag, ok := guestFileOpenModes[mode]
	if !ok {
		return 0, fmt.Errorf("invalid file open mode '%s'", mode)
	}
	// Check capacity before open can create or truncate anything.
	if len(r.handles) >= fileHandleMax {
		return 0, fmt.Errorf("too many open guest file handles (maximum %d)", fileHandleMax)
	}
	oflag |= fileOpenBaseFlag

	created := oflag&unix.O_CREAT != 0
	flags := oflag
	if created {
		flags |= unix.O_EXCL
	}
	fd, err := unix.Open(path, flags, 0)
	if created && errors.Is(err, unix.EEXIST) {
		created = false
		fd, err = unix.Open(path, oflag&^unix.O_CREAT, 0)
	}
	if err != nil {
		return 0, fmt.Errorf("failed to open file '%s' (mode: '%s'): %w", path, mode, err)
	}
	// New files get 0666 independent of the umask, matching upstream.
	if created {
		if err := unix.Fchmod(fd, fileNewFileMode); err != nil {
			_ = unix.Close(fd)
			return 0, fmt.Errorf("failed to set permission 0%o on new file '%s' (mode: '%s'): %w", fileNewFileMode, path, mode, err)
		}
	}
	r.next++
	r.handles[r.next] = &guestFileHandle{fd: fd}
	return r.next, nil
}

func (r *fileRegistry) close(id int64) error {
	h, err := r.get(id)
	if err != nil {
		return err
	}
	delete(r.handles, id)
	if err := unix.Close(h.fd); err != nil {
		return fmt.Errorf("failed to close handle '%d': %w", id, err)
	}
	return nil
}

func (r *fileRegistry) closeAll() {
	if r == nil {
		return
	}
	for id, h := range r.handles {
		_ = unix.Close(h.fd)
		delete(r.handles, id)
	}
}

func (r *fileRegistry) read(id, count int64) (guestFileRead, error) {
	h, err := r.get(id)
	if err != nil {
		return guestFileRead{}, err
	}
	if count < 0 || count > fileReadMax {
		return guestFileRead{}, fmt.Errorf("value '%d' is invalid for argument count", count)
	}
	buf := make([]byte, count)
	n, eof := 0, false
	for n < len(buf) {
		m, err := unix.Read(h.fd, buf[n:])
		if errors.Is(err, unix.EINTR) {
			continue
		}
		if err != nil {
			if n > 0 && errors.Is(err, unix.EAGAIN) {
				break
			}
			return guestFileRead{}, fmt.Errorf("failed to read file: %w", err)
		}
		if m == 0 {
			eof = true
			break
		}
		n += m
	}
	h.eof = eof
	return guestFileRead{
		Count:  n,
		BufB64: base64.StdEncoding.EncodeToString(buf[:n]),
		EOF:    eof,
	}, nil
}

func (r *fileRegistry) write(id int64, data []byte) (guestFileWrite, error) {
	h, err := r.get(id)
	if err != nil {
		return guestFileWrite{}, err
	}
	n := 0
	for n < len(data) {
		m, err := unix.Write(h.fd, data[n:])
		if errors.Is(err, unix.EINTR) {
			continue
		}
		if err != nil {
			if n > 0 && errors.Is(err, unix.EAGAIN) {
				break
			}
			return guestFileWrite{}, fmt.Errorf("failed to write to file: %w", err)
		}
		if m == 0 {
			break
		}
		n += m
	}
	// Upstream repositions the stream when switching from reading to writing,
	// which clears the EOF indicator, and fwrite() never sets it.
	h.eof = false
	return guestFileWrite{Count: n}, nil
}

func (r *fileRegistry) seek(id, offset int64, whence guestFileWhence) (guestFileSeek, error) {
	h, err := r.get(id)
	if err != nil {
		return guestFileSeek{}, err
	}
	pos, err := unix.Seek(h.fd, offset, int(whence))
	if err != nil {
		return guestFileSeek{}, fmt.Errorf("failed to seek file: %w", err)
	}
	h.eof = false
	return guestFileSeek{Position: pos}, nil
}

// The agent writes directly to descriptors, so there is no userspace buffer
// to flush; validating the handle matches fflush() on an unbuffered stream.
func (r *fileRegistry) flush(id int64) error {
	_, err := r.get(id)
	return err
}
