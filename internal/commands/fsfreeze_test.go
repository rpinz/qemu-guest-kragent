package commands

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"golang.org/x/sys/unix"
)

func TestFreezeMountPointsRollsBackOnFreezeError(t *testing.T) {
	t.Parallel()

	s := newTestService(t, nil)

	dir := t.TempDir()
	m1 := filepath.Join(dir, "m1")
	m2 := filepath.Join(dir, "m2")
	for _, p := range []string{m1, m2} {
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatalf("WriteFile(%q): %v", p, err)
		}
	}

	callIdx := 0
	requests := make([]uintptr, 0, 4)
	s.env.FreezeIoctl = func(_ uintptr, request uintptr) error {
		callIdx++
		requests = append(requests, request)
		switch callIdx {
		case 1:
			return nil // freeze m2
		case 2:
			return syscall.EIO // freeze m1 fails
		case 3:
			return nil // rollback thaw m2
		case 4:
			return syscall.EINVAL
		default:
			t.Fatalf("unexpected ioctl call %d", callIdx)
			return nil
		}
	}

	_, err := s.freezeMountPoints([]mountEntry{
		{fsFile: m1},
		{fsFile: m2},
	})
	if err == nil {
		t.Fatal("expected freezeMountPoints error")
	}
	if len(requests) != 4 {
		t.Fatalf("ioctl calls = %d, want 4", len(requests))
	}
	if got, want := requests[0], uintptr(ioctlFIFREEZE); got != want {
		t.Fatalf("request[0] = %#x, want %#x", got, want)
	}
	if got, want := requests[1], uintptr(ioctlFIFREEZE); got != want {
		t.Fatalf("request[1] = %#x, want %#x", got, want)
	}
	if got, want := requests[2], uintptr(ioctlFITHAW); got != want {
		t.Fatalf("request[2] = %#x, want %#x", got, want)
	}
}

func TestFreezeMountPointsRollsBackOnOpenError(t *testing.T) {
	t.Parallel()

	s := newTestService(t, nil)

	dir := t.TempDir()
	m1 := filepath.Join(dir, "m1")
	if err := os.WriteFile(m1, []byte("x"), 0o644); err != nil {
		t.Fatalf("WriteFile(%q): %v", m1, err)
	}
	missing := filepath.Join(dir, "missing")

	requests := make([]uintptr, 0, 2)
	s.env.FreezeIoctl = func(_ uintptr, request uintptr) error {
		requests = append(requests, request)
		if request == ioctlFITHAW {
			return syscall.EINVAL
		}
		return nil
	}

	_, err := s.freezeMountPoints([]mountEntry{
		{fsFile: missing},
		{fsFile: m1},
	})
	if err == nil {
		t.Fatal("expected freezeMountPoints error")
	}
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("error = %v, want not-exist", err)
	}
	if len(requests) != 2 {
		t.Fatalf("ioctl calls = %d, want 2", len(requests))
	}
	if got, want := requests[0], uintptr(ioctlFIFREEZE); got != want {
		t.Fatalf("request[0] = %#x, want %#x", got, want)
	}
	if got, want := requests[1], uintptr(ioctlFITHAW); got != want {
		t.Fatalf("request[1] = %#x, want %#x", got, want)
	}
}

func TestFsfreezeWrapperFunctions(t *testing.T) {
	t.Parallel()

	s := newTestService(t, nil)

	dir := t.TempDir()
	m1 := filepath.Join(dir, "m1")
	m2 := filepath.Join(dir, "m2")
	for _, p := range []string{m1, m2} {
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatalf("WriteFile(%q): %v", p, err)
		}
	}

	writeMountTable(t, s.env.Paths.Mounts, m1, m2)
	s.env.Open = os.Open
	s.env.CloseFile = func(f *os.File) error { return f.Close() }
	ops := make([]uintptr, 0, 8)
	thawCalls := 0
	s.env.FreezeIoctl = func(_ uintptr, req uintptr) error {
		ops = append(ops, req)
		if req == ioctlFITHAW {
			thawCalls++
			switch thawCalls {
			case 3, 5:
				return syscall.EINVAL
			case 6, 7:
				return syscall.EOPNOTSUPP
			}
		}
		return nil
	}

	if count, err := s.fsfreezeFreeze(); err != nil || count != 2 {
		t.Fatalf("fsfreezeFreeze = (%d, %v), want (2, nil)", count, err)
	}
	if count, err := s.fsfreezeFreezeList([]string{m2}); err != nil || count != 1 {
		t.Fatalf("fsfreezeFreezeList = (%d, %v), want (1, nil)", count, err)
	}
	if count, err := s.fsfreezeThaw(); err != nil || count != 2 {
		t.Fatalf("fsfreezeThaw = (%d, %v), want (2, nil)", count, err)
	}
	if count, err := s.fsfreezeThaw(); err != nil || count != 0 {
		t.Fatalf("fsfreezeThaw already thawed = (%d, %v), want (0, nil)", count, err)
	}

	if len(ops) < 5 {
		t.Fatalf("ioctl ops = %d, want at least 5", len(ops))
	}
}

