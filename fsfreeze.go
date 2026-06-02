package main

import (
	"bufio"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

// From linux/fs.h.
const ioctlFIFREEZE = 0xC0045877
const ioctlFITHAW = 0xC0045878

const guestFsfreezeStatusThawed = "thawed"
const guestFsfreezeStatusFrozen = "frozen"

type mountEntry struct {
	fsSpec string
	fsFile string
	fsType string
}

var fsfreezeOpen = os.Open
var fsfreezeClose = func(f *os.File) error { return f.Close() }
var fsfreezeIoctl = ioctl
var fsfreezeMountsProvider = getMountPoints
var fsfreezeMountsPath = "/proc/self/mounts"
var fsfreezeLstat = os.Lstat
var fsfreezeReadlink = os.Readlink
var fsfreezeSyscall = syscall.Syscall

func fsfreezeFreeze() (int, error) {
	mounts, err := fsfreezeMountsProvider()
	if err != nil {
		return 0, fmt.Errorf("get mountpoints for fsfreeze-freeze: %w", err)
	}
	return freezeMountPoints(mounts)
}

func fsfreezeFreezeList(mountpoints []string) (int, error) {
	mounts, err := fsfreezeMountsProvider()
	if err != nil {
		return 0, fmt.Errorf("get mountpoints for fsfreeze-freeze-list: %w", err)
	}
	if len(mountpoints) == 0 {
		return freezeMountPoints(mounts)
	}

	byPath := make(map[string]mountEntry, len(mounts))
	for _, mount := range mounts {
		byPath[mount.fsFile] = mount
	}
	selected := make([]mountEntry, 0, len(mountpoints))
	seen := map[string]struct{}{}
	for _, path := range mountpoints {
		if _, done := seen[path]; done {
			continue
		}
		mount, ok := byPath[path]
		if !ok {
			continue
		}
		seen[path] = struct{}{}
		selected = append(selected, mount)
	}
	return freezeMountPoints(selected)
}

func freezeMountPoints(mounts []mountEntry) (int, error) {
	frozenCount := 0
	frozenPaths := make([]string, 0, len(mounts))
	for _, mp := range mounts {
		f, err := fsfreezeOpen(mp.fsFile)
		if err != nil {
			return 0, withFreezeRollbackErr(frozenPaths, fmt.Errorf("open mount path for fsfreeze-freeze: %w", err))
		}
		err = fsfreezeIoctl(f.Fd(), ioctlFIFREEZE)
		if closeErr := fsfreezeClose(f); closeErr != nil {
			if err == nil {
				frozenCount++
				frozenPaths = append(frozenPaths, mp.fsFile)
			} else if errors.Is(err, syscall.EBUSY) {
				frozenCount++
			}
			return 0, withFreezeRollbackErr(frozenPaths, fmt.Errorf("close mount path for fsfreeze-freeze: %w", closeErr))
		}
		if err == nil {
			frozenCount++
			frozenPaths = append(frozenPaths, mp.fsFile)
			continue
		}
		if errors.Is(err, syscall.EBUSY) {
			frozenCount++
			continue
		}
		if errors.Is(err, syscall.EOPNOTSUPP) {
			continue
		}
		return 0, withFreezeRollbackErr(frozenPaths, fmt.Errorf("fsfreeze-freeze mount %q: %w", mp.fsFile, err))
	}
	return frozenCount, nil
}

func fsfreezeThaw() (int, error) {
	thawedCount := 0
	mounts, err := fsfreezeMountsProvider()
	if err != nil {
		return 0, fmt.Errorf("get mountpoints for fsfreeze-thaw: %w", err)
	}
	for _, mp := range mounts {
		f, err := fsfreezeOpen(mp.fsFile)
		if err != nil {
			return 0, fmt.Errorf("open mount path for fsfreeze-thaw: %w", err)
		}
		err = fsfreezeIoctl(f.Fd(), ioctlFITHAW)
		if closeErr := fsfreezeClose(f); closeErr != nil {
			return 0, fmt.Errorf("close mount path for fsfreeze-thaw: %w", closeErr)
		}
		if err != nil && !errors.Is(err, syscall.EINVAL) {
			return 0, fmt.Errorf("fsfreeze-thaw mount %q: %w", mp.fsFile, err)
		}
		thawedCount++
	}
	return thawedCount, nil
}

func withFreezeRollbackErr(frozenPaths []string, err error) error {
	if len(frozenPaths) == 0 {
		return err
	}
	if rollbackErr := thawMountPaths(frozenPaths); rollbackErr != nil {
		return fmt.Errorf("%v (rollback thaw failed: %v)", err, rollbackErr)
	}
	return err
}

func thawMountPaths(paths []string) error {
	for i := len(paths) - 1; i >= 0; i-- {
		path := paths[i]
		f, err := fsfreezeOpen(path)
		if err != nil {
			return fmt.Errorf("open mount path for rollback thaw %q: %w", path, err)
		}
		thawErr := fsfreezeIoctl(f.Fd(), ioctlFITHAW)
		if closeErr := fsfreezeClose(f); closeErr != nil {
			return fmt.Errorf("close mount path for rollback thaw %q: %w", path, closeErr)
		}
		if thawErr != nil && !errors.Is(thawErr, syscall.EINVAL) {
			return fmt.Errorf("rollback thaw mount %q: %w", path, thawErr)
		}
	}
	return nil
}

func getMountPoints() ([]mountEntry, error) {
	f, err := os.Open(fsfreezeMountsPath)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	mounts := make([]mountEntry, 0, 10)
	seenSpec := map[string]struct{}{}
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) < 3 {
			continue
		}
		spec := unescapeMountField(fields[0])
		if spec == "" || spec[0] != '/' {
			continue
		}
		if _, ok := seenSpec[spec]; ok {
			continue
		}
		if fields[2] == "smbfs" || fields[2] == "cifs" {
			continue
		}
		if strings.HasPrefix(spec, "/dev/root") || strings.HasPrefix(spec, "/dev/loop") {
			continue
		}
		if strings.HasPrefix(filepath.Base(spec), "dm-") {
			continue
		}

		st, err := fsfreezeLstat(spec)
		if err != nil {
			log.Printf("fsfreeze: skipping mount %q at %q due to stat error: %v", spec, fields[1], err)
			continue
		}
		if st.Mode()&os.ModeSymlink != 0 {
			target, err := fsfreezeReadlink(spec)
			if err != nil {
				log.Printf("fsfreeze: skipping mount %q at %q due to readlink error: %v", spec, fields[1], err)
				continue
			}
			if strings.HasPrefix(filepath.Base(target), "dm-") {
				continue
			}
		}

		seenSpec[spec] = struct{}{}
		mounts = append(mounts, mountEntry{
			fsSpec: spec,
			fsFile: unescapeMountField(fields[1]),
			fsType: fields[2],
		})
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return mounts, nil
}

func ioctl(fd uintptr, request uintptr) error {
	_, _, errno := fsfreezeSyscall(syscall.SYS_IOCTL, fd, request, 0)
	if errno != 0 {
		return os.NewSyscallError("ioctl", errno)
	}
	return nil
}

func unescapeMountField(value string) string {
	if !strings.ContainsRune(value, '\\') {
		return value
	}
	out := make([]byte, 0, len(value))
	for i := 0; i < len(value); i++ {
		if value[i] == '\\' && i+3 < len(value) {
			d1, d2, d3 := value[i+1], value[i+2], value[i+3]
			if d1 >= '0' && d1 <= '7' && d2 >= '0' && d2 <= '7' && d3 >= '0' && d3 <= '7' {
				decoded := (d1-'0')*64 + (d2-'0')*8 + (d3 - '0')
				out = append(out, decoded)
				i += 3
				continue
			}
		}
		out = append(out, value[i])
	}
	return string(out)
}
