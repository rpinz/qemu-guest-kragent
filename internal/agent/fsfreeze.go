package agent

import (
	"bufio"
	"errors"
	"fmt"
	"log"
	"os"
	"slices"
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
	if mountpoints == nil {
		return freezeMountPoints(mounts)
	}

	wanted := make(map[string]bool, len(mountpoints))
	for _, path := range mountpoints {
		wanted[path] = true
	}
	selected := make([]mountEntry, 0, len(mountpoints))
	for _, mount := range mounts {
		if wanted[mount.fsFile] {
			selected = append(selected, mount)
			delete(wanted, mount.fsFile)
		}
	}
	return freezeMountPoints(selected)
}

func freezeMountPoints(mounts []mountEntry) (int, error) {
	frozenCount := 0
	frozenPaths := make([]string, 0, len(mounts))
	for _, mp := range slices.Backward(mounts) {

		f, err := fsfreezeOpen(mp.fsFile)
		if err != nil {
			return 0, withFreezeRollbackErr(frozenPaths, fmt.Errorf("open mount path for fsfreeze-freeze: %w", err))
		}
		err = fsfreezeIoctl(f.Fd(), ioctlFIFREEZE)
		if closeErr := fsfreezeClose(f); closeErr != nil {
			if err == nil {
				frozenPaths = append(frozenPaths, mp.fsFile)
			}
			return 0, withFreezeRollbackErr(frozenPaths, fmt.Errorf("close mount path for fsfreeze-freeze: %w", closeErr))
		}
		if err == nil {
			frozenCount++
			frozenPaths = append(frozenPaths, mp.fsFile)
			continue
		}
		if errors.Is(err, syscall.EBUSY) || errors.Is(err, syscall.EOPNOTSUPP) {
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
	var thawErr error
	for _, mp := range mounts {
		thawed, err := thawMount(mp.fsFile)
		if err != nil {
			thawErr = errors.Join(thawErr, err)
		}
		if thawed {
			thawedCount++
		}
	}
	return thawedCount, thawErr
}

func withFreezeRollbackErr(frozenPaths []string, err error) error {
	if len(frozenPaths) == 0 {
		return err
	}
	if rollbackErr := thawMountPaths(frozenPaths); rollbackErr != nil {
		return fmt.Errorf("%w (rollback thaw failed: %w)", err, rollbackErr)
	}
	return err
}

func thawMountPaths(paths []string) error {
	var rollbackErr error
	for _, path := range slices.Backward(paths) {
		_, err := thawMount(path)
		rollbackErr = errors.Join(rollbackErr, err)
	}
	return rollbackErr
}

func thawMount(path string) (bool, error) {
	f, err := fsfreezeOpen(path)
	if err != nil {
		return false, fmt.Errorf("open mount %q for thaw: %w", path, err)
	}
	thawed := false
	for {
		err = fsfreezeIoctl(f.Fd(), ioctlFITHAW)
		if err != nil {
			break
		}
		thawed = true
	}
	if errors.Is(err, syscall.EINVAL) || errors.Is(err, syscall.EOPNOTSUPP) {
		err = nil
	}
	if err := errors.Join(err, fsfreezeClose(f)); err != nil {
		return thawed, fmt.Errorf("thaw mount %q: %w", path, err)
	}
	return thawed, nil
}

func getMountPoints() ([]mountEntry, error) {
	f, err := os.Open(fsfreezeMountsPath)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()

	mounts := make([]mountEntry, 0, 10)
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
		switch fields[2] {
		case "smbfs", "cifs", "nfs", "nfs4", "9p":
			continue
		}
		st, err := fsfreezeLstat(spec)
		if err != nil && spec != "/dev/root" {
			log.Printf("fsfreeze: skipping mount %q at %q due to stat error: %v", spec, fields[1], err)
			continue
		}
		if err == nil && st.Mode()&os.ModeSymlink != 0 {
			if _, err := fsfreezeReadlink(spec); err != nil {
				log.Printf("fsfreeze: skipping mount %q at %q due to readlink error: %v", spec, fields[1], err)
				continue
			}
		}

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