func TestFsfreezeMountProviderErrorPaths(t *testing.T) {
	t.Parallel()

	s := newTestService(t, nil)

	if _, err := s.fsfreezeFreeze(); err == nil {
		t.Fatal("expected fsfreezeFreeze provider error")
	}
	if _, err := s.fsfreezeFreezeList(nil); err == nil {
		t.Fatal("expected fsfreezeFreezeList provider error")
	}
	if _, err := s.fsfreezeThaw(); err == nil {
		t.Fatal("expected fsfreezeThaw provider error")
	}
}

func TestGetMountPointsUsesKernelDeviceIdentity(t *testing.T) {
	t.Parallel()

	s := newTestService(t, nil)
	writeTestFile(t, s.env.Paths.Mounts, `invalid line
1 2 8:1 / /mnt/bean\040ops rw shared:5 - ext4 /dev/missing\040alias rw
2 1 8:1 /sub /mnt/bind rw - ext4 /dev/other-alias rw
3 1 0:32 / /mnt/nfs rw - nfs server:/source rw
4 1 0:33 / /mnt/tmp rw - tmpfs tmpfs rw
5 1 0:34 / /mnt/btrfs rw - btrfs /dev/btrfs rw
6 1 0:35 /sub /mnt/btrfs-subvol rw - btrfs /dev/btrfs rw
7 1 0:36 / /mnt/btrfs-missing rw - btrfs /dev/gone rw
8 1 broken / /mnt/invalid rw - ext4 /dev/other rw
`)
	s.env.Stat = func(path string, st *unix.Stat_t) error {
		if path != "/dev/btrfs" {
			return os.ErrNotExist
		}
		st.Mode, st.Rdev = unix.S_IFBLK, unix.Mkdev(8, 2)
		return nil
	}

	mounts, err := s.getMountPoints()
	if err != nil || len(mounts) != 3 {
		t.Fatalf("getMountPoints = %#v, %v; want three distinct filesystems", mounts, err)
	}
	if mounts[0].fsFile != "/mnt/bean ops" || mounts[0].fsSpec != "/dev/missing alias" ||
		mounts[0].device != unix.Mkdev(8, 1) || mounts[1].fsFile != "/mnt/btrfs" ||
		mounts[1].device != unix.Mkdev(8, 2) || mounts[2].fsFile != "/mnt/btrfs-missing" {
		t.Fatalf("mounts = %#v, want ext4 and btrfs mounts even when their aliases are missing", mounts)
	}
}

func TestIoctlErrorPath(t *testing.T) {
	t.Parallel()

	ok := func(uintptr, uintptr, uintptr, uintptr) (uintptr, uintptr, syscall.Errno) {
		return 0, 0, 0
	}
	if err := ioctlVia(ok, 1, ioctlFIFREEZE); err != nil {
		t.Fatalf("ioctl success path: %v", err)
	}

	eperm := func(uintptr, uintptr, uintptr, uintptr) (uintptr, uintptr, syscall.Errno) {
		return 0, 0, syscall.EPERM
	}
	if err := ioctlVia(eperm, 1, ioctlFIFREEZE); err == nil {
		t.Fatal("expected ioctl error for EPERM")
	}
}

func TestFreezeMountPointsSpecialErrorBranches(t *testing.T) {
	t.Parallel()

	s := newTestService(t, nil)

	dir := t.TempDir()
	m1 := filepath.Join(dir, "m1")
	m2 := filepath.Join(dir, "m2")
	for _, p := range []string{m1, m2} {
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatalf("WriteFile(%q): %v", p, err)
		}
	}
	s.env.Open = os.Open
	s.env.CloseFile = func(f *os.File) error { return f.Close() }
	ioctlCalls := 0
	s.env.FreezeIoctl = func(_ uintptr, req uintptr) error {
		ioctlCalls++
		if req == ioctlFITHAW {
			return errors.New("rollback failed")
		}
		if ioctlCalls == 1 {
			return syscall.EBUSY
		}
		if ioctlCalls == 2 {
			return syscall.EOPNOTSUPP
		}
		return nil
	}
	count, err := s.freezeMountPoints([]mountEntry{{fsFile: m1}, {fsFile: m2}})
	if err != nil {
		t.Fatalf("freezeMountPoints busy/eopnotsupp: %v", err)
	}
	if count != 0 {
		t.Fatalf("count = %d, want 0 for busy and unsupported mounts", count)
	}

	call := 0
	s.env.FreezeIoctl = func(_ uintptr, req uintptr) error {
		if req == ioctlFITHAW {
			return errors.New("rollback failed")
		}
		call++
		if call == 1 {
			return nil
		}
		return syscall.EIO
	}
	_, err = s.freezeMountPoints([]mountEntry{{fsFile: m1}, {fsFile: m2}})
	if err == nil || !strings.Contains(err.Error(), "rollback thaw failed") {
		t.Fatalf("error = %v, want rollback failure annotation", err)
	}
	if !errors.Is(err, syscall.EIO) {
		t.Fatalf("error = %v, want the freeze errno to stay wrapped after a failed rollback", err)
	}
}

