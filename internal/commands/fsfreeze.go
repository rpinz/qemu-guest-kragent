package commands

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"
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
	device uint64
}

func (s *Service) fsfreezeFreeze() (int, error) {
	mounts, err := s.getMountPoints()
	if err != nil {
		return 0, fmt.Errorf("get mountpoints for fsfreeze-freeze: %w", err)
	}
	return s.freezeMountPoints(mounts)
}

func (s *Service) fsfreezeFreezeList(mountpoints []string) (int, error) {
	mounts, err := s.getMountPoints()
	if err != nil {
		return 0, fmt.Errorf("get mountpoints for fsfreeze-freeze-list: %w", err)
	}
	if mountpoints == nil {
		return s.freezeMountPoints(mounts)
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
	return s.freezeMountPoints(selected)
}

func (s *Service) freezeMountPoints(mounts []mountEntry) (int, error) {
	frozenCount := 0
	frozenPaths := make([]string, 0, len(mounts))
	for _, mp := range slices.Backward(mounts) {

		f, err := s.env.Open(mp.fsFile)
		if err != nil {
			return 0, s.withFreezeRollbackErr(frozenPaths, fmt.Errorf("open mount path for fsfreeze-freeze: %w", err))
		}
		err = s.env.FreezeIoctl(f.Fd(), ioctlFIFREEZE)
		if closeErr := s.env.CloseFile(f); closeErr != nil {
			if err == nil {
				frozenPaths = append(frozenPaths, mp.fsFile)
			}
			return 0, s.withFreezeRollbackErr(frozenPaths, fmt.Errorf("close mount path for fsfreeze-freeze: %w", closeErr))
		}
		if err == nil {
			frozenCount++
			frozenPaths = append(frozenPaths, mp.fsFile)
			continue
		}
		if errors.Is(err, syscall.EBUSY) || errors.Is(err, syscall.EOPNOTSUPP) {
			continue
		}
		return 0, s.withFreezeRollbackErr(frozenPaths, fmt.Errorf("fsfreeze-freeze mount %q: %w", mp.fsFile, err))
	}
	return frozenCount, nil
}

func (s *Service) fsfreezeThaw() (int, error) {
	thawedCount := 0
	mounts, err := s.getMountPoints()
	if err != nil {
		return 0, fmt.Errorf("get mountpoints for fsfreeze-thaw: %w", err)
	}
	var thawErr error
	for _, mp := range mounts {
		thawed, err := s.thawMount(mp.fsFile)
		if err != nil {
			thawErr = errors.Join(thawErr, err)
		}
		if thawed {
			thawedCount++
		}
	}
	return thawedCount, thawErr
}

func (s *Service) withFreezeRollbackErr(frozenPaths []string, err error) error {
	if len(frozenPaths) == 0 {
		return err
	}
	if rollbackErr := s.thawMountPaths(frozenPaths); rollbackErr != nil {
		s.freezeStatus = guestFsfreezeStatusFrozen
		return fmt.Errorf("%w (rollback thaw failed: %w)", err, rollbackErr)
	}
	return err
}

func (s *Service) thawMountPaths(paths []string) error {
	var rollbackErr error
	for _, path := range slices.Backward(paths) {
		_, err := s.thawMount(path)
		rollbackErr = errors.Join(rollbackErr, err)
	}
	return rollbackErr
}

func (s *Service) thawMount(path string) (bool, error) {
	f, err := s.env.Open(path)
	if err != nil {
		return false, fmt.Errorf("open mount %q for thaw: %w", path, err)
	}
	thawed := false
	for {
		err = s.env.FreezeIoctl(f.Fd(), ioctlFITHAW)
		if err != nil {
			break
		}
		thawed = true
	}
	if errors.Is(err, syscall.EINVAL) || errors.Is(err, syscall.EOPNOTSUPP) {
		err = nil
	}
	if err := errors.Join(err, s.env.CloseFile(f)); err != nil {
		return thawed, fmt.Errorf("thaw mount %q: %w", path, err)
	}
	return thawed, nil
}

func (s *Service) getMountPoints() ([]mountEntry, error) {
	f, err := s.env.Open(s.env.Paths.Mounts)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()

	mounts := make([]mountEntry, 0, 10)
	seen := make(map[uint64]bool)
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		before, after, ok := strings.Cut(scanner.Text(), " - ")
		if !ok {
			continue
		}
		mount, fs := strings.Fields(before), strings.Fields(after)
		if len(mount) < 6 || len(fs) < 3 {
			continue
		}
		switch fs[0] {
		case "smbfs", "cifs", "nfs", "nfs4", "9p":
			continue
		}
		majorText, minorText, ok := strings.Cut(mount[2], ":")
		major, majorErr := strconv.ParseUint(majorText, 10, 32)
		minor, minorErr := strconv.ParseUint(minorText, 10, 32)
		if !ok || majorErr != nil || minorErr != nil {
			continue
		}
		spec := unescapeMountField(fs[1])
		device := unix.Mkdev(uint32(major), uint32(minor))
		// btrfs uses an anonymous device number in mountinfo.
		if major == 0 {
			var st unix.Stat_t
			if fs[0] != "btrfs" {
				continue
			}
			if s.env.Stat(spec, &st) == nil && st.Mode&unix.S_IFMT == unix.S_IFBLK {
				device = st.Rdev
			}
		}
		if seen[device] {
			continue
		}
		seen[device] = true
		mounts = append(mounts, mountEntry{
			fsSpec: spec,
			fsFile: unescapeMountField(mount[4]),
			fsType: fs[0],
			device: device,
		})
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return mounts, nil
}

func ioctl(fd uintptr, request uintptr) error {
	return ioctlVia(syscall.Syscall, fd, request)
}

func ioctlVia(sys syscallFunc, fd uintptr, request uintptr) error {
	_, _, errno := sys(syscall.SYS_IOCTL, fd, request, 0)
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
