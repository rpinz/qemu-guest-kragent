package commands

import (
	"encoding/json"
	"errors"
	"math"
	"os"
	"syscall"
	"unsafe"

	"github.com/rpinz/qemu-guest-kragent/internal/qga"
)

// From linux/fs.h.
const ioctlFITRIM = 0xC0185879

type fstrimArgs struct {
	Minimum *int64 `json:"minimum,omitempty"`
}

type guestFilesystemTrimResult struct {
	Path    string `json:"path"`
	Trimmed *int64 `json:"trimmed,omitempty"`
	Minimum *int64 `json:"minimum,omitempty"`
	Error   string `json:"error,omitempty"`
}

type guestFilesystemTrimResponse struct {
	Paths []guestFilesystemTrimResult `json:"paths"`
}

type fstrimRange struct {
	Start  uint64
	Len    uint64
	Minlen uint64
}

type syscallFunc func(trap, a1, a2, a3 uintptr) (r1, r2 uintptr, err syscall.Errno)

func fstrimIoctl(fd uintptr, r *fstrimRange) syscall.Errno {
	return fstrimIoctlVia(syscall.Syscall, fd, r)
}

func fstrimIoctlVia(sys syscallFunc, fd uintptr, r *fstrimRange) syscall.Errno {
	_, _, errno := sys(syscall.SYS_IOCTL, fd, ioctlFITRIM, uintptr(unsafe.Pointer(r)))
	return errno
}

func (s *Service) guestFstrimCommand() qga.Command {
	return qga.Command{
		Name:        "guest-fstrim",
		Handle:      s.handleGuestFstrim,
		AcceptsArgs: true,
	}
}

func (s *Service) handleGuestFstrim(raw json.RawMessage) (qga.Result, error) {
	var args fstrimArgs
	if err := qga.ParseArgs(raw, &args); err != nil {
		return qga.Result{}, err
	}
	minimum := int64(0)
	if args.Minimum != nil {
		minimum = *args.Minimum
		if minimum < 0 {
			return qga.Result{}, errors.New("minimum must not be negative")
		}
	}
	resp, err := s.runGuestFstrim(minimum)
	if err != nil {
		return qga.Result{}, err
	}
	return qga.Result{Response: resp}, nil
}

func (s *Service) runGuestFstrim(minimum int64) (guestFilesystemTrimResponse, error) {
	mounts, err := s.getMountPoints()
	if err != nil {
		return guestFilesystemTrimResponse{}, err
	}
	results := make([]guestFilesystemTrimResult, 0, len(mounts))
	for _, mp := range mounts {
		result := guestFilesystemTrimResult{
			Path: mp.fsFile,
		}
		trimmed, effectiveMinimum, err := s.runFstrimOnMount(mp.fsFile, minimum)
		if err != nil {
			result.Error = err.Error()
		} else {
			result.Trimmed = new(trimmed)
			result.Minimum = new(effectiveMinimum)
		}
		results = append(results, result)
	}
	return guestFilesystemTrimResponse{Paths: results}, nil
}

func (s *Service) runFstrimOnMount(path string, minimum int64) (trimmed, effectiveMinimum int64, err error) {
	if minimum < 0 {
		return 0, 0, errors.New("minimum must not be negative")
	}
	f, err := s.env.Open(path)
	if err != nil {
		return 0, 0, err
	}
	defer func() { _ = f.Close() }()

	r := fstrimRange{
		Start:  0,
		Len:    ^uint64(0),
		Minlen: uint64(minimum),
	}
	errno := s.env.FstrimIoctl(f.Fd(), &r)
	if errno != 0 {
		return 0, 0, os.NewSyscallError("ioctl", errno)
	}
	return clampInt64(r.Len), clampInt64(r.Minlen), nil
}

func clampInt64(v uint64) int64 {
	if v > math.MaxInt64 {
		return math.MaxInt64
	}
	return int64(v)
}