func TestThawMountPathsErrorBranches(t *testing.T) {
	t.Parallel()

	s := newTestService(t, nil)

	dir := t.TempDir()
	m := filepath.Join(dir, "m")
	if err := os.WriteFile(m, []byte("x"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	s.env.Open = os.Open
	s.env.CloseFile = func(f *os.File) error { return f.Close() }
	s.env.FreezeIoctl = func(_ uintptr, _ uintptr) error { return syscall.EINVAL }
	if err := s.thawMountPaths([]string{m}); err != nil {
		t.Fatalf("thawMountPaths should ignore EINVAL: %v", err)
	}

	s.env.FreezeIoctl = func(_ uintptr, _ uintptr) error { return syscall.EIO }
	if err := s.thawMountPaths([]string{m}); err == nil {
		t.Fatal("expected thawMountPaths error")
	}

	if err := s.thawMountPaths([]string{filepath.Join(dir, "missing")}); err == nil {
		t.Fatal("expected thawMountPaths open error")
	}
}

func TestWithFreezeRollbackErrBranches(t *testing.T) {
	t.Parallel()

	s := newTestService(t, nil)
	if got := s.withFreezeRollbackErr(nil, errors.New("base")); got == nil || got.Error() != "base" {
		t.Fatalf("withFreezeRollbackErr nil paths = %v, want base", got)
	}

	path := filepath.Join(t.TempDir(), "m")
	if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	s.env.Open = os.Open
	s.env.CloseFile = func(f *os.File) error { return f.Close() }
	s.env.FreezeIoctl = func(_ uintptr, _ uintptr) error { return syscall.EINVAL }
	baseErr := errors.New("base")
	if got := s.withFreezeRollbackErr([]string{path}, baseErr); !errors.Is(got, baseErr) || got.Error() != baseErr.Error() {
		t.Fatalf("withFreezeRollbackErr rollback success = %v, want base err", got)
	}
}

func TestFsfreezeCloseErrorBranches(t *testing.T) {
	t.Parallel()

	s := newTestService(t, nil)

	path := filepath.Join(t.TempDir(), "m")
	if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	s.env.Open = os.Open
	s.env.CloseFile = func(*os.File) error { return errors.New("close failed") }
	s.env.FreezeIoctl = func(_ uintptr, req uintptr) error {
		if req == ioctlFITHAW {
			return syscall.EINVAL
		}
		return nil
	}
	writeMountTable(t, s.env.Paths.Mounts, path)
	if _, err := s.freezeMountPoints([]mountEntry{{fsFile: path}}); err == nil {
		t.Fatal("expected freeze close error")
	}
	if _, err := s.fsfreezeThaw(); err == nil {
		t.Fatal("expected fsfreezeThaw close error")
	}
	if err := s.thawMountPaths([]string{path}); err == nil {
		t.Fatal("expected thawMountPaths close error")
	}
}

func TestFsfreezeFreezeListDistinguishesOmittedAndEmpty(t *testing.T) {
	t.Parallel()

	s := newTestService(t, nil)

	path := filepath.Join(t.TempDir(), "m")
	if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	writeMountTable(t, s.env.Paths.Mounts, path)
	s.env.Open = os.Open
	s.env.CloseFile = func(f *os.File) error { return f.Close() }
	s.env.FreezeIoctl = func(_ uintptr, _ uintptr) error { return nil }

	count, err := s.fsfreezeFreezeList(nil)
	if err != nil {
		t.Fatalf("fsfreezeFreezeList: %v", err)
	}
	if count != 1 {
		t.Fatalf("count = %d, want 1", count)
	}
	if count, err := s.fsfreezeFreezeList([]string{}); err != nil || count != 0 {
		t.Fatalf("explicit empty mount list = (%d, %v), want (0, nil)", count, err)
	}
}

func TestGetMountPointsScannerError(t *testing.T) {
	t.Parallel()

	s := newTestService(t, nil)

	path := filepath.Join(t.TempDir(), "mounts")
	longLine := "/" + strings.Repeat("a", 70*1024) + " /mnt ext4 rw 0 0\n"
	if err := os.WriteFile(path, []byte(longLine), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	s.env.Paths.Mounts = path
	if _, err := s.getMountPoints(); err == nil {
		t.Fatal("expected scanner token-too-long error")
	}
}
