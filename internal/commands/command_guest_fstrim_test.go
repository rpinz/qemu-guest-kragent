package commands

import (
	"math"
	"path/filepath"
	"syscall"
	"testing"
)

func TestHandleGuestFstrim(t *testing.T) {
	t.Parallel()

	var mounts []string
	s := newTestService(t, func(env *Env) {
		mounts = fakeMounts(t, env, 2)
		env.FstrimIoctl = func(fd uintptr, r *fstrimRange) syscall.Errno {
			if r.Minlen != 4096 {
				t.Errorf("minlen = %d, want 4096", r.Minlen)
			}
			if path := fdPath(t, fd); path == mounts[1] {
				return syscall.EPERM
			}
			r.Len, r.Minlen = 1024, 8192
			return 0
		}
	})

	result, err := dispatch(s, "guest-fstrim", `{"minimum":4096}`)
	if err != nil {
		t.Fatalf("guest-fstrim: %v", err)
	}
	resp, ok := result.Response.(guestFilesystemTrimResponse)
	if !ok {
		t.Fatalf("response type = %T, want guestFilesystemTrimResponse", result.Response)
	}
	if len(resp.Paths) != 2 {
		t.Fatalf("paths = %#v, want two entries", resp.Paths)
	}
	ok0 := resp.Paths[0]
	if ok0.Path != mounts[0] || ok0.Trimmed == nil || *ok0.Trimmed != 1024 ||
		ok0.Minimum == nil || *ok0.Minimum != 8192 || ok0.Error != "" {
		t.Fatalf("trimmed mount = %#v, want 1024 bytes at effective minimum 8192", ok0)
	}
	if failed := resp.Paths[1]; failed.Path != mounts[1] || failed.Error == "" || failed.Minimum != nil {
		t.Fatalf("failed mount = %#v, want an error without effective minimum", failed)
	}
}

func TestHandleGuestFstrimErrors(t *testing.T) {
	t.Parallel()

	s := newTestService(t, nil)
	if _, err := dispatch(s, "guest-fstrim", `{`); err == nil {
		t.Fatal("expected invalid args error")
	}
	if _, err := dispatch(s, "guest-fstrim", `{"minimum":-1}`); err == nil {
		t.Fatal("negative minimum must be rejected")
	}
	if _, err := dispatch(s, "guest-fstrim", `{}`); err == nil {
		t.Fatal("expected missing mount table error")
	}
}

func TestRunFstrimOnMount(t *testing.T) {
	t.Parallel()

	var errno syscall.Errno
	var length uint64
	s := newTestService(t, func(env *Env) {
		env.FstrimIoctl = func(_ uintptr, r *fstrimRange) syscall.Errno {
			r.Len = length
			return errno
		}
	})
	path := filepath.Join(t.TempDir(), "mnt")
	writeTestFile(t, path, "x")

	length = ^uint64(0)
	if trimmed, _, err := s.runFstrimOnMount(path, 0); err != nil || trimmed != math.MaxInt64 {
		t.Fatalf("trimmed = %d, %v; want MaxInt64 clamp", trimmed, err)
	}
	if _, _, err := s.runFstrimOnMount(path, -1); err == nil {
		t.Fatal("expected negative minimum error")
	}
	errno = syscall.EPERM
	if _, _, err := s.runFstrimOnMount(path, 0); err == nil {
		t.Fatal("expected syscall error")
	}
	if _, _, err := s.runFstrimOnMount(filepath.Join(path, "missing"), 0); err == nil {
		t.Fatal("expected open error")
	}
}

func TestFstrimIoctlVia(t *testing.T) {
	t.Parallel()

	r := &fstrimRange{}
	errno := fstrimIoctlVia(func(trap, a1, a2, a3 uintptr) (uintptr, uintptr, syscall.Errno) {
		if trap != syscall.SYS_IOCTL || a1 != 3 || a2 != ioctlFITRIM || a3 == 0 {
			t.Errorf("syscall(%d, %d, %#x, %#x)", trap, a1, a2, a3)
		}
		return 0, 0, syscall.EPERM
	}, 3, r)
	if errno != syscall.EPERM {
		t.Fatalf("errno = %v, want EPERM", errno)
	}
}
