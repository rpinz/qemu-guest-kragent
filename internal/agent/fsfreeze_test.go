package agent

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func TestFreezeMountPointsRollsBackOnFreezeError(t *testing.T) {
	prevOpen := fsfreezeOpen
	prevClose := fsfreezeClose
	prevIoctl := fsfreezeIoctl
	t.Cleanup(func() {
		fsfreezeOpen = prevOpen
		fsfreezeClose = prevClose
		fsfreezeIoctl = prevIoctl
	})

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
	fsfreezeIoctl = func(_ uintptr, request uintptr) error {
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

	_, err := freezeMountPoints([]mountEntry{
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
	prevOpen := fsfreezeOpen
	prevClose := fsfreezeClose
	prevIoctl := fsfreezeIoctl
	t.Cleanup(func() {
		fsfreezeOpen = prevOpen
		fsfreezeClose = prevClose
		fsfreezeIoctl = prevIoctl
	})

	dir := t.TempDir()
	m1 := filepath.Join(dir, "m1")
	if err := os.WriteFile(m1, []byte("x"), 0o644); err != nil {
		t.Fatalf("WriteFile(%q): %v", m1, err)
	}
	missing := filepath.Join(dir, "missing")

	requests := make([]uintptr, 0, 2)
	fsfreezeIoctl = func(_ uintptr, request uintptr) error {
		requests = append(requests, request)
		if request == ioctlFITHAW {
			return syscall.EINVAL
		}
		return nil
	}

	_, err := freezeMountPoints([]mountEntry{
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
	prevMounts := fsfreezeMountsProvider
	prevOpen := fsfreezeOpen
	prevClose := fsfreezeClose
	prevIoctl := fsfreezeIoctl
	t.Cleanup(func() {
		fsfreezeMountsProvider = prevMounts
		fsfreezeOpen = prevOpen
		fsfreezeClose = prevClose
		fsfreezeIoctl = prevIoctl
	})

	dir := t.TempDir()
	m1 := filepath.Join(dir, "m1")
	m2 := filepath.Join(dir, "m2")
	for _, p := range []string{m1, m2} {
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatalf("WriteFile(%q): %v", p, err)
		}
	}

	fsfreezeMountsProvider = func() ([]mountEntry, error) {
		return []mountEntry{
			{fsFile: m1, fsSpec: "/dev/vda1", fsType: "ext4"},
			{fsFile: m2, fsSpec: "/dev/vdb1", fsType: "ext4"},
		}, nil
	}
	fsfreezeOpen = os.Open
	fsfreezeClose = func(f *os.File) error { return f.Close() }
	ops := make([]uintptr, 0, 8)
	thawCalls := 0
	fsfreezeIoctl = func(_ uintptr, req uintptr) error {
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

	if count, err := fsfreezeFreeze(); err != nil || count != 2 {
		t.Fatalf("fsfreezeFreeze = (%d, %v), want (2, nil)", count, err)
	}
	if count, err := fsfreezeFreezeList([]string{m2}); err != nil || count != 1 {
		t.Fatalf("fsfreezeFreezeList = (%d, %v), want (1, nil)", count, err)
	}
	if count, err := fsfreezeThaw(); err != nil || count != 2 {
		t.Fatalf("fsfreezeThaw = (%d, %v), want (2, nil)", count, err)
	}
	if count, err := fsfreezeThaw(); err != nil || count != 0 {
		t.Fatalf("fsfreezeThaw already thawed = (%d, %v), want (0, nil)", count, err)
	}

	if len(ops) < 5 {
		t.Fatalf("ioctl ops = %d, want at least 5", len(ops))
	}
}

func TestFsfreezeMountProviderErrorPaths(t *testing.T) {
	prevMounts := fsfreezeMountsProvider
	t.Cleanup(func() { fsfreezeMountsProvider = prevMounts })

	fsfreezeMountsProvider = func() ([]mountEntry, error) { return nil, errors.New("boom") }
	if _, err := fsfreezeFreeze(); err == nil {
		t.Fatal("expected fsfreezeFreeze provider error")
	}
	if _, err := fsfreezeFreezeList(nil); err == nil {
		t.Fatal("expected fsfreezeFreezeList provider error")
	}
	if _, err := fsfreezeThaw(); err == nil {
		t.Fatal("expected fsfreezeThaw provider error")
	}
}

func TestGetMountPointsParsesAndFilters(t *testing.T) {
	prevPath := fsfreezeMountsPath
	prevLstat := fsfreezeLstat
	prevReadlink := fsfreezeReadlink
	t.Cleanup(func() {
		fsfreezeMountsPath = prevPath
		fsfreezeLstat = prevLstat
		fsfreezeReadlink = prevReadlink
	})

	dir := t.TempDir()
	spec := filepath.Join(dir, "devA")
	if err := os.WriteFile(spec, []byte("x"), 0o644); err != nil {
		t.Fatalf("WriteFile(spec): %v", err)
	}
	dmSpec := filepath.Join(dir, "dm-1")
	if err := os.WriteFile(dmSpec, []byte("x"), 0o644); err != nil {
		t.Fatalf("WriteFile(dmSpec): %v", err)
	}

	symlinkSpec := filepath.Join(dir, "devB")
	if err := os.Symlink("/dev/dm-0", symlinkSpec); err != nil {
		t.Fatalf("Symlink: %v", err)
	}
	mountsFile := filepath.Join(dir, "mounts")
	content := strings.Join([]string{
		spec + " /mnt/a ext4 rw 0 0",
		spec + " /mnt/dup ext4 rw 0 0",
		dmSpec + " /mnt/dm ext4 rw 0 0",
		"/dev/loop1 /mnt/loop ext4 rw 0 0",
		symlinkSpec + " /mnt/symlink ext4 rw 0 0",
		"tmpfs /mnt/tmp tmpfs rw 0 0",
	}, "\n")
	if err := os.WriteFile(mountsFile, []byte(content), 0o644); err != nil {
		t.Fatalf("WriteFile(mounts): %v", err)
	}
	fsfreezeMountsPath = mountsFile
	fsfreezeLstat = func(path string) (os.FileInfo, error) {
		if path == "/dev/loop1" {
			path = spec
		}
		return os.Lstat(path)
	}
	fsfreezeReadlink = os.Readlink

	mounts, err := getMountPoints()
	if err != nil {
		t.Fatalf("getMountPoints: %v", err)
	}
	if len(mounts) != 5 {
		t.Fatalf("mounts = %#v, want five mounts including bind, loop and device-mapper mounts", mounts)
	}
	if mounts[0].fsFile != "/mnt/a" {
		t.Fatalf("mountpoint = %q, want /mnt/a", mounts[0].fsFile)
	}
	if mounts[1].fsFile != "/mnt/dup" {
		t.Fatalf("mountpoint = %q, want /mnt/dup", mounts[1].fsFile)
	}
	if mounts[2].fsFile != "/mnt/dm" || mounts[3].fsFile != "/mnt/loop" || mounts[4].fsFile != "/mnt/symlink" {
		t.Fatalf("mounts = %#v, want /mnt/dm, /mnt/loop and /mnt/symlink", mounts[2:])
	}
}

func TestGetMountPointsSkipsBrokenSpecEntries(t *testing.T) {
	prevPath := fsfreezeMountsPath
	prevLstat := fsfreezeLstat
	prevReadlink := fsfreezeReadlink
	t.Cleanup(func() {
		fsfreezeMountsPath = prevPath
		fsfreezeLstat = prevLstat
		fsfreezeReadlink = prevReadlink
	})

	dir := t.TempDir()
	validSpec := filepath.Join(dir, "valid")
	if err := os.WriteFile(validSpec, []byte("x"), 0o644); err != nil {
		t.Fatalf("WriteFile(validSpec): %v", err)
	}
	mountsFile := filepath.Join(dir, "mounts")
	content := strings.Join([]string{
		filepath.Join(dir, "missing") + " /mnt/missing ext4 rw 0 0",
		validSpec + " /mnt/ok ext4 rw 0 0",
	}, "\n")
	if err := os.WriteFile(mountsFile, []byte(content), 0o644); err != nil {
		t.Fatalf("WriteFile(mounts): %v", err)
	}
	fsfreezeMountsPath = mountsFile
	fsfreezeLstat = os.Lstat
	fsfreezeReadlink = os.Readlink

	mounts, err := getMountPoints()
	if err != nil {
		t.Fatalf("getMountPoints: %v", err)
	}
	if len(mounts) != 1 {
		t.Fatalf("mounts = %#v, want single valid mount", mounts)
	}
	if got, want := mounts[0].fsFile, "/mnt/ok"; got != want {
		t.Fatalf("mountpoint = %q, want %q", got, want)
	}
}

func TestGetMountPointsUnescapesAndSkipsMissingDevice(t *testing.T) {
	prevPath := fsfreezeMountsPath
	prevLstat := fsfreezeLstat
	prevReadlink := fsfreezeReadlink
	t.Cleanup(func() {
		fsfreezeMountsPath = prevPath
		fsfreezeLstat = prevLstat
		fsfreezeReadlink = prevReadlink
	})

	dir := t.TempDir()
	spec := filepath.Join(dir, "spec")
	if err := os.WriteFile(spec, []byte("x"), 0o644); err != nil {
		t.Fatalf("WriteFile(spec): %v", err)
	}
	mountsFile := filepath.Join(dir, "mounts")
	content := strings.Join([]string{
		"/dev/dm-0 /mnt/dm ext4 rw 0 0",
		spec + " /mnt/bean\\040ops ext4 rw 0 0",
	}, "\n")
	if err := os.WriteFile(mountsFile, []byte(content), 0o644); err != nil {
		t.Fatalf("WriteFile(mounts): %v", err)
	}
	fsfreezeMountsPath = mountsFile
	// Hermetic: CI hosts with LVM or dm-crypt have a real /dev/dm-0.
	fsfreezeLstat = func(name string) (os.FileInfo, error) {
		if name == "/dev/dm-0" {
			return nil, &os.PathError{Op: "lstat", Path: name, Err: syscall.ENOENT}
		}
		return os.Lstat(name)
	}
	fsfreezeReadlink = os.Readlink

	mounts, err := getMountPoints()
	if err != nil {
		t.Fatalf("getMountPoints: %v", err)
	}
	if len(mounts) != 1 {
		t.Fatalf("mounts = %#v, want only the mount whose device exists", mounts)
	}
	if got, want := mounts[0].fsFile, "/mnt/bean ops"; got != want {
		t.Fatalf("mountpoint = %q, want %q", got, want)
	}
}

func TestIoctlErrorPath(t *testing.T) {
	prev := fsfreezeSyscall
	t.Cleanup(func() { fsfreezeSyscall = prev })

	fsfreezeSyscall = func(uintptr, uintptr, uintptr, uintptr) (uintptr, uintptr, syscall.Errno) {
		return 0, 0, 0
	}
	if err := ioctl(1, ioctlFIFREEZE); err != nil {
		t.Fatalf("ioctl success path: %v", err)
	}

	fsfreezeSyscall = func(uintptr, uintptr, uintptr, uintptr) (uintptr, uintptr, syscall.Errno) {
		return 0, 0, syscall.EPERM
	}
	if err := ioctl(1, ioctlFIFREEZE); err == nil {
		t.Fatal("expected ioctl error for EPERM")
	}
}

func TestFreezeMountPointsSpecialErrorBranches(t *testing.T) {
	prevOpen := fsfreezeOpen
	prevClose := fsfreezeClose
	prevIoctl := fsfreezeIoctl
	t.Cleanup(func() {
		fsfreezeOpen = prevOpen
		fsfreezeClose = prevClose
		fsfreezeIoctl = prevIoctl
	})

	dir := t.TempDir()
	m1 := filepath.Join(dir, "m1")
	m2 := filepath.Join(dir, "m2")
	for _, p := range []string{m1, m2} {
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatalf("WriteFile(%q): %v", p, err)
		}
	}
	fsfreezeOpen = os.Open
	fsfreezeClose = func(f *os.File) error { return f.Close() }
	ioctlCalls := 0
	fsfreezeIoctl = func(_ uintptr, req uintptr) error {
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
	count, err := freezeMountPoints([]mountEntry{{fsFile: m1}, {fsFile: m2}})
	if err != nil {
		t.Fatalf("freezeMountPoints busy/eopnotsupp: %v", err)
	}
	if count != 0 {
		t.Fatalf("count = %d, want 0 for busy and unsupported mounts", count)
	}

	call := 0
	fsfreezeIoctl = func(_ uintptr, req uintptr) error {
		if req == ioctlFITHAW {
			return errors.New("rollback failed")
		}
		call++
		if call == 1 {
			return nil
		}
		return syscall.EIO
	}
	_, err = freezeMountPoints([]mountEntry{{fsFile: m1}, {fsFile: m2}})
	if err == nil || !strings.Contains(err.Error(), "rollback thaw failed") {
		t.Fatalf("error = %v, want rollback failure annotation", err)
	}
	if !errors.Is(err, syscall.EIO) {
		t.Fatalf("error = %v, want the freeze errno to stay wrapped after a failed rollback", err)
	}
}

func TestThawMountPathsErrorBranches(t *testing.T) {
	prevOpen := fsfreezeOpen
	prevClose := fsfreezeClose
	prevIoctl := fsfreezeIoctl
	t.Cleanup(func() {
		fsfreezeOpen = prevOpen
		fsfreezeClose = prevClose
		fsfreezeIoctl = prevIoctl
	})

	dir := t.TempDir()
	m := filepath.Join(dir, "m")
	if err := os.WriteFile(m, []byte("x"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	fsfreezeOpen = os.Open
	fsfreezeClose = func(f *os.File) error { return f.Close() }
	fsfreezeIoctl = func(_ uintptr, _ uintptr) error { return syscall.EINVAL }
	if err := thawMountPaths([]string{m}); err != nil {
		t.Fatalf("thawMountPaths should ignore EINVAL: %v", err)
	}

	fsfreezeIoctl = func(_ uintptr, _ uintptr) error { return syscall.EIO }
	if err := thawMountPaths([]string{m}); err == nil {
		t.Fatal("expected thawMountPaths error")
	}

	if err := thawMountPaths([]string{filepath.Join(dir, "missing")}); err == nil {
		t.Fatal("expected thawMountPaths open error")
	}
}

func TestWithFreezeRollbackErrBranches(t *testing.T) {
	if got := withFreezeRollbackErr(nil, errors.New("base")); got == nil || got.Error() != "base" {
		t.Fatalf("withFreezeRollbackErr nil paths = %v, want base", got)
	}

	prevOpen := fsfreezeOpen
	prevClose := fsfreezeClose
	prevIoctl := fsfreezeIoctl
	t.Cleanup(func() {
		fsfreezeOpen = prevOpen
		fsfreezeClose = prevClose
		fsfreezeIoctl = prevIoctl
	})

	path := filepath.Join(t.TempDir(), "m")
	if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	fsfreezeOpen = os.Open
	fsfreezeClose = func(f *os.File) error { return f.Close() }
	fsfreezeIoctl = func(_ uintptr, _ uintptr) error { return syscall.EINVAL }
	baseErr := errors.New("base")
	if got := withFreezeRollbackErr([]string{path}, baseErr); !errors.Is(got, baseErr) || got.Error() != baseErr.Error() {
		t.Fatalf("withFreezeRollbackErr rollback success = %v, want base err", got)
	}
}

func TestFsfreezeCloseErrorBranches(t *testing.T) {
	prevOpen := fsfreezeOpen
	prevClose := fsfreezeClose
	prevIoctl := fsfreezeIoctl
	prevMounts := fsfreezeMountsProvider
	t.Cleanup(func() {
		fsfreezeOpen = prevOpen
		fsfreezeClose = prevClose
		fsfreezeIoctl = prevIoctl
		fsfreezeMountsProvider = prevMounts
	})

	path := filepath.Join(t.TempDir(), "m")
	if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	fsfreezeOpen = os.Open
	fsfreezeClose = func(*os.File) error { return errors.New("close failed") }
	fsfreezeIoctl = func(_ uintptr, req uintptr) error {
		if req == ioctlFITHAW {
			return syscall.EINVAL
		}
		return nil
	}
	fsfreezeMountsProvider = func() ([]mountEntry, error) { return []mountEntry{{fsFile: path}}, nil }
	if _, err := freezeMountPoints([]mountEntry{{fsFile: path}}); err == nil {
		t.Fatal("expected freeze close error")
	}
	if _, err := fsfreezeThaw(); err == nil {
		t.Fatal("expected fsfreezeThaw close error")
	}
	if err := thawMountPaths([]string{path}); err == nil {
		t.Fatal("expected thawMountPaths close error")
	}
}

func TestFsfreezeFreezeListDistinguishesOmittedAndEmpty(t *testing.T) {
	prevMounts := fsfreezeMountsProvider
	prevOpen := fsfreezeOpen
	prevClose := fsfreezeClose
	prevIoctl := fsfreezeIoctl
	t.Cleanup(func() {
		fsfreezeMountsProvider = prevMounts
		fsfreezeOpen = prevOpen
		fsfreezeClose = prevClose
		fsfreezeIoctl = prevIoctl
	})

	path := filepath.Join(t.TempDir(), "m")
	if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	fsfreezeMountsProvider = func() ([]mountEntry, error) { return []mountEntry{{fsFile: path}}, nil }
	fsfreezeOpen = os.Open
	fsfreezeClose = func(f *os.File) error { return f.Close() }
	fsfreezeIoctl = func(_ uintptr, _ uintptr) error { return nil }

	count, err := fsfreezeFreezeList(nil)
	if err != nil {
		t.Fatalf("fsfreezeFreezeList: %v", err)
	}
	if count != 1 {
		t.Fatalf("count = %d, want 1", count)
	}
	if count, err := fsfreezeFreezeList([]string{}); err != nil || count != 0 {
		t.Fatalf("explicit empty mount list = (%d, %v), want (0, nil)", count, err)
	}
}

func TestGetMountPointsScannerError(t *testing.T) {
	prevPath := fsfreezeMountsPath
	t.Cleanup(func() { fsfreezeMountsPath = prevPath })

	path := filepath.Join(t.TempDir(), "mounts")
	longLine := "/" + strings.Repeat("a", 70*1024) + " /mnt ext4 rw 0 0\n"
	if err := os.WriteFile(path, []byte(longLine), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	fsfreezeMountsPath = path
	if _, err := getMountPoints(); err == nil {
		t.Fatal("expected scanner token-too-long error")
	}
}
