package main

import (
	"encoding/json"
	"errors"
	"math"
	"os"
	"syscall"
	"unsafe"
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

var guestFstrimFunc = runGuestFstrim
var guestFstrimMountsProvider = getMountPoints
var guestFstrimOnMount = runFstrimOnMount
var guestFstrimOpen = os.Open
var guestFstrimSyscall = syscall.Syscall
var guestFstrimIoctl = func(fd uintptr, r *fstrimRange) syscall.Errno {
	_, _, errno := guestFstrimSyscall(syscall.SYS_IOCTL, fd, ioctlFITRIM, uintptr(unsafe.Pointer(r)))
	return errno
}

func guestFstrimCommand() commandDefinition {
	return commandDefinition{
		Name:        "guest-fstrim",
		Handle:      handleGuestFstrim,
		AcceptsArgs: true,
	}
}

func handleGuestFstrim(raw json.RawMessage, _ *agentState) (commandResult, error) {
	var args fstrimArgs
	if err := parseArgs(raw, &args); err != nil {
		return commandResult{}, err
	}
	minimum := int64(0)
	if args.Minimum != nil {
		minimum = *args.Minimum
		if minimum < 0 {
			return commandResult{}, errors.New("minimum must not be negative")
		}
	}
	resp, err := guestFstrimFunc(minimum)
	if err != nil {
		return commandResult{}, err
	}
	return commandResult{Response: resp}, nil
}

func runGuestFstrim(minimum int64) (guestFilesystemTrimResponse, error) {
	mounts, err := guestFstrimMountsProvider()
	if err != nil {
		return guestFilesystemTrimResponse{}, err
	}
	results := make([]guestFilesystemTrimResult, 0, len(mounts))
	for _, mp := range mounts {
		result := guestFilesystemTrimResult{
			Path: mp.fsFile,
		}
		trimmed, effectiveMinimum, err := guestFstrimOnMount(mp.fsFile, minimum)
		if err != nil {
			result.Error = err.Error()
		} else {
			result.Trimmed = int64Ptr(trimmed)
			result.Minimum = int64Ptr(effectiveMinimum)
		}
		results = append(results, result)
	}
	return guestFilesystemTrimResponse{Paths: results}, nil
}

func runFstrimOnMount(path string, minimum int64) (trimmed, effectiveMinimum int64, err error) {
	if minimum < 0 {
		return 0, 0, errors.New("minimum must not be negative")
	}
	f, err := guestFstrimOpen(path)
	if err != nil {
		return 0, 0, err
	}
	defer func() { _ = f.Close() }()

	r := fstrimRange{
		Start:  0,
		Len:    ^uint64(0),
		Minlen: uint64(minimum),
	}
	errno := guestFstrimIoctl(f.Fd(), &r)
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

func int64Ptr(v int64) *int64 {
	return &v
}
