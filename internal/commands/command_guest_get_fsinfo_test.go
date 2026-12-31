package commands

import (
	"errors"
	"testing"

	"golang.org/x/sys/unix"
)

func TestHandleGuestGetFSInfo(t *testing.T) {
	t.Parallel()

	var mounts []string
	s := newTestService(t, func(env *Env) {
		mounts = fakeMounts(t, env, 2)
		env.Statfs = func(path string, st *unix.Statfs_t) error {
			if path == mounts[1] {
				return errors.New("boom")
			}
			st.Bsize, st.Frsize = 16, 4
			st.Blocks, st.Bfree, st.Bavail = 10, 3, 2
			return nil
		}
	})

	result, err := dispatch(s, "guest-get-fsinfo", "")
	if err != nil {
		t.Fatalf("guest-get-fsinfo: %v", err)
	}
	info, ok := result.Response.([]guestFilesystemInfo)
	if !ok {
		t.Fatalf("response type = %T, want []guestFilesystemInfo", result.Response)
	}
	if len(info) != 1 || info[0].Mountpoint != mounts[0] || info[0].Type != "ext4" {
		t.Fatalf("fsinfo = %#v, want only the first mount", info)
	}
	if got := info[0]; *got.UsedBytes != 28 || *got.TotalBytes != 36 || *got.TotalBytesPrivileged != 40 {
		t.Fatalf("used, total, privileged = %d, %d, %d; want 28, 36, 40",
			*got.UsedBytes, *got.TotalBytes, *got.TotalBytesPrivileged)
	}
}

func TestHandleGuestGetFSInfoMountTableError(t *testing.T) {
	t.Parallel()

	if _, err := dispatch(newTestService(t, nil), "guest-get-fsinfo", ""); err == nil {
		t.Fatal("expected missing mount table error")
	}
}

func TestPositiveUint64(t *testing.T) {
	t.Parallel()

	if got := positiveUint64(int32(-1)); got != 0 {
		t.Fatalf("positiveUint64(-1) = %d, want 0", got)
	}
	if got := positiveUint64(int64(4096)); got != 4096 {
		t.Fatalf("positiveUint64(4096) = %d, want 4096", got)
	}
}
