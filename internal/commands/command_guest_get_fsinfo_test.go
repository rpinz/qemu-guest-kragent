package commands

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"
)

func TestHandleGuestGetFSInfo(t *testing.T) {
	t.Parallel()

	var mounts []string
	s := newTestService(t, func(env *Env) {
		mounts = fakeMounts(t, env, 2)
		writeTestFile(t, env.Paths.Mounts, fmt.Sprintf(
			"10 1 252:1 / %s rw - ext4 /dev/missing-alias rw\n"+
				"11 1 0:42 / %s rw - btrfs /dev/dm-0 rw\n", mounts[0], mounts[1]))
		sys := t.TempDir()
		env.Paths.SysDevBlock = filepath.Join(sys, "dev", "block")
		controller := filepath.Join(sys, "devices", "pci0000:00", "0000:00:05.0")
		partition := filepath.Join(controller, "virtio0", "block", "vda", "vda1")
		stack := filepath.Join(sys, "devices", "virtual", "block", "dm-0")
		writeTestFile(t, filepath.Join(partition, "uevent"), "DEVNAME=vda1\nDEVTYPE=partition\n")
		symlinkForFSInfo(t, "/sys/bus/pci/drivers/virtio-pci", filepath.Join(controller, "driver"))
		symlinkForFSInfo(t, partition, filepath.Join(env.Paths.SysDevBlock, "252:1"))
		symlinkForFSInfo(t, stack, filepath.Join(env.Paths.SysDevBlock, "253:0"))
		symlinkForFSInfo(t, partition, filepath.Join(stack, "slaves", "vda1"))
		env.Stat = func(path string, st *unix.Stat_t) error {
			switch path {
			case "/dev/dm-0":
				st.Mode = unix.S_IFBLK
				st.Rdev = unix.Mkdev(253, 0)
			default:
				return os.ErrNotExist
			}
			return nil
		}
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
	if len(info) != 2 || info[0].Mountpoint != mounts[0] || info[1].Mountpoint != mounts[1] || info[0].Type != "ext4" {
		t.Fatalf("fsinfo = %#v, want both mounts", info)
	}
	if info[0].Name != "vda1" || info[1].Name != "dm-0" {
		t.Fatalf("filesystem names = %q and %q, want vda1 and dm-0", info[0].Name, info[1].Name)
	}
	if got := info[0]; *got.UsedBytes != 28 || *got.TotalBytes != 36 || *got.TotalBytesPrivileged != 40 {
		t.Fatalf("used, total, privileged = %d, %d, %d; want 28, 36, 40",
			*got.UsedBytes, *got.TotalBytes, *got.TotalBytesPrivileged)
	}
	if got := info[1]; got.UsedBytes != nil || got.TotalBytes != nil || got.TotalBytesPrivileged != nil {
		t.Fatalf("fsinfo for %s should omit unavailable capacity fields: %#v", mounts[1], got)
	}
	disk := guestDiskAddress{PCIController: guestPCIAddress{Slot: 5}, BusType: "virtio", Dev: "/dev/vda1"}
	for _, entry := range info {
		if len(entry.Disk) != 1 || entry.Disk[0] != disk {
			t.Errorf("disk for %s = %+v, want %+v", entry.Mountpoint, entry.Disk, disk)
		}
	}
}

func symlinkForFSInfo(t *testing.T, target, link string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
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
